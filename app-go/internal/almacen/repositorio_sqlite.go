package almacen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/registro"
	_ "modernc.org/sqlite"
)

// MensajeGuardado representa un mensaje recuperado del historial descifrado.
type MensajeGuardado struct {
	ID             int64  `json:"id"`
	RemitenteID    int64  `json:"remitenteID"`
	DestinatarioID int64  `json:"destinatarioID"`
	Contenido      string `json:"contenido,omitempty"`
	EnviadoEn      int64  `json:"enviadoEn"`
	Error          string `json:"error,omitempty"`
}

// RepositorioSQLite persiste mensajes cifrados con AES-256-GCM en SQLite (C-12).
type RepositorioSQLite struct {
	db       *sql.DB
	cifrador *Cifrador
}

// NuevoRepositorioSQLite abre la base SQLite y crea la tabla mensajes si no existe.
func NuevoRepositorioSQLite(rutaDB string, cifrador *Cifrador) (*RepositorioSQLite, error) {
	if rutaDB == "" {
		return nil, errors.New("falta la ruta de la base de datos (MENSAJES_DB)")
	}
	if cifrador == nil {
		return nil, errors.New("el cifrador AES es obligatorio")
	}
	if err := os.MkdirAll(filepath.Dir(rutaDB), 0o750); err != nil {
		return nil, fmt.Errorf("no se pudo crear el directorio de base de datos: %w", err)
	}
	// busy_timeout: si otra escritura tiene la base bloqueada, espera hasta 5 s en lugar de
	// fallar con SQLITE_BUSY (CP-32). WAL permite leer el historial mientras se escribe.
	db, err := sql.Open("sqlite", rutaDB+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir SQLite: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("no se pudo conectar a SQLite: %w", err)
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS mensajes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		remitente_id INTEGER NOT NULL,
		destinatario_id INTEGER NOT NULL,
		contenido BLOB NOT NULL,
		enviado_en INTEGER NOT NULL
	)`)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("no se pudo inicializar la tabla mensajes: %w", err)
	}
	return &RepositorioSQLite{db: db, cifrador: cifrador}, nil
}

// Cerrar libera la conexión con SQLite.
func (r *RepositorioSQLite) Cerrar() error {
	return r.db.Close()
}

// GuardarMensaje cifra el texto con AES-256-GCM y lo inserta como BLOB en SQLite.
func (r *RepositorioSQLite) GuardarMensaje(ctx context.Context, remitenteID, destinatarioID int64, contenido string) (int64, time.Time, error) {
	cifrado, err := r.cifrador.Cifrar(contenido, remitenteID, destinatarioID)
	if err != nil {
		return 0, time.Time{}, err
	}
	ahora := time.Now().UTC()
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO mensajes (remitente_id, destinatario_id, contenido, enviado_en) VALUES (?, ?, ?, ?)`,
		remitenteID, destinatarioID, cifrado, ahora.Unix(),
	)
	if err != nil {
		return 0, time.Time{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, time.Time{}, err
	}
	return id, ahora, nil
}

// MaxHistorial es la cantidad de mensajes más recientes que devuelve ObtenerHistorial (RF-SW-02.3).
const MaxHistorial = 50

// RepositorioMensajes es lo que el servidor necesita de la persistencia. ManejadoresHTTP
// depende de esta interfaz y no de SQLite, como en el diseño de la Fase 3.
type RepositorioMensajes interface {
	GuardarMensaje(ctx context.Context, remitenteID, destinatarioID int64, contenido string) (int64, time.Time, error)
	ObtenerHistorial(ctx context.Context, usuarioA, usuarioB int64) ([]MensajeGuardado, error)
}

// ObtenerHistorial devuelve los últimos MaxHistorial mensajes de la conversación, en orden cronológico, entre dos usuarios descifrando cada mensaje.
// Si un registro fue alterado, registra el incidente (C-07) y devuelve un error controlado
// en ese elemento sin interrumpir el resto del historial ni tumbar el servidor (C-06).
func (r *RepositorioSQLite) ObtenerHistorial(ctx context.Context, usuarioA, usuarioB int64) ([]MensajeGuardado, error) {
	filas, err := r.db.QueryContext(ctx,
		`SELECT id, remitente_id, destinatario_id, contenido, enviado_en FROM (
		   SELECT id, remitente_id, destinatario_id, contenido, enviado_en
		   FROM mensajes
		   WHERE (remitente_id = ? AND destinatario_id = ?)
		      OR (remitente_id = ? AND destinatario_id = ?)
		   ORDER BY id DESC
		   LIMIT ?
		 ) ORDER BY id ASC`,
		usuarioA, usuarioB, usuarioB, usuarioA, MaxHistorial,
	)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	historial := make([]MensajeGuardado, 0)
	for filas.Next() {
		var (
			id, remID, destID, enviadoEn int64
			blob                         []byte
		)
		if err := filas.Scan(&id, &remID, &destID, &blob, &enviadoEn); err != nil {
			return nil, err
		}
		texto, err := r.cifrador.Descifrar(blob, remID, destID)
		if err != nil {
			if errors.Is(err, ErrMensajeAlterado) {
				registro.Evento("mensaje_alterado", fmt.Sprintf("id=%d remitente=%d destinatario=%d", id, remID, destID))
				historial = append(historial, MensajeGuardado{
					ID:             id,
					RemitenteID:    remID,
					DestinatarioID: destID,
					EnviadoEn:      enviadoEn,
					Error:          ErrMensajeAlterado.Error(),
				})
				continue
			}
			return nil, err
		}
		historial = append(historial, MensajeGuardado{
			ID:             id,
			RemitenteID:    remID,
			DestinatarioID: destID,
			Contenido:      texto,
			EnviadoEn:      enviadoEn,
		})
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	return historial, nil
}
