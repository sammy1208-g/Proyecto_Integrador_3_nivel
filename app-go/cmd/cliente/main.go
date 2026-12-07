// Programa cliente: muestra los menús en consola y lee lo que escribe el usuario.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"correo/internal/cliente"
	"correo/internal/modelo"
)

func entorno(nombre, porDefecto string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return porDefecto
}

var entrada = bufio.NewReader(os.Stdin)

// leer muestra la pregunta y devuelve la línea escrita sin espacios en los extremos.
// Si se cierra la entrada (Ctrl+Z / Ctrl+D) termina el programa sin error.
func leer(pregunta string) string {
	fmt.Print(pregunta)
	linea, err := entrada.ReadString('\n')
	if err != nil && linea == "" {
		fmt.Println("\nSe cerró la entrada. Hasta luego.")
		os.Exit(0)
	}
	return strings.TrimSpace(linea)
}

func leerNumero(pregunta string) (int64, bool) {
	n, err := strconv.ParseInt(leer(pregunta), 10, 64)
	if err != nil || n <= 0 {
		fmt.Println("Error: escriba un número mayor que 0.")
		return 0, false
	}
	return n, true
}

func listar(titulo string, lista []modelo.Mensaje, enviados bool) {
	fmt.Printf("\n=== %s (%d) ===\n", titulo, len(lista))
	if len(lista) == 0 {
		fmt.Println("No hay mensajes.")
		return
	}
	fmt.Printf("%-5s %-6s %-17s %-28s %s\n", "ID", "Estado", "Fecha", map[bool]string{true: "Para", false: "De"}[enviados], "Asunto")
	for _, m := range lista {
		estado, quien := "Nuevo", m.Remitente
		if m.Leido {
			estado = "Leído"
		}
		if enviados {
			quien = m.Destinatario
		}
		fmt.Printf("%-5d %-6s %-17s %-28s %s\n", m.ID, estado, m.Fecha.Local().Format("02/01/2006 15:04"), quien, m.Asunto)
	}
}

func main() {
	url := entorno("SERVIDOR_URL", "")
	if url == "" {
		fmt.Println("Error: falta la variable de entorno SERVIDOR_URL (por ejemplo https://192.168.1.20:8080). Vea .env.example")
		os.Exit(1)
	}
	c, err := cliente.Nuevo(url, entorno("SERVIDOR_CA_CERT", ""))
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	fmt.Println("=== Sistema de Gestión de Correos Internos ===")
	for {
		if !c.EstaAutenticado() {
			if !pantallaInicio(c) {
				return
			}
			continue
		}
		pantallaMenu(c)
	}
}

// pantallaInicio es la Pantalla 1. Devuelve false si el usuario decide salir.
func pantallaInicio(c *cliente.ClienteCorreo) bool {
	fmt.Println("\n--- Inicio de sesión (escriba 0 en el correo para salir) ---")
	correo := leer("Correo: ")
	if correo == "0" {
		return false
	}
	// Aviso: sin librerías externas la contraseña se ve mientras se escribe.
	clave := leer("Contraseña: ")
	if err := c.IniciarSesion(correo, clave); err != nil {
		fmt.Println("Error:", err)
		return true
	}
	fmt.Printf("\nBienvenido/a, %s.\n", c.Usuario().Nombre)
	return true
}

// pantallaMenu es la Pantalla 2: las opciones 7 y 8 solo aparecen para el administrador.
func pantallaMenu(c *cliente.ClienteCorreo) {
	admin := c.Usuario().EsAdministrador()
	fmt.Println("\n--- Menú principal ---")
	fmt.Println("1. Bandeja de entrada\n2. Nuevo mensaje\n3. Enviados\n4. Leer un mensaje\n5. Eliminar un mensaje\n6. Cerrar sesión")
	if admin {
		fmt.Println("7. Registrar usuario\n8. Desactivar usuario")
	}
	switch opcion := leer("Elija una opción: "); opcion {
	case "1":
		if l, err := c.ConsultarBandeja(); err != nil {
			fmt.Println("Error:", err)
		} else {
			listar("Bandeja de entrada", l, false)
		}
	case "2":
		d, a := leer("Para (correo): "), leer("Asunto (máx. 100 caracteres): ")
		ct := leer("Mensaje (máx. 2000 caracteres): ")
		if err := c.Enviar(d, a, ct); err != nil {
			fmt.Println("Error:", err)
		} else {
			fmt.Println("Mensaje enviado.")
		}
	case "3":
		if l, err := c.ConsultarEnviados(); err != nil {
			fmt.Println("Error:", err)
		} else {
			listar("Enviados", l, true)
		}
	case "4":
		if id, ok := leerNumero("ID del mensaje: "); ok {
			if m, err := c.Leer(id); err != nil {
				fmt.Println("Error:", err)
			} else {
				fmt.Printf("\nDe: %s\nPara: %s\nFecha: %s\nAsunto: %s\n\n%s\n", m.Remitente, m.Destinatario,
					m.Fecha.Local().Format("02/01/2006 15:04"), m.Asunto, m.Contenido)
			}
		}
	case "5":
		if id, ok := leerNumero("ID del mensaje a eliminar: "); ok {
			if strings.ToLower(leer("¿Seguro que desea eliminarlo? (s/n): ")) != "s" {
				fmt.Println("No se eliminó nada.")
			} else if err := c.Eliminar(id); err != nil {
				fmt.Println("Error:", err)
			} else {
				fmt.Println("Mensaje eliminado.")
			}
		}
	case "6":
		if err := c.CerrarSesion(); err != nil {
			fmt.Println("Aviso:", err)
		}
		fmt.Println("Sesión cerrada.")
	case "7":
		if !admin {
			fmt.Println("Error: opción no válida.")
			return
		}
		n, e := leer("Nombre: "), leer("Correo: ")
		p, r := leer("Contraseña inicial (mínimo 8 caracteres): "), leer("Rol (usuario/administrador, Enter = usuario): ")
		if err := c.RegistrarUsuario(n, e, p, r); err != nil {
			fmt.Println("Error:", err)
		} else {
			fmt.Println("Usuario registrado.")
		}
	case "8":
		if !admin {
			fmt.Println("Error: opción no válida.")
			return
		}
		if id, ok := leerNumero("ID del usuario a desactivar: "); ok {
			if strings.ToLower(leer("¿Seguro que desea desactivarlo? (s/n): ")) != "s" {
				fmt.Println("No se desactivó a nadie.")
			} else if err := c.DesactivarUsuario(int(id)); err != nil {
				fmt.Println("Error:", err)
			} else {
				fmt.Println("Usuario desactivado.")
			}
		}
	default:
		fmt.Println("Error: opción no válida. Escriba un número del menú.")
	}
}
