//go:build !sinsqlite

package repositorio_test

import (
	"path/filepath"
	"testing"
	"time"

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

// El cierre de sesión se guarda en SQLite y sigue ahí si se vuelve a abrir la base (reinicio del servidor).
func TestSesionesCerradasSobreviven(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "sesiones.db")
	r, err := repositorio.NuevoBD(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Revocar("huella-vigente", time.Now().Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := r.Revocar("huella-vencida", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	r.Cerrar()

	r2, err := repositorio.NuevoBD(ruta) // "reinicio"
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Cerrar()
	if ok, err := r2.EstaRevocado("huella-vigente"); err != nil || !ok {
		t.Errorf("la huella vigente debía seguir cerrada tras reabrir la base: ok=%v err=%v", ok, err)
	}
	if ok, _ := r2.EstaRevocado("huella-vencida"); ok {
		t.Error("una huella cuyo token ya venció no debe contar")
	}
	if ok, _ := r2.EstaRevocado("otra"); ok {
		t.Error("una huella desconocida no debe estar cerrada")
	}
}
