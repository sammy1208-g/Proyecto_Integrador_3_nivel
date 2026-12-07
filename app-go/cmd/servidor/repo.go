//go:build !sinsqlite

package main

import "correo/internal/repositorio"

func abrirRepositorio(ruta string) (repositorio.RepositorioMensajes, error) {
	return repositorio.NuevoBD(ruta)
}
