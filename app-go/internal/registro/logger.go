// Package registro centraliza la bitácora de auditoría de seguridad (control C-07)
// sin almacenar contraseñas, tokens ni contenido en claro de mensajes.
package registro

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	mu          sync.Mutex
	rutaArchivo = "logs/eventos.log"
)

// Evento escribe una línea de auditoría en logs/eventos.log y en la salida estándar.
func Evento(tipo, detalle string) {
	mu.Lock()
	defer mu.Unlock()

	marca := time.Now().UTC().Format(time.RFC3339)
	linea := fmt.Sprintf("%s | evento=%s | %s\n", marca, tipo, detalle)
	log.Print(linea)

	if err := os.MkdirAll(filepath.Dir(rutaArchivo), 0o750); err != nil {
		return
	}
	f, err := os.OpenFile(rutaArchivo, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(linea)
}
