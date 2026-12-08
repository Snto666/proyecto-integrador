// Package autenticacion define el contrato con el servicio de autenticación.
package autenticacion

import (
	"context"

	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
)

// Autenticador abstrae al servicio de autenticación para permitir polimorfismo
// entre el cliente real (FastAPI por TLS) y simuladores en pruebas unitarias.
type Autenticador interface {
	IniciarSesion(ctx context.Context, usuario, clave, ipCliente string) (*modelo.Sesion, *modelo.Usuario, error)
	ValidarToken(ctx context.Context, token, ipCliente string) (*modelo.Sesion, *modelo.Usuario, error)
	CerrarSesion(ctx context.Context, token, ipCliente string) error
	BuscarUsuarioID(ctx context.Context, nombreUsuario, ipCliente string) (int64, error)
	SesionesActivas(ctx context.Context, tokenAdmin, ipCliente string) ([]byte, error)
	CerrarSesionesDe(ctx context.Context, tokenAdmin, usuario, ipCliente string) error
}
