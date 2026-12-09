// Programa gui: abre la interfaz web del sistema de correos. Se usa desde el navegador.
package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"correo/internal/cliente"
	"correo/internal/gui"
)

func entorno(nombre string) string { return os.Getenv(nombre) }

func main() {
	url, direccion := entorno("SERVIDOR_URL"), entorno("GUI_DIRECCION")
	if url == "" || direccion == "" {
		fmt.Println("Error: faltan variables de entorno. Defina SERVIDOR_URL (por ejemplo https://192.168.1.20:8080) y GUI_DIRECCION (por ejemplo 127.0.0.1:9090). Vea .env.example")
		os.Exit(1)
	}
	ca := entorno("SERVIDOR_CA_CERT")
	// se comprueba el certificado al arrancar para fallar con un mensaje claro y no al primer clic
	if _, err := cliente.Nuevo(url, ca); err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	app, err := gui.Nueva(func() (*cliente.ClienteCorreo, error) { return cliente.Nuevo(url, ca) })
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	srv := &http.Server{Addr: direccion, Handler: app.Manejador(), ReadHeaderTimeout: 10 * time.Second}
	fmt.Printf("Interfaz lista. Abra en el navegador: http://%s\n", direccion)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Println("Error: no se pudo abrir la interfaz en", direccion, "-", err)
		os.Exit(1)
	}
}
