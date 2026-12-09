package autenticacion

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"correo/internal/modelo"
)

// almacenFalso imita la tabla de sesiones cerradas; se comparte entre "reinicios" del servidor.
type almacenFalso struct {
	mu     sync.Mutex
	datos  map[string]time.Time
	fallar bool
}

func (a *almacenFalso) Revocar(h string, hasta time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.datos[h] = hasta
	return nil
}

func (a *almacenFalso) EstaRevocado(h string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fallar {
		return false, errors.New("base de datos caída")
	}
	hasta, ok := a.datos[h]
	return ok && hasta.After(time.Now()), nil
}

// fastapiFalso responde /auth/me con un usuario válido y cuenta cuántas veces lo consultaron.
func fastapiFalso(t *testing.T, consultas *int) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*consultas++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"nombre":"Ana","correo":"ana@empresa.test","rol":"usuario"}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func nuevoCliente(t *testing.T, url string, a AlmacenRevocados) *ClienteAutenticacion {
	t.Helper()
	c, err := Nuevo(url, "", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if a != nil {
		c.ConAlmacen(a)
	}
	return c
}

// El cierre de sesión se mantiene aunque se reinicie el servidor (se crea otro cliente con el mismo almacén).
func TestCierreDeSesionSobreviveAlReinicio(t *testing.T) {
	consultas := 0
	srv := fastapiFalso(t, &consultas)
	almacen := &almacenFalso{datos: map[string]time.Time{}}
	ctx := context.Background()

	antes := nuevoCliente(t, srv.URL, almacen)
	if _, err := antes.ValidarToken(ctx, "token-1"); err != nil {
		t.Fatalf("el token abierto debía servir: %v", err)
	}
	antes.CerrarSesion("token-1")
	if _, err := antes.ValidarToken(ctx, "token-1"); !errors.Is(err, modelo.ErrNoAutorizado) {
		t.Fatalf("el token cerrado debía rechazarse: %v", err)
	}

	// "reinicio": un cliente nuevo, con la memoria vacía, pero con el mismo almacén
	despues := nuevoCliente(t, srv.URL, almacen)
	consultasAntes := consultas
	_, err := despues.ValidarToken(ctx, "token-1")
	if !errors.Is(err, modelo.ErrNoAutorizado) {
		t.Fatalf("tras el reinicio el token cerrado debía seguir rechazado: %v", err)
	}
	if consultas != consultasAntes {
		t.Error("un token cerrado se debía rechazar sin preguntar a FastAPI")
	}
	if _, err := despues.ValidarToken(ctx, "token-2"); err != nil {
		t.Errorf("otro token no debía verse afectado: %v", err)
	}
}

// Sin almacén (solo memoria) el cierre de sesión también funciona mientras el servidor siga encendido.
func TestCierreDeSesionSoloEnMemoria(t *testing.T) {
	consultas := 0
	srv := fastapiFalso(t, &consultas)
	c := nuevoCliente(t, srv.URL, nil)
	c.CerrarSesion("t")
	if _, err := c.ValidarToken(context.Background(), "t"); !errors.Is(err, modelo.ErrNoAutorizado) {
		t.Fatalf("debía rechazarse: %v", err)
	}
}

// Si no se puede comprobar el almacén, por seguridad no se acepta el token.
func TestAlmacenCaidoNoAceptaElToken(t *testing.T) {
	consultas := 0
	srv := fastapiFalso(t, &consultas)
	c := nuevoCliente(t, srv.URL, &almacenFalso{datos: map[string]time.Time{}, fallar: true})
	if _, err := c.ValidarToken(context.Background(), "t"); !errors.Is(err, modelo.ErrServicioNoDisponible) {
		t.Fatalf("debía dar servicio no disponible: %v", err)
	}
}

// El token no se guarda: solo su huella.
func TestSoloSeGuardaLaHuella(t *testing.T) {
	almacen := &almacenFalso{datos: map[string]time.Time{}}
	nuevoCliente(t, "http://127.0.0.1:1", almacen).CerrarSesion("token-secreto")
	for h := range almacen.datos {
		if h == "token-secreto" || len(h) != 64 {
			t.Errorf("se debía guardar una huella SHA-256 de 64 caracteres y se guardó %q", h)
		}
	}
	if len(almacen.datos) != 1 {
		t.Errorf("debía haber 1 huella y hay %d", len(almacen.datos))
	}
}
