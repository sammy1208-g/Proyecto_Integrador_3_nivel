package gui

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"correo/internal/cliente"
	"correo/internal/modelo"
)

// servidorFalso imita al servidor Go. Si vencida es true, rechaza el token con 401.
type servidorFalso struct {
	vencida  bool
	enviados []map[string]string
}

func (s *servidorFalso) Handler() http.Handler {
	m := http.NewServeMux()
	responder := func(w http.ResponseWriter, estado int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(estado)
		_ = json.NewEncoder(w).Encode(v)
	}
	exigir := func(w http.ResponseWriter, r *http.Request) bool {
		if s.vencida || r.Header.Get("Authorization") == "" {
			responder(w, 401, map[string]string{"error": "Sesión inválida o vencida."})
			return false
		}
		return true
	}
	m.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		var d map[string]string
		_ = json.NewDecoder(r.Body).Decode(&d)
		rol := "usuario"
		if d["correo"] == "admin@empresa.test" {
			rol = "administrador"
		}
		if d["clave"] != "correcta123" {
			responder(w, 401, map[string]string{"error": "Correo o contraseña incorrectos."})
			return
		}
		responder(w, 200, modelo.Sesion{Token: "tok", Usuario: modelo.Usuario{ID: 1, Nombre: "Ana", Correo: d["correo"], Rol: rol, Activo: true}})
	})
	m.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) { responder(w, 200, map[string]string{}) })
	m.HandleFunc("GET /bandeja", func(w http.ResponseWriter, r *http.Request) {
		if exigir(w, r) {
			responder(w, 200, []modelo.Mensaje{{ID: 7, Remitente: "luis@empresa.test", Destinatario: "ana@empresa.test", Asunto: "Hola <b>equipo</b>", Fecha: time.Now()}})
		}
	})
	m.HandleFunc("GET /enviados", func(w http.ResponseWriter, r *http.Request) {
		if exigir(w, r) {
			responder(w, 200, []modelo.Mensaje{})
		}
	})
	m.HandleFunc("POST /mensajes", func(w http.ResponseWriter, r *http.Request) {
		if !exigir(w, r) {
			return
		}
		var d map[string]string
		_ = json.NewDecoder(r.Body).Decode(&d)
		if d["destinatario"] == "noexiste@empresa.test" {
			responder(w, 404, map[string]string{"error": "el destinatario no está registrado. Revise que el correo esté bien escrito"})
			return
		}
		s.enviados = append(s.enviados, d)
		responder(w, 201, map[string]string{})
	})
	m.HandleFunc("GET /mensajes/{id}", func(w http.ResponseWriter, r *http.Request) {
		if exigir(w, r) {
			responder(w, 200, modelo.Mensaje{ID: 7, Remitente: "luis@empresa.test", Destinatario: "ana@empresa.test", Asunto: "Hola", Contenido: "Texto del mensaje", Fecha: time.Now()})
		}
	})
	m.HandleFunc("DELETE /mensajes/{id}", func(w http.ResponseWriter, r *http.Request) {
		if exigir(w, r) {
			responder(w, 200, map[string]string{})
		}
	})
	m.HandleFunc("POST /usuarios", func(w http.ResponseWriter, r *http.Request) {
		if exigir(w, r) {
			responder(w, 201, map[string]string{})
		}
	})
	m.HandleFunc("POST /usuarios/{id}/desactivar", func(w http.ResponseWriter, r *http.Request) {
		if exigir(w, r) {
			responder(w, 200, map[string]string{})
		}
	})
	return m
}

type entorno struct {
	back *servidorFalso
	web  *httptest.Server
	http *http.Client
}

func nuevoEntorno(t *testing.T, urlServidor string) *entorno {
	t.Helper()
	e := &entorno{back: &servidorFalso{}}
	if urlServidor == "" {
		b := httptest.NewServer(e.back.Handler())
		t.Cleanup(b.Close)
		urlServidor = b.URL
	}
	app, err := Nueva(func() (*cliente.ClienteCorreo, error) { return cliente.Nuevo(urlServidor, "") })
	if err != nil {
		t.Fatal(err)
	}
	e.web = httptest.NewServer(app.Manejador())
	t.Cleanup(e.web.Close)
	jar, _ := cookiejar.New(nil)
	e.http = &http.Client{Jar: jar, Timeout: 15 * time.Second}
	return e
}

func (e *entorno) get(t *testing.T, ruta string) (int, string) {
	t.Helper()
	r, err := e.http.Get(e.web.URL + ruta)
	if err != nil {
		t.Fatal(err)
	}
	return leer(t, r)
}

func (e *entorno) post(t *testing.T, ruta string, campos url.Values) (int, string) {
	t.Helper()
	r, err := e.http.PostForm(e.web.URL+ruta, campos)
	if err != nil {
		t.Fatal(err)
	}
	return leer(t, r)
}

func leer(t *testing.T, r *http.Response) (int, string) {
	t.Helper()
	defer r.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := r.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return r.StatusCode, sb.String()
}

func (e *entorno) entrar(t *testing.T, correo string) {
	t.Helper()
	if _, cuerpo := e.post(t, "/login", url.Values{"correo": {correo}, "clave": {"correcta123"}}); !strings.Contains(cuerpo, "Bandeja de entrada") {
		t.Fatalf("no se pudo iniciar sesión: %s", cuerpo)
	}
}

func debeContener(t *testing.T, cuerpo string, textos ...string) {
	t.Helper()
	for _, x := range textos {
		if !strings.Contains(cuerpo, x) {
			t.Errorf("la página debía contener %q", x)
		}
	}
}

func TestLoginOcultaLaContrasenaYTieneEtiquetas(t *testing.T) {
	e := nuevoEntorno(t, "")
	_, c := e.get(t, "/login")
	debeContener(t, c, `type="password"`, `<label for="clave">Contraseña</label>`, `<label for="correo">Correo</label>`, `lang="es"`)
}

func TestLoginCorrectoEIncorrecto(t *testing.T) {
	e := nuevoEntorno(t, "")
	_, c := e.post(t, "/login", url.Values{"correo": {"ana@empresa.test"}, "clave": {"mala"}})
	debeContener(t, c, "Correo o contraseña incorrectos.", "Iniciar sesión")
	_, c = e.post(t, "/login", url.Values{"correo": {"ana@empresa.test"}, "clave": {"correcta123"}})
	debeContener(t, c, "Bandeja de entrada", "Ana", "Cerrar sesión")
}

func TestLoginCamposVacios(t *testing.T) {
	e := nuevoEntorno(t, "")
	_, c := e.post(t, "/login", url.Values{})
	debeContener(t, c, "escriba el correo y la contraseña")
}

func TestSinSesionNoSeHaceNada(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, ruta := range []string{"/bandeja", "/enviados", "/nuevo", "/mensaje/7", "/mensaje/7/eliminar", "/usuarios/nuevo", "/usuarios/desactivar"} {
		r, err := e.http.Get(e.web.URL + ruta)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
			t.Errorf("%s sin sesión debía redirigir a /login y dio %d", ruta, r.StatusCode)
		}
		r.Body.Close()
	}
	for _, ruta := range []string{"/nuevo", "/mensaje/7/eliminar", "/usuarios/nuevo", "/usuarios/desactivar", "/salir"} {
		r, err := e.http.PostForm(e.web.URL+ruta, url.Values{})
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
			t.Errorf("POST %s sin sesión debía redirigir a /login y dio %d", ruta, r.StatusCode)
		}
		r.Body.Close()
	}
}

func TestBandejaEscapaElHTML(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "ana@empresa.test")
	_, c := e.get(t, "/bandeja")
	if strings.Contains(c, "<b>equipo</b>") {
		t.Error("el asunto debía escaparse")
	}
	debeContener(t, c, "luis@empresa.test", "Nuevo")
}

func TestEnviarExitoYErrores(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "ana@empresa.test")
	_, c := e.post(t, "/nuevo", url.Values{"para": {"luis@empresa.test"}, "asunto": {"Hola"}, "contenido": {"Texto"}})
	debeContener(t, c, "Mensaje enviado.")
	if len(e.back.enviados) != 1 {
		t.Fatalf("el servidor debía recibir 1 mensaje y recibió %d", len(e.back.enviados))
	}
	_, c = e.post(t, "/nuevo", url.Values{"para": {"luis@empresa.test"}, "asunto": {""}, "contenido": {"Texto"}})
	debeContener(t, c, "complete el destinatario, el asunto y el contenido", `value="luis@empresa.test"`)
	_, c = e.post(t, "/nuevo", url.Values{"para": {"noexiste@empresa.test"}, "asunto": {"A"}, "contenido": {"B"}})
	debeContener(t, c, "Revise que el correo esté bien escrito")
}

func TestLeerEliminarYEnviados(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "ana@empresa.test")
	_, c := e.get(t, "/mensaje/7")
	debeContener(t, c, "Texto del mensaje")
	_, c = e.get(t, "/mensaje/7/eliminar")
	debeContener(t, c, "¿Seguro que desea eliminar")
	_, c = e.post(t, "/mensaje/7/eliminar", url.Values{})
	debeContener(t, c, "Mensaje eliminado.")
	_, c = e.get(t, "/enviados")
	debeContener(t, c, "No hay mensajes.")
	_, c = e.get(t, "/mensaje/abc")
	debeContener(t, c, "el número de mensaje no es válido")
}

func TestSoloAdministrador(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "ana@empresa.test")
	estado, c := e.get(t, "/usuarios/nuevo")
	if estado != http.StatusForbidden {
		t.Errorf("un usuario normal debía recibir 403 y recibió %d", estado)
	}
	debeContener(t, c, "solo para administradores")
	if strings.Contains(c, "Registrar usuario") {
		t.Error("el menú de administrador no debía mostrarse a un usuario normal")
	}
}

func TestAdministradorRegistraYDesactiva(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "admin@empresa.test")
	_, c := e.post(t, "/usuarios/nuevo", url.Values{"nombre": {"Eva"}, "correo": {"eva@empresa.test"}, "clave": {"claveSegura1"}, "rol": {"usuario"}})
	debeContener(t, c, "Usuario registrado.")
	_, c = e.post(t, "/usuarios/nuevo", url.Values{"nombre": {""}, "correo": {"eva@empresa.test"}, "clave": {"x"}})
	debeContener(t, c, "complete el nombre, el correo y la contraseña inicial")
	_, c = e.post(t, "/usuarios/desactivar", url.Values{"id": {"3"}})
	debeContener(t, c, "No se desactivó a nadie")
	_, c = e.post(t, "/usuarios/desactivar", url.Values{"id": {"abc"}, "confirmar": {"si"}})
	debeContener(t, c, "escriba el número del usuario")
	_, c = e.post(t, "/usuarios/desactivar", url.Values{"id": {"3"}, "confirmar": {"si"}})
	debeContener(t, c, "Usuario desactivado.")
}

func TestSesionVencida(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "ana@empresa.test")
	e.back.vencida = true
	estado, c := e.get(t, "/bandeja")
	if estado != http.StatusUnauthorized {
		t.Errorf("con la sesión vencida debía dar 401 y dio %d", estado)
	}
	debeContener(t, c, "Sesión inválida o vencida.", "Inicie sesión de nuevo", `type="password"`)
	if n := strings.Count(c, "Inicie sesión de nuevo"); n != 1 {
		t.Errorf("la instrucción debía aparecer 1 vez y aparece %d", n)
	}
}

func TestServidorSinRespuesta(t *testing.T) {
	// dirección donde no escucha nadie
	e := nuevoEntorno(t, "http://127.0.0.1:1")
	estado, c := e.post(t, "/login", url.Values{"correo": {"ana@empresa.test"}, "clave": {"x"}})
	if estado != http.StatusOK {
		t.Errorf("la interfaz no debía fallar y dio %d", estado)
	}
	debeContener(t, c, "no se pudo conectar con el servidor. Revise que esté encendido")
}

func TestCerrarSesion(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "ana@empresa.test")
	_, c := e.post(t, "/salir", url.Values{})
	debeContener(t, c, "Sesión cerrada.", `type="password"`)
	e.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r, _ := e.http.Get(e.web.URL + "/bandeja")
	if r.StatusCode != http.StatusSeeOther {
		t.Errorf("después de cerrar sesión /bandeja debía redirigir y dio %d", r.StatusCode)
	}
	r.Body.Close()
}

// Accesibilidad: cada campo de cada formulario tiene su etiqueta y los botones se llaman igual.
func TestCadaCampoTieneEtiqueta(t *testing.T) {
	e := nuevoEntorno(t, "")
	e.entrar(t, "admin@empresa.test")
	campo := regexp.MustCompile(`<(?:input|textarea|select)[^>]*\bid="([^"]+)"[^>]*>`)
	for _, ruta := range []string{"/login", "/nuevo", "/usuarios/nuevo", "/usuarios/desactivar"} {
		_, c := e.get(t, ruta)
		campos := campo.FindAllStringSubmatch(c, -1)
		if len(campos) == 0 {
			t.Errorf("%s debía tener campos", ruta)
		}
		for _, m := range campos {
			if !strings.Contains(c, `for="`+m[1]+`"`) {
				t.Errorf("%s: el campo %q no tiene etiqueta", ruta, m[1])
			}
		}
	}
}

// Hallazgo de la evaluación con usuarios: la contraseña se podía revisar solo borrándola.
// Ahora hay una casilla para verla, pero el campo sigue oculto por defecto.
func TestMostrarContrasenaYAyudasDeEscritura(t *testing.T) {
	e := nuevoEntorno(t, "")
	_, c := e.get(t, "/login")
	debeContener(t, c, `type="password"`, `id="ver-clave"`, "Mostrar contraseña", "Ejemplo: nombre@empresa.test", "Respete las mayúsculas y las minúsculas.", "/estaticos/mostrar_clave.js")
	if strings.Contains(c, `id="clave" name="clave" type="text"`) || strings.Contains(c, `type="text" id="clave"`) {
		t.Error("la contraseña no debe verse por defecto")
	}
	estado, js := e.get(t, "/estaticos/mostrar_clave.js")
	if estado != http.StatusOK {
		t.Fatalf("el script debía responder 200 y respondió %d", estado)
	}
	debeContener(t, js, "ver-clave", "password")

	e.entrar(t, "admin@empresa.test")
	_, c = e.get(t, "/usuarios/nuevo")
	debeContener(t, c, "Mostrar contraseña", "Ejemplo: nombre@empresa.test", "/estaticos/mostrar_clave.js")
	_, c = e.get(t, "/nuevo")
	debeContener(t, c, "Ejemplo: nombre@empresa.test")
}
