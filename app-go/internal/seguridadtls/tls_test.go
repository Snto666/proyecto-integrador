package seguridadtls

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

// PS-09 (parte Go): el servidor acepta TLS 1.2 y rechaza TLS 1.1.
func TestServidorRechazaTLS11(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = ConfigServidor()
	srv.StartTLS()
	defer srv.Close()
	addr := srv.Listener.Addr().String()

	c12, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatalf("TLS 1.2 debió aceptarse: %v", err)
	}
	c12.Close()
	if c11, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS11, MaxVersion: tls.VersionTLS11}); err == nil {
		c11.Close()
		t.Fatal("TLS 1.1 debió rechazarse")
	}
}
