// Package servidor implementa el control de acceso (C-05), validación de entrada (C-06)
// y los manejadores HTTP sobre TLS del servidor de chat.
package servidor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/Snto666/proyecto-integrador/app-go/internal/autenticacion"
	"github.com/Snto666/proyecto-integrador/app-go/internal/auth"
	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
	"github.com/Snto666/proyecto-integrador/app-go/internal/registro"
)

type claveContexto string

const (
	ctxUsuario claveContexto = "usuario_autenticado"
	ctxToken   claveContexto = "token_autenticado"
)

// ControlAcceso verifica sesiones y roles consultando siempre al servicio de autenticación.
type ControlAcceso struct {
	auth autenticacion.Autenticador
}

// NuevoControlAcceso construye el guardia de rutas HTTP.
func NuevoControlAcceso(a autenticacion.Autenticador) *ControlAcceso {
	return &ControlAcceso{auth: a}
}

// RequiereSesion exige un encabezado Authorization: Bearer <token> válido.
func (ca *ControlAcceso) RequiereSesion(siguiente http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := extraerTokenBearer(r)
		if token == "" {
			responderError(w, http.StatusUnauthorized, "Token de sesión requerido")
			return
		}
		ip := ipRealCliente(r)
		ses, usr, err := ca.auth.ValidarToken(r.Context(), token, ip)
		if err != nil {
			if errors.Is(err, auth.ErrAutenticacionCaida) {
				responderError(w, http.StatusServiceUnavailable, "Servicio de autenticación no disponible")
				return
			}
			responderError(w, http.StatusUnauthorized, "Sesión inválida o vencida")
			return
		}
		if ses == nil || usr == nil {
			responderError(w, http.StatusUnauthorized, "Sesión inválida o vencida")
			return
		}
		ctx := context.WithValue(r.Context(), ctxUsuario, usr)
		ctx = context.WithValue(ctx, ctxToken, token)
		siguiente(w, r.WithContext(ctx))
	}
}

// RequiereAdmin exige una sesión válida con rol "administrador" (C-05).
func (ca *ControlAcceso) RequiereAdmin(siguiente http.HandlerFunc) http.HandlerFunc {
	return ca.RequiereSesion(func(w http.ResponseWriter, r *http.Request) {
		usr := usuarioDesdeContexto(r.Context())
		if usr == nil || !usr.EsAdmin() {
			nombre := "desconocido"
			if usr != nil {
				nombre = usr.NombreUsuario()
			}
			registro.Evento("acceso_admin_denegado", fmt.Sprintf("usuario=%s ip=%s ruta=%s", nombre, ipRealCliente(r), r.URL.Path))
			responderError(w, http.StatusForbidden, "Acceso denegado: se requiere rol administrador")
			return
		}
		siguiente(w, r)
	})
}

func usuarioDesdeContexto(ctx context.Context) *modelo.Usuario {
	u, _ := ctx.Value(ctxUsuario).(*modelo.Usuario)
	return u
}

func tokenDesdeContexto(ctx context.Context) string {
	t, _ := ctx.Value(ctxToken).(string)
	return t
}

func extraerTokenBearer(r *http.Request) string {
	enc := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(enc) < 8 || !strings.EqualFold(enc[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(enc[7:])
}

func ipRealCliente(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}
