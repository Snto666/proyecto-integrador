// Package gui es la interfaz gráfica del chat: una aplicación web local servida por Go.
// El navegador solo habla con este programa; este programa hace cada operación contra
// el servidor Go por HTTPS (que a su vez consulta a FastAPI) y nunca entrega el token
// de sesión al navegador.
package gui

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
	"github.com/Snto666/proyecto-integrador/app-go/internal/seguridadtls"
	"github.com/Snto666/proyecto-integrador/app-go/internal/validacion"
	"github.com/Snto666/proyecto-integrador/app-go/internal/vivo"
)

// duracionSesionLocal es solo una referencia para modelo.Sesion; quien decide si la sesión
// sigue vigente es FastAPI, a través del servidor Go (un 401 la da por vencida).
const duracionSesionLocal = 8 * time.Hour

// esperaServidor es el máximo que se espera al servidor Go. Es mayor que la espera del
// servidor hacia FastAPI (5 s por llamada) para que un FastAPI caído se informe como tal
// y no como servidor Go sin respuesta.
const esperaServidor = 12 * time.Second

// ClienteAPI hace las operaciones de RF-SW-02 contra el servidor Go.
type ClienteAPI struct {
	base    string
	http    *http.Client
	confTLS *tls.Config
}

// NuevoClienteAPI crea el cliente HTTPS que confía solo en el certificado del servidor Go.
func NuevoClienteAPI(baseURL, rutaCA string) (*ClienteAPI, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("SERVIDOR_URL debe ser una dirección https://host:puerto")
	}
	cli, err := seguridadtls.ClienteHTTPConCA(rutaCA, esperaServidor)
	if err != nil {
		return nil, err
	}
	var conf *tls.Config
	if t, ok := cli.Transport.(*http.Transport); ok {
		conf = t.TLSClientConfig
	}
	return &ClienteAPI{base: baseURL, http: cli, confTLS: conf}, nil
}

// nuevoClienteAPIConHTTP permite usar un http.Client ya configurado (pruebas).
func nuevoClienteAPIConHTTP(baseURL string, cli *http.Client, conf *tls.Config) *ClienteAPI {
	return &ClienteAPI{base: strings.TrimRight(baseURL, "/"), http: cli, confTLS: conf}
}

// MensajeVista es un mensaje listo para mostrarse en pantalla.
type MensajeVista struct {
	ID       int64  `json:"id"`
	De       string `json:"de"`
	Para     string `json:"para"`
	Texto    string `json:"texto"`
	Hora     string `json:"hora"`
	Alterado bool   `json:"alterado"`
}

// mensajeServidor es el formato JSON de un mensaje en el servidor Go.
type mensajeServidor struct {
	ID             int64  `json:"id"`
	RemitenteID    int64  `json:"remitenteID"`
	Remitente      string `json:"remitente"`
	DestinatarioID int64  `json:"destinatarioID"`
	Contenido      string `json:"contenido"`
	EnviadoEn      int64  `json:"enviadoEn"`
	Error          string `json:"error"`
}

// aVista convierte el mensaje del servidor pasando por modelo.Mensaje, que valida el contenido.
func (m mensajeServidor) aVista(de, para string) MensajeVista {
	hora := time.Unix(m.EnviadoEn, 0).Local().Format("02/01/2006 15:04")
	vista := MensajeVista{ID: m.ID, De: de, Para: para, Hora: hora}
	msg, err := modelo.NuevoMensaje(strconv.FormatInt(m.ID, 10), strconv.FormatInt(m.RemitenteID, 10),
		strconv.FormatInt(m.DestinatarioID, 10), m.Contenido, time.Unix(m.EnviadoEn, 0))
	if m.Error != "" || err != nil {
		vista.Alterado = true
		vista.Texto = "Mensaje dañado o alterado: no se puede mostrar."
		return vista
	}
	vista.Texto = msg.Contenido()
	return vista
}

func (c *ClienteAPI) peticion(ctx context.Context, metodo, ruta, token string, cuerpo any, esLogin bool) ([]byte, error) {
	var lector io.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			return nil, nuevoError(ErrorInterno, 0, "No se pudo preparar la petición.")
		}
		lector = bytes.NewReader(datos)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, c.base+ruta, lector)
	if err != nil {
		return nil, nuevoError(ErrorInterno, 0, "No se pudo preparar la petición.")
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errorSinConexion()
	}
	defer resp.Body.Close()
	datos, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, errorSinConexion()
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(datos, &e)
		return nil, errorDesdeRespuesta(resp.StatusCode, e.Error, esLogin)
	}
	return datos, nil
}

// IniciarSesion valida las credenciales con el servidor Go (que consulta a FastAPI).
func (c *ClienteAPI) IniciarSesion(ctx context.Context, usuario, clave string) (*modelo.Sesion, *modelo.Usuario, error) {
	nombre, err := validacion.NombreUsuario(usuario)
	if err != nil {
		return nil, nil, nuevoError(ErrorDatoInvalido, 0, "El usuario debe tener de 3 a 32 caracteres: letras minúsculas, números, punto, guion o guion bajo.")
	}
	if clave == "" {
		return nil, nil, nuevoError(ErrorDatoInvalido, 0, "Escriba la contraseña.")
	}
	datos, err := c.peticion(ctx, http.MethodPost, "/api/login", "",
		map[string]string{"usuario": nombre, "contrasena": clave}, true)
	if err != nil {
		return nil, nil, err
	}
	var r struct {
		Token         string          `json:"token"`
		UsuarioID     json.RawMessage `json:"usuarioID"`
		NombreUsuario string          `json:"nombreUsuario"`
		Rol           string          `json:"rol"`
	}
	if err := json.Unmarshal(datos, &r); err != nil {
		return nil, nil, nuevoError(ErrorInterno, 0, "El servidor respondió en un formato inesperado.")
	}
	id := strings.Trim(string(r.UsuarioID), `"`)
	usr, err := modelo.NuevoUsuario(id, r.NombreUsuario, r.Rol)
	if err != nil {
		return nil, nil, nuevoError(ErrorInterno, 0, "El servidor devolvió un usuario inválido.")
	}
	ses, err := modelo.NuevaSesion(r.Token, id, time.Now().Add(duracionSesionLocal))
	if err != nil {
		return nil, nil, nuevoError(ErrorInterno, 0, "El servidor no devolvió una sesión válida.")
	}
	return ses, usr, nil
}

// EnviarMensaje valida con modelo.Mensaje y envía. Devuelve true si el destinatario
// lo recibió en ese momento por el canal en vivo.
func (c *ClienteAPI) EnviarMensaje(ctx context.Context, ses *modelo.Sesion, para, contenido string) (bool, error) {
	destino, err := validacion.NombreUsuario(para)
	if err != nil {
		return false, nuevoError(ErrorDatoInvalido, 0, "El destinatario no es un nombre de usuario válido.")
	}
	if _, err := modelo.NuevoMensaje("nuevo", ses.UsuarioID(), destino, contenido, time.Now()); err != nil {
		return false, nuevoError(ErrorDatoInvalido, 0,
			fmt.Sprintf("El mensaje debe tener entre 1 y %d caracteres.", modelo.MaxLongitudMensaje))
	}
	datos, err := c.peticion(ctx, http.MethodPost, "/api/mensajes", ses.Token(),
		map[string]string{"para": destino, "contenido": contenido}, false)
	if err != nil {
		return false, err
	}
	var r struct {
		EntregadoEnVivo bool `json:"entregadoEnVivo"`
	}
	_ = json.Unmarshal(datos, &r)
	return r.EntregadoEnVivo, nil
}

// Historial trae los últimos mensajes con otro usuario.
func (c *ClienteAPI) Historial(ctx context.Context, ses *modelo.Sesion, usr *modelo.Usuario, con string) ([]MensajeVista, error) {
	otro, err := validacion.NombreUsuario(con)
	if err != nil {
		return nil, nuevoError(ErrorDatoInvalido, 0, "Escriba un nombre de usuario válido para ver el historial.")
	}
	datos, err := c.peticion(ctx, http.MethodGet, "/api/historial?con="+url.QueryEscape(otro), ses.Token(), nil, false)
	if err != nil {
		return nil, err
	}
	var lista []mensajeServidor
	if err := json.Unmarshal(datos, &lista); err != nil {
		return nil, nuevoError(ErrorInterno, 0, "El servidor respondió en un formato inesperado.")
	}
	vistas := make([]MensajeVista, 0, len(lista))
	for _, m := range lista {
		de, para := otro, usr.NombreUsuario()
		if strconv.FormatInt(m.RemitenteID, 10) == usr.ID() {
			de, para = usr.NombreUsuario(), otro
		}
		vistas = append(vistas, m.aVista(de, para))
	}
	return vistas, nil
}

// Pendientes trae los mensajes que llegaron sin el canal en vivo abierto.
func (c *ClienteAPI) Pendientes(ctx context.Context, ses *modelo.Sesion, usr *modelo.Usuario) ([]MensajeVista, error) {
	datos, err := c.peticion(ctx, http.MethodGet, "/api/mensajes/pendientes", ses.Token(), nil, false)
	if err != nil {
		return nil, err
	}
	var lista []mensajeServidor
	if err := json.Unmarshal(datos, &lista); err != nil {
		return nil, nuevoError(ErrorInterno, 0, "El servidor respondió en un formato inesperado.")
	}
	vistas := make([]MensajeVista, 0, len(lista))
	for _, m := range lista {
		vistas = append(vistas, m.aVista(nombreRemitente(m), usr.NombreUsuario()))
	}
	return vistas, nil
}

func nombreRemitente(m mensajeServidor) string {
	if m.Remitente != "" {
		return m.Remitente
	}
	return "usuario " + strconv.FormatInt(m.RemitenteID, 10)
}

// SesionesActivas devuelve la lista de sesiones abiertas (solo administrador).
func (c *ClienteAPI) SesionesActivas(ctx context.Context, ses *modelo.Sesion) ([]map[string]any, error) {
	datos, err := c.peticion(ctx, http.MethodGet, "/api/admin/sesiones", ses.Token(), nil, false)
	if err != nil {
		return nil, err
	}
	var lista []map[string]any
	if err := json.Unmarshal(datos, &lista); err != nil {
		return nil, nuevoError(ErrorInterno, 0, "El servidor respondió en un formato inesperado.")
	}
	for _, s := range lista {
		delete(s, "token")
	}
	return lista, nil
}

// CerrarSesionesDe cierra las sesiones de otro usuario (solo administrador, RF-SW-02.6).
func (c *ClienteAPI) CerrarSesionesDe(ctx context.Context, ses *modelo.Sesion, usuario string) error {
	nombre, err := validacion.NombreUsuario(usuario)
	if err != nil {
		return nuevoError(ErrorDatoInvalido, 0, "Escriba un nombre de usuario válido.")
	}
	_, err = c.peticion(ctx, http.MethodDelete, "/api/admin/sesiones/"+url.PathEscape(nombre), ses.Token(), nil, false)
	return err
}

// CerrarSesion termina la sesión en FastAPI a través del servidor Go.
func (c *ClienteAPI) CerrarSesion(ctx context.Context, ses *modelo.Sesion) error {
	_, err := c.peticion(ctx, http.MethodPost, "/api/logout", ses.Token(), nil, false)
	return err
}

// AbrirCanal abre el canal en vivo (wss) del servidor Go con la sesión indicada.
func (c *ClienteAPI) AbrirCanal(ctx context.Context, ses *modelo.Sesion) (*vivo.Conexion, error) {
	canal, err := vivo.Conectar(ctx, c.base+"/api/vivo", ses.Token(), c.confTLS)
	if err == nil {
		return canal, nil
	}
	var rechazo *vivo.ErrRespuestaServidor
	if errors.As(err, &rechazo) {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal([]byte(rechazo.Mensaje), &e)
		return nil, errorDesdeRespuesta(rechazo.Codigo, e.Error, false)
	}
	return nil, errorSinConexion()
}
