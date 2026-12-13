// Validación final de seguridad (Fase 4 de Fundamentos de Seguridad).
//
// Ejecuta pruebas positivas y negativas contra el sistema ya encendido (servidor Go + FastAPI)
// y muestra una tabla con el resultado esperado, el obtenido y si se cumplió.
// Crea usuarios de prueba nuevos en cada ejecución. No imprime contraseñas ni tokens.
//
// Variables de entorno:
//
//	SERVIDOR_URL      dirección del servidor Go        (por defecto https://127.0.0.1:8080)
//	AUTH_URL          dirección de FastAPI             (por defecto https://127.0.0.1:8443)
//	SERVIDOR_CA_CERT  certificado de confianza (cert.pem) (por defecto certs/cert.pem)
//	ADMIN_CORREO      correo del administrador
//	ADMIN_CLAVE       contraseña del administrador (si no está, se pide por teclado sin mostrarla)
package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

const claveUsuarios = "ClavePrueba-ps-2026" // solo para los usuarios de prueba creados por este programa

type resultado struct {
	id, tipo, prueba, esperado, obtenido string
	ok                                   bool
}

var (
	servidor, authURL string
	conCA, sinCA      *http.Client
	resultados        []resultado
)

func entorno(n, d string) string {
	if v := os.Getenv(n); v != "" {
		return strings.TrimRight(v, "/")
	}
	return d
}

func cliente(pool *x509.CertPool) *http.Client {
	return &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}},
	}
}

// llamar envía una petición JSON y devuelve el código HTTP y el cuerpo.
func llamar(c *http.Client, metodo, url, token string, cuerpo any) (int, string, error) {
	var lector io.Reader
	if cuerpo != nil {
		b, _ := json.Marshal(cuerpo)
		lector = bytes.NewReader(b)
	}
	req, err := http.NewRequest(metodo, url, lector)
	if err != nil {
		return 0, "", err
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, string(b), nil
}

func anotar(id, tipo, prueba, esperado, obtenido string, ok bool) {
	resultados = append(resultados, resultado{id, tipo, prueba, esperado, obtenido, ok})
	marca := "CUMPLIDA"
	if !ok {
		marca = "FALLÓ"
	}
	fmt.Printf("%-7s %-2s %-8s %s\n", id, tipo, marca, prueba)
}

func fatal(msg string, err error) {
	fmt.Fprintln(os.Stderr, "No se pudo continuar:", msg, err)
	os.Exit(1)
}

type sesion struct {
	Token   string `json:"token"`
	Usuario struct {
		ID int `json:"id"`
	} `json:"usuario"`
}

func login(correo, clave string) (int, sesion, string) {
	c, b, err := llamar(conCA, "POST", servidor+"/login", "", map[string]string{"correo": correo, "clave": clave})
	var s sesion
	if err == nil && c == 200 {
		_ = json.Unmarshal([]byte(b), &s)
	}
	return c, s, b
}

func registrar(tokenAdmin, nombre, correo string) {
	c, b, err := llamar(conCA, "POST", servidor+"/usuarios", tokenAdmin,
		map[string]string{"nombre": nombre, "correo": correo, "clave": claveUsuarios, "rol": "usuario"})
	if err != nil || c != 201 {
		fatal(fmt.Sprintf("no se pudo registrar %s (código %d %s)", correo, c, b), err)
	}
}

func main() {
	servidor = entorno("SERVIDOR_URL", "https://127.0.0.1:8080")
	authURL = entorno("AUTH_URL", "https://127.0.0.1:8443")
	rutaCA := entorno("SERVIDOR_CA_CERT", "certs/cert.pem")
	adminCorreo := os.Getenv("ADMIN_CORREO")
	if adminCorreo == "" {
		fmt.Print("Correo del administrador: ")
		fmt.Scanln(&adminCorreo)
	}
	adminClave := os.Getenv("ADMIN_CLAVE")
	if adminClave == "" {
		fmt.Print("Contraseña del administrador (no se muestra): ")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			fatal("no se pudo leer la contraseña", err)
		}
		adminClave = string(b)
	}

	pem, err := os.ReadFile(rutaCA)
	if err != nil {
		fatal("no se pudo leer el certificado "+rutaCA, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		fatal("el archivo "+rutaCA+" no es un certificado válido", nil)
	}
	conCA = cliente(pool)
	sinCA = cliente(nil) // solo confía en las autoridades del sistema: no conoce nuestro certificado

	fmt.Println("Servidor:", servidor, "| FastAPI:", authURL)
	fmt.Println(strings.Repeat("-", 72))

	// Preparación: administrador y cuatro usuarios de prueba nuevos.
	c, admin, _ := login(adminCorreo, adminClave)
	if c != 200 {
		fatal(fmt.Sprintf("el administrador no pudo iniciar sesión (código %d). Revise correo y contraseña", c), nil)
	}
	suf := fmt.Sprintf("%d", time.Now().Unix()%100000)
	ana := "ps.samantha." + suf + "@empresa.test"
	luis := "ps.andres." + suf + "@empresa.test"
	tercero := "ps.tercero." + suf + "@empresa.test"
	bloq := "ps.bloq." + suf + "@empresa.test"
	for _, u := range []string{ana, luis, tercero, bloq} {
		registrar(admin.Token, strings.Split(u, "@")[0], u)
	}

	// PS-01 (+) login válido.
	c, sAna, _ := login(ana, claveUsuarios)
	anotar("PS-01", "+", "Login con credenciales válidas", "HTTP 200 y token emitido", fmt.Sprintf("HTTP %d, token emitido: %t", c, sAna.Token != ""), c == 200 && sAna.Token != "")
	_, sLuis, _ := login(luis, claveUsuarios)
	_, sTer, _ := login(tercero, claveUsuarios)

	// PS-02 (−) credenciales inválidas con mensaje genérico (no revela qué dato falló).
	c1, _, b1 := login(ana, "clave-equivocada-1")
	c2, _, b2 := login("no.existe."+suf+"@empresa.test", "clave-equivocada-1")
	generico := b1 == b2 && strings.Contains(b1, "Correo o contraseña incorrectos")
	anotar("PS-02", "-", "Login con clave errónea y con usuario inexistente", "HTTP 401 y el mismo mensaje genérico en ambos casos",
		fmt.Sprintf("HTTP %d y %d, mensajes iguales y genéricos: %t", c1, c2, generico), c1 == 401 && c2 == 401 && generico)

	// PS-03 (−) bloqueo tras 5 intentos fallidos: el 6.º falla aunque la clave sea correcta.
	for i := 0; i < 5; i++ {
		login(bloq, "clave-equivocada-2")
	}
	c, _, _ = login(bloq, claveUsuarios)
	anotar("PS-03", "-", "5 intentos fallidos y 6.º intento con la clave correcta", "HTTP 401 por cuenta bloqueada", fmt.Sprintf("HTTP %d", c), c == 401)

	// PS-04 (+) el destinatario lee su propio mensaje.
	_, cuerpo, _ := llamar(conCA, "POST", servidor+"/mensajes", sLuis.Token,
		map[string]string{"destinatario": ana, "asunto": "Prueba de seguridad", "contenido": "Mensaje privado entre Andres y Samantha"})
	var m struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal([]byte(cuerpo), &m)
	url := fmt.Sprintf("%s/mensajes/%d", servidor, m.ID)
	c, b, _ := llamar(conCA, "GET", url, sAna.Token, nil)
	anotar("PS-04", "+", "El destinatario lee un mensaje propio", "HTTP 200 con el contenido", fmt.Sprintf("HTTP %d, contenido recibido: %t", c, strings.Contains(b, "Mensaje privado")), c == 200 && strings.Contains(b, "Mensaje privado"))

	// PS-05 (−) un tercero intenta leer un mensaje ajeno.
	c, b, _ = llamar(conCA, "GET", url, sTer.Token, nil)
	anotar("PS-05", "-", "Un usuario ajeno intenta leer el mensaje", "HTTP 403 sin el contenido", fmt.Sprintf("HTTP %d, contenido filtrado: %t", c, strings.Contains(b, "Mensaje privado")), c == 403 && !strings.Contains(b, "Mensaje privado"))

	// PS-06 (−) un usuario común intenta registrar usuarios.
	c, _, _ = llamar(conCA, "POST", servidor+"/usuarios", sAna.Token,
		map[string]string{"nombre": "Intruso", "correo": "intruso." + suf + "@empresa.test", "clave": claveUsuarios, "rol": "usuario"})
	anotar("PS-06", "-", "Usuario común intenta registrar un usuario", "HTTP 403 por falta de privilegios", fmt.Sprintf("HTTP %d", c), c == 403)

	// PS-08 TLS: con el certificado de confianza sí; sin él, no; por HTTP plano, no.
	c, _, err = llamar(conCA, "GET", servidor+"/yo", sAna.Token, nil)
	anotar("PS-08a", "+", "Conexión HTTPS verificando el certificado del servidor", "HTTP 200 por canal cifrado", fmt.Sprintf("HTTP %d", c), err == nil && c == 200)
	_, _, err = llamar(sinCA, "GET", servidor+"/yo", sAna.Token, nil)
	rechazo := "sin error"
	if err != nil {
		rechazo = "conexión rechazada: certificado no confiable"
	}
	anotar("PS-08b", "-", "Cliente que no confía en el certificado", "La conexión se rechaza", rechazo, err != nil && strings.Contains(err.Error(), "certificate"))
	c, b, err = llamar(conCA, "GET", strings.Replace(servidor, "https://", "http://", 1)+"/yo", sAna.Token, nil)
	okPlano := err != nil || c != 200
	obt := fmt.Sprintf("HTTP %d", c)
	if err != nil {
		obt = "conexión fallida"
	}
	anotar("PS-08c", "-", "Mismo pedido por HTTP sin cifrar al puerto HTTPS", "No se entrega la información (no 200)", obt, okPlano && !strings.Contains(b, "usuario"))

	// PS-11 (−) recurso protegido sin sesión.
	c, _, _ = llamar(conCA, "GET", servidor+"/bandeja", "", nil)
	anotar("PS-11", "-", "Consultar la bandeja sin token", "HTTP 401", fmt.Sprintf("HTTP %d", c), c == 401)

	// PS-12 (−) token manipulado.
	falso := sAna.Token[:len(sAna.Token)-3] + "abc"
	if falso == sAna.Token {
		falso = sAna.Token[:len(sAna.Token)-3] + "xyz"
	}
	c, _, _ = llamar(conCA, "GET", servidor+"/bandeja", falso, nil)
	anotar("PS-12", "-", "Consultar la bandeja con un token alterado", "HTTP 401", fmt.Sprintf("HTTP %d", c), c == 401)

	// PS-13 (−) un tercero intenta eliminar el mensaje ajeno; el mensaje sigue existiendo.
	c, _, _ = llamar(conCA, "DELETE", url, sTer.Token, nil)
	c2, _, _ = llamar(conCA, "GET", url, sAna.Token, nil)
	anotar("PS-13", "-", "Un usuario ajeno intenta eliminar el mensaje", "HTTP 403 y el mensaje sigue existiendo", fmt.Sprintf("HTTP %d; el dueño lo sigue leyendo (HTTP %d)", c, c2), c == 403 && c2 == 200)

	// PS-14 (−) cierre de sesión: el token deja de servir.
	c, _, _ = llamar(conCA, "POST", servidor+"/logout", sLuis.Token, nil)
	c2, _, _ = llamar(conCA, "GET", servidor+"/bandeja", sLuis.Token, nil)
	anotar("PS-14", "-", "Usar el token después de cerrar sesión", "Cierre HTTP 200 y luego HTTP 401", fmt.Sprintf("Cierre HTTP %d; luego HTTP %d", c, c2), c == 200 && c2 == 401)

	// PS-15 (+) la auditoría registra los eventos y no guarda contraseñas.
	c, b, err = llamar(conCA, "GET", authURL+"/admin/auditoria", admin.Token, nil)
	sinClaves := !strings.Contains(b, claveUsuarios) && !strings.Contains(b, adminClave) && !strings.Contains(b, "clave-equivocada")
	registra := strings.Contains(b, "LOGIN_BLOQUEADO") && strings.Contains(b, "LOGIN_FALLIDO")
	anotar("PS-15", "+", "Revisar la auditoría de FastAPI tras las pruebas", "Eventos registrados y ninguna contraseña en el registro",
		fmt.Sprintf("HTTP %d, eventos de fallo y bloqueo: %t, contraseñas visibles: %t", c, registra, !sinClaves), err == nil && c == 200 && registra && sinClaves)

	// Resumen y archivo CSV.
	fmt.Println(strings.Repeat("-", 72))
	cumplidas := 0
	f, _ := os.Create("validacion_seguridad.csv")
	w := csv.NewWriter(f)
	_ = w.Write([]string{"ID", "Tipo", "Prueba", "Esperado", "Obtenido", "Resultado"})
	for _, r := range resultados {
		res := "Cumplida"
		if r.ok {
			cumplidas++
		} else {
			res = "Falló"
		}
		_ = w.Write([]string{r.id, r.tipo, r.prueba, r.esperado, r.obtenido, res})
		fmt.Printf("%-7s | esperado: %s\n        | obtenido: %s\n", r.id, r.esperado, r.obtenido)
	}
	w.Flush()
	f.Close()
	fmt.Println(strings.Repeat("-", 72))
	fmt.Printf("Resultado: %d de %d pruebas cumplidas. Detalle guardado en validacion_seguridad.csv\n", cumplidas, len(resultados))
	if cumplidas != len(resultados) {
		os.Exit(1)
	}
}
