package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// FastAPI simulado por HTTPS que exige la clave de servicio.
func fastapiFalso(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Service-Key") != "clave-de-prueba" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var c map[string]string
		_ = json.NewDecoder(r.Body).Decode(&c)
		if r.URL.Path == "/auth/login" && c["contrasena"] == "Correcta-12345" {
			_ = json.NewEncoder(w).Encode(Sesion{Token: "t", UsuarioID: 7, NombreUsuario: "ana", Rol: "empleado", ExpiraEn: 1})
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	ruta := filepath.Join(t.TempDir(), "fastapi.pem")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(ruta, cert, 0o600); err != nil {
		t.Fatal(err)
	}
	return srv, ruta
}

func TestLoginPorTLSConClaveDeServicio(t *testing.T) {
	srv, cert := fastapiFalso(t)
	defer srv.Close()
	a, err := NuevoAutenticadorFastAPI(srv.URL, "clave-de-prueba", cert)
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.IniciarSesion(context.Background(), "ana", "Correcta-12345", "10.10.1.20")
	if err != nil || s.NombreUsuario != "ana" {
		t.Fatalf("login válido falló: %v", err)
	}
	if _, err := a.IniciarSesion(context.Background(), "ana", "otra", ""); !errors.Is(err, ErrCredencialesInvalidas) {
		t.Fatalf("se esperaba ErrCredencialesInvalidas, se obtuvo %v", err)
	}
}

func TestRechazaHTTPSinCifrar(t *testing.T) {
	if _, err := NuevoAutenticadorFastAPI("http://10.10.0.195:8000", "x", "no-importa.pem"); err == nil {
		t.Fatal("debió rechazar una URL http://")
	}
}

func TestCertificadoNoConfiableDa503(t *testing.T) {
	srv, _ := fastapiFalso(t)
	defer srv.Close()
	otroCert := certificadoAjeno(t) // certificado de otro servidor
	a, _ := NuevoAutenticadorFastAPI(srv.URL, "clave-de-prueba", otroCert)
	if _, err := a.IniciarSesion(context.Background(), "ana", "Correcta-12345", ""); !errors.Is(err, ErrAutenticacionCaida) {
		t.Fatalf("se esperaba ErrAutenticacionCaida, se obtuvo %v", err)
	}
}

func TestFastAPICaidoDa503(t *testing.T) {
	srv, cert := fastapiFalso(t)
	srv.Close()
	a, _ := NuevoAutenticadorFastAPI(srv.URL, "clave-de-prueba", cert)
	if _, err := a.IniciarSesion(context.Background(), "ana", "x", ""); !errors.Is(err, ErrAutenticacionCaida) {
		t.Fatalf("se esperaba ErrAutenticacionCaida, se obtuvo %v", err)
	}
}

func certificadoAjeno(t *testing.T) string {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	plantilla := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "otro"},
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, plantilla, plantilla, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	ruta := filepath.Join(t.TempDir(), "otro.pem")
	_ = os.WriteFile(ruta, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	return ruta
}
