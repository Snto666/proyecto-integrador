// Interfaz gráfica del chat: abre una aplicación web local que se usa desde el navegador.
// Todas las operaciones pasan por el servidor Go (SERVIDOR_URL) por HTTPS, validando su
// certificado con GO_CA_CERT.
package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/gui"
)

func main() {
	servidorURL := strings.TrimSpace(os.Getenv("SERVIDOR_URL"))
	rutaCA := strings.TrimSpace(os.Getenv("GO_CA_CERT"))
	if servidorURL == "" || rutaCA == "" {
		fmt.Println("ERROR: defina SERVIDOR_URL y GO_CA_CERT antes de abrir la interfaz.")
		fmt.Println(`Ejemplo (PowerShell): $env:SERVIDOR_URL="https://100.108.2.76:8080"; $env:GO_CA_CERT="certs\go.pem"`)
		os.Exit(1)
	}
	direccion := strings.TrimSpace(os.Getenv("GUI_DIRECCION"))
	if direccion == "" {
		direccion = "127.0.0.1:8090"
	}
	if host, _, err := net.SplitHostPort(direccion); err != nil || !esLocal(host) {
		log.Fatal("ERROR: GUI_DIRECCION debe ser una dirección local, por ejemplo 127.0.0.1:8090")
	}

	api, err := gui.NuevoClienteAPI(servidorURL, rutaCA)
	if err != nil {
		log.Fatalf("ERROR de configuración: %v", err)
	}

	srv := &http.Server{
		Addr:              direccion,
		Handler:           gui.NuevaAplicacionGUI(api).Rutas(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("Interfaz del chat lista. Abra http://%s en el navegador.\n", direccion)
	fmt.Println("Para salir, cierre esta ventana o presione Ctrl+C.")
	log.Fatal(srv.ListenAndServe())
}

// esLocal evita exponer la interfaz a la red: solo atiende en el propio equipo.
func esLocal(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
