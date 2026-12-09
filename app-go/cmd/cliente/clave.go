package main

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

// leerClave pide la contraseña sin mostrarla en pantalla (golang.org/x/term, mantenida por el equipo de Go).
// Si la entrada no es una terminal (por ejemplo, un archivo redirigido), se lee como una línea normal.
func leerClave(pregunta string) string {
	fmt.Print(pregunta)
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		linea, _ := entrada.ReadString('\n')
		return strings.TrimRight(linea, "\r\n")
	}
	clave, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return ""
	}
	return string(clave)
}
