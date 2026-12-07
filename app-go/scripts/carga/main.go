// Programa de pruebas de carga y medición del sistema (no es parte del servidor ni del cliente).
//
//	rendimiento   CP-27 / RNF-01 / RNF-07: 30 repeticiones por operación y percentil 95
//	usuarios      CP-33 / RNF-06: registra 20 usuarios y conecta 10 a la vez
//	disponibilidad CP-28 / RNF-02: peticiones periódicas durante un tiempo, cuenta interrupciones
//
// Uso (PowerShell, desde app-go):
//
//	$env:SERVIDOR_URL="https://IP:8080"; $env:SERVIDOR_CA_CERT="certs\cert.pem"
//	$env:CARGA_ADMIN="admin@empresa.test"; $env:CARGA_CLAVE="clave del administrador de prueba"
//	go run ./scripts/carga -modo rendimiento
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"sync"
	"time"

	"correo/internal/cliente"
)

const umbral = 2 * time.Second

func entorno(n string) string { return os.Getenv(n) }

func nuevoCliente() *cliente.ClienteCorreo {
	url := entorno("SERVIDOR_URL")
	if url == "" {
		fmt.Println("Error: falta la variable de entorno SERVIDOR_URL")
		os.Exit(1)
	}
	c, err := cliente.Nuevo(url, entorno("SERVIDOR_CA_CERT"))
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	return c
}

func entrarComoAdmin() (*cliente.ClienteCorreo, string) {
	admin, clave := entorno("CARGA_ADMIN"), entorno("CARGA_CLAVE")
	if admin == "" || clave == "" {
		fmt.Println("Error: faltan las variables de entorno CARGA_ADMIN y CARGA_CLAVE (administrador de prueba)")
		os.Exit(1)
	}
	c := nuevoCliente()
	if err := c.IniciarSesion(admin, clave); err != nil {
		fmt.Println("Error al iniciar sesión:", err)
		os.Exit(1)
	}
	return c, admin
}

func percentil(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	c := append([]time.Duration(nil), d...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	i := int(float64(len(c))*p/100+0.999999) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(c) {
		i = len(c) - 1
	}
	return c[i]
}

func ms(d time.Duration) string {
	return strconv.FormatFloat(float64(d.Microseconds())/1000, 'f', 1, 64)
}

// ---------- CP-27 / CP-34 ----------

func rendimiento() {
	c, admin := entrarComoAdmin()
	if err := c.Enviar(admin, "Mensaje de medición", "Mensaje para medir tiempos"); err != nil {
		fmt.Println("Error al preparar la prueba:", err)
		os.Exit(1)
	}
	lista, err := c.ConsultarBandeja()
	if err != nil || len(lista) == 0 {
		fmt.Println("Error: no se pudo preparar la bandeja:", err)
		os.Exit(1)
	}
	id := lista[0].ID
	ops := []struct {
		nombre string
		f      func() error
	}{
		{"enviar", func() error { return c.Enviar(admin, "Medición", "x") }},
		{"bandeja", func() error { _, e := c.ConsultarBandeja(); return e }},
		{"enviados", func() error { _, e := c.ConsultarEnviados(); return e }},
		{"leer", func() error { _, e := c.Leer(id); return e }},
	}
	f, _ := os.Create("rendimiento.csv")
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"fecha_hora", "operacion", "duracion_ms", "error"})
	fmt.Printf("\n%-10s %5s %10s %10s %10s %10s  %s\n", "Operación", "n", "p50 (ms)", "p95 (ms)", "máx (ms)", "umbral", "¿Cumple?")
	todoOK := true
	for _, op := range ops {
		var d []time.Duration
		errores := 0
		for i := 0; i < 30; i++ {
			t0 := time.Now()
			err := op.f()
			dur := time.Since(t0)
			d = append(d, dur)
			msg := ""
			if err != nil {
				errores++
				msg = err.Error()
			}
			_ = w.Write([]string{t0.Format(time.RFC3339), op.nombre, ms(dur), msg})
		}
		p95 := percentil(d, 95)
		ok := p95 <= umbral && errores == 0
		todoOK = todoOK && ok
		fmt.Printf("%-10s %5d %10s %10s %10s %10s  %v (errores: %d)\n", op.nombre, len(d), ms(percentil(d, 50)), ms(p95), ms(percentil(d, 100)), "2000", map[bool]string{true: "Sí", false: "No"}[ok], errores)
	}
	w.Flush()
	fmt.Println("\nSe guardó rendimiento.csv (30 filas por operación, cada una con fecha y hora).")
	if !todoOK {
		os.Exit(2)
	}
}

// ---------- CP-33 ----------

func usuarios() {
	c, _ := entrarComoAdmin()
	clavePrueba := entorno("CARGA_CLAVE_USUARIOS")
	if clavePrueba == "" {
		clavePrueba = "ClavePrueba123"
	}
	creados, errores := 0, 0
	for i := 1; i <= 20; i++ {
		correo := fmt.Sprintf("carga%02d@empresa.test", i)
		err := c.RegistrarUsuario(fmt.Sprintf("Usuario Carga %02d", i), correo, clavePrueba, "usuario")
		if err == nil {
			creados++
		} else if es, ok := err.(*cliente.ErrorServidor); ok && es.Estado == 409 {
			creados++ // ya existía de una ejecución anterior
		} else {
			errores++
			fmt.Println("Error al registrar", correo, "->", err)
		}
	}
	fmt.Printf("\nUsuarios registrados o ya existentes: %d de 20 | errores: %d\n", creados, errores)

	var mu sync.Mutex
	var todos []time.Duration
	var wg sync.WaitGroup
	erroresConexion := 0
	inicio := time.Now()
	for i := 1; i <= 10; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			u := nuevoCliente()
			medir := func(f func() error) {
				t0 := time.Now()
				err := f()
				d := time.Since(t0)
				mu.Lock()
				todos = append(todos, d)
				if err != nil {
					erroresConexion++
					fmt.Println("Error usuario", n, "->", err)
				}
				mu.Unlock()
			}
			medir(func() error { return u.IniciarSesion(fmt.Sprintf("carga%02d@empresa.test", n), clavePrueba) })
			for k := 0; k < 5; k++ {
				medir(func() error { _, e := u.ConsultarBandeja(); return e })
				medir(func() error { return u.Enviar(fmt.Sprintf("carga%02d@empresa.test", n), "Carga", "x") })
			}
			_ = u.CerrarSesion()
		}(i)
	}
	wg.Wait()
	p95 := percentil(todos, 95)
	fmt.Printf("10 usuarios conectados a la vez: %d peticiones en %v | errores: %d | p95: %s ms | máx: %s ms (umbral 2000 ms)\n",
		len(todos), time.Since(inicio).Round(time.Millisecond), erroresConexion, ms(p95), ms(percentil(todos, 100)))
	ok := creados == 20 && errores == 0 && erroresConexion == 0 && percentil(todos, 100) <= umbral
	fmt.Println("¿CP-33 cumple (20 usuarios, 0 errores, respuestas en máximo 2 s)?", map[bool]string{true: "Sí", false: "No"}[ok])
	if !ok {
		os.Exit(2)
	}
}

// ---------- CP-28 ----------

func disponibilidad(minutos, cadaSeg int) {
	c, admin := entrarComoAdmin()
	clave := entorno("CARGA_CLAVE")
	f, _ := os.Create("disponibilidad.csv")
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"fecha_hora", "resultado", "duracion_ms", "detalle"})

	fin := time.Now().Add(time.Duration(minutos) * time.Minute)
	parar := make(chan os.Signal, 1)
	signal.Notify(parar, os.Interrupt)
	cada := time.NewTicker(time.Duration(cadaSeg) * time.Second)
	defer cada.Stop()

	total, fallidas := 0, 0
	var caidaDesde time.Time
	var interrupciones []string
	var tiempoCaido time.Duration
	inicio := time.Now()
	fmt.Printf("Prueba de disponibilidad: una petición cada %d s durante %d minutos (Ctrl+C para terminar antes)\n", cadaSeg, minutos)

	paso := func() {
		t0 := time.Now()
		_, err := c.ConsultarBandeja()
		if err != nil && !c.EstaAutenticado() { // la sesión venció (15 min): se entra de nuevo y se repite
			if e2 := c.IniciarSesion(admin, clave); e2 == nil {
				t0 = time.Now()
				_, err = c.ConsultarBandeja()
			}
		}
		d := time.Since(t0)
		total++
		if err != nil {
			fallidas++
			if caidaDesde.IsZero() {
				caidaDesde = t0
			}
			_ = w.Write([]string{t0.Format(time.RFC3339), "FALLO", ms(d), err.Error()})
			fmt.Printf("%s FALLO: %v\n", t0.Format("15:04:05"), err)
		} else {
			if !caidaDesde.IsZero() {
				dur := time.Since(caidaDesde)
				tiempoCaido += dur
				interrupciones = append(interrupciones, fmt.Sprintf("%s, duración %v", caidaDesde.Format("15:04:05"), dur.Round(time.Second)))
				caidaDesde = time.Time{}
			}
			_ = w.Write([]string{t0.Format(time.RFC3339), "OK", ms(d), ""})
		}
		w.Flush()
	}

	paso()
bucle:
	for time.Now().Before(fin) {
		select {
		case <-cada.C:
			paso()
		case <-parar:
			break bucle
		}
	}
	if !caidaDesde.IsZero() {
		dur := time.Since(caidaDesde)
		tiempoCaido += dur
		interrupciones = append(interrupciones, fmt.Sprintf("%s, duración %v (no se recuperó)", caidaDesde.Format("15:04:05"), dur.Round(time.Second)))
	}
	duracion := time.Since(inicio)
	disp := 100.0
	if duracion > 0 {
		disp = 100 * (1 - float64(tiempoCaido)/float64(duracion))
	}
	fmt.Printf("\nDuración: %v | peticiones: %d | fallidas: %d\n", duracion.Round(time.Second), total, fallidas)
	fmt.Printf("Tiempo sin respuesta: %v | disponibilidad: %.2f %% (umbral 95 %%)\n", tiempoCaido.Round(time.Second), disp)
	for _, i := range interrupciones {
		fmt.Println("Interrupción:", i)
	}
	fmt.Println("¿CP-28 cumple (disponibilidad de al menos 95 %)?", map[bool]string{true: "Sí", false: "No"}[disp >= 95])
	fmt.Println("Se guardó disponibilidad.csv con la hora de cada petición.")
}

func main() {
	modo := flag.String("modo", "", "rendimiento | usuarios | disponibilidad")
	minutos := flag.Int("minutos", 60, "disponibilidad: duración en minutos")
	cada := flag.Int("cada", 10, "disponibilidad: segundos entre peticiones")
	flag.Parse()
	switch *modo {
	case "rendimiento":
		rendimiento()
	case "usuarios":
		usuarios()
	case "disponibilidad":
		disponibilidad(*minutos, *cada)
	default:
		fmt.Println("Indique -modo rendimiento, -modo usuarios o -modo disponibilidad")
		os.Exit(1)
	}
}
