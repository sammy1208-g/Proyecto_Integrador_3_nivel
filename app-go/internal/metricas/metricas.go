// Paquete metricas: registra el tiempo de cada operación y lo exporta a CSV.
package metricas

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"
)

// RegistroTiempo es una medición de una operación.
type RegistroTiempo struct {
	Fecha     time.Time
	Operacion string
	Duracion  time.Duration
	Estado    int // código HTTP devuelto
}

// MedidorTiempos guarda las mediciones en memoria y las exporta a un CSV.
type MedidorTiempos struct {
	mu        sync.Mutex
	registros []RegistroTiempo
}

func NuevoMedidor() *MedidorTiempos { return &MedidorTiempos{} }

// Registrar agrega una medición.
func (m *MedidorTiempos) Registrar(operacion string, duracion time.Duration, estado int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.registros = append(m.registros, RegistroTiempo{Fecha: time.Now(), Operacion: operacion, Duracion: duracion, Estado: estado})
}

// Registros devuelve una copia de las mediciones.
func (m *MedidorTiempos) Registros() []RegistroTiempo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]RegistroTiempo(nil), m.registros...)
}

// ExportarCSV escribe todas las mediciones: fecha_hora, operacion, duracion_ms, estado.
func (m *MedidorTiempos) ExportarCSV(ruta string) error {
	f, err := os.Create(ruta)
	if err != nil {
		return fmt.Errorf("no se pudo crear %s: %w", ruta, err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"fecha_hora", "operacion", "duracion_ms", "estado"})
	for _, r := range m.Registros() {
		_ = w.Write([]string{
			r.Fecha.Format(time.RFC3339),
			r.Operacion,
			strconv.FormatFloat(float64(r.Duracion.Microseconds())/1000, 'f', 3, 64),
			strconv.Itoa(r.Estado),
		})
	}
	w.Flush()
	return w.Error()
}

// Percentil devuelve el percentil p (0-100) de las duraciones de una operación ("" = todas).
func (m *MedidorTiempos) Percentil(operacion string, p float64) time.Duration {
	var d []time.Duration
	for _, r := range m.Registros() {
		if operacion == "" || r.Operacion == operacion {
			d = append(d, r.Duracion)
		}
	}
	if len(d) == 0 {
		return 0
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	idx := int(float64(len(d))*p/100+0.999999) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(d) {
		idx = len(d) - 1
	}
	return d[idx]
}
