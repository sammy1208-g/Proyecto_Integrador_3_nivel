// Paquete repositorio: guarda y consulta los mensajes (SQLite en producción, memoria en las pruebas).
package repositorio

import (
	"sort"
	"sync"
	"time"

	"correo/internal/modelo"
)

// RepositorioMensajes es lo que el servidor necesita para guardar mensajes.
type RepositorioMensajes interface {
	Guardar(m *modelo.Mensaje) error
	ObtenerBandeja(correo string) ([]modelo.Mensaje, error)
	ObtenerEnviados(correo string) ([]modelo.Mensaje, error)
	// ObtenerPorID devuelve modelo.ErrNoEncontrado si no existe o si el usuario ya lo eliminó de su lado.
	ObtenerPorID(id int64, correo string) (modelo.Mensaje, error)
	MarcarLeido(id int64) error
	// Eliminar quita el mensaje solo para ese usuario; cuando ambos lo eliminan, se borra de verdad.
	Eliminar(id int64, correo string) error
	Contar() (int, error)
	Cerrar() error
}

// ---------- Versión en memoria (pruebas) ----------

type registro struct {
	m        modelo.Mensaje
	elimRem  bool
	elimDest bool
}

// RepositorioMemoria cumple la misma interfaz sin base de datos; sirve para probar el servidor por separado.
type RepositorioMemoria struct {
	mu        sync.Mutex
	siguiente int64
	datos     map[int64]*registro
}

func NuevoMemoria() *RepositorioMemoria {
	return &RepositorioMemoria{siguiente: 1, datos: map[int64]*registro{}}
}

func (r *RepositorioMemoria) Guardar(m *modelo.Mensaje) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m.ID = r.siguiente
	r.siguiente++
	if m.Fecha.IsZero() {
		m.Fecha = time.Now().UTC()
	}
	r.datos[m.ID] = &registro{m: *m}
	return nil
}

func (r *RepositorioMemoria) listar(filtro func(*registro) bool) []modelo.Mensaje {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := []modelo.Mensaje{}
	for _, reg := range r.datos {
		if filtro(reg) {
			c := reg.m
			c.Contenido = "" // las listas no llevan el contenido completo
			res = append(res, c)
		}
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Fecha.After(res[j].Fecha) })
	return res
}

func (r *RepositorioMemoria) ObtenerBandeja(correo string) ([]modelo.Mensaje, error) {
	return r.listar(func(g *registro) bool { return g.m.Destinatario == correo && !g.elimDest }), nil
}

func (r *RepositorioMemoria) ObtenerEnviados(correo string) ([]modelo.Mensaje, error) {
	return r.listar(func(g *registro) bool { return g.m.Remitente == correo && !g.elimRem }), nil
}

func (r *RepositorioMemoria) ObtenerPorID(id int64, correo string) (modelo.Mensaje, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.datos[id]
	if !ok || !visiblePara(g.m, g.elimRem, g.elimDest, correo) {
		return modelo.Mensaje{}, modelo.ErrNoEncontrado
	}
	return g.m, nil
}

func (r *RepositorioMemoria) MarcarLeido(id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.datos[id]
	if !ok {
		return modelo.ErrNoEncontrado
	}
	g.m.MarcarComoLeido()
	return nil
}

func (r *RepositorioMemoria) Eliminar(id int64, correo string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.datos[id]
	if !ok || !visiblePara(g.m, g.elimRem, g.elimDest, correo) {
		return modelo.ErrNoEncontrado
	}
	if g.m.Remitente == correo {
		g.elimRem = true
	}
	if g.m.Destinatario == correo {
		g.elimDest = true
	}
	if g.elimRem && g.elimDest {
		delete(r.datos, id)
	}
	return nil
}

func (r *RepositorioMemoria) Contar() (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.datos), nil
}

func (r *RepositorioMemoria) Cerrar() error { return nil }

// Todos devuelve una copia de todo lo guardado (solo para pruebas, por ejemplo buscar contraseñas en texto plano).
func (r *RepositorioMemoria) Todos() []modelo.Mensaje {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := []modelo.Mensaje{}
	for _, g := range r.datos {
		res = append(res, g.m)
	}
	return res
}

// visiblePara: el mensaje es del usuario si es remitente o destinatario y no lo eliminó de su lado.
func visiblePara(m modelo.Mensaje, elimRem, elimDest bool, correo string) bool {
	return (m.Remitente == correo && !elimRem) || (m.Destinatario == correo && !elimDest)
}
