// probar_fastapi comprueba en vivo la integración Go ↔ FastAPI por TLS con la clave
// de servicio, antes de tener el servidor de chat completo. No imprime el token.
//
//	FASTAPI_URL=https://10.10.0.195:8000 FASTAPI_CERT=certs/fastapi.pem SERVICE_KEY=... \
//	PRUEBA_USUARIO=... PRUEBA_CONTRASENA=... go run ./cmd/probar_fastapi
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/auth"
)

func main() {
	a, err := auth.NuevoAutenticadorFastAPI(os.Getenv("FASTAPI_URL"), os.Getenv("SERVICE_KEY"), os.Getenv("FASTAPI_CERT"))
	if err != nil {
		fmt.Println("ERROR de configuración:", err)
		os.Exit(1)
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	u, c := os.Getenv("PRUEBA_USUARIO"), os.Getenv("PRUEBA_CONTRASENA")

	inicio := time.Now()
	s, err := a.IniciarSesion(ctx, u, c, "")
	fmt.Printf("1. Login válido por TLS ............ %s (%d ms)\n", resultado(err == nil, err), time.Since(inicio).Milliseconds())
	if err != nil {
		os.Exit(1)
	}
	_, err = a.ValidarSesion(ctx, s.Token, "")
	fmt.Printf("2. Validar sesión .................. %s (usuario %s, rol %s)\n", resultado(err == nil, err), s.NombreUsuario, s.Rol)
	_, err = a.IniciarSesion(ctx, u, c+"-mal", "")
	fmt.Printf("3. Contraseña incorrecta → 401 ..... %s\n", resultado(errors.Is(err, auth.ErrCredencialesInvalidas), err))
	err = a.CerrarSesion(ctx, s.Token, "")
	fmt.Printf("4. Cerrar sesión ................... %s\n", resultado(err == nil, err))
	_, err = a.ValidarSesion(ctx, s.Token, "")
	fmt.Printf("5. Token cerrado ya no sirve ....... %s\n", resultado(errors.Is(err, auth.ErrSesionInvalida), err))
	malo, _ := auth.NuevoAutenticadorFastAPI(os.Getenv("FASTAPI_URL"), "clave-incorrecta", os.Getenv("FASTAPI_CERT"))
	_, err = malo.IniciarSesion(ctx, u, c, "")
	fmt.Printf("6. Clave de servicio incorrecta .... %s\n", resultado(errors.Is(err, auth.ErrCredencialesInvalidas) || errors.Is(err, auth.ErrAutenticacionCaida), err))
}

func resultado(ok bool, err error) string {
	if ok {
		return "PASA"
	}
	return fmt.Sprintf("FALLA (%v)", err)
}
