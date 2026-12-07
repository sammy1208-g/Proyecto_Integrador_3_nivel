package servidor_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"correo/internal/autenticacion"
	"correo/internal/metricas"
	"correo/internal/repositorio"
	"correo/internal/servidor"
)

const claveDePrueba = "ClavePrueba123"

type usuarioFalso struct {
	ID     int
	Nombre string
	Correo string
	Rol    string
	Activo bool
}

// fastAPIFalso imita al servicio de autenticación real (mismas rutas y códigos) para probar el servidor Go solo.
type fastAPIFalso struct {
	mu       sync.Mutex
	usuarios map[string]*usuarioFalso // por correo
	tokens   map[string]string        // token -> correo
	venc     map[string]bool          // tokens vencidos
	sig      int
	srv      *httptest.Server
}

func nuevoFastAPIFalso() *fastAPIFalso {
	f := &fastAPIFalso{usuarios: map[string]*usuarioFalso{}, tokens: map[string]string{}, venc: map[string]bool{}, sig: 1}
	f.agregar("Admin Prueba", "admin@empresa.test", "administrador")
	f.agregar("Ana Prueba", "ana@empresa.test", "usuario")
	f.agregar("Beto Prueba", "beto@empresa.test", "usuario")
	f.srv = httptest.NewServer(http.HandlerFunc(f.atender))
	return f
}

func (f *fastAPIFalso) agregar(nombre, correo, rol string) {
	f.usuarios[correo] = &usuarioFalso{ID: f.sig, Nombre: nombre, Correo: correo, Rol: rol, Activo: true}
	f.sig++
}

func (f *fastAPIFalso) error(w http.ResponseWriter, c int, d string) {
	w.WriteHeader(c)
	_ = json.NewEncoder(w).Encode(map[string]string{"detail": d})
}

func (f *fastAPIFalso) quien(r *http.Request) *usuarioFalso {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	correo, ok := f.tokens[tok]
	if !ok || f.venc[tok] {
		return nil
	}
	u := f.usuarios[correo]
	if u == nil || !u.Activo {
		return nil
	}
	return u
}

func (f *fastAPIFalso) atender(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	ruta := r.URL.Path
	switch {
	case ruta == "/auth/login":
		var d struct{ Correo, Clave string }
		_ = json.NewDecoder(r.Body).Decode(&d)
		u := f.usuarios[strings.ToLower(d.Correo)]
		if u == nil || !u.Activo || d.Clave != claveDePrueba {
			f.error(w, 401, "Correo o contraseña incorrectos.")
			return
		}
		tok := "token-" + strconv.Itoa(len(f.tokens)+1)
		f.tokens[tok] = u.Correo
		_ = json.NewEncoder(w).Encode(map[string]any{"token": tok, "tipo": "bearer", "rol": u.Rol, "expira_en_minutos": 15})
	case ruta == "/auth/me":
		u := f.quien(r)
		if u == nil {
			f.error(w, 401, "Sesión inválida o vencida. Inicie sesión de nuevo.")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": u.ID, "nombre": u.Nombre, "correo": u.Correo, "rol": u.Rol})
	case strings.HasPrefix(ruta, "/auth/existe/"):
		if f.quien(r) == nil {
			f.error(w, 401, "Sesión inválida o vencida.")
			return
		}
		u := f.usuarios[strings.TrimPrefix(ruta, "/auth/existe/")]
		_ = json.NewEncoder(w).Encode(map[string]bool{"existe": u != nil && u.Activo})
	case ruta == "/auth/registrar":
		u := f.quien(r)
		if u == nil {
			f.error(w, 401, "Sesión inválida.")
			return
		}
		if u.Rol != "administrador" {
			f.error(w, 403, "No tiene permisos para esta acción.")
			return
		}
		var d struct{ Nombre, Correo, Clave, Rol string }
		_ = json.NewDecoder(r.Body).Decode(&d)
		if f.usuarios[strings.ToLower(d.Correo)] != nil {
			f.error(w, 409, "Ese correo ya está registrado.")
			return
		}
		f.agregar(d.Nombre, strings.ToLower(d.Correo), d.Rol)
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"mensaje":"Usuario registrado."}`))
	case strings.HasPrefix(ruta, "/auth/desactivar/"):
		u := f.quien(r)
		if u == nil {
			f.error(w, 401, "Sesión inválida.")
			return
		}
		if u.Rol != "administrador" {
			f.error(w, 403, "No tiene permisos para esta acción.")
			return
		}
		id, _ := strconv.Atoi(strings.TrimPrefix(ruta, "/auth/desactivar/"))
		for _, x := range f.usuarios {
			if x.ID == id {
				x.Activo = false
				_, _ = w.Write([]byte(`{"mensaje":"Usuario desactivado."}`))
				return
			}
		}
		f.error(w, 404, "El usuario no existe.")
	default:
		f.error(w, 404, "ruta desconocida")
	}
}

func (f *fastAPIFalso) vencer(token string) { f.mu.Lock(); f.venc[token] = true; f.mu.Unlock() }
func (f *fastAPIFalso) cantidad() int       { f.mu.Lock(); defer f.mu.Unlock(); return len(f.usuarios) }

// entorno arma el servidor Go real con el repositorio en memoria y el FastAPI falso.
type entorno struct {
	api     *fastAPIFalso
	repo    *repositorio.RepositorioMemoria
	medidor *metricas.MedidorTiempos
	srv     *httptest.Server
}

func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	api := nuevoFastAPIFalso()
	aut, err := autenticacion.Nuevo(api.srv.URL, "", 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	repo := repositorio.NuevoMemoria()
	med := metricas.NuevoMedidor()
	s := httptest.NewServer(servidor.Nuevo(repo, aut, med).Manejador())
	t.Cleanup(func() { s.Close(); api.srv.Close() })
	return &entorno{api: api, repo: repo, medidor: med, srv: s}
}

// llamar hace una petición HTTP y devuelve el código y el cuerpo.
func (e *entorno) llamar(t *testing.T, metodo, ruta, token string, cuerpo any) (int, string) {
	t.Helper()
	var rd *strings.Reader
	if cuerpo != nil {
		b, _ := json.Marshal(cuerpo)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	req, _ := http.NewRequest(metodo, e.srv.URL+ruta, rd)
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, b.String()
}

func (e *entorno) token(t *testing.T, correo string) string {
	t.Helper()
	c, cuerpo := e.llamar(t, "POST", "/login", "", map[string]string{"correo": correo, "clave": claveDePrueba})
	if c != 200 {
		t.Fatalf("no se pudo iniciar sesión con %s: %d %s", correo, c, cuerpo)
	}
	var s struct{ Token string }
	_ = json.Unmarshal([]byte(cuerpo), &s)
	return s.Token
}

func (e *entorno) enviar(t *testing.T, token, para, asunto, contenido string) (int, string) {
	return e.llamar(t, "POST", "/mensajes", token, map[string]string{"destinatario": para, "asunto": asunto, "contenido": contenido})
}
