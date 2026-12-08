// Paquete cliente: comunicación del cliente con el servidor. Arma las peticiones, guarda el token
// y controla el tiempo de espera (10 s).
package cliente

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"correo/internal/modelo"
)

const EsperaMaxima = 10 * time.Second

// ErrorServidor es un error que el servidor devolvió con un mensaje para mostrar al usuario.
type ErrorServidor struct {
	Estado  int
	Mensaje string
}

func (e *ErrorServidor) Error() string { return e.Mensaje }

// ClienteCorreo envía las peticiones al servidor Go y guarda la sesión en memoria (nunca la contraseña).
type ClienteCorreo struct {
	base   string
	http   *http.Client
	sesion modelo.Sesion
}

// Nuevo crea el cliente. Si rutaCA no está vacía, se confía en ese certificado (certificado autofirmado de pruebas).
func Nuevo(baseURL, rutaCA string) (*ClienteCorreo, error) {
	transporte := &http.Transport{}
	if rutaCA != "" {
		pem, err := os.ReadFile(rutaCA)
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer el certificado del servidor (%s): %w", rutaCA, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("el archivo %s no contiene un certificado válido", rutaCA)
		}
		transporte.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &ClienteCorreo{
		base: strings.TrimRight(baseURL, "/"),
		http: &http.Client{Timeout: EsperaMaxima, Transport: transporte},
	}, nil
}

func (c *ClienteCorreo) Usuario() modelo.Usuario { return c.sesion.Usuario }
func (c *ClienteCorreo) EstaAutenticado() bool   { return c.sesion.Token != "" }

func vacio(s string) bool { return strings.TrimSpace(s) == "" }

// hacer envía la petición. Los errores de red se convierten en mensajes claros (tiempo de espera, servidor apagado).
func (c *ClienteCorreo) hacer(metodo, ruta string, cuerpo, destino any) error {
	var lector io.Reader
	if cuerpo != nil {
		b, _ := json.Marshal(cuerpo)
		lector = bytes.NewReader(b)
	}
	req, err := http.NewRequest(metodo, c.base+ruta, lector)
	if err != nil {
		return fmt.Errorf("la dirección del servidor no es válida: %w", err)
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.sesion.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.sesion.Token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return errors.New("el servidor no respondió en 10 segundos (tiempo de espera agotado). Revise la conexión e intente de nuevo")
		}
		return errors.New("no se pudo conectar con el servidor. Revise que esté encendido y que la dirección sea correcta")
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if destino != nil {
			if err := json.Unmarshal(datos, destino); err != nil {
				return errors.New("el servidor envió una respuesta que no se pudo leer")
			}
		}
		return nil
	}
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(datos, &e)
	if e.Error == "" {
		e.Error = "el servidor respondió con el código " + strconv.Itoa(resp.StatusCode)
	}
	if resp.StatusCode == http.StatusUnauthorized && c.EstaAutenticado() {
		// la sesión venció o se cerró: se descarta
		c.sesion = modelo.Sesion{}
		// el servidor ya puede traer la instrucción; no se repite
		if !strings.Contains(e.Error, "Inicie sesión de nuevo") {
			e.Error += " Inicie sesión de nuevo."
		}
	}
	return &ErrorServidor{Estado: resp.StatusCode, Mensaje: e.Error}
}

// IniciarSesion valida los campos antes de enviar (CP-04) y guarda el token recibido.
func (c *ClienteCorreo) IniciarSesion(correo, clave string) error {
	if vacio(correo) || clave == "" {
		return errors.New("escriba el correo y la contraseña")
	}
	var s modelo.Sesion
	if err := c.hacer(http.MethodPost, "/login", map[string]string{"correo": strings.TrimSpace(correo), "clave": clave}, &s); err != nil {
		return err
	}
	c.sesion = s
	return nil
}

// CerrarSesion avisa al servidor y descarta el token local.
func (c *ClienteCorreo) CerrarSesion() error {
	err := c.hacer(http.MethodPost, "/logout", nil, nil)
	c.sesion = modelo.Sesion{}
	return err
}

func (c *ClienteCorreo) Enviar(destinatario, asunto, contenido string) error {
	if vacio(destinatario) || vacio(asunto) || vacio(contenido) {
		return errors.New("complete el destinatario, el asunto y el contenido")
	}
	return c.hacer(http.MethodPost, "/mensajes", map[string]string{
		"destinatario": destinatario, "asunto": asunto, "contenido": contenido}, nil)
}

func (c *ClienteCorreo) ConsultarBandeja() ([]modelo.Mensaje, error) {
	var l []modelo.Mensaje
	err := c.hacer(http.MethodGet, "/bandeja", nil, &l)
	return l, err
}

func (c *ClienteCorreo) ConsultarEnviados() ([]modelo.Mensaje, error) {
	var l []modelo.Mensaje
	err := c.hacer(http.MethodGet, "/enviados", nil, &l)
	return l, err
}

func (c *ClienteCorreo) Leer(id int64) (modelo.Mensaje, error) {
	var m modelo.Mensaje
	err := c.hacer(http.MethodGet, "/mensajes/"+strconv.FormatInt(id, 10), nil, &m)
	return m, err
}

func (c *ClienteCorreo) Eliminar(id int64) error {
	return c.hacer(http.MethodDelete, "/mensajes/"+strconv.FormatInt(id, 10), nil, nil)
}

func (c *ClienteCorreo) RegistrarUsuario(nombre, correo, clave, rol string) error {
	if vacio(nombre) || vacio(correo) || clave == "" {
		return errors.New("complete el nombre, el correo y la contraseña inicial")
	}
	return c.hacer(http.MethodPost, "/usuarios", map[string]string{
		"nombre": nombre, "correo": correo, "clave": clave, "rol": rol}, nil)
}

func (c *ClienteCorreo) DesactivarUsuario(id int) error {
	return c.hacer(http.MethodPost, "/usuarios/"+strconv.Itoa(id)+"/desactivar", nil, nil)
}
