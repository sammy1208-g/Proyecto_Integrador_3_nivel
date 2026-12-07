// Paquete modelo: datos básicos del sistema (Usuario, Mensaje, Sesion) y errores comunes.
package modelo

import (
	"errors"
	"time"
)

// Errores comunes. El servidor los traduce a códigos HTTP y el cliente a mensajes claros.
var (
	ErrNoAutorizado         = errors.New("no autorizado")                      // 401
	ErrProhibido            = errors.New("no tiene permisos para esta acción") // 403
	ErrNoEncontrado         = errors.New("no encontrado")                      // 404
	ErrConflicto            = errors.New("ya existe")                          // 409
	ErrDatosInvalidos       = errors.New("datos inválidos")                    // 400
	ErrServicioNoDisponible = errors.New("servicio no disponible")             // 504
)

const (
	RolUsuario       = "usuario"
	RolAdministrador = "administrador"
	MaxAsunto        = 100
	MaxContenido     = 2000
)

// Usuario es una persona registrada en el servicio de autenticación (FastAPI).
type Usuario struct {
	ID     int    `json:"id"`
	Nombre string `json:"nombre"`
	Correo string `json:"correo"`
	Rol    string `json:"rol"`
	Activo bool   `json:"activo"`
}

func (u Usuario) EsAdministrador() bool { return u.Rol == RolAdministrador }
func (u Usuario) EstaActivo() bool      { return u.Activo }

// Mensaje es un correo interno entre dos usuarios.
type Mensaje struct {
	ID           int64     `json:"id"`
	Remitente    string    `json:"remitente"`
	Destinatario string    `json:"destinatario"`
	Asunto       string    `json:"asunto"`
	Contenido    string    `json:"contenido,omitempty"`
	Fecha        time.Time `json:"fecha"`
	Leido        bool      `json:"leido"`
}

// MarcarComoLeido cambia el estado del mensaje a leído.
func (m *Mensaje) MarcarComoLeido() { m.Leido = true }

// Sesion contiene al usuario (composición, sin herencia) y el token que emitió FastAPI.
type Sesion struct {
	Token   string    `json:"token"`
	Usuario Usuario   `json:"usuario"`
	Expira  time.Time `json:"expira"`
}

// EsValida indica si la sesión tiene token y todavía no venció.
func (s Sesion) EsValida(ahora time.Time) bool {
	return s.Token != "" && ahora.Before(s.Expira)
}
