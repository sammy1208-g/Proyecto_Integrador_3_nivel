// Paquete autenticacion: comunicación con el servicio FastAPI (inicio de sesión y validación del token).
// La aplicación Go nunca guarda contraseñas: solo las reenvía a FastAPI por HTTPS.
package autenticacion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"correo/internal/modelo"
)

// ValidadorSesion es lo que el servidor necesita del servicio de autenticación.
type ValidadorSesion interface {
	IniciarSesion(ctx context.Context, correo, clave string) (modelo.Sesion, error)
	ValidarToken(ctx context.Context, token string) (modelo.Usuario, error)
	CerrarSesion(token string)
	ExisteUsuario(ctx context.Context, token, correo string) (bool, error)
	RegistrarUsuario(ctx context.Context, token, nombre, correo, clave, rol string) error
	DesactivarUsuario(ctx context.Context, token string, id int) error
}

// VidaMaximaToken es lo máximo que puede seguir siendo válido un token (FastAPI los emite por 15 minutos).
// Se guarda el cierre de sesión un poco más que eso.
const VidaMaximaToken = 20 * time.Minute

// AlmacenRevocados guarda las huellas de los tokens de sesiones cerradas para que sobrevivan a un reinicio.
// La implementa repositorio.RepositorioBD (SQLite).
type AlmacenRevocados interface {
	Revocar(huella string, hasta time.Time) error
	EstaRevocado(huella string) (bool, error)
}

// ClienteAutenticacion habla con FastAPI.
type ClienteAutenticacion struct {
	base      string
	http      *http.Client
	mu        sync.Mutex
	revocados map[string]bool  // huellas (SHA-256) de tokens de sesiones cerradas (copia rápida en memoria)
	almacen   AlmacenRevocados // copia permanente; puede ser nil (solo memoria)
}

// ConAlmacen hace que los cierres de sesión se guarden de forma permanente.
func (c *ClienteAutenticacion) ConAlmacen(a AlmacenRevocados) *ClienteAutenticacion {
	c.almacen = a
	return c
}

// Nuevo crea el cliente. Si rutaCA no está vacía, se confía en ese certificado (certificado autofirmado de pruebas).
func Nuevo(baseURL, rutaCA string, espera time.Duration) (*ClienteAutenticacion, error) {
	transporte := &http.Transport{}
	if rutaCA != "" {
		pem, err := os.ReadFile(rutaCA)
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer el certificado de FastAPI (%s): %w", rutaCA, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("el archivo %s no contiene un certificado válido", rutaCA)
		}
		transporte.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &ClienteAutenticacion{
		base:      baseURL,
		http:      &http.Client{Timeout: espera, Transport: transporte},
		revocados: map[string]bool{},
	}, nil
}

func huella(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// hacer envía la petición y traduce los errores de red y los códigos HTTP a errores del modelo.
func (c *ClienteAutenticacion) hacer(ctx context.Context, metodo, ruta, token string, cuerpo any, destino any) error {
	var lector io.Reader
	if cuerpo != nil {
		b, _ := json.Marshal(cuerpo)
		lector = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, c.base+ruta, lector)
	if err != nil {
		return fmt.Errorf("%w: %v", modelo.ErrServicioNoDisponible, err)
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: el servicio de autenticación no responde", modelo.ErrServicioNoDisponible)
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if destino != nil {
			if err := json.Unmarshal(datos, destino); err != nil {
				return fmt.Errorf("%w: respuesta no válida de FastAPI", modelo.ErrServicioNoDisponible)
			}
		}
		return nil
	}
	var e struct {
		Detail any `json:"detail"`
	}
	_ = json.Unmarshal(datos, &e)
	msg := ""
	if s, ok := e.Detail.(string); ok {
		msg = s
	}
	var base error
	switch resp.StatusCode {
	case 400, 422:
		base = modelo.ErrDatosInvalidos
	case 401:
		base = modelo.ErrNoAutorizado
	case 403:
		base = modelo.ErrProhibido
	case 404:
		base = modelo.ErrNoEncontrado
	case 409:
		base = modelo.ErrConflicto
	default:
		base = modelo.ErrServicioNoDisponible
	}
	if msg == "" {
		return base
	}
	return fmt.Errorf("%w: %s", base, msg)
}

// IniciarSesion envía las credenciales a FastAPI y devuelve la sesión con el token emitido.
func (c *ClienteAutenticacion) IniciarSesion(ctx context.Context, correo, clave string) (modelo.Sesion, error) {
	var r struct {
		Token    string `json:"token"`
		Rol      string `json:"rol"`
		ExpiraEn int    `json:"expira_en_minutos"`
	}
	err := c.hacer(ctx, http.MethodPost, "/auth/login", "", map[string]string{"correo": correo, "clave": clave}, &r)
	if err != nil {
		return modelo.Sesion{}, err
	}
	u, err := c.ValidarToken(ctx, r.Token)
	if err != nil {
		return modelo.Sesion{}, err
	}
	return modelo.Sesion{
		Token:   r.Token,
		Usuario: u,
		Expira:  time.Now().Add(time.Duration(r.ExpiraEn) * time.Minute),
	}, nil
}

// ValidarToken pregunta a FastAPI quién es el dueño del token. Un token cerrado en el servidor se rechaza sin preguntar.
func (c *ClienteAutenticacion) ValidarToken(ctx context.Context, token string) (modelo.Usuario, error) {
	if token == "" {
		return modelo.Usuario{}, fmt.Errorf("%w: se requiere iniciar sesión", modelo.ErrNoAutorizado)
	}
	h := huella(token)
	c.mu.Lock()
	cerrado := c.revocados[h]
	c.mu.Unlock()
	if !cerrado && c.almacen != nil {
		var err error
		if cerrado, err = c.almacen.EstaRevocado(h); err != nil {
			// no se puede comprobar si la sesión fue cerrada: por seguridad no se acepta
			return modelo.Usuario{}, fmt.Errorf("%w: no se pudo comprobar la sesión", modelo.ErrServicioNoDisponible)
		}
	}
	if cerrado {
		return modelo.Usuario{}, fmt.Errorf("%w: la sesión fue cerrada. Inicie sesión de nuevo", modelo.ErrNoAutorizado)
	}
	var u modelo.Usuario
	if err := c.hacer(ctx, http.MethodGet, "/auth/me", token, nil, &u); err != nil {
		return modelo.Usuario{}, err
	}
	u.Activo = true
	return u, nil
}

// CerrarSesion marca el token como cerrado: ya no se acepta aunque no haya vencido.
func (c *ClienteAutenticacion) CerrarSesion(token string) {
	h := huella(token)
	c.mu.Lock()
	c.revocados[h] = true
	c.mu.Unlock()
	if c.almacen != nil {
		if err := c.almacen.Revocar(h, time.Now().Add(VidaMaximaToken)); err != nil {
			// sigue cerrada en memoria; solo se perdería si se reinicia el servidor
			log.Println("aviso: no se pudo guardar el cierre de sesión:", err)
		}
	}
}

// ExisteUsuario consulta a FastAPI si el correo pertenece a un usuario activo.
func (c *ClienteAutenticacion) ExisteUsuario(ctx context.Context, token, correo string) (bool, error) {
	var r struct {
		Existe bool `json:"existe"`
	}
	err := c.hacer(ctx, http.MethodGet, "/auth/existe/"+url.PathEscape(correo), token, nil, &r)
	if err != nil {
		return false, err
	}
	return r.Existe, nil
}

// RegistrarUsuario crea un usuario en FastAPI (solo administrador; FastAPI vuelve a comprobarlo).
func (c *ClienteAutenticacion) RegistrarUsuario(ctx context.Context, token, nombre, correo, clave, rol string) error {
	return c.hacer(ctx, http.MethodPost, "/auth/registrar", token,
		map[string]string{"nombre": nombre, "correo": correo, "clave": clave, "rol": rol}, nil)
}

// DesactivarUsuario desactiva un usuario en FastAPI; su token deja de funcionar en la siguiente validación.
func (c *ClienteAutenticacion) DesactivarUsuario(ctx context.Context, token string, id int) error {
	return c.hacer(ctx, http.MethodPost, fmt.Sprintf("/auth/desactivar/%d", id), token, nil, nil)
}

// EsErrorDeRed indica si el error es de comunicación (para responder 504).
func EsErrorDeRed(err error) bool { return errors.Is(err, modelo.ErrServicioNoDisponible) }
