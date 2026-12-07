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
	"net/http"
	"strings"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/seguridadtls"
)

// Errores que el servidor Go traduce a HTTP (401, 423, 401, 503).
var (
	ErrCredencialesInvalidas = errors.New("Credenciales inválidas")
	ErrCuentaBloqueada       = errors.New("Cuenta bloqueada temporalmente")
	ErrSesionInvalida        = errors.New("Sesión inválida o vencida")
	ErrAutenticacionCaida    = errors.New("Servicio de autenticación no disponible")
)

// Sesion es la respuesta de FastAPI a /auth/login y /auth/validar.
type Sesion struct {
	Token         string `json:"token"`
	UsuarioID     int64  `json:"usuarioID"`
	NombreUsuario string `json:"nombreUsuario"`
	Rol           string `json:"rol"`
	ExpiraEn      float64  `json:"expiraEn"`
}

// AutenticadorFastAPI implementa la interfaz Autenticador contra el servicio real.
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
	estado, err := a.llamar(ctx, http.MethodPost, "/auth/login", ipCliente,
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
	estado, err := a.llamar(ctx, http.MethodPost, "/auth/validar", ipCliente, map[string]string{"token": token}, &s)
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
	estado, err := a.llamar(ctx, http.MethodPost, "/auth/logout", ipCliente, map[string]string{"token": token}, nil)
	if err != nil {
		return err
	}
	if estado != http.StatusNoContent && estado != http.StatusOK {
		return ErrSesionInvalida
	}
	return nil
}

func (a *AutenticadorFastAPI) llamar(ctx context.Context, metodo, ruta, ipCliente string, cuerpo any, destino any) (int, error) {
	datos, err := json.Marshal(cuerpo)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, metodo, a.urlBase+ruta, bytes.NewReader(datos))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Service-Key", a.claveServicio)
	if ipCliente != "" {
		req.Header.Set("X-Origen-Cliente", ipCliente)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		// FastAPI caído, certificado no confiable o tiempo agotado: 503 para el cliente.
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
