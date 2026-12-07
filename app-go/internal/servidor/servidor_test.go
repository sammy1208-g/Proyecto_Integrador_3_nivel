package servidor_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"correo/internal/cliente"
	"correo/internal/modelo"
)

func TestCP01_LoginValido(t *testing.T) {
	e := nuevoEntorno(t)
	c, cuerpo := e.llamar(t, "POST", "/login", "", map[string]string{"correo": "ana@empresa.test", "clave": claveDePrueba})
	if c != 200 || !strings.Contains(cuerpo, `"token":"token-`) {
		t.Fatalf("esperaba 200 con token, llegó %d %s", c, cuerpo)
	}
}

func TestCP02_LoginClaveIncorrecta(t *testing.T) {
	e := nuevoEntorno(t)
	c, cuerpo := e.llamar(t, "POST", "/login", "", map[string]string{"correo": "ana@empresa.test", "clave": "mala"})
	if c != 401 || strings.Contains(cuerpo, "token") || !strings.Contains(cuerpo, "Correo o contraseña incorrectos.") {
		t.Fatalf("esperaba 401 genérico sin token, llegó %d %s", c, cuerpo)
	}
}

func TestCP03_LoginUsuarioDesactivado(t *testing.T) {
	e := nuevoEntorno(t)
	admin := e.token(t, "admin@empresa.test")
	if c, _ := e.llamar(t, "POST", "/usuarios/3/desactivar", admin, nil); c != 200 {
		t.Fatalf("no se pudo desactivar: %d", c)
	}
	c, cuerpo := e.llamar(t, "POST", "/login", "", map[string]string{"correo": "beto@empresa.test", "clave": claveDePrueba})
	if c != 401 || strings.Contains(cuerpo, "token-") {
		t.Fatalf("esperaba 401 sin token, llegó %d %s", c, cuerpo)
	}
}

func TestCP05_LoginConFastAPIApagado(t *testing.T) {
	e := nuevoEntorno(t)
	e.api.srv.Close() // se apaga FastAPI
	inicio := time.Now()
	c, _ := e.llamar(t, "POST", "/login", "", map[string]string{"correo": "ana@empresa.test", "clave": claveDePrueba})
	if c != 504 || time.Since(inicio) > 10*time.Second {
		t.Fatalf("esperaba 504 en menos de 10 s, llegó %d en %v", c, time.Since(inicio))
	}
}

func TestCP06_EnviarYRecibir(t *testing.T) {
	e := nuevoEntorno(t)
	ana, beto := e.token(t, "ana@empresa.test"), e.token(t, "beto@empresa.test")
	if c, b := e.enviar(t, ana, "beto@empresa.test", "Hola", "Contenido"); c != 201 {
		t.Fatalf("enviar: %d %s", c, b)
	}
	_, b := e.llamar(t, "GET", "/bandeja", beto, nil)
	if !strings.Contains(b, `"asunto":"Hola"`) {
		t.Fatalf("el destinatario no ve el mensaje: %s", b)
	}
}

func TestCP07_DestinatarioInexistente(t *testing.T) {
	e := nuevoEntorno(t)
	ana := e.token(t, "ana@empresa.test")
	antes, _ := e.repo.Contar()
	c, _ := e.enviar(t, ana, "nadie@empresa.test", "Hola", "x")
	despues, _ := e.repo.Contar()
	if c != 404 || antes != despues {
		t.Fatalf("esperaba 404 sin cambios, llegó %d (%d -> %d)", c, antes, despues)
	}
}

func TestCP08_DatosIncorrectos(t *testing.T) {
	e := nuevoEntorno(t)
	ana := e.token(t, "ana@empresa.test")
	casos := map[string][3]string{
		"asunto vacío":      {"beto@empresa.test", "", "x"},
		"asunto de 101":     {"beto@empresa.test", strings.Repeat("a", 101), "x"},
		"contenido de 2001": {"beto@empresa.test", "Hola", strings.Repeat("b", 2001)},
	}
	for nombre, d := range casos {
		if c, _ := e.enviar(t, ana, d[0], d[1], d[2]); c != 400 {
			t.Errorf("%s: esperaba 400, llegó %d", nombre, c)
		}
	}
	if n, _ := e.repo.Contar(); n != 0 {
		t.Errorf("no debía guardarse nada, hay %d mensajes", n)
	}
	// Los límites exactos sí se aceptan.
	if c, _ := e.enviar(t, ana, "beto@empresa.test", strings.Repeat("a", 100), strings.Repeat("b", 2000)); c != 201 {
		t.Errorf("los límites exactos (100 y 2000) debían aceptarse, llegó %d", c)
	}
}

func TestCP09_BandejaOrdenada(t *testing.T) {
	e := nuevoEntorno(t)
	ana, beto := e.token(t, "ana@empresa.test"), e.token(t, "beto@empresa.test")
	for i := 1; i <= 3; i++ {
		e.enviar(t, ana, "beto@empresa.test", fmt.Sprintf("Mensaje %d", i), "x")
		time.Sleep(5 * time.Millisecond)
	}
	_, b := e.llamar(t, "GET", "/bandeja", beto, nil)
	var l []modelo.Mensaje
	_ = json.Unmarshal([]byte(b), &l)
	if len(l) != 3 || l[0].Asunto != "Mensaje 3" || l[2].Asunto != "Mensaje 1" {
		t.Fatalf("orden incorrecto: %+v", l)
	}
	for i := 1; i < len(l); i++ {
		if l[i].Fecha.After(l[i-1].Fecha) {
			t.Fatal("las fechas no van en orden descendente")
		}
	}
}

func TestCP10_BandejaVacia(t *testing.T) {
	e := nuevoEntorno(t)
	c, b := e.llamar(t, "GET", "/bandeja", e.token(t, "ana@empresa.test"), nil)
	if c != 200 || strings.TrimSpace(b) != "[]" {
		t.Fatalf("esperaba 200 con lista vacía, llegó %d %s", c, b)
	}
}

func TestCP11_EnviadosSoloPropios(t *testing.T) {
	e := nuevoEntorno(t)
	ana, beto := e.token(t, "ana@empresa.test"), e.token(t, "beto@empresa.test")
	e.enviar(t, ana, "beto@empresa.test", "De Ana", "x")
	e.enviar(t, beto, "ana@empresa.test", "De Beto", "x")
	_, b := e.llamar(t, "GET", "/enviados", ana, nil)
	if !strings.Contains(b, "De Ana") || strings.Contains(b, "De Beto") {
		t.Fatalf("A debe ver solo lo suyo: %s", b)
	}
}

func TestCP12_LeerPropio(t *testing.T) {
	e := nuevoEntorno(t)
	ana, beto := e.token(t, "ana@empresa.test"), e.token(t, "beto@empresa.test")
	e.enviar(t, ana, "beto@empresa.test", "Hola", "Texto completo")
	c, b := e.llamar(t, "GET", "/mensajes/1", beto, nil)
	if c != 200 || !strings.Contains(b, "Texto completo") || !strings.Contains(b, `"leido":true`) {
		t.Fatalf("esperaba el contenido y marcado como leído: %d %s", c, b)
	}
}

func TestCP13_LeerAjenoOInexistente(t *testing.T) {
	e := nuevoEntorno(t)
	ana, admin := e.token(t, "ana@empresa.test"), e.token(t, "admin@empresa.test")
	e.enviar(t, ana, "beto@empresa.test", "Privado", "Secreto")
	for _, id := range []string{"1", "999"} {
		c, b := e.llamar(t, "GET", "/mensajes/"+id, admin, nil)
		if c != 403 || strings.Contains(b, "Secreto") {
			t.Errorf("id %s: esperaba 403 sin contenido, llegó %d %s", id, c, b)
		}
	}
}

func TestCP14_EliminarPropio(t *testing.T) {
	e := nuevoEntorno(t)
	ana, beto := e.token(t, "ana@empresa.test"), e.token(t, "beto@empresa.test")
	e.enviar(t, ana, "beto@empresa.test", "Borrar", "x")
	if c, _ := e.llamar(t, "DELETE", "/mensajes/1", beto, nil); c != 200 {
		t.Fatalf("eliminar: %d", c)
	}
	_, b := e.llamar(t, "GET", "/bandeja", beto, nil)
	if strings.Contains(b, "Borrar") {
		t.Fatalf("el mensaje sigue en la bandeja: %s", b)
	}
	// Ana todavía lo ve en Enviados: eliminar solo afecta al propio buzón.
	if _, b := e.llamar(t, "GET", "/enviados", ana, nil); !strings.Contains(b, "Borrar") {
		t.Fatalf("el remitente debía conservar su copia: %s", b)
	}
}

func TestCP15_EliminarAjenoOInexistente(t *testing.T) {
	e := nuevoEntorno(t)
	ana, admin := e.token(t, "ana@empresa.test"), e.token(t, "admin@empresa.test")
	e.enviar(t, ana, "beto@empresa.test", "Ajeno", "x")
	antes, _ := e.repo.Contar()
	for _, id := range []string{"1", "999"} {
		if c, _ := e.llamar(t, "DELETE", "/mensajes/"+id, admin, nil); c != 403 && c != 404 {
			t.Errorf("id %s: esperaba 403 o 404, llegó %d", id, c)
		}
	}
	if despues, _ := e.repo.Contar(); despues != antes {
		t.Fatalf("el número de mensajes cambió: %d -> %d", antes, despues)
	}
}

func TestCP16_CerrarSesion(t *testing.T) {
	e := nuevoEntorno(t)
	ana := e.token(t, "ana@empresa.test")
	if c, _ := e.llamar(t, "POST", "/logout", ana, nil); c != 200 {
		t.Fatalf("logout: %d", c)
	}
	if c, _ := e.llamar(t, "GET", "/bandeja", ana, nil); c != 401 {
		t.Fatalf("con el token cerrado esperaba 401, llegó %d", c)
	}
}

func TestCP17_SinToken(t *testing.T) {
	e := nuevoEntorno(t)
	c, b := e.llamar(t, "GET", "/bandeja", "", nil)
	if c != 401 || strings.Contains(b, "asunto") {
		t.Fatalf("esperaba 401 sin datos, llegó %d %s", c, b)
	}
}

func TestCP18_SesionVencida(t *testing.T) {
	e := nuevoEntorno(t)
	ana := e.token(t, "ana@empresa.test")
	e.api.vencer(ana)
	c, b := e.llamar(t, "GET", "/bandeja", ana, nil)
	if c != 401 || strings.Contains(b, "asunto") {
		t.Fatalf("esperaba 401 sin datos, llegó %d %s", c, b)
	}
}

func TestCP19_CP20_RegistrarUsuario(t *testing.T) {
	e := nuevoEntorno(t)
	admin := e.token(t, "admin@empresa.test")
	nuevo := map[string]string{"nombre": "Carla Prueba", "correo": "carla@empresa.test", "clave": claveDePrueba, "rol": "usuario"}
	if c, b := e.llamar(t, "POST", "/usuarios", admin, nuevo); c != 201 {
		t.Fatalf("CP-19 registrar: %d %s", c, b)
	}
	if c, _ := e.llamar(t, "POST", "/login", "", map[string]string{"correo": "carla@empresa.test", "clave": claveDePrueba}); c != 200 {
		t.Fatalf("CP-19 el nuevo usuario debía iniciar sesión, llegó %d", c)
	}
	antes := e.api.cantidad()
	if c, _ := e.llamar(t, "POST", "/usuarios", admin, nuevo); c != 409 || e.api.cantidad() != antes {
		t.Fatalf("CP-20 esperaba 409 sin crear otro usuario, llegó %d", c)
	}
}

func TestCP21_EmpleadoNoPuedeAdministrar(t *testing.T) {
	e := nuevoEntorno(t)
	ana := e.token(t, "ana@empresa.test")
	nuevo := map[string]string{"nombre": "X", "correo": "x@empresa.test", "clave": claveDePrueba}
	if c, _ := e.llamar(t, "POST", "/usuarios", ana, nuevo); c != 403 {
		t.Errorf("registrar: esperaba 403, llegó %d", c)
	}
	if c, _ := e.llamar(t, "POST", "/usuarios/3/desactivar", ana, nil); c != 403 {
		t.Errorf("desactivar: esperaba 403, llegó %d", c)
	}
}

func TestCP22_DesactivarCierraSesion(t *testing.T) {
	e := nuevoEntorno(t)
	admin, beto := e.token(t, "admin@empresa.test"), e.token(t, "beto@empresa.test")
	if c, _ := e.llamar(t, "POST", "/usuarios/3/desactivar", admin, nil); c != 200 {
		t.Fatalf("desactivar: %d", c)
	}
	if c, _ := e.llamar(t, "POST", "/login", "", map[string]string{"correo": "beto@empresa.test", "clave": claveDePrueba}); c != 401 {
		t.Errorf("login esperaba 401, llegó %d", c)
	}
	if c, _ := e.llamar(t, "GET", "/bandeja", beto, nil); c != 401 {
		t.Errorf("el token anterior esperaba 401, llegó %d", c)
	}
}

func TestCP23_DesactivarInexistente(t *testing.T) {
	e := nuevoEntorno(t)
	admin := e.token(t, "admin@empresa.test")
	if c, _ := e.llamar(t, "POST", "/usuarios/999/desactivar", admin, nil); c != 404 {
		t.Fatalf("esperaba 404, llegó %d", c)
	}
}

func TestCP29_NueveOperacionesSinToken(t *testing.T) {
	e := nuevoEntorno(t)
	ops := [][2]string{
		{"POST", "/logout"}, {"GET", "/yo"}, {"GET", "/bandeja"}, {"GET", "/enviados"},
		{"POST", "/mensajes"}, {"GET", "/mensajes/1"}, {"DELETE", "/mensajes/1"},
		{"POST", "/usuarios"}, {"POST", "/usuarios/1/desactivar"},
	}
	rechazadas := 0
	for _, op := range ops {
		if c, _ := e.llamar(t, op[0], op[1], "", nil); c == 401 {
			rechazadas++
		} else {
			t.Errorf("%s %s: esperaba 401, llegó %d", op[0], op[1], c)
		}
	}
	t.Logf("CP-29: %d de %d operaciones respondieron 401", rechazadas, len(ops))
	if rechazadas != 9 {
		t.Fatalf("esperaba 9 de 9, hubo %d", rechazadas)
	}
}

func TestCP30_SinContrasenasEnTextoPlano(t *testing.T) {
	e := nuevoEntorno(t)
	ana := e.token(t, "ana@empresa.test")
	e.enviar(t, ana, "beto@empresa.test", "Hola", "Texto normal")
	for i := 0; i < 5; i++ {
		e.llamar(t, "GET", "/bandeja", ana, nil)
	}
	csv := filepath.Join(t.TempDir(), "m.csv")
	if err := e.medidor.ExportarCSV(csv); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(csv)
	hallazgos := 0
	if strings.Contains(string(b), claveDePrueba) {
		hallazgos++
	}
	for _, m := range e.repo.Todos() {
		if strings.Contains(m.Asunto+m.Contenido+m.Remitente+m.Destinatario, claveDePrueba) {
			hallazgos++
		}
	}
	t.Logf("CP-30: %d contraseñas encontradas en mensajes y CSV", hallazgos)
	if hallazgos != 0 {
		t.Fatalf("se encontraron %d contraseñas", hallazgos)
	}
}

// CP-27 y CP-34: 30 repeticiones por operación, percentil 95 y CSV con 30 filas por operación.
func TestCP27_CP34_MetricasPorOperacion(t *testing.T) {
	e := nuevoEntorno(t)
	ana := e.token(t, "ana@empresa.test")
	e.enviar(t, ana, "ana@empresa.test", "Para mí", "x")
	for i := 0; i < 30; i++ {
		e.llamar(t, "POST", "/mensajes", ana, map[string]string{"destinatario": "beto@empresa.test", "asunto": "m", "contenido": "x"})
		e.llamar(t, "GET", "/bandeja", ana, nil)
		e.llamar(t, "GET", "/enviados", ana, nil)
		e.llamar(t, "GET", "/mensajes/1", ana, nil)
	}
	for _, op := range []string{"enviar", "bandeja", "enviados", "leer"} {
		p95 := e.medidor.Percentil(op, 95)
		t.Logf("RNF-01 %-9s p95 = %v (umbral 2 s)", op, p95)
		if p95 > 2*time.Second {
			t.Errorf("%s: el percentil 95 (%v) supera 2 s", op, p95)
		}
	}
	csv := filepath.Join(t.TempDir(), "m.csv")
	if err := e.medidor.ExportarCSV(csv); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(csv)
	filas := map[string]int{}
	for _, linea := range strings.Split(strings.TrimSpace(string(b)), "\n")[1:] {
		campos := strings.Split(linea, ",")
		if len(campos) != 4 || campos[0] == "" {
			t.Fatalf("fila mal formada: %q", linea)
		}
		filas[campos[1]]++
	}
	for _, op := range []string{"enviar", "bandeja", "enviados", "leer"} {
		if filas[op] < 30 {
			t.Errorf("RNF-07 %s: el CSV tiene %d filas y se esperaban al menos 30", op, filas[op])
		}
		t.Logf("RNF-07 %s: %d filas en el CSV", op, filas[op])
	}
}

// CP-26: flujo completo con el cliente real. Ana envía, Beto lo lee, tres veces seguidas con el mismo resultado.
func TestCP26_FlujoCompleto(t *testing.T) {
	e := nuevoEntorno(t)
	for intento := 1; intento <= 3; intento++ {
		ana, _ := cliente.Nuevo(e.srv.URL, "")
		beto, _ := cliente.Nuevo(e.srv.URL, "")
		if err := ana.IniciarSesion("ana@empresa.test", claveDePrueba); err != nil {
			t.Fatalf("intento %d, login de Ana: %v", intento, err)
		}
		asunto := fmt.Sprintf("Intento %d", intento)
		if err := ana.Enviar("beto@empresa.test", asunto, "Hola desde la Sede A"); err != nil {
			t.Fatalf("intento %d, enviar: %v", intento, err)
		}
		if err := beto.IniciarSesion("beto@empresa.test", claveDePrueba); err != nil {
			t.Fatalf("intento %d, login de Beto: %v", intento, err)
		}
		lista, err := beto.ConsultarBandeja()
		if err != nil || len(lista) == 0 || lista[0].Asunto != asunto {
			t.Fatalf("intento %d, la bandeja de Beto no muestra el mensaje: %v %v", intento, lista, err)
		}
		m, err := beto.Leer(lista[0].ID)
		if err != nil || m.Contenido != "Hola desde la Sede A" {
			t.Fatalf("intento %d, leer: %v %v", intento, m, err)
		}
		_ = ana.CerrarSesion()
		_ = beto.CerrarSesion()
	}
	_ = modelo.RolUsuario
}
