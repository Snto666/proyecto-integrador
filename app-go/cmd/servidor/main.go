package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/almacen"
	"github.com/Snto666/proyecto-integrador/app-go/internal/auth"
	"github.com/Snto666/proyecto-integrador/app-go/internal/seguridadtls"
	"github.com/Snto666/proyecto-integrador/app-go/internal/servidor"
)

func main() {
	direccion := os.Getenv("SERVIDOR_DIRECCION")
	if direccion == "" {
		log.Fatal("ERROR de configuración: falta SERVIDOR_DIRECCION (ej. 10.10.0.194:8080)")
	}
	certTLS := os.Getenv("TLS_CERT")
	keyTLS := os.Getenv("TLS_KEY")
	if certTLS == "" || keyTLS == "" {
		log.Fatal("ERROR de configuración: faltan TLS_CERT o TLS_KEY")
	}

	cifrador, err := almacen.NuevoCifradorDesdeEntorno("MENSAJES_CLAVE_AES")
	if err != nil {
		log.Fatalf("ERROR de configuración: %v", err)
	}

	repo, err := almacen.NuevoRepositorioSQLite(os.Getenv("MENSAJES_DB"), cifrador)
	if err != nil {
		log.Fatalf("ERROR de base de datos: %v", err)
	}
	defer repo.Cerrar()

	apiAuth, err := auth.NuevoAutenticadorFastAPI(
		os.Getenv("FASTAPI_URL"),
		os.Getenv("SERVICE_KEY"),
		os.Getenv("FASTAPI_CERT"),
	)
	if err != nil {
		log.Fatalf("ERROR de configuración de autenticación: %v", err)
	}

	mux := http.NewServeMux()
	manejadores := servidor.NuevoManejadoresHTTP(auth.NuevoAdaptadorDominio(apiAuth), repo)
	manejadores.RegistrarRutas(mux)

	srv := &http.Server{
		Addr:              direccion,
		Handler:           mux,
		TLSConfig:         seguridadtls.ConfigServidor(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	log.Printf("Servidor de chat escuchando en https://%s (TLS 1.2+)", srv.Addr)
	log.Fatal(srv.ListenAndServeTLS(certTLS, keyTLS))
}
