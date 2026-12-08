// Package validacion reúne las reglas de entrada que el servidor revisa antes de
// llamar al servicio de autenticación o a la base de datos (control C-06).
package validacion

import (
	"errors"
	"regexp"
	"strings"
)

// ErrUsuarioInvalido indica que el nombre no cumple el formato acordado con FastAPI.
var ErrUsuarioInvalido = errors.New("nombre de usuario inválido (3 a 32 caracteres: a-z, 0-9, . _ -)")

// Mismo formato que usa auth-service (app/seguridad.py, _RE_USUARIO).
var patronUsuario = regexp.MustCompile(`^[a-z0-9._-]{3,32}$`)

// NombreUsuario limpia los espacios del borde y comprueba el formato.
// Devuelve el nombre limpio o ErrUsuarioInvalido.
func NombreUsuario(nombre string) (string, error) {
	limpio := strings.TrimSpace(nombre)
	if !patronUsuario.MatchString(limpio) {
		return "", ErrUsuarioInvalido
	}
	return limpio, nil
}
