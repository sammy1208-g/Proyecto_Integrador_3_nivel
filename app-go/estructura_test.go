package estructura

import (
	"os"
	"testing"
)

// CP-31 / RNF-04: 6 paquetes en internal/ y 2 programas en cmd/.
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
	if p := contar("internal"); len(p) != 6 {
		t.Errorf("internal/ debe tener 6 paquetes y tiene %d: %v", len(p), p)
	}
	if p := contar("cmd"); len(p) != 2 {
		t.Errorf("cmd/ debe tener 2 programas y tiene %d: %v", len(p), p)
	}
}
