package validacion

import (
"errors"
"strings"
"unicode"
)

// NombreUsuario normaliza y valida un identificador de usuario.
func NombreUsuario(valor string) (string, error) {
limpio := strings.TrimSpace(valor)
if limpio == "" {
return "", errors.New("el nombre de usuario es obligatorio")
}
if len([]rune(limpio)) > 64 {
return "", errors.New("el nombre de usuario excede el máximo permitido")
}
for _, r := range limpio {
if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`"'/\\!@#$%^&*()+={}[]|<>?~`, r) {
return "", errors.New("el nombre de usuario contiene caracteres no válidos")
}
}
return limpio, nil
}
