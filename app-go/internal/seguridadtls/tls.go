// Paquete seguridadtls reúne la configuración TLS común (control C-01, RF-SEC-05):
// solo TLS 1.2 o superior, en el servidor Go y en su conexión con FastAPI.
package seguridadtls

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"time"
)

// ConfigServidor es la configuración del servidor Go (puerto 8080): rechaza TLS 1.0 y 1.1.
func ConfigServidor() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12}
}

// ClienteHTTPConCA crea un cliente HTTPS que solo confía en el certificado indicado
// (el de FastAPI o el del servidor Go). No desactiva la verificación del certificado.
func ClienteHTTPConCA(rutaCertificado string, espera time.Duration) (*http.Client, error) {
	pem, err := os.ReadFile(rutaCertificado)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el certificado %s: %w", rutaCertificado, err)
	}
	confiables := x509.NewCertPool()
	if !confiables.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("el archivo %s no contiene un certificado PEM válido", rutaCertificado)
	}
	transporte := &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: confiables},
	}
	return &http.Client{Transport: transporte, Timeout: espera}, nil
}
