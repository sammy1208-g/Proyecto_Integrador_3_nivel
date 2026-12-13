package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const frase = "frase-de-prueba-larga"

func TestIdaYVuelta(t *testing.T) {
	original := []byte("mensaje secreto: hola Ana")
	enc, err := Cifrar(original, frase)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, []byte("secreto")) {
		t.Fatal("el respaldo contiene texto legible")
	}
	got, err := Descifrar(enc, frase)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("no se recuperó el original: %v", err)
	}
}

func TestFraseIncorrecta(t *testing.T) {
	enc, _ := Cifrar([]byte("datos"), frase)
	if _, err := Descifrar(enc, "otra-frase-distinta"); err == nil {
		t.Fatal("debió fallar con otra frase")
	}
}

func TestArchivoAlterado(t *testing.T) {
	enc, _ := Cifrar([]byte("datos importantes"), frase)
	enc[len(enc)-1] ^= 0xFF
	if _, err := Descifrar(enc, frase); err == nil {
		t.Fatal("debió detectar la modificación")
	}
}

func TestFraseCorta(t *testing.T) {
	if _, err := Cifrar([]byte("x"), "corta"); err == nil {
		t.Fatal("debió rechazar una frase corta")
	}
}

func TestSalDistintaEnCadaRespaldo(t *testing.T) {
	a, _ := Cifrar([]byte("igual"), frase)
	b, _ := Cifrar([]byte("igual"), frase)
	if bytes.Equal(a, b) {
		t.Fatal("dos respaldos del mismo dato no deben ser iguales")
	}
}

func TestRespaldarYRestaurarArchivo(t *testing.T) {
	dir := t.TempDir()
	bd := filepath.Join(dir, "correo.db")
	os.WriteFile(bd, []byte("contenido de la base"), 0o600)
	ruta, err := respaldar(bd, filepath.Join(dir, "r"), frase)
	if err != nil {
		t.Fatal(err)
	}
	salida := filepath.Join(dir, "restaurada.db")
	if err := restaurar(ruta, salida, frase); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(salida)
	if string(got) != "contenido de la base" {
		t.Fatal("la base restaurada no coincide")
	}
	if err := restaurar(ruta, salida, frase); err == nil {
		t.Fatal("no debe sobrescribir un archivo existente")
	}
}
