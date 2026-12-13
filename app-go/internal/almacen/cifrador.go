package almacen

// Control C-12 (valor agregado): cifrado de mensajes en reposo con AES-256-GCM.
// Cada mensaje lleva un nonce único de 12 bytes. GCM detecta si el texto cifrado
// fue alterado. Remitente y destinatario no se cifran (se necesitan para el
// historial), pero se usan como "datos asociados": si alguien los cambia en la
// base, el descifrado también falla.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
)

// ErrMensajeAlterado se devuelve cuando el contenido guardado no pasa la verificación de GCM.
var ErrMensajeAlterado = errors.New("el mensaje guardado está dañado o fue alterado")

// Cifrador cifra y descifra el contenido de los mensajes.
type Cifrador struct {
	aead cipher.AEAD
}

// NuevoCifradorDesdeEntorno lee la clave (32 bytes en base64) de la variable indicada,
// por ejemplo MENSAJES_CLAVE_AES. La clave nunca va en el código ni en el repositorio (C-08).
func NuevoCifradorDesdeEntorno(variable string) (*Cifrador, error) {
	valor := os.Getenv(variable)
	if valor == "" {
		return nil, fmt.Errorf("falta la variable de entorno %s", variable)
	}
	clave, err := base64.StdEncoding.DecodeString(valor)
	if err != nil {
		return nil, fmt.Errorf("%s no es base64 válido", variable)
	}
	return NuevoCifrador(clave)
}

// NuevoCifrador crea el cifrador con una clave de 32 bytes (AES-256).
func NuevoCifrador(clave []byte) (*Cifrador, error) {
	if len(clave) != 32 {
		return nil, fmt.Errorf("la clave AES debe tener 32 bytes y tiene %d", len(clave))
	}
	bloque, err := aes.NewCipher(clave)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}
	return &Cifrador{aead: aead}, nil
}

// Cifrar devuelve nonce || texto cifrado || etiqueta, listo para guardar en una columna BLOB.
func (c *Cifrador) Cifrar(texto string, remitenteID, destinatarioID int64) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("no se pudo generar el nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, []byte(texto), datosAsociados(remitenteID, destinatarioID)), nil
}

// Descifrar recupera el texto. Si un solo byte cambió, devuelve ErrMensajeAlterado.
func (c *Cifrador) Descifrar(guardado []byte, remitenteID, destinatarioID int64) (string, error) {
	n := c.aead.NonceSize()
	if len(guardado) < n+c.aead.Overhead() {
		return "", ErrMensajeAlterado
	}
	texto, err := c.aead.Open(nil, guardado[:n], guardado[n:], datosAsociados(remitenteID, destinatarioID))
	if err != nil {
		return "", ErrMensajeAlterado
	}
	return string(texto), nil
}

func datosAsociados(remitenteID, destinatarioID int64) []byte {
	return []byte(fmt.Sprintf("msg:%d>%d", remitenteID, destinatarioID))
}
