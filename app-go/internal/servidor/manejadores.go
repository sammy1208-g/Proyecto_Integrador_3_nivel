package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"correo/internal/modelo"
)

const esperaFastAPI = 10 * time.Second

// Manejador devuelve las rutas del servidor, envueltas con la medición de tiempos.
func (s *ServidorCorreo) Manejador() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", s.medir("login", s.hLogin))
	mux.HandleFunc("POST /logout", s.medir("logout", s.ValidarSesion(s.hLogout)))
	mux.HandleFunc("GET /yo", s.medir("yo", s.ValidarSesion(s.hYo)))
	mux.HandleFunc("GET /bandeja", s.medir("bandeja", s.ValidarSesion(s.hBandeja)))
	mux.HandleFunc("GET /enviados", s.medir("enviados", s.ValidarSesion(s.hEnviados)))
	mux.HandleFunc("POST /mensajes", s.medir("enviar", s.ValidarSesion(s.hEnviar)))
	mux.HandleFunc("GET /mensajes/{id}", s.medir("leer", s.ValidarSesion(s.hLeer)))
	mux.HandleFunc("DELETE /mensajes/{id}", s.medir("eliminar", s.ValidarSesion(s.hEliminar)))
	mux.HandleFunc("POST /usuarios", s.medir("registrar_usuario", s.ValidarSesion(s.hRegistrar)))
	mux.HandleFunc("POST /usuarios/{id}/desactivar", s.medir("desactivar_usuario", s.ValidarSesion(s.hDesactivar)))
	return mux
}

type registroEstado struct {
	http.ResponseWriter
	estado int
}

func (r *registroEstado) WriteHeader(c int) { r.estado = c; r.ResponseWriter.WriteHeader(c) }

// medir registra el tiempo de cada operación para el CSV (RNF-01, RNF-07).
func (s *ServidorCorreo) medir(operacion string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		rw := &registroEstado{ResponseWriter: w, estado: http.StatusOK}
		h(rw, r)
		if s.medidor != nil {
			s.medidor.Registrar(operacion, time.Since(inicio), rw.estado)
		}
	}
}

// ---------- Respuestas ----------

func responderJSON(w http.ResponseWriter, estado int, datos any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(datos)
}

// estadoDe traduce un error del modelo a su código HTTP.
func estadoDe(err error) int {
	switch {
	case errors.Is(err, modelo.ErrDatosInvalidos):
		return http.StatusBadRequest
	case errors.Is(err, modelo.ErrNoAutorizado):
		return http.StatusUnauthorized
	case errors.Is(err, modelo.ErrProhibido):
		return http.StatusForbidden
	case errors.Is(err, modelo.ErrNoEncontrado):
		return http.StatusNotFound
	case errors.Is(err, modelo.ErrConflicto):
		return http.StatusConflict
	case errors.Is(err, modelo.ErrServicioNoDisponible):
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}

// mensajeDe quita el prefijo técnico del error y deja un texto claro para el usuario.
func mensajeDe(err error) string {
	texto := err.Error()
	for _, base := range []error{modelo.ErrDatosInvalidos, modelo.ErrNoAutorizado, modelo.ErrProhibido,
		modelo.ErrNoEncontrado, modelo.ErrConflicto, modelo.ErrServicioNoDisponible} {
		if resto, ok := strings.CutPrefix(texto, base.Error()+": "); ok {
			return resto
		}
	}
	return texto
}

func responderError(w http.ResponseWriter, err error, texto string) {
	estado := estadoDe(err)
	if texto == "" {
		texto = mensajeDe(err)
	}
	if estado == http.StatusInternalServerError {
		texto = "Error interno del servidor. Intente de nuevo."
	}
	if estado == http.StatusGatewayTimeout {
		texto = "El servicio de autenticación no está disponible. Intente más tarde."
	}
	responderJSON(w, estado, map[string]string{"error": texto})
}

func leerJSON(r *http.Request, destino any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(destino); err != nil {
		return invalido("el cuerpo de la petición no es un JSON válido")
	}
	return nil
}

func idDe(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, invalido("el identificador no es válido")
	}
	return id, nil
}

func conEspera(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), esperaFastAPI)
}

// ---------- Manejadores ----------

func (s *ServidorCorreo) hLogin(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Correo string `json:"correo"`
		Clave  string `json:"clave"`
	}
	if err := leerJSON(r, &d); err != nil {
		responderError(w, err, "")
		return
	}
	ctx, cancelar := conEspera(r)
	defer cancelar()
	sesion, err := s.IniciarSesion(ctx, d.Correo, d.Clave)
	if err != nil {
		if errors.Is(err, modelo.ErrNoAutorizado) {
			// Mensaje genérico: no revela si falló el correo o la contraseña.
			responderError(w, err, "Correo o contraseña incorrectos. Revíselos e intente de nuevo.")
			return
		}
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusOK, sesion)
}

func (s *ServidorCorreo) hLogout(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	_ = s.CerrarSesion(se)
	responderJSON(w, http.StatusOK, map[string]string{"mensaje": "Sesión cerrada."})
}

func (s *ServidorCorreo) hYo(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	responderJSON(w, http.StatusOK, se.Usuario)
}

func (s *ServidorCorreo) hBandeja(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	lista, err := s.ConsultarBandeja(se)
	if err != nil {
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusOK, lista)
}

func (s *ServidorCorreo) hEnviados(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	lista, err := s.ConsultarEnviados(se)
	if err != nil {
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusOK, lista)
}

func (s *ServidorCorreo) hEnviar(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	var d struct {
		Destinatario string `json:"destinatario"`
		Asunto       string `json:"asunto"`
		Contenido    string `json:"contenido"`
	}
	if err := leerJSON(r, &d); err != nil {
		responderError(w, err, "")
		return
	}
	ctx, cancelar := conEspera(r)
	defer cancelar()
	m, err := s.EnviarMensaje(ctx, se, d.Destinatario, d.Asunto, d.Contenido)
	if err != nil {
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusCreated, m)
}

func (s *ServidorCorreo) hLeer(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	id, err := idDe(r)
	if err != nil {
		responderError(w, err, "")
		return
	}
	m, err := s.LeerMensaje(se, id)
	if err != nil {
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusOK, m)
}

func (s *ServidorCorreo) hEliminar(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	id, err := idDe(r)
	if err != nil {
		responderError(w, err, "")
		return
	}
	if err := s.EliminarMensaje(se, id); err != nil {
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusOK, map[string]string{"mensaje": "Mensaje eliminado."})
}

func (s *ServidorCorreo) hRegistrar(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	var d struct {
		Nombre string `json:"nombre"`
		Correo string `json:"correo"`
		Clave  string `json:"clave"`
		Rol    string `json:"rol"`
	}
	if err := leerJSON(r, &d); err != nil {
		responderError(w, err, "")
		return
	}
	ctx, cancelar := conEspera(r)
	defer cancelar()
	if err := s.RegistrarUsuario(ctx, se, d.Nombre, d.Correo, d.Clave, d.Rol); err != nil {
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusCreated, map[string]string{"mensaje": "Usuario registrado."})
}

func (s *ServidorCorreo) hDesactivar(w http.ResponseWriter, r *http.Request, se modelo.Sesion) {
	id, err := idDe(r)
	if err != nil {
		responderError(w, err, "")
		return
	}
	ctx, cancelar := conEspera(r)
	defer cancelar()
	if err := s.DesactivarUsuario(ctx, se, int(id)); err != nil {
		responderError(w, err, "")
		return
	}
	responderJSON(w, http.StatusOK, map[string]string{"mensaje": "Usuario desactivado."})
}
