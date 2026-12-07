//go:build !sinsqlite

package repositorio_test

import (
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"correo/internal/modelo"
	"correo/internal/repositorio"
)

// Prueba el repositorio SQLite real (necesita el driver instalado: go get modernc.org/sqlite).
func TestRepositorioSQLite(t *testing.T) {
	r, err := repositorio.NuevoBD(filepath.Join(t.TempDir(), "prueba.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Cerrar()
	m := &modelo.Mensaje{Remitente: "a@x.co", Destinatario: "b@x.co", Asunto: "Hola", Contenido: "Texto"}
	if err := r.Guardar(m); err != nil || m.ID == 0 {
		t.Fatalf("guardar: %v id=%d", err, m.ID)
	}
	if l, _ := r.ObtenerBandeja("b@x.co"); len(l) != 1 {
		t.Fatalf("bandeja de b: %d", len(l))
	}
	if l, _ := r.ObtenerEnviados("a@x.co"); len(l) != 1 {
		t.Fatalf("enviados de a: %d", len(l))
	}
	if _, err := r.ObtenerPorID(m.ID, "c@x.co"); err == nil {
		t.Fatal("un tercero no debe ver el mensaje")
	}
	if err := r.Eliminar(m.ID, "b@x.co"); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.Contar(); n != 1 {
		t.Fatalf("tras eliminar el destinatario debe quedar la copia del remitente, hay %d", n)
	}
	if err := r.Eliminar(m.ID, "a@x.co"); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.Contar(); n != 0 {
		t.Fatalf("tras eliminar ambos debe borrarse, hay %d", n)
	}
}
