package servidor

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/almacen"
	"github.com/Snto666/proyecto-integrador/app-go/internal/vivo"
)

func servidorTLSPrueba(t *testing.T) (*httptest.Server, *tls.Config) {
	t.Helper()
	srv := httptest.NewTLSServer(prepararServidorPrueba(t))
	t.Cleanup(srv.Close)
	confiables := x509.NewCertPool()
	confiables.AddCert(srv.Certificate())
	return srv, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: confiables}
}

func enviarPrueba(t *testing.T, srv *httptest.Server, token, para, contenido string) map[string]any {
	t.Helper()
	cuerpo, _ := json.Marshal(map[string]string{"para": para, "contenido": contenido})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/mensajes", bytes.NewReader(cuerpo))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("esperaba 201 al enviar, obtuvo %d", resp.StatusCode)
	}
	var datos map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&datos)
	return datos
}

func pendientesPrueba(t *testing.T, srv *httptest.Server, token string) []almacen.MensajeGuardado {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/mensajes/pendientes", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("esperaba 200 en pendientes, obtuvo %d", resp.StatusCode)
	}
	var lista []almacen.MensajeGuardado
	if err := json.NewDecoder(resp.Body).Decode(&lista); err != nil {
		t.Fatal(err)
	}
	return lista
}

// CP-11: con el canal en vivo abierto, el mensaje llega al destinatario sin consultar nada.
func TestCP11_CanalEnVivo(t *testing.T) {
	srv, conf := servidorTLSPrueba(t)
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()

	canal, err := vivo.Conectar(ctx, srv.URL+"/api/vivo", "tok-admin", conf)
	if err != nil {
		t.Fatalf("no se pudo abrir el canal en vivo: %v", err)
	}
	defer canal.Cerrar()

	// Espera a que el servidor registre la conexión antes de enviar.
	time.Sleep(100 * time.Millisecond)
	resp := enviarPrueba(t, srv, "tok-ana", "admin_prueba", "hola en vivo")
	if resp["entregadoEnVivo"] != true {
		t.Fatalf("el servidor no reportó entrega en vivo: %v", resp)
	}

	recibido := make(chan []byte, 1)
	go func() {
		datos, err := canal.Leer()
		if err == nil {
			recibido <- datos
		}
	}()
	select {
	case datos := <-recibido:
		var m almacen.MensajeGuardado
		if err := json.Unmarshal(datos, &m); err != nil {
			t.Fatal(err)
		}
		if m.Contenido != "hola en vivo" || m.Remitente != "ana" {
			t.Fatalf("mensaje en vivo inesperado: %+v", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("el mensaje no llegó por el canal en vivo")
	}

	// Lo entregado en vivo no se repite como pendiente.
	if p := pendientesPrueba(t, srv, "tok-admin"); len(p) != 0 {
		t.Fatalf("no debía haber pendientes, hay %d", len(p))
	}
}

// CP-12: sin canal abierto el mensaje queda pendiente y se entrega una sola vez.
func TestCP12_MensajesPendientes(t *testing.T) {
	srv, _ := servidorTLSPrueba(t)
	resp := enviarPrueba(t, srv, "tok-ana", "admin_prueba", "te escribí mientras no estabas")
	if resp["entregadoEnVivo"] != false {
		t.Fatalf("sin canal abierto no debe entregarse en vivo: %v", resp)
	}
	p := pendientesPrueba(t, srv, "tok-admin")
	if len(p) != 1 || p[0].Contenido != "te escribí mientras no estabas" || p[0].Remitente != "ana" {
		t.Fatalf("pendientes inesperados: %+v", p)
	}
	if p := pendientesPrueba(t, srv, "tok-admin"); len(p) != 0 {
		t.Fatalf("los pendientes no deben repetirse, hay %d", len(p))
	}
}

// El canal en vivo exige sesión: sin token o con token inventado responde 401.
func TestCanalEnVivoSinSesion(t *testing.T) {
	srv, conf := servidorTLSPrueba(t)
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	_, err := vivo.Conectar(ctx, srv.URL+"/api/vivo", "inventado", conf)
	var rechazo *vivo.ErrRespuestaServidor
	if err == nil {
		t.Fatal("el canal se abrió con un token inventado")
	}
	if !errors.As(err, &rechazo) || rechazo.Codigo != http.StatusUnauthorized {
		t.Fatalf("esperaba 401, obtuvo %v", err)
	}
}
