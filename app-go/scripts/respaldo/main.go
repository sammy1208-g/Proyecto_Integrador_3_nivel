// Respaldo cifrado de la base de datos de mensajes (control C-06).
//
// Uso:
//
//	$env:RESPALDO_CLAVE = "frase-de-mas-de-12-caracteres"
//	go run ./scripts/respaldo respaldar -bd correo.db -salida respaldos
//	go run ./scripts/respaldo restaurar -archivo respaldos\correo_20261213-101500.bak -salida correo_restaurado.db
//
// El respaldo se cifra con AES-256-GCM. La llave se deriva de la frase (variable RESPALDO_CLAVE)
// con PBKDF2-SHA256 y una sal aleatoria distinta en cada respaldo. La frase nunca se guarda en disco.
// Si alguien modifica el archivo o usa otra frase, GCM lo detecta y la restauración falla.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	cabecera    = "RESPALDO1"
	largoSal    = 16
	iteraciones = 600000
	largoMinimo = 12
)

var errFormato = errors.New("el archivo no es un respaldo válido de esta aplicación")

func llave(frase string, sal []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, frase, sal, iteraciones, 32)
}

// Cifrar devuelve: cabecera | sal | nonce | texto cifrado. La cabecera y la sal viajan autenticadas.
func Cifrar(datos []byte, frase string) ([]byte, error) {
	if len(frase) < largoMinimo {
		return nil, fmt.Errorf("la frase debe tener al menos %d caracteres", largoMinimo)
	}
	sal := make([]byte, largoSal)
	if _, err := rand.Read(sal); err != nil {
		return nil, err
	}
	k, err := llave(frase, sal)
	if err != nil {
		return nil, err
	}
	bloque, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	enc := append([]byte(cabecera), sal...)
	adicional := append([]byte(nil), enc...)
	enc = append(enc, nonce...)
	return gcm.Seal(enc, nonce, datos, adicional), nil
}

// Descifrar revierte Cifrar. Falla si la frase es incorrecta o el archivo fue alterado.
func Descifrar(enc []byte, frase string) ([]byte, error) {
	n := len(cabecera) + largoSal
	if len(enc) < n || string(enc[:len(cabecera)]) != cabecera {
		return nil, errFormato
	}
	sal := enc[len(cabecera):n]
	k, err := llave(frase, sal)
	if err != nil {
		return nil, err
	}
	bloque, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}
	if len(enc) < n+gcm.NonceSize() {
		return nil, errFormato
	}
	nonce := enc[n : n+gcm.NonceSize()]
	datos, err := gcm.Open(nil, nonce, enc[n+gcm.NonceSize():], enc[:n])
	if err != nil {
		return nil, errors.New("no se pudo descifrar: la frase es incorrecta o el archivo fue modificado")
	}
	return datos, nil
}

func respaldar(bd, carpeta, frase string) (string, error) {
	datos, err := os.ReadFile(bd)
	if err != nil {
		return "", fmt.Errorf("no se pudo leer la base de datos: %w", err)
	}
	enc, err := Cifrar(datos, frase)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(carpeta, 0o700); err != nil {
		return "", err
	}
	nombre := fmt.Sprintf("%s_%s.bak", nombreBase(bd), time.Now().Format("20060102-150405"))
	ruta := filepath.Join(carpeta, nombre)
	return ruta, os.WriteFile(ruta, enc, 0o600)
}

func nombreBase(ruta string) string {
	b := filepath.Base(ruta)
	return b[:len(b)-len(filepath.Ext(b))]
}

func restaurar(archivo, salida, frase string) error {
	if _, err := os.Stat(salida); err == nil {
		return fmt.Errorf("%s ya existe; elija otro nombre para no sobrescribir datos", salida)
	}
	enc, err := os.ReadFile(archivo)
	if err != nil {
		return fmt.Errorf("no se pudo leer el respaldo: %w", err)
	}
	datos, err := Descifrar(enc, frase)
	if err != nil {
		return err
	}
	return os.WriteFile(salida, datos, 0o600)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: respaldo respaldar|restaurar [opciones]")
		os.Exit(2)
	}
	frase := os.Getenv("RESPALDO_CLAVE")
	if frase == "" {
		fmt.Fprintln(os.Stderr, "Falta la variable de entorno RESPALDO_CLAVE (frase de al menos 12 caracteres).")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	switch os.Args[1] {
	case "respaldar":
		bd := fs.String("bd", "correo.db", "base de datos a respaldar")
		salida := fs.String("salida", "respaldos", "carpeta de destino")
		fs.Parse(os.Args[2:])
		ruta, err := respaldar(*bd, *salida, frase)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		fmt.Println("Respaldo cifrado creado:", ruta)
	case "restaurar":
		archivo := fs.String("archivo", "", "respaldo .bak a restaurar")
		salida := fs.String("salida", "correo_restaurado.db", "archivo donde se escribe la base restaurada")
		fs.Parse(os.Args[2:])
		if *archivo == "" {
			fmt.Fprintln(os.Stderr, "Indique -archivo")
			os.Exit(2)
		}
		if err := restaurar(*archivo, *salida, frase); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		fmt.Println("Base restaurada en:", *salida)
	default:
		fmt.Fprintln(os.Stderr, "operación desconocida:", os.Args[1])
		os.Exit(2)
	}
}
