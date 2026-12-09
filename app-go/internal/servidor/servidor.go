// Paquete servidor: recibe las peticiones, valida los datos y ejecuta las operaciones de correo.
package servidor

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"correo/internal/autenticacion"
	"correo/internal/metricas"
	"correo/internal/modelo"
	"correo/internal/repositorio"
)

// ServicioCorreo son las operaciones de correo (RF-SW-02). Cada una recibe la sesión ya validada.
type ServicioCorreo interface {
	IniciarSesion(ctx context.Context, correo, clave string) (modelo.Sesion, error)
	CerrarSesion(s modelo.Sesion) error
	EnviarMensaje(ctx context.Context, s modelo.Sesion, destinatario, asunto, contenido string) (modelo.Mensaje, error)
	ConsultarBandeja(s modelo.Sesion) ([]modelo.Mensaje, error)
	ConsultarEnviados(s modelo.Sesion) ([]modelo.Mensaje, error)
	LeerMensaje(s modelo.Sesion, id int64) (modelo.Mensaje, error)
	EliminarMensaje(s modelo.Sesion, id int64) error
	RegistrarUsuario(ctx context.Context, s modelo.Sesion, nombre, correo, clave, rol string) error
	DesactivarUsuario(ctx context.Context, s modelo.Sesion, id int) error
}

// ServidorCorreo implementa ServicioCorreo y atiende las peticiones HTTP.
type ServidorCorreo struct {
	repo    repositorio.RepositorioMensajes
	auth    autenticacion.ValidadorSesion
	medidor *metricas.MedidorTiempos
}

var _ ServicioCorreo = (*ServidorCorreo)(nil)

// Nuevo crea el servidor con sus dependencias (el repositorio, FastAPI y el medidor se reciben desde cmd/servidor).
func Nuevo(repo repositorio.RepositorioMensajes, auth autenticacion.ValidadorSesion, medidor *metricas.MedidorTiempos) *ServidorCorreo {
	return &ServidorCorreo{repo: repo, auth: auth, medidor: medidor}
}

var reCorreo = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func invalido(formato string, a ...any) error {
	return fmt.Errorf("%w: %s", modelo.ErrDatosInvalidos, fmt.Sprintf(formato, a...))
}

// validarCampos rechaza campos vacíos o demasiado largos (RNF-03).
func (s *ServidorCorreo) validarCampos(destinatario, asunto, contenido string) error {
	if !reCorreo.MatchString(strings.TrimSpace(destinatario)) {
		return invalido("el destinatario debe ser un correo válido")
	}
	if strings.TrimSpace(asunto) == "" {
		return invalido("el asunto no puede estar vacío. Escriba un asunto e intente de nuevo")
	}
	if utf8.RuneCountInString(asunto) > modelo.MaxAsunto {
		return invalido("el asunto no puede pasar de %d caracteres. Acórtelo e intente de nuevo", modelo.MaxAsunto)
	}
	if strings.TrimSpace(contenido) == "" {
		return invalido("el contenido no puede estar vacío. Escriba el mensaje e intente de nuevo")
	}
	if utf8.RuneCountInString(contenido) > modelo.MaxContenido {
		return invalido("el contenido no puede pasar de %d caracteres. Acórtelo e intente de nuevo", modelo.MaxContenido)
	}
	return nil
}

func (s *ServidorCorreo) IniciarSesion(ctx context.Context, correo, clave string) (modelo.Sesion, error) {
	if strings.TrimSpace(correo) == "" || clave == "" {
		return modelo.Sesion{}, invalido("escriba el correo y la contraseña")
	}
	return s.auth.IniciarSesion(ctx, strings.TrimSpace(correo), clave)
}

func (s *ServidorCorreo) CerrarSesion(se modelo.Sesion) error {
	s.auth.CerrarSesion(se.Token)
	return nil
}

func (s *ServidorCorreo) EnviarMensaje(ctx context.Context, se modelo.Sesion, destinatario, asunto, contenido string) (modelo.Mensaje, error) {
	destinatario = strings.ToLower(strings.TrimSpace(destinatario))
	if err := s.validarCampos(destinatario, asunto, contenido); err != nil {
		return modelo.Mensaje{}, err
	}
	existe, err := s.auth.ExisteUsuario(ctx, se.Token, destinatario)
	if err != nil {
		return modelo.Mensaje{}, err
	}
	if !existe {
		return modelo.Mensaje{}, fmt.Errorf("%w: el destinatario %s no está registrado. Revise que el correo esté bien escrito", modelo.ErrNoEncontrado, destinatario)
	}
	m := modelo.Mensaje{
		Remitente:    se.Usuario.Correo,
		Destinatario: destinatario,
		Asunto:       strings.TrimSpace(asunto),
		Contenido:    contenido,
		Fecha:        time.Now().UTC(),
	}
	if err := s.repo.Guardar(&m); err != nil {
		return modelo.Mensaje{}, err
	}
	m.Contenido = ""
	return m, nil
}

func (s *ServidorCorreo) ConsultarBandeja(se modelo.Sesion) ([]modelo.Mensaje, error) {
	return s.repo.ObtenerBandeja(se.Usuario.Correo)
}

func (s *ServidorCorreo) ConsultarEnviados(se modelo.Sesion) ([]modelo.Mensaje, error) {
	return s.repo.ObtenerEnviados(se.Usuario.Correo)
}

// LeerMensaje devuelve el mensaje solo si es del usuario. Si es ajeno o no existe responde igual (403),
// para no revelar qué identificadores existen.
func (s *ServidorCorreo) LeerMensaje(se modelo.Sesion, id int64) (modelo.Mensaje, error) {
	m, err := s.repo.ObtenerPorID(id, se.Usuario.Correo)
	if err != nil {
		return modelo.Mensaje{}, prohibidoSiNoExiste(err)
	}
	if m.Destinatario == se.Usuario.Correo && !m.Leido {
		m.MarcarComoLeido()
		if err := s.repo.MarcarLeido(m.ID); err != nil {
			return modelo.Mensaje{}, err
		}
	}
	return m, nil
}

func (s *ServidorCorreo) EliminarMensaje(se modelo.Sesion, id int64) error {
	if _, err := s.repo.ObtenerPorID(id, se.Usuario.Correo); err != nil {
		return prohibidoSiNoExiste(err)
	}
	return s.repo.Eliminar(id, se.Usuario.Correo)
}

func prohibidoSiNoExiste(err error) error {
	if err != nil && errorsIs(err, modelo.ErrNoEncontrado) {
		return fmt.Errorf("%w: el mensaje no existe o no es suyo", modelo.ErrProhibido)
	}
	return err
}

func (s *ServidorCorreo) RegistrarUsuario(ctx context.Context, se modelo.Sesion, nombre, correo, clave, rol string) error {
	if !se.Usuario.EsAdministrador() {
		return modelo.ErrProhibido
	}
	if strings.TrimSpace(nombre) == "" {
		return invalido("el nombre no puede estar vacío. Escriba el nombre del usuario")
	}
	if !reCorreo.MatchString(strings.TrimSpace(correo)) {
		return invalido("el correo no es válido. Escríbalo con la forma nombre@empresa.test")
	}
	if len(clave) < 8 {
		return invalido("la contraseña inicial debe tener al menos 8 caracteres. Escriba una más larga")
	}
	if rol == "" {
		rol = modelo.RolUsuario
	}
	if rol != modelo.RolUsuario && rol != modelo.RolAdministrador {
		return invalido("el rol debe ser usuario o administrador. Elija uno de la lista")
	}
	err := s.auth.RegistrarUsuario(ctx, se.Token, strings.TrimSpace(nombre), strings.TrimSpace(correo), clave, rol)
	if errors.Is(err, modelo.ErrConflicto) {
		// el mensaje de FastAPI dice la causa; aquí se agrega el paso siguiente
		return fmt.Errorf("%w: ese correo ya está registrado. Escriba otro correo", modelo.ErrConflicto)
	}
	return err
}

func (s *ServidorCorreo) DesactivarUsuario(ctx context.Context, se modelo.Sesion, id int) error {
	if !se.Usuario.EsAdministrador() {
		return modelo.ErrProhibido
	}
	if id <= 0 {
		return invalido("el identificador del usuario no es válido")
	}
	if id == se.Usuario.ID {
		return invalido("no puede desactivar su propia cuenta")
	}
	return s.auth.DesactivarUsuario(ctx, se.Token, id)
}
