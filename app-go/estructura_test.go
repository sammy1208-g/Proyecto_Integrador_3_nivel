package estructura

import (
	"os"
	"testing"
)

// CP-31 / RNF-04: 7 paquetes en internal/ (se agregó gui) y 3 programas en cmd/ (se agregó gui).
func TestCP31_EstructuraModular(t *testing.T) {
	contar := func(ruta string) []string {
		entradas, err := os.ReadDir(ruta)
		if err != nil {
			t.Fatalf("no se pudo leer %s: %v", ruta, err)
		}
		var nombres []string
		for _, e := range entradas {
			if e.IsDir() {
				nombres = append(nombres, e.Name())
			}
		}
		return nombres
	}
	if p := contar("internal"); len(p) != 7 {
		t.Errorf("internal/ debe tener 7 paquetes y tiene %d: %v", len(p), p)
	}
	if p := contar("cmd"); len(p) != 3 {
		t.Errorf("cmd/ debe tener 3 programas y tiene %d: %v", len(p), p)
	}
}
