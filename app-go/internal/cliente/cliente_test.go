package cliente_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"correo/internal/cliente"
)

// CP-04: con campos vacíos no se envía ninguna petición.
func TestCP04_CamposVaciosNoEnviaPeticion(t *testing.T) {
	var llamadas int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { atomic.AddInt32(&llamadas, 1) }))
	defer s.Close()
	c, _ := cliente.Nuevo(s.URL, "")
	for _, d := range [][2]string{{"", "clave"}, {"ana@empresa.test", ""}, {"  ", "  "}} {
		err := c.IniciarSesion(d[0], d[1])
		if err == nil || !strings.Contains(err.Error(), "escriba el correo y la contraseña") {
			t.Errorf("esperaba mensaje de validación, llegó %v", err)
		}
	}
	if atomic.LoadInt32(&llamadas) != 0 {
		t.Fatalf("no debía enviarse ninguna petición, se enviaron %d", llamadas)
	}
}

// CP-24: con el servidor apagado el cliente avisa con un error claro y en menos de 10 s.
func TestCP24_ServidorApagado(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	url := s.URL
	s.Close()
	c, _ := cliente.Nuevo(url, "")
	inicio := time.Now()
	_, err := c.ConsultarBandeja()
	if err == nil || time.Since(inicio) > 10*time.Second {
		t.Fatalf("esperaba un error en menos de 10 s, llegó %v en %v", err, time.Since(inicio))
	}
	if !strings.Contains(err.Error(), "no se pudo conectar") {
		t.Fatalf("el mensaje debe decir qué falló y qué hacer, llegó %q", err)
	}
}

// El cliente no se cierra ante una respuesta de error: devuelve el mensaje del servidor.
func TestErrorDelServidorSeMuestraSinCerrar(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":"el asunto no puede estar vacío"}`))
	}))
	defer s.Close()
	c, _ := cliente.Nuevo(s.URL, "")
	err := c.Enviar("a@b.co", "asunto", "texto")
	var es *cliente.ErrorServidor
	if err == nil || !strings.Contains(err.Error(), "el asunto no puede estar vacío") {
		t.Fatalf("esperaba el mensaje del servidor, llegó %v", err)
	}
	_ = es
}
