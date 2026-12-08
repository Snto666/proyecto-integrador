package auth

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fastapiCompleto simula las rutas de auth-service que usa el servidor de chat.
func fastapiCompleto(t *testing.T) *AdaptadorDominio {
	t.Helper()
	expira := float64(time.Now().Add(time.Hour).Unix()) + 0.5
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Service-Key") != "clave-de-prueba" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var c map[string]string
		_ = json.NewDecoder(r.Body).Decode(&c)
		admin := r.Header.Get("Authorization") == "Bearer tok-admin"
		switch {
		case r.URL.Path == "/auth/login" && c["usuario"] == "bloqueado":
			w.WriteHeader(http.StatusLocked)
		case r.URL.Path == "/auth/login" && c["contrasena"] == "Correcta-12345":
			_ = json.NewEncoder(w).Encode(Sesion{Token: "tok-ana", UsuarioID: 2, NombreUsuario: "ana", Rol: "empleado", ExpiraEn: expira})
		case r.URL.Path == "/auth/login":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/auth/validar" && c["token"] == "tok-admin":
			// /auth/validar no devuelve el token: el adaptador debe conservarlo.
			_ = json.NewEncoder(w).Encode(Sesion{UsuarioID: 1, NombreUsuario: "admin_prueba", Rol: "administrador", ExpiraEn: expira})
		case r.URL.Path == "/auth/validar":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/auth/logout":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/auth/usuarios/beto":
			_ = json.NewEncoder(w).Encode(map[string]int64{"usuarioID": 3})
		case strings.HasPrefix(r.URL.Path, "/auth/usuarios/"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/admin/sesiones" && admin:
			_, _ = w.Write([]byte(`[{"usuario":"ana","inicio":1,"origen":"100.75.126.47"}]`))
		case r.URL.Path == "/admin/sesiones/ana" && admin && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case strings.HasPrefix(r.URL.Path, "/admin/sesiones/") && admin:
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)
	ruta := filepath.Join(t.TempDir(), "fastapi.pem")
	if err := os.WriteFile(ruta, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	api, err := NuevoAutenticadorFastAPI(srv.URL, "clave-de-prueba", ruta)
	if err != nil {
		t.Fatal(err)
	}
	return NuevoAdaptadorDominio(api)
}

func TestAdaptadorConvierteSesionYUsuario(t *testing.T) {
	ad := fastapiCompleto(t)
	ctx := context.Background()
	s, u, err := ad.IniciarSesion(ctx, "ana", "Correcta-12345", "100.75.126.47")
	if err != nil || u.NombreUsuario() != "ana" || u.EsAdmin() || s.Token() != "tok-ana" {
		t.Fatalf("login: %v %+v %+v", err, s, u)
	}
	if _, _, err := ad.IniciarSesion(ctx, "ana", "mala", ""); !errors.Is(err, ErrCredencialesInvalidas) {
		t.Fatalf("esperaba ErrCredencialesInvalidas, obtuvo %v", err)
	}
	if _, _, err := ad.IniciarSesion(ctx, "bloqueado", "x", ""); !errors.Is(err, ErrCuentaBloqueada) {
		t.Fatalf("esperaba ErrCuentaBloqueada, obtuvo %v", err)
	}
	s, u, err = ad.ValidarToken(ctx, "tok-admin", "")
	if err != nil || !u.EsAdmin() || s.Token() != "tok-admin" {
		t.Fatalf("validar admin: %v", err)
	}
	if _, _, err := ad.ValidarToken(ctx, "inventado", ""); !errors.Is(err, ErrSesionInvalida) {
		t.Fatalf("esperaba ErrSesionInvalida, obtuvo %v", err)
	}
	if err := ad.CerrarSesion(ctx, "tok-ana", ""); err != nil {
		t.Fatalf("logout: %v", err)
	}
}

func TestAdaptadorUsuariosYSesionesAdmin(t *testing.T) {
	ad := fastapiCompleto(t)
	ctx := context.Background()
	if id, err := ad.BuscarUsuarioID(ctx, "beto", ""); err != nil || id != 3 {
		t.Fatalf("buscar beto: %d %v", id, err)
	}
	if _, err := ad.BuscarUsuarioID(ctx, "noexiste", ""); !errors.Is(err, ErrUsuarioNoEncontrado) {
		t.Fatalf("esperaba ErrUsuarioNoEncontrado, obtuvo %v", err)
	}
	datos, err := ad.SesionesActivas(ctx, "tok-admin", "")
	if err != nil || !strings.Contains(string(datos), "100.75.126.47") {
		t.Fatalf("sesiones: %v %s", err, datos)
	}
	if _, err := ad.SesionesActivas(ctx, "tok-ana", ""); !errors.Is(err, ErrAutenticacionCaida) {
		t.Fatalf("sesiones sin admin: esperaba error, obtuvo %v", err)
	}
	if err := ad.CerrarSesionesDe(ctx, "tok-admin", "ana", ""); err != nil {
		t.Fatalf("cerrar sesiones de ana: %v", err)
	}
	if err := ad.CerrarSesionesDe(ctx, "tok-admin", "beto", ""); !errors.Is(err, ErrSinSesionActiva) {
		t.Fatalf("esperaba ErrSinSesionActiva, obtuvo %v", err)
	}
	if err := ad.CerrarSesionesDe(ctx, "tok-ana", "beto", ""); !errors.Is(err, ErrSesionInvalida) {
		t.Fatalf("empleado: esperaba ErrSesionInvalida, obtuvo %v", err)
	}
}
