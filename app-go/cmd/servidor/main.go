// Programa servidor: abre la base de datos, crea los componentes y arranca el servicio.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"correo/internal/autenticacion"
	"correo/internal/metricas"
	"correo/internal/servidor"
)

func entorno(nombre, porDefecto string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return porDefecto
}

func main() {
	direccion := entorno("SERVIDOR_DIR", ":8080")      // en qué dirección escucha este servidor
	authURL := entorno("AUTH_URL", "")                 // dirección de FastAPI (obligatoria)
	authCA := entorno("AUTH_CA_CERT", "")              // certificado de FastAPI (si es autofirmado)
	rutaBD := entorno("DB_PATH", "correo.db")          // archivo SQLite de los mensajes
	rutaCSV := entorno("METRICAS_CSV", "metricas.csv") // aquí se exportan los tiempos
	cert := entorno("SERVIDOR_CERT", "")
	clave := entorno("SERVIDOR_KEY", "")

	if authURL == "" {
		log.Fatal("Falta la variable de entorno AUTH_URL (dirección de FastAPI, por ejemplo https://192.168.1.10:8000). Vea .env.example")
	}

	auth, err := autenticacion.Nuevo(authURL, authCA, 10*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	repo, err := abrirRepositorio(rutaBD)
	if err != nil {
		log.Fatal(err)
	}
	defer repo.Cerrar()
	// los cierres de sesión se guardan en la misma base de datos (si el repositorio lo permite)
	if almacen, ok := repo.(autenticacion.AlmacenRevocados); ok {
		auth.ConAlmacen(almacen)
	}

	medidor := metricas.NuevoMedidor()
	srv := servidor.Nuevo(repo, auth, medidor)

	http1 := &http.Server{
		Addr:              direccion,
		Handler:           srv.Manejador(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	// Exporta los tiempos cada 30 s y al cerrar.
	parar := make(chan os.Signal, 1)
	signal.Notify(parar, os.Interrupt, syscall.SIGTERM)
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if err := medidor.ExportarCSV(rutaCSV); err != nil {
					log.Println("no se pudo exportar las métricas:", err)
				}
			case <-parar:
				_ = medidor.ExportarCSV(rutaCSV)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = http1.Shutdown(ctx)
				return
			}
		}
	}()

	if cert != "" && clave != "" {
		log.Printf("Servidor de correo escuchando en %s con HTTPS (FastAPI: %s)", direccion, authURL)
		err = http1.ListenAndServeTLS(cert, clave)
	} else {
		log.Printf("AVISO: sin SERVIDOR_CERT y SERVIDOR_KEY el servidor usa HTTP sin cifrar. Solo para pruebas locales.")
		log.Printf("Servidor de correo escuchando en %s (FastAPI: %s)", direccion, authURL)
		err = http1.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
}
