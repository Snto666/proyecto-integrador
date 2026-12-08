package auth

// AutenticadorFastAPI habla con el servicio de autenticación por HTTPS (TLS 1.2+),
// con la clave de servicio X-Service-Key (C-09) y reenviando la IP real del empleado
// en X-Origen-Cliente. Go nunca guarda ni compara contraseñas: solo las reenvía.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
	"github.com/Snto666/proyecto-integrador/app-go/internal/seguridadtls"
)

// Errores que el servidor Go traduce a HTTP (401, 423, 404, 503).
var (
	ErrCredencialesInvalidas = errors.New("Credenciales inválidas")
	ErrCuentaBloqueada       = errors.New("Cuenta bloqueada temporalmente")
	ErrSesionInvalida        = errors.New("Sesión inválida o vencida")
	ErrUsuarioNoEncontrado   = errors.New("Usuario no encontrado")
	ErrAutenticacionCaida    = errors.New("Servicio de autenticación no disponible")
	ErrSinSesionActiva       = errors.New("El usuario no tiene sesión activa")
)

// Sesion es la respuesta de FastAPI a /auth/login y /auth/validar.
type Sesion struct {
	Token         string  `json:"token"`
	UsuarioID     int64   `json:"usuarioID"`
	NombreUsuario string  `json:"nombreUsuario"`
	Rol           string  `json:"rol"`
	ExpiraEn      float64 `json:"expiraEn"`
}

// AutenticadorFastAPI implementa la comunicación real con FastAPI por TLS.
type AutenticadorFastAPI struct {
	urlBase       string
	claveServicio string
	http          *http.Client
}

// NuevoAutenticadorFastAPI lee todo de la configuración: URL (https://10.10.0.195:8000),
// clave de servicio y ruta del certificado de FastAPI.
func NuevoAutenticadorFastAPI(urlBase, claveServicio, rutaCertFastAPI string) (*AutenticadorFastAPI, error) {
	if !strings.HasPrefix(urlBase, "https://") {
		return nil, fmt.Errorf("FASTAPI_URL debe empezar con https:// (RF-SEC-05)")
	}
	if claveServicio == "" {
		return nil, fmt.Errorf("falta la clave de servicio (SERVICE_KEY)")
	}
	cliente, err := seguridadtls.ClienteHTTPConCA(rutaCertFastAPI, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return &AutenticadorFastAPI{urlBase: strings.TrimRight(urlBase, "/"), claveServicio: claveServicio, http: cliente}, nil
}

// IniciarSesion envía usuario y contraseña a FastAPI. ipCliente es la IP del empleado.
func (a *AutenticadorFastAPI) IniciarSesion(ctx context.Context, usuario, contrasena, ipCliente string) (*Sesion, error) {
	var s Sesion
	estado, err := a.llamar(ctx, http.MethodPost, "/auth/login", ipCliente, "",
		map[string]string{"usuario": usuario, "contrasena": contrasena}, &s)
	if err != nil {
		return nil, err
	}
	switch estado {
	case http.StatusOK:
		return &s, nil
	case http.StatusUnauthorized:
		return nil, ErrCredencialesInvalidas
	case http.StatusLocked:
		return nil, ErrCuentaBloqueada
	default:
		return nil, ErrAutenticacionCaida
	}
}

// ValidarSesion pregunta a FastAPI si el token sigue vigente.
func (a *AutenticadorFastAPI) ValidarSesion(ctx context.Context, token, ipCliente string) (*Sesion, error) {
	var s Sesion
	estado, err := a.llamar(ctx, http.MethodPost, "/auth/validar", ipCliente, "", map[string]string{"token": token}, &s)
	if err != nil {
		return nil, err
	}
	switch estado {
	case http.StatusOK:
		return &s, nil
	case http.StatusUnauthorized:
		return nil, ErrSesionInvalida
	default:
		return nil, ErrAutenticacionCaida
	}
}

// CerrarSesion invalida el token en FastAPI (responde 204).
func (a *AutenticadorFastAPI) CerrarSesion(ctx context.Context, token, ipCliente string) error {
	estado, err := a.llamar(ctx, http.MethodPost, "/auth/logout", ipCliente, "", map[string]string{"token": token}, nil)
	if err != nil {
		return err
	}
	if estado != http.StatusNoContent && estado != http.StatusOK {
		return ErrSesionInvalida
	}
	return nil
}

// BuscarUsuarioID consulta GET /auth/usuarios/{nombre} para obtener el identificador numérico.
func (a *AutenticadorFastAPI) BuscarUsuarioID(ctx context.Context, nombreUsuario, ipCliente string) (int64, error) {
	var resp struct {
		UsuarioID int64 `json:"usuarioID"`
		ID        int64 `json:"id"`
	}
	ruta := "/auth/usuarios/" + url.PathEscape(strings.TrimSpace(nombreUsuario))
	estado, err := a.llamar(ctx, http.MethodGet, ruta, ipCliente, "", nil, &resp)
	if err != nil {
		return 0, err
	}
	switch estado {
	case http.StatusOK:
		if resp.UsuarioID != 0 {
			return resp.UsuarioID, nil
		}
		if resp.ID != 0 {
			return resp.ID, nil
		}
		return 0, fmt.Errorf("%w: identificador vacío", ErrAutenticacionCaida)
	case http.StatusNotFound:
		return 0, ErrUsuarioNoEncontrado
	default:
		return 0, ErrAutenticacionCaida
	}
}

// SesionesActivas consulta GET /admin/sesiones reenviando el token del administrador.
func (a *AutenticadorFastAPI) SesionesActivas(ctx context.Context, tokenAdmin, ipCliente string) ([]byte, error) {
	var crudo json.RawMessage
	estado, err := a.llamar(ctx, http.MethodGet, "/admin/sesiones", ipCliente, tokenAdmin, nil, &crudo)
	if err != nil {
		return nil, err
	}
	if estado != http.StatusOK {
		return nil, ErrAutenticacionCaida
	}
	return crudo, nil
}

// CerrarSesionesDe llama a DELETE /admin/sesiones/{usuario} con el token del administrador
// (RF-SW-02.6). FastAPI responde 204 si revocó al menos una sesión y 404 si no había ninguna.
func (a *AutenticadorFastAPI) CerrarSesionesDe(ctx context.Context, tokenAdmin, usuario, ipCliente string) error {
	ruta := "/admin/sesiones/" + url.PathEscape(usuario)
	estado, err := a.llamar(ctx, http.MethodDelete, ruta, ipCliente, tokenAdmin, nil, nil)
	if err != nil {
		return err
	}
	switch estado {
	case http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusNotFound:
		return ErrSinSesionActiva
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrSesionInvalida
	default:
		return ErrAutenticacionCaida
	}
}

func (a *AutenticadorFastAPI) llamar(ctx context.Context, metodo, ruta, ipCliente, bearer string, cuerpo any, destino any) (int, error) {
	var lector io.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			return 0, err
		}
		lector = bytes.NewReader(datos)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, a.urlBase+ruta, lector)
	if err != nil {
		return 0, err
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Service-Key", a.claveServicio)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if ipCliente != "" {
		req.Header.Set("X-Origen-Cliente", ipCliente)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrAutenticacionCaida, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK && destino != nil {
		if err := json.NewDecoder(resp.Body).Decode(destino); err != nil {
			return 0, fmt.Errorf("%w: respuesta inesperada", ErrAutenticacionCaida)
		}
	}
	return resp.StatusCode, nil
}

// AdaptadorDominio adapta AutenticadorFastAPI a la interfaz autenticacion.Autenticador.
type AdaptadorDominio struct {
	api *AutenticadorFastAPI
}

// NuevoAdaptadorDominio envuelve el cliente HTTPS para devolver entidades del dominio.
func NuevoAdaptadorDominio(api *AutenticadorFastAPI) *AdaptadorDominio {
	return &AdaptadorDominio{api: api}
}

func (ad *AdaptadorDominio) IniciarSesion(ctx context.Context, usuario, clave, ipCliente string) (*modelo.Sesion, *modelo.Usuario, error) {
	s, err := ad.api.IniciarSesion(ctx, usuario, clave, ipCliente)
	if err != nil {
		return nil, nil, err
	}
	return convertirSesionYUsuario(s)
}

func (ad *AdaptadorDominio) ValidarToken(ctx context.Context, token, ipCliente string) (*modelo.Sesion, *modelo.Usuario, error) {
	s, err := ad.api.ValidarSesion(ctx, token, ipCliente)
	if err != nil {
		return nil, nil, err
	}
	if s.Token == "" {
		s.Token = token
	}
	return convertirSesionYUsuario(s)
}

func (ad *AdaptadorDominio) CerrarSesion(ctx context.Context, token, ipCliente string) error {
	return ad.api.CerrarSesion(ctx, token, ipCliente)
}

func (ad *AdaptadorDominio) BuscarUsuarioID(ctx context.Context, nombreUsuario, ipCliente string) (int64, error) {
	return ad.api.BuscarUsuarioID(ctx, nombreUsuario, ipCliente)
}

func (ad *AdaptadorDominio) SesionesActivas(ctx context.Context, tokenAdmin, ipCliente string) ([]byte, error) {
	return ad.api.SesionesActivas(ctx, tokenAdmin, ipCliente)
}

func (ad *AdaptadorDominio) CerrarSesionesDe(ctx context.Context, tokenAdmin, usuario, ipCliente string) error {
	return ad.api.CerrarSesionesDe(ctx, tokenAdmin, usuario, ipCliente)
}

func convertirSesionYUsuario(s *Sesion) (*modelo.Sesion, *modelo.Usuario, error) {
	idTexto := strconv.FormatInt(s.UsuarioID, 10)
	expira := time.Unix(int64(s.ExpiraEn), 0)
	ses, err := modelo.NuevaSesion(s.Token, idTexto, expira)
	if err != nil {
		return nil, nil, err
	}
	usr, err := modelo.NuevoUsuario(idTexto, s.NombreUsuario, s.Rol)
	if err != nil {
		return nil, nil, err
	}
	return ses, usr, nil
}
