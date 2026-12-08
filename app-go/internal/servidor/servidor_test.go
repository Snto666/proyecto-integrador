package servidor

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/almacen"
	"github.com/Snto666/proyecto-integrador/app-go/internal/auth"
	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
)

type authSimulado struct{}

func (a *authSimulado) IniciarSesion(_ context.Context, usuario, clave, _ string) (*modelo.Sesion, *modelo.Usuario, error) {
	if usuario == "ana" && clave == "clave-simulada-ana" {
		s, _ := modelo.NuevaSesion("tok-ana", "2", time.Now().Add(time.Hour))
		u, _ := modelo.NuevoUsuario("2", "ana", "empleado")
		return s, u, nil
	}
	return nil, nil, auth.ErrCredencialesInvalidas
}

func (a *authSimulado) ValidarToken(_ context.Context, token, _ string) (*modelo.Sesion, *modelo.Usuario, error) {
	switch token {
	case "tok-ana":
		s, _ := modelo.NuevaSesion("tok-ana", "2", time.Now().Add(time.Hour))
		u, _ := modelo.NuevoUsuario("2", "ana", "empleado")
		return s, u, nil
	case "tok-admin":
		s, _ := modelo.NuevaSesion("tok-admin", "1", time.Now().Add(time.Hour))
		u, _ := modelo.NuevoUsuario("1", "admin_prueba", "administrador")
		return s, u, nil
	default:
		return nil, nil, auth.ErrSesionInvalida
	}
}

func (a *authSimulado) CerrarSesion(_ context.Context, _, _ string) error { return nil }

func (a *authSimulado) BuscarUsuarioID(_ context.Context, nombre, _ string) (int64, error) {
	switch nombre {
	case "admin_prueba":
		return 1, nil
	case "ana":
		return 2, nil
	case "beto":
		return 3, nil
	default:
		return 0, auth.ErrUsuarioNoEncontrado
	}
}

func (a *authSimulado) SesionesActivas(_ context.Context, _, _ string) ([]byte, error) {
	return []byte(`[{"usuario":"ana"}]`), nil
}

func (a *authSimulado) CerrarSesionesDe(_ context.Context, _, usuario, _ string) error {
	if usuario == "ana" {
		return nil
	}
	return auth.ErrSinSesionActiva
}

func prepararServidorPrueba(t *testing.T) *http.ServeMux {
	t.Helper()
	cif, err := almacen.NuevoCifrador([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := almacen.NuevoRepositorioSQLite(filepath.Join(t.TempDir(), "test.db"), cif)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Cerrar() })

	mux := http.NewServeMux()
	NuevoManejadoresHTTP(&authSimulado{}, repo).RegistrarRutas(mux)
	return mux
}

func TestC05_ControlAccesoYRoles(t *testing.T) {
	mux := prepararServidorPrueba(t)

	// 1. Sin token -> 401
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/historial?con=beto", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 sin token, obtuvo %d", rec.Code)
	}

	// 2. Token inventado -> 401
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/historial?con=beto", nil)
	req.Header.Set("Authorization", "Bearer inventado")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 con token inventado, obtuvo %d", rec.Code)
	}

	// 3. Empleado a ruta admin -> 403
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/admin/sesiones", nil)
	req.Header.Set("Authorization", "Bearer tok-ana")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 para empleado en admin, obtuvo %d", rec.Code)
	}

	// 4. Administrador a ruta admin -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/admin/sesiones", nil)
	req.Header.Set("Authorization", "Bearer tok-admin")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 para administrador, obtuvo %d", rec.Code)
	}
}

func TestC06_ValidacionEntradaYTamano(t *testing.T) {
	mux := prepararServidorPrueba(t)

	// 1. Mensaje vacío -> 400
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/mensajes", strings.NewReader(`{"para":"beto","contenido":"   "}`))
	req.Header.Set("Authorization", "Bearer tok-ana")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 para mensaje vacío, obtuvo %d", rec.Code)
	}

	// 2. Mensaje de 1001 caracteres -> 400
	largo := `{"para":"beto","contenido":"` + strings.Repeat("x", 1001) + `"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/mensajes", strings.NewReader(largo))
	req.Header.Set("Authorization", "Bearer tok-ana")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 para >1000 caracteres, obtuvo %d", rec.Code)
	}

	// 3. Cuerpo > 4096 bytes -> 413
	gigante := `{"para":"beto","contenido":"` + strings.Repeat("a", 4500) + `"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/mensajes", strings.NewReader(gigante))
	req.Header.Set("Authorization", "Bearer tok-ana")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("esperaba 413 para cuerpo >4096 bytes, obtuvo %d", rec.Code)
	}
}

func TestFlujoMensajeCifradoEHistorial(t *testing.T) {
	mux := prepararServidorPrueba(t)

	cuerpo, _ := json.Marshal(map[string]string{"para": "beto", "contenido": "Hola Beto desde Go"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/mensajes", bytes.NewReader(cuerpo))
	req.Header.Set("Authorization", "Bearer tok-ana")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperaba 201 al enviar mensaje, obtuvo %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/historial?con=beto", nil)
	req.Header.Set("Authorization", "Bearer tok-ana")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Hola Beto desde Go") {
		t.Fatalf("historial inesperado (%d): %s", rec.Code, rec.Body.String())
	}
}

func peticion(mux *http.ServeMux, metodo, ruta, token, cuerpo string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	mux.ServeHTTP(rec, req)
	return rec
}

// CP-04: el servidor rechaza nombres de usuario con formato inválido antes de llamar a FastAPI.
func TestCP04_FormatoDeUsuario(t *testing.T) {
	mux := prepararServidorPrueba(t)
	casos := []struct{ metodo, ruta, token, cuerpo string }{
		{http.MethodPost, "/api/login", "", `{"usuario":"emp<script>","contrasena":"x"}`},
		{http.MethodPost, "/api/mensajes", "tok-ana", `{"para":"Beto Perez","contenido":"hola"}`},
		{http.MethodGet, "/api/historial?con=a%3Bb", "tok-ana", ""},
		{http.MethodDelete, "/api/admin/sesiones/A%3Cb", "tok-admin", ""},
	}
	for _, c := range casos {
		if rec := peticion(mux, c.metodo, c.ruta, c.token, c.cuerpo); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s: esperaba 400, obtuvo %d", c.metodo, c.ruta, rec.Code)
		}
	}
	if rec := peticion(mux, http.MethodPost, "/api/login", "", `{"usuario":"ana","contrasena":"clave-simulada-ana"}`); rec.Code != http.StatusOK {
		t.Fatalf("login válido: esperaba 200, obtuvo %d", rec.Code)
	}
}

// CP-20 a CP-22: cerrar la sesión de otro usuario (RF-SW-02.6).
func TestCP21_AdminCierraSesionDeOtro(t *testing.T) {
	mux := prepararServidorPrueba(t)
	if rec := peticion(mux, http.MethodDelete, "/api/admin/sesiones/ana", "tok-admin", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("admin: esperaba 204, obtuvo %d", rec.Code)
	}
	rec := peticion(mux, http.MethodDelete, "/api/admin/sesiones/beto", "tok-admin", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "no tiene sesión activa") {
		t.Fatalf("sin sesión: esperaba 404 con mensaje, obtuvo %d %s", rec.Code, rec.Body.String())
	}
	if rec := peticion(mux, http.MethodDelete, "/api/admin/sesiones/beto", "tok-ana", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("empleado: esperaba 403, obtuvo %d", rec.Code)
	}
	if rec := peticion(mux, http.MethodDelete, "/api/admin/sesiones/beto", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sin token: esperaba 401, obtuvo %d", rec.Code)
	}
	if rec := peticion(mux, http.MethodGet, "/api/admin/sesiones/ana", "tok-admin", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: esperaba 405, obtuvo %d", rec.Code)
	}
}
