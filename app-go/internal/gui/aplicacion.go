package gui

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
)

//go:embed web
var archivosWeb embed.FS

const nombreCookie = "gui_sesion"

// esperaOperacion limita cada operación para que la pantalla nunca quede esperando
// indefinidamente si el servidor Go o FastAPI dejan de responder.
const esperaOperacion = 15 * time.Second

// sesionGUI es lo que la aplicación recuerda de cada navegador que inició sesión.
type sesionGUI struct {
	sesion  *modelo.Sesion
	usuario *modelo.Usuario
}

// AplicacionGUI sirve las pantallas y atiende las acciones del navegador.
type AplicacionGUI struct {
	api      *ClienteAPI
	mu       sync.Mutex
	sesiones map[string]*sesionGUI
}

// NuevaAplicacionGUI crea la interfaz sobre un ClienteAPI ya configurado.
func NuevaAplicacionGUI(api *ClienteAPI) *AplicacionGUI {
	return &AplicacionGUI{api: api, sesiones: make(map[string]*sesionGUI)}
}

// Rutas devuelve el manejador HTTP de la interfaz.
func (a *AplicacionGUI) Rutas() http.Handler {
	mux := http.NewServeMux()
	estaticos, _ := fs.Sub(archivosWeb, "web")
	mux.Handle("GET /", http.FileServerFS(estaticos))
	mux.HandleFunc("POST /gui/login", a.iniciarSesion)
	mux.HandleFunc("GET /gui/estado", a.conSesion(a.estado))
	mux.HandleFunc("POST /gui/mensajes", a.conSesion(a.enviarMensaje))
	mux.HandleFunc("GET /gui/historial", a.conSesion(a.historial))
	mux.HandleFunc("GET /gui/pendientes", a.conSesion(a.pendientes))
	mux.HandleFunc("GET /gui/eventos", a.conSesion(a.eventos))
	mux.HandleFunc("GET /gui/sesiones", a.conSesion(a.sesionesActivas))
	mux.HandleFunc("DELETE /gui/sesiones/{usuario}", a.conSesion(a.cerrarSesionesDe))
	mux.HandleFunc("POST /gui/logout", a.conSesion(a.cerrarSesion))
	return cabecerasSeguras(mux)
}

// cabecerasSeguras agrega cabeceras de seguridad y rechaza peticiones que modifican datos
// si vienen de otro sitio (el navegador manda Origin en esos casos).
func cabecerasSeguras(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origen := r.Header.Get("Origin"); origen != "" && origen != "http://"+r.Host {
				responderErrorGUI(w, http.StatusForbidden, nuevoError(ErrorPermiso, 0, "Origen no permitido."))
				return
			}
		}
		siguiente.ServeHTTP(w, r)
	})
}

type manejadorConSesion func(w http.ResponseWriter, r *http.Request, s *sesionGUI)

func (a *AplicacionGUI) conSesion(siguiente manejadorConSesion) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := a.sesionDe(r)
		if s == nil {
			responderErrorGUI(w, http.StatusUnauthorized,
				nuevoError(ErrorSesionVencida, 0, "No hay una sesión iniciada. Inicie sesión."))
			return
		}
		siguiente(w, r, s)
	}
}

func (a *AplicacionGUI) sesionDe(r *http.Request) *sesionGUI {
	c, err := r.Cookie(nombreCookie)
	if err != nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sesiones[c.Value]
}

func (a *AplicacionGUI) olvidarSesion(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(nombreCookie); err == nil {
		a.mu.Lock()
		delete(a.sesiones, c.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: nombreCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// fallo responde el error y, si la sesión venció, la borra para volver al inicio de sesión.
func (a *AplicacionGUI) fallo(w http.ResponseWriter, r *http.Request, err error) {
	e := comoErrorAPI(err)
	if e.Tipo == ErrorSesionVencida {
		a.olvidarSesion(w, r)
	}
	codigo := e.Codigo
	if codigo == 0 {
		switch e.Tipo {
		case ErrorDatoInvalido:
			codigo = http.StatusBadRequest
		case ErrorServidorCaido:
			codigo = http.StatusBadGateway
		default:
			codigo = http.StatusInternalServerError
		}
	}
	responderErrorGUI(w, codigo, e)
}

func contexto(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), esperaOperacion)
}

func (a *AplicacionGUI) iniciarSesion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Usuario    string `json:"usuario"`
		Contrasena string `json:"contrasena"`
	}
	if !leerCuerpo(w, r, &req) {
		return
	}
	ctx, cancelar := contexto(r)
	defer cancelar()
	ses, usr, err := a.api.IniciarSesion(ctx, req.Usuario, req.Contrasena)
	if err != nil {
		a.fallo(w, r, err)
		return
	}
	crudo := make([]byte, 32)
	if _, err := rand.Read(crudo); err != nil {
		a.fallo(w, r, nuevoError(ErrorInterno, 0, "No se pudo crear la sesión local."))
		return
	}
	id := hex.EncodeToString(crudo)
	a.mu.Lock()
	a.sesiones[id] = &sesionGUI{sesion: ses, usuario: usr}
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: nombreCookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	responderGUI(w, "Sesión iniciada. Bienvenido, "+usr.NombreUsuario()+".", datosUsuario(usr))
}

func datosUsuario(u *modelo.Usuario) map[string]any {
	return map[string]any{"nombreUsuario": u.NombreUsuario(), "rol": u.Rol(), "esAdmin": u.EsAdmin()}
}

func (a *AplicacionGUI) estado(w http.ResponseWriter, _ *http.Request, s *sesionGUI) {
	responderGUI(w, "", datosUsuario(s.usuario))
}

func (a *AplicacionGUI) enviarMensaje(w http.ResponseWriter, r *http.Request, s *sesionGUI) {
	var req struct {
		Para      string `json:"para"`
		Contenido string `json:"contenido"`
	}
	if !leerCuerpo(w, r, &req) {
		return
	}
	ctx, cancelar := contexto(r)
	defer cancelar()
	enVivo, err := a.api.EnviarMensaje(ctx, s.sesion, req.Para, req.Contenido)
	if err != nil {
		a.fallo(w, r, err)
		return
	}
	texto := "Mensaje enviado. " + strings.TrimSpace(req.Para) + " lo verá en sus mensajes pendientes."
	if enVivo {
		texto = "Mensaje enviado y entregado en vivo a " + strings.TrimSpace(req.Para) + "."
	}
	responderGUI(w, texto, map[string]any{"entregadoEnVivo": enVivo})
}

func (a *AplicacionGUI) historial(w http.ResponseWriter, r *http.Request, s *sesionGUI) {
	ctx, cancelar := contexto(r)
	defer cancelar()
	con := r.URL.Query().Get("con")
	lista, err := a.api.Historial(ctx, s.sesion, s.usuario, con)
	if err != nil {
		a.fallo(w, r, err)
		return
	}
	texto := fmt.Sprintf("Historial cargado: %d mensajes con %s.", len(lista), strings.TrimSpace(con))
	if len(lista) == 0 {
		texto = "No hay mensajes con " + strings.TrimSpace(con) + " todavía."
	}
	responderGUI(w, texto, lista)
}

func (a *AplicacionGUI) pendientes(w http.ResponseWriter, r *http.Request, s *sesionGUI) {
	ctx, cancelar := contexto(r)
	defer cancelar()
	lista, err := a.api.Pendientes(ctx, s.sesion, s.usuario)
	if err != nil {
		a.fallo(w, r, err)
		return
	}
	texto := fmt.Sprintf("Tiene %d mensajes pendientes.", len(lista))
	if len(lista) == 0 {
		texto = "No tiene mensajes pendientes."
	}
	responderGUI(w, texto, lista)
}

func (a *AplicacionGUI) sesionesActivas(w http.ResponseWriter, r *http.Request, s *sesionGUI) {
	if !s.usuario.EsAdmin() {
		a.fallo(w, r, nuevoError(ErrorPermiso, http.StatusForbidden, "Esta operación es solo para administradores."))
		return
	}
	ctx, cancelar := contexto(r)
	defer cancelar()
	lista, err := a.api.SesionesActivas(ctx, s.sesion)
	if err != nil {
		a.fallo(w, r, err)
		return
	}
	responderGUI(w, fmt.Sprintf("Hay %d sesiones activas.", len(lista)), lista)
}

func (a *AplicacionGUI) cerrarSesionesDe(w http.ResponseWriter, r *http.Request, s *sesionGUI) {
	if !s.usuario.EsAdmin() {
		a.fallo(w, r, nuevoError(ErrorPermiso, http.StatusForbidden, "Esta operación es solo para administradores."))
		return
	}
	ctx, cancelar := contexto(r)
	defer cancelar()
	usuario := r.PathValue("usuario")
	if err := a.api.CerrarSesionesDe(ctx, s.sesion, usuario); err != nil {
		a.fallo(w, r, err)
		return
	}
	responderGUI(w, "Se cerraron las sesiones de "+usuario+".", nil)
}

func (a *AplicacionGUI) cerrarSesion(w http.ResponseWriter, r *http.Request, s *sesionGUI) {
	ctx, cancelar := contexto(r)
	defer cancelar()
	err := a.api.CerrarSesion(ctx, s.sesion)
	a.olvidarSesion(w, r)
	if err != nil {
		e := comoErrorAPI(err)
		if e.Tipo != ErrorSesionVencida {
			responderGUI(w, "Sesión cerrada en este equipo. No se pudo avisar al servidor: "+e.Mensaje, nil)
			return
		}
	}
	responderGUI(w, "Sesión cerrada.", nil)
}

// eventos mantiene abierto un flujo text/event-stream hacia el navegador y le reenvía
// lo que llega por el canal en vivo (wss) del servidor Go.
func (a *AplicacionGUI) eventos(w http.ResponseWriter, r *http.Request, s *sesionGUI) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		a.fallo(w, r, nuevoError(ErrorInterno, 0, "El navegador no admite eventos."))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	enviar := func(evento string, datos any) {
		j, _ := json.Marshal(datos)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evento, j)
		flusher.Flush()
	}
	fmt.Fprint(w, "retry: 10000\n\n")

	ctx, cancelar := context.WithTimeout(r.Context(), esperaOperacion)
	canal, err := a.api.AbrirCanal(ctx, s.sesion)
	cancelar()
	if err != nil {
		e := comoErrorAPI(err)
		if e.Tipo == ErrorSesionVencida {
			a.mu.Lock()
			for id, otra := range a.sesiones {
				if otra == s {
					delete(a.sesiones, id)
				}
			}
			a.mu.Unlock()
		}
		enviar("aviso", map[string]string{"tipo": string(e.Tipo), "mensaje": e.Mensaje})
		return
	}
	go func() {
		<-r.Context().Done()
		_ = canal.Cerrar()
	}()
	enviar("conectado", map[string]string{"mensaje": "Canal en vivo conectado."})
	for {
		datos, err := canal.Leer()
		if err != nil {
			if r.Context().Err() == nil {
				enviar("aviso", map[string]string{"tipo": string(ErrorServidorCaido),
					"mensaje": "Se perdió el canal en vivo con el servidor. Se reintentará en 10 segundos."})
			}
			return
		}
		var m mensajeServidor
		if json.Unmarshal(datos, &m) != nil {
			continue
		}
		enviar("mensaje", m.aVista(nombreRemitente(m), s.usuario.NombreUsuario()))
	}
}

func leerCuerpo(w http.ResponseWriter, r *http.Request, destino any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := json.NewDecoder(r.Body).Decode(destino); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			responderErrorGUI(w, http.StatusRequestEntityTooLarge, nuevoError(ErrorDatoInvalido, 0, "Los datos enviados son demasiado grandes."))
			return false
		}
		responderErrorGUI(w, http.StatusBadRequest, nuevoError(ErrorDatoInvalido, 0, "Datos inválidos."))
		return false
	}
	return true
}

func responderGUI(w http.ResponseWriter, mensaje string, datos any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"mensaje": mensaje, "datos": datos})
}

func responderErrorGUI(w http.ResponseWriter, codigo int, e *ErrorAPI) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(codigo)
	_ = json.NewEncoder(w).Encode(map[string]string{"tipo": string(e.Tipo), "mensaje": e.Mensaje})
}
