package gui

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/almacen"
	"github.com/Snto666/proyecto-integrador/app-go/internal/auth"
	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
	"github.com/Snto666/proyecto-integrador/app-go/internal/servidor"
)

// authPrueba reemplaza a FastAPI: ana y beto son empleados, jefe es administrador.
type authPrueba struct {
	mu       sync.Mutex
	caido    bool
	cerrados map[string]bool
}

var usuariosPrueba = map[string]struct{ id, rol string }{
	"ana":  {"2", "empleado"},
	"beto": {"3", "empleado"},
	"jefe": {"1", "administrador"},
}

func (a *authPrueba) estaCaido() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.caido
}

func (a *authPrueba) IniciarSesion(_ context.Context, usuario, clave, _ string) (*modelo.Sesion, *modelo.Usuario, error) {
	if a.estaCaido() {
		return nil, nil, auth.ErrAutenticacionCaida
	}
	d, ok := usuariosPrueba[usuario]
	if !ok || clave != "clave-de-prueba" {
		return nil, nil, auth.ErrCredencialesInvalidas
	}
	s, _ := modelo.NuevaSesion("tok-"+usuario, d.id, time.Now().Add(time.Hour))
	u, _ := modelo.NuevoUsuario(d.id, usuario, d.rol)
	return s, u, nil
}

func (a *authPrueba) ValidarToken(_ context.Context, token, _ string) (*modelo.Sesion, *modelo.Usuario, error) {
	if a.estaCaido() {
		return nil, nil, auth.ErrAutenticacionCaida
	}
	a.mu.Lock()
	cerrado := a.cerrados[token]
	a.mu.Unlock()
	nombre := strings.TrimPrefix(token, "tok-")
	d, ok := usuariosPrueba[nombre]
	if !ok || cerrado {
		return nil, nil, auth.ErrSesionInvalida
	}
	s, _ := modelo.NuevaSesion(token, d.id, time.Now().Add(time.Hour))
	u, _ := modelo.NuevoUsuario(d.id, nombre, d.rol)
	return s, u, nil
}

func (a *authPrueba) CerrarSesion(_ context.Context, token, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cerrados[token] = true
	return nil
}

func (a *authPrueba) BuscarUsuarioID(_ context.Context, nombre, _ string) (int64, error) {
	switch nombre {
	case "jefe":
		return 1, nil
	case "ana":
		return 2, nil
	case "beto":
		return 3, nil
	}
	return 0, auth.ErrUsuarioNoEncontrado
}

func (a *authPrueba) SesionesActivas(_ context.Context, _, _ string) ([]byte, error) {
	return []byte(`[{"usuario":"ana","inicio":"2026-12-12T18:00:00","origen":"127.0.0.1"}]`), nil
}

func (a *authPrueba) CerrarSesionesDe(_ context.Context, _, _, _ string) error { return nil }

type entorno struct {
	auth       *authPrueba
	servidorGo *httptest.Server
	gui        *httptest.Server
	cliente    *http.Client
}

// prepararEntorno levanta el servidor Go real (con FastAPI simulado) y la GUI delante.
func prepararEntorno(t *testing.T) *entorno {
	t.Helper()
	cif, err := almacen.NuevoCifrador([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := almacen.NuevoRepositorioSQLite(filepath.Join(t.TempDir(), "gui.db"), cif)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Cerrar() })

	a := &authPrueba{cerrados: map[string]bool{}}
	mux := http.NewServeMux()
	servidor.NuevoManejadoresHTTP(a, repo).RegistrarRutas(mux)
	srvGo := httptest.NewTLSServer(mux)
	t.Cleanup(srvGo.Close)

	confiables := x509.NewCertPool()
	confiables.AddCert(srvGo.Certificate())
	conf := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: confiables}
	api := nuevoClienteAPIConHTTP(srvGo.URL, &http.Client{Transport: &http.Transport{TLSClientConfig: conf}, Timeout: 5 * time.Second}, conf)

	srvGUI := httptest.NewServer(NuevaAplicacionGUI(api).Rutas())
	t.Cleanup(srvGUI.Close)
	return &entorno{auth: a, servidorGo: srvGo, gui: srvGUI, cliente: navegador(t)}
}

func navegador(t *testing.T) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 5 * time.Second}
}

type respuestaGUI struct {
	codigo  int
	Tipo    string          `json:"tipo"`
	Mensaje string          `json:"mensaje"`
	Datos   json.RawMessage `json:"datos"`
}

func (e *entorno) llamar(t *testing.T, cli *http.Client, metodo, ruta string, cuerpo any) respuestaGUI {
	t.Helper()
	var lector *bytes.Reader
	if cuerpo != nil {
		j, _ := json.Marshal(cuerpo)
		lector = bytes.NewReader(j)
	} else {
		lector = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(metodo, e.gui.URL+ruta, lector)
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r respuestaGUI
	_ = json.NewDecoder(resp.Body).Decode(&r)
	r.codigo = resp.StatusCode
	return r
}

func (e *entorno) entrar(t *testing.T, cli *http.Client, usuario string) {
	t.Helper()
	r := e.llamar(t, cli, http.MethodPost, "/gui/login", map[string]string{"usuario": usuario, "contrasena": "clave-de-prueba"})
	if r.codigo != http.StatusOK {
		t.Fatalf("no se pudo iniciar sesión como %s: %d %s", usuario, r.codigo, r.Mensaje)
	}
}

func TestPantallasEmbebidas(t *testing.T) {
	e := prepararEntorno(t)
	resp, err := e.cliente.Get(e.gui.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	html := b.String()
	for _, debe := range []string{`type="password"`, `<label for="login-usuario">`, `<label for="login-contrasena">`, `role="alert"`} {
		if !strings.Contains(html, debe) {
			t.Errorf("index.html no contiene %s", debe)
		}
	}
}

func TestContrasenaIncorrecta(t *testing.T) {
	e := prepararEntorno(t)
	r := e.llamar(t, e.cliente, http.MethodPost, "/gui/login", map[string]string{"usuario": "ana", "contrasena": "otra"})
	if r.codigo != http.StatusUnauthorized || r.Tipo != string(ErrorCredenciales) {
		t.Fatalf("esperaba 401 credenciales, obtuvo %d %s", r.codigo, r.Tipo)
	}
}

func TestEnviarYVerHistorial(t *testing.T) {
	e := prepararEntorno(t)
	e.entrar(t, e.cliente, "ana")
	r := e.llamar(t, e.cliente, http.MethodPost, "/gui/mensajes", map[string]string{"para": "beto", "contenido": "hola beto"})
	if r.codigo != http.StatusOK {
		t.Fatalf("envío falló: %d %s", r.codigo, r.Mensaje)
	}
	r = e.llamar(t, e.cliente, http.MethodGet, "/gui/historial?con=beto", nil)
	var lista []MensajeVista
	_ = json.Unmarshal(r.Datos, &lista)
	if r.codigo != http.StatusOK || len(lista) != 1 || lista[0].De != "ana" || lista[0].Para != "beto" || lista[0].Texto != "hola beto" {
		t.Fatalf("historial inesperado: %d %+v", r.codigo, lista)
	}
}

func TestDatoInvalido(t *testing.T) {
	e := prepararEntorno(t)
	e.entrar(t, e.cliente, "ana")
	casos := []map[string]string{
		{"para": "beto", "contenido": "   "},
		{"para": "beto", "contenido": strings.Repeat("a", 1001)},
		{"para": "Nombre Raro!", "contenido": "hola"},
		{"para": "noexiste", "contenido": "hola"},
	}
	for _, c := range casos {
		r := e.llamar(t, e.cliente, http.MethodPost, "/gui/mensajes", c)
		if r.Tipo != string(ErrorDatoInvalido) {
			t.Errorf("para=%q: esperaba dato_invalido, obtuvo %d %s", c["para"], r.codigo, r.Tipo)
		}
	}
}

func TestSesionVencida(t *testing.T) {
	e := prepararEntorno(t)
	e.entrar(t, e.cliente, "ana")
	_ = e.auth.CerrarSesion(context.Background(), "tok-ana", "")
	r := e.llamar(t, e.cliente, http.MethodGet, "/gui/historial?con=beto", nil)
	if r.codigo != http.StatusUnauthorized || r.Tipo != string(ErrorSesionVencida) {
		t.Fatalf("esperaba sesión vencida, obtuvo %d %s", r.codigo, r.Tipo)
	}
	r = e.llamar(t, e.cliente, http.MethodGet, "/gui/estado", nil)
	if r.codigo != http.StatusUnauthorized {
		t.Fatalf("la sesión local debía borrarse, obtuvo %d", r.codigo)
	}
}

func TestFastAPISinRespuesta(t *testing.T) {
	e := prepararEntorno(t)
	e.auth.mu.Lock()
	e.auth.caido = true
	e.auth.mu.Unlock()
	r := e.llamar(t, e.cliente, http.MethodPost, "/gui/login", map[string]string{"usuario": "ana", "contrasena": "clave-de-prueba"})
	if r.Tipo != string(ErrorFastAPICaido) {
		t.Fatalf("esperaba fastapi_caido, obtuvo %d %s", r.codigo, r.Tipo)
	}
}

func TestServidorGoSinRespuesta(t *testing.T) {
	e := prepararEntorno(t)
	e.servidorGo.Close()
	r := e.llamar(t, e.cliente, http.MethodPost, "/gui/login", map[string]string{"usuario": "ana", "contrasena": "clave-de-prueba"})
	if r.Tipo != string(ErrorServidorCaido) {
		t.Fatalf("esperaba servidor_caido, obtuvo %d %s", r.codigo, r.Tipo)
	}
}

func TestSesionesSoloAdministrador(t *testing.T) {
	e := prepararEntorno(t)
	e.entrar(t, e.cliente, "ana")
	if r := e.llamar(t, e.cliente, http.MethodGet, "/gui/sesiones", nil); r.codigo != http.StatusForbidden {
		t.Fatalf("un empleado no debe ver sesiones, obtuvo %d", r.codigo)
	}
	admin := navegador(t)
	e.entrar(t, admin, "jefe")
	r := e.llamar(t, admin, http.MethodGet, "/gui/sesiones", nil)
	if r.codigo != http.StatusOK || strings.Contains(string(r.Datos), "token") {
		t.Fatalf("respuesta de sesiones inesperada: %d %s", r.codigo, r.Datos)
	}
}

func TestPendientesYCanalEnVivo(t *testing.T) {
	e := prepararEntorno(t)
	beto := navegador(t)
	e.entrar(t, e.cliente, "ana")
	e.entrar(t, beto, "beto")

	// Sin canal abierto: el mensaje queda pendiente (CP-12).
	e.llamar(t, e.cliente, http.MethodPost, "/gui/mensajes", map[string]string{"para": "beto", "contenido": "pendiente"})
	r := e.llamar(t, beto, http.MethodGet, "/gui/pendientes", nil)
	var lista []MensajeVista
	_ = json.Unmarshal(r.Datos, &lista)
	if len(lista) != 1 || lista[0].De != "ana" || lista[0].Texto != "pendiente" {
		t.Fatalf("pendientes inesperados: %+v", lista)
	}

	// Con la pantalla abierta: llega por el canal en vivo (CP-11).
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.gui.URL+"/gui/eventos", nil)
	sinLimite := &http.Client{Jar: beto.Jar}
	resp, err := sinLimite.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lector := bufio.NewReader(resp.Body)
	esperarEvento(t, lector, "conectado")

	r = e.llamar(t, e.cliente, http.MethodPost, "/gui/mensajes", map[string]string{"para": "beto", "contenido": "en vivo"})
	if !strings.Contains(r.Mensaje, "en vivo") {
		t.Fatalf("el envío no se reportó como entregado en vivo: %s", r.Mensaje)
	}
	datos := esperarEvento(t, lector, "mensaje")
	var m MensajeVista
	_ = json.Unmarshal([]byte(datos), &m)
	if m.De != "ana" || m.Texto != "en vivo" {
		t.Fatalf("mensaje en vivo inesperado: %+v", m)
	}
}

func esperarEvento(t *testing.T, lector *bufio.Reader, nombre string) string {
	t.Helper()
	evento := ""
	for {
		linea, err := lector.ReadString('\n')
		if err != nil {
			t.Fatalf("el flujo de eventos terminó antes de %q: %v", nombre, err)
		}
		linea = strings.TrimRight(linea, "\n")
		switch {
		case strings.HasPrefix(linea, "event: "):
			evento = strings.TrimPrefix(linea, "event: ")
		case strings.HasPrefix(linea, "data: ") && evento == nombre:
			return strings.TrimPrefix(linea, "data: ")
		}
	}
}

func TestOrigenAjenoRechazado(t *testing.T) {
	e := prepararEntorno(t)
	req, _ := http.NewRequest(http.MethodPost, e.gui.URL+"/gui/login", strings.NewReader(`{"usuario":"ana","contrasena":"clave-de-prueba"}`))
	req.Header.Set("Origin", "http://sitio-ajeno.example")
	resp, err := e.cliente.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("esperaba 403 para otro origen, obtuvo %d", resp.StatusCode)
	}
}
