package repositorio

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"correo/internal/modelo"
)

// RepositorioBD guarda los mensajes en SQLite usando database/sql.
// El driver ("sqlite") se importa en cmd/servidor/driver_sqlite.go, así este paquete no depende de él.
type RepositorioBD struct {
	db *sql.DB
}

const esquema = `
CREATE TABLE IF NOT EXISTS mensajes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	remitente TEXT NOT NULL,
	destinatario TEXT NOT NULL,
	asunto TEXT NOT NULL,
	contenido TEXT NOT NULL,
	fecha TEXT NOT NULL,
	leido INTEGER NOT NULL DEFAULT 0,
	elim_remitente INTEGER NOT NULL DEFAULT 0,
	elim_destinatario INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_mensajes_dest ON mensajes(destinatario);
CREATE INDEX IF NOT EXISTS idx_mensajes_rem ON mensajes(remitente);
CREATE TABLE IF NOT EXISTS sesiones_cerradas (
	huella TEXT PRIMARY KEY,
	expira INTEGER NOT NULL
);
`

// NuevoBD abre (o crea) la base de datos SQLite en la ruta indicada.
func NuevoBD(ruta string) (*RepositorioBD, error) {
	db, err := sql.Open("sqlite", ruta)
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir la base de datos: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite escribe de a una conexión; evita errores "database is locked"
	if _, err := db.Exec(esquema); err != nil {
		db.Close()
		return nil, fmt.Errorf("no se pudo crear el esquema: %w", err)
	}
	return &RepositorioBD{db: db}, nil
}

func (r *RepositorioBD) Guardar(m *modelo.Mensaje) error {
	if m.Fecha.IsZero() {
		m.Fecha = time.Now().UTC()
	}
	res, err := r.db.Exec(
		`INSERT INTO mensajes (remitente, destinatario, asunto, contenido, fecha) VALUES (?, ?, ?, ?, ?)`,
		m.Remitente, m.Destinatario, m.Asunto, m.Contenido, m.Fecha.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("no se pudo guardar el mensaje: %w", err)
	}
	m.ID, err = res.LastInsertId()
	return err
}

func (r *RepositorioBD) listar(consulta, correo string) ([]modelo.Mensaje, error) {
	filas, err := r.db.Query(consulta, correo)
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar los mensajes: %w", err)
	}
	defer filas.Close()
	res := []modelo.Mensaje{}
	for filas.Next() {
		var m modelo.Mensaje
		var fecha string
		var leido int
		if err := filas.Scan(&m.ID, &m.Remitente, &m.Destinatario, &m.Asunto, &fecha, &leido); err != nil {
			return nil, err
		}
		m.Fecha, _ = time.Parse(time.RFC3339Nano, fecha)
		m.Leido = leido == 1
		res = append(res, m)
	}
	return res, filas.Err()
}

func (r *RepositorioBD) ObtenerBandeja(correo string) ([]modelo.Mensaje, error) {
	return r.listar(`SELECT id, remitente, destinatario, asunto, fecha, leido FROM mensajes
		WHERE destinatario = ? AND elim_destinatario = 0 ORDER BY fecha DESC, id DESC`, correo)
}

func (r *RepositorioBD) ObtenerEnviados(correo string) ([]modelo.Mensaje, error) {
	return r.listar(`SELECT id, remitente, destinatario, asunto, fecha, leido FROM mensajes
		WHERE remitente = ? AND elim_remitente = 0 ORDER BY fecha DESC, id DESC`, correo)
}

func (r *RepositorioBD) ObtenerPorID(id int64, correo string) (modelo.Mensaje, error) {
	var m modelo.Mensaje
	var fecha string
	var leido int
	err := r.db.QueryRow(`SELECT id, remitente, destinatario, asunto, contenido, fecha, leido FROM mensajes
		WHERE id = ? AND ((remitente = ? AND elim_remitente = 0) OR (destinatario = ? AND elim_destinatario = 0))`,
		id, correo, correo).Scan(&m.ID, &m.Remitente, &m.Destinatario, &m.Asunto, &m.Contenido, &fecha, &leido)
	if errors.Is(err, sql.ErrNoRows) {
		return modelo.Mensaje{}, modelo.ErrNoEncontrado
	}
	if err != nil {
		return modelo.Mensaje{}, fmt.Errorf("no se pudo leer el mensaje: %w", err)
	}
	m.Fecha, _ = time.Parse(time.RFC3339Nano, fecha)
	m.Leido = leido == 1
	return m, nil
}

func (r *RepositorioBD) MarcarLeido(id int64) error {
	_, err := r.db.Exec(`UPDATE mensajes SET leido = 1 WHERE id = ?`, id)
	return err
}

func (r *RepositorioBD) Eliminar(id int64, correo string) error {
	if _, err := r.ObtenerPorID(id, correo); err != nil {
		return err
	}
	if _, err := r.db.Exec(`UPDATE mensajes SET elim_remitente = 1 WHERE id = ? AND remitente = ?`, id, correo); err != nil {
		return err
	}
	if _, err := r.db.Exec(`UPDATE mensajes SET elim_destinatario = 1 WHERE id = ? AND destinatario = ?`, id, correo); err != nil {
		return err
	}
	_, err := r.db.Exec(`DELETE FROM mensajes WHERE id = ? AND elim_remitente = 1 AND elim_destinatario = 1`, id)
	return err
}

func (r *RepositorioBD) Contar() (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM mensajes`).Scan(&n)
	return n, err
}

func (r *RepositorioBD) Cerrar() error { return r.db.Close() }

// Revocar guarda la huella (SHA-256) de un token cerrado hasta que el token venza por sí solo.
// Así el cierre de sesión se mantiene aunque se reinicie el servidor. Nunca se guarda el token.
// Cumple la interfaz autenticacion.AlmacenRevocados sin importar ese paquete.
func (r *RepositorioBD) Revocar(huella string, hasta time.Time) error {
	ahora := time.Now().Unix()
	// se borran las huellas de tokens que ya vencieron: no hace falta recordarlas
	if _, err := r.db.Exec(`DELETE FROM sesiones_cerradas WHERE expira < ?`, ahora); err != nil {
		return fmt.Errorf("no se pudo limpiar las sesiones cerradas: %w", err)
	}
	if _, err := r.db.Exec(`INSERT OR REPLACE INTO sesiones_cerradas (huella, expira) VALUES (?, ?)`, huella, hasta.Unix()); err != nil {
		return fmt.Errorf("no se pudo guardar el cierre de sesión: %w", err)
	}
	return nil
}

// EstaRevocado dice si la huella corresponde a un token cerrado que todavía no vence.
func (r *RepositorioBD) EstaRevocado(huella string) (bool, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM sesiones_cerradas WHERE huella = ? AND expira >= ?`, huella, time.Now().Unix()).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("no se pudo consultar las sesiones cerradas: %w", err)
	}
	return n > 0, nil
}
