//go:build sinsqlite

package main

import (
	"log"

	"correo/internal/repositorio"
)

// Solo para compilar y probar sin el driver de SQLite: los mensajes se pierden al apagar el servidor.
func abrirRepositorio(string) (repositorio.RepositorioMensajes, error) {
	log.Println("AVISO: compilado con -tags sinsqlite, los mensajes se guardan solo en memoria")
	return repositorio.NuevoMemoria(), nil
}
