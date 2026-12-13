// Paquete gui: interfaz gráfica web del sistema de correos.
// Solo pide y muestra datos: todas las operaciones pasan por cliente.ClienteCorreo (servidor Go)
// y la sesión la valida el servidor con FastAPI. Aquí no hay lógica de negocio ni acceso a datos.
package gui

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"sync"
	"time"

	"correo/internal/cliente"
	"correo/internal/modelo"
)

//go:embed plantillas/*.html
var archivos embed.FS

//go:embed estaticos/mostrar_clave.js
var scriptMostrarClave []byte

const nombreCookie = "sesion_gui"

// FabricaCliente crea un cliente nuevo para cada persona que abre la interfaz.
type FabricaCliente func() (*cliente.ClienteCorreo, error)

// Aplicacion es la interfaz web: guarda un ClienteCorreo por cada navegador (cookie) y nunca guarda contraseñas.
type Aplicacion struct {
	nuevo     FabricaCliente
	plantilla *template.Template
	mu        sync.Mutex
	sesiones  map[string]*cliente.ClienteCorreo
}

// Nueva prepara la interfaz con las plantillas embebidas.
func Nueva(nuevo FabricaCliente) (*Aplicacion, error) {
	t, err := template.ParseFS(archivos, "plantillas/*.html")
	if err != nil {
		return nil, err
	}
	return &Aplicacion{nuevo: nuevo, plantilla: t, sesiones: map[string]*cliente.ClienteCorreo{}}, nil
}

// Manejador devuelve las rutas de la interfaz.
func (a *Aplicacion) Manejador() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", a.inicio)
	m.HandleFunc("GET /estaticos/mostrar_clave.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(scriptMostrarClave)
	})
	m.HandleFunc("GET /login", a.verLogin)
	m.HandleFunc("POST /login", a.iniciarSesion)
	m.HandleFunc("POST /salir", a.protegida(a.cerrarSesion))
	m.HandleFunc("GET /bandeja", a.protegida(a.bandeja))
	m.HandleFunc("GET /enviados", a.protegida(a.enviados))
	m.HandleFunc("GET /nuevo", a.protegida(a.verNuevo))
	m.HandleFunc("POST /nuevo", a.protegida(a.enviar))
	m.HandleFunc("GET /mensaje/{id}", a.protegida(a.leer))
	m.HandleFunc("GET /mensaje/{id}/eliminar", a.protegida(a.confirmarEliminar))
	m.HandleFunc("POST /mensaje/{id}/eliminar", a.protegida(a.eliminar))
	m.HandleFunc("GET /usuarios/nuevo", a.soloAdmin(a.verRegistrar))
	m.HandleFunc("POST /usuarios/nuevo", a.soloAdmin(a.registrar))
	m.HandleFunc("GET /usuarios/desactivar", a.soloAdmin(a.verDesactivar))
	m.HandleFunc("POST /usuarios/desactivar", a.soloAdmin(a.desactivar))
	return cabeceras(m)
}

// cabeceras agrega protecciones básicas del navegador a todas las respuestas.
func cabeceras(sig http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		sig.ServeHTTP(w, r)
	})
}

// Pagina son los datos que reciben las plantillas.
type Pagina struct {
	Titulo   string
	Usuario  *modelo.Usuario
	Admin    bool
	Exito    string
	Error    string
	Lista    []modelo.Mensaje
	Mensaje  *modelo.Mensaje
	Enviados bool
	// valores que se conservan si hay un error en el formulario
	Para, Asunto, Contenido, Nombre, Correo, Rol string
	ID                                           int64
}

func (a *Aplicacion) mostrar(w http.ResponseWriter, plantilla string, p Pagina, estado int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(estado)
	if err := a.plantilla.ExecuteTemplate(w, plantilla, p); err != nil {
		http.Error(w, "No se pudo mostrar la página", http.StatusInternalServerError)
	}
}

func idAleatorio() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// clienteDe devuelve el cliente del navegador, o crea uno nuevo (y su cookie) si no existe.
func (a *Aplicacion) clienteDe(w http.ResponseWriter, r *http.Request) (*cliente.ClienteCorreo, error) {
	if ck, err := r.Cookie(nombreCookie); err == nil {
		a.mu.Lock()
		c, ok := a.sesiones[ck.Value]
		a.mu.Unlock()
		if ok {
			return c, nil
		}
	}
	c, err := a.nuevo()
	if err != nil {
		return nil, err
	}
	id := idAleatorio()
	a.mu.Lock()
	a.sesiones[id] = c
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: nombreCookie, Value: id, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int((8 * time.Hour).Seconds())})
	return c, nil
}

func (a *Aplicacion) olvidar(r *http.Request) {
	if ck, err := r.Cookie(nombreCookie); err == nil {
		a.mu.Lock()
		delete(a.sesiones, ck.Value)
		a.mu.Unlock()
	}
}

type conCliente func(http.ResponseWriter, *http.Request, *cliente.ClienteCorreo)

// protegida exige sesión válida: sin sesión no se muestra ni se hace nada.
func (a *Aplicacion) protegida(h conCliente) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := a.clienteDe(w, r)
		if err != nil {
			a.mostrar(w, "login", Pagina{Titulo: "Iniciar sesión", Error: err.Error()}, http.StatusInternalServerError)
			return
		}
		if !c.EstaAutenticado() {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		h(w, r, c)
	}
}

func (a *Aplicacion) soloAdmin(h conCliente) http.HandlerFunc {
	return a.protegida(func(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
		if !c.Usuario().EsAdministrador() {
			a.mostrar(w, "bandeja", a.base(c, "Bandeja de entrada", Pagina{Error: "Esta operación es solo para administradores."}), http.StatusForbidden)
			return
		}
		h(w, r, c)
	})
}

func (a *Aplicacion) base(c *cliente.ClienteCorreo, titulo string, p Pagina) Pagina {
	u := c.Usuario()
	p.Titulo, p.Usuario, p.Admin = titulo, &u, u.EsAdministrador()
	return p
}

// falla muestra el error en pantalla. Si la sesión venció (401), vuelve al inicio de sesión con el aviso.
func (a *Aplicacion) falla(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo, plantilla, titulo string, p Pagina, err error) {
	var es *cliente.ErrorServidor
	if errors.As(err, &es) && es.Estado == http.StatusUnauthorized && !c.EstaAutenticado() {
		a.olvidar(r)
		a.mostrar(w, "login", Pagina{Titulo: "Iniciar sesión", Error: err.Error()}, http.StatusUnauthorized)
		return
	}
	p.Error = err.Error()
	a.mostrar(w, plantilla, a.base(c, titulo, p), http.StatusOK)
}

func (a *Aplicacion) inicio(w http.ResponseWriter, r *http.Request) {
	c, err := a.clienteDe(w, r)
	if err == nil && c.EstaAutenticado() {
		http.Redirect(w, r, "/bandeja", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *Aplicacion) verLogin(w http.ResponseWriter, r *http.Request) {
	a.mostrar(w, "login", Pagina{Titulo: "Iniciar sesión"}, http.StatusOK)
}

func (a *Aplicacion) iniciarSesion(w http.ResponseWriter, r *http.Request) {
	c, err := a.clienteDe(w, r)
	if err != nil {
		a.mostrar(w, "login", Pagina{Titulo: "Iniciar sesión", Error: err.Error()}, http.StatusInternalServerError)
		return
	}
	correo := r.FormValue("correo")
	if err := c.IniciarSesion(correo, r.FormValue("clave")); err != nil {
		a.mostrar(w, "login", Pagina{Titulo: "Iniciar sesión", Error: err.Error(), Correo: correo}, http.StatusOK)
		return
	}
	http.Redirect(w, r, "/bandeja", http.StatusSeeOther)
}

func (a *Aplicacion) cerrarSesion(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	aviso := "Sesión cerrada."
	if err := c.CerrarSesion(); err != nil {
		aviso = "Sesión cerrada en este equipo. Aviso: " + err.Error()
	}
	a.olvidar(r)
	a.mostrar(w, "login", Pagina{Titulo: "Iniciar sesión", Exito: aviso}, http.StatusOK)
}

func (a *Aplicacion) bandeja(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	l, err := c.ConsultarBandeja()
	if err != nil {
		a.falla(w, r, c, "bandeja", "Bandeja de entrada", Pagina{}, err)
		return
	}
	a.mostrar(w, "bandeja", a.base(c, "Bandeja de entrada", Pagina{Lista: l, Exito: r.URL.Query().Get("ok")}), http.StatusOK)
}

func (a *Aplicacion) enviados(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	l, err := c.ConsultarEnviados()
	if err != nil {
		a.falla(w, r, c, "bandeja", "Enviados", Pagina{Enviados: true}, err)
		return
	}
	a.mostrar(w, "bandeja", a.base(c, "Enviados", Pagina{Lista: l, Enviados: true}), http.StatusOK)
}

func (a *Aplicacion) verNuevo(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	a.mostrar(w, "nuevo", a.base(c, "Nuevo mensaje", Pagina{}), http.StatusOK)
}

func (a *Aplicacion) enviar(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	p := Pagina{Para: r.FormValue("para"), Asunto: r.FormValue("asunto"), Contenido: r.FormValue("contenido")}
	if err := c.Enviar(p.Para, p.Asunto, p.Contenido); err != nil {
		a.falla(w, r, c, "nuevo", "Nuevo mensaje", p, err)
		return
	}
	a.mostrar(w, "nuevo", a.base(c, "Nuevo mensaje", Pagina{Exito: "Mensaje enviado."}), http.StatusOK)
}

func idDe(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("el número de mensaje no es válido. Elija un mensaje de la lista")
	}
	return id, nil
}

func (a *Aplicacion) leer(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	id, err := idDe(r)
	if err != nil {
		a.falla(w, r, c, "bandeja", "Bandeja de entrada", Pagina{}, err)
		return
	}
	m, err := c.Leer(id)
	if err != nil {
		a.falla(w, r, c, "bandeja", "Bandeja de entrada", Pagina{}, err)
		return
	}
	a.mostrar(w, "mensaje", a.base(c, "Mensaje", Pagina{Mensaje: &m, ID: id}), http.StatusOK)
}

func (a *Aplicacion) confirmarEliminar(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	id, err := idDe(r)
	if err != nil {
		a.falla(w, r, c, "bandeja", "Bandeja de entrada", Pagina{}, err)
		return
	}
	a.mostrar(w, "eliminar", a.base(c, "Eliminar mensaje", Pagina{ID: id}), http.StatusOK)
}

func (a *Aplicacion) eliminar(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	id, err := idDe(r)
	if err == nil {
		err = c.Eliminar(id)
	}
	if err != nil {
		a.falla(w, r, c, "bandeja", "Bandeja de entrada", Pagina{}, err)
		return
	}
	http.Redirect(w, r, "/bandeja?ok="+template.URLQueryEscaper("Mensaje eliminado."), http.StatusSeeOther)
}

func (a *Aplicacion) verRegistrar(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	a.mostrar(w, "registrar", a.base(c, "Registrar usuario", Pagina{Rol: "usuario"}), http.StatusOK)
}

func (a *Aplicacion) registrar(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	p := Pagina{Nombre: r.FormValue("nombre"), Correo: r.FormValue("correo"), Rol: r.FormValue("rol")}
	if err := c.RegistrarUsuario(p.Nombre, p.Correo, r.FormValue("clave"), p.Rol); err != nil {
		a.falla(w, r, c, "registrar", "Registrar usuario", p, err)
		return
	}
	a.mostrar(w, "registrar", a.base(c, "Registrar usuario", Pagina{Rol: "usuario", Exito: "Usuario registrado."}), http.StatusOK)
}

func (a *Aplicacion) verDesactivar(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	a.mostrar(w, "desactivar", a.base(c, "Desactivar usuario", Pagina{}), http.StatusOK)
}

func (a *Aplicacion) desactivar(w http.ResponseWriter, r *http.Request, c *cliente.ClienteCorreo) {
	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id <= 0 {
		a.falla(w, r, c, "desactivar", "Desactivar usuario", Pagina{}, errors.New("escriba el número del usuario (mayor que 0)"))
		return
	}
	if r.FormValue("confirmar") != "si" {
		a.falla(w, r, c, "desactivar", "Desactivar usuario", Pagina{}, errors.New("marque la casilla para confirmar. No se desactivó a nadie"))
		return
	}
	if err := c.DesactivarUsuario(id); err != nil {
		a.falla(w, r, c, "desactivar", "Desactivar usuario", Pagina{}, err)
		return
	}
	a.mostrar(w, "desactivar", a.base(c, "Desactivar usuario", Pagina{Exito: "Usuario desactivado."}), http.StatusOK)
}
