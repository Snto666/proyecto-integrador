package gui

import (
	"errors"
	"fmt"
	"net/http"
)

// TipoError clasifica los fallos que la interfaz muestra al usuario.
type TipoError string

const (
	ErrorCredenciales    TipoError = "credenciales"
	ErrorSesionVencida   TipoError = "sesion_vencida"
	ErrorServidorCaido   TipoError = "servidor_caido"
	ErrorFastAPICaido    TipoError = "fastapi_caido"
	ErrorDatoInvalido    TipoError = "dato_invalido"
	ErrorPermiso         TipoError = "permiso"
	ErrorCuentaBloqueada TipoError = "cuenta_bloqueada"
	ErrorInterno         TipoError = "interno"
)

// ErrorAPI es un fallo de una operación, con el texto que verá el usuario.
type ErrorAPI struct {
	Tipo    TipoError
	Codigo  int
	Mensaje string
}

func (e *ErrorAPI) Error() string {
	return fmt.Sprintf("%s (%d): %s", e.Tipo, e.Codigo, e.Mensaje)
}

func nuevoError(tipo TipoError, codigo int, mensaje string) *ErrorAPI {
	return &ErrorAPI{Tipo: tipo, Codigo: codigo, Mensaje: mensaje}
}

func errorSinConexion() *ErrorAPI {
	return nuevoError(ErrorServidorCaido, 0,
		"El servidor de chat no responde. Revise que esté encendido, la red o la VPN, y vuelva a intentar.")
}

// errorDesdeRespuesta traduce el código HTTP del servidor Go. esLogin distingue un 401
// por contraseña incorrecta de un 401 por sesión vencida.
func errorDesdeRespuesta(codigo int, mensajeServidor string, esLogin bool) *ErrorAPI {
	switch {
	case codigo == http.StatusUnauthorized && esLogin:
		return nuevoError(ErrorCredenciales, codigo, "Usuario o contraseña incorrectos.")
	case codigo == http.StatusUnauthorized:
		return nuevoError(ErrorSesionVencida, codigo, "Su sesión venció o fue cerrada. Inicie sesión de nuevo.")
	case codigo == http.StatusLocked:
		return nuevoError(ErrorCuentaBloqueada, codigo, "La cuenta está bloqueada temporalmente por intentos fallidos. Espere unos minutos.")
	case codigo == http.StatusServiceUnavailable:
		return nuevoError(ErrorFastAPICaido, codigo, "El servicio de autenticación (FastAPI) no responde. Intente más tarde.")
	case codigo == http.StatusForbidden:
		return nuevoError(ErrorPermiso, codigo, "Esta operación es solo para administradores.")
	case codigo == http.StatusBadRequest || codigo == http.StatusNotFound || codigo == http.StatusRequestEntityTooLarge:
		if mensajeServidor == "" {
			mensajeServidor = "Dato inválido."
		}
		return nuevoError(ErrorDatoInvalido, codigo, mensajeServidor+".")
	default:
		return nuevoError(ErrorInterno, codigo, "El servidor no pudo completar la operación. Intente de nuevo.")
	}
}

// comoErrorAPI devuelve el ErrorAPI contenido en err o uno genérico.
func comoErrorAPI(err error) *ErrorAPI {
	var e *ErrorAPI
	if errors.As(err, &e) {
		return e
	}
	return nuevoError(ErrorInterno, 0, "Ocurrió un error inesperado. Intente de nuevo.")
}
