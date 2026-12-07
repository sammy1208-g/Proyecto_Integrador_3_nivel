package servidor

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"correo/internal/modelo"
)

func errorsIs(err, objetivo error) bool { return errors.Is(err, objetivo) }

// ValidarSesion exige un token válido en cada operación protegida (RF-SW-03).
// Sin token, vencido, cerrado o de un usuario desactivado responde 401 y no entrega datos.
func (s *ServidorCorreo) ValidarSesion(siguiente func(http.ResponseWriter, *http.Request, modelo.Sesion)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cabecera := r.Header.Get("Authorization")
		token, ok := strings.CutPrefix(cabecera, "Bearer ")
		if !ok || strings.TrimSpace(token) == "" {
			responderError(w, modelo.ErrNoAutorizado, "Debe iniciar sesión.")
			return
		}
		ctx, cancelar := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancelar()
		usuario, err := s.auth.ValidarToken(ctx, strings.TrimSpace(token))
		if err != nil {
			responderError(w, err, "")
			return
		}
		sesion := modelo.Sesion{Token: strings.TrimSpace(token), Usuario: usuario, Expira: time.Now().Add(15 * time.Minute)}
		siguiente(w, r, sesion)
	}
}
