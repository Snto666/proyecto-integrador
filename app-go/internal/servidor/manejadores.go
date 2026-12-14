package servidor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Snto666/proyecto-integrador/app-go/internal/almacen"
	"github.com/Snto666/proyecto-integrador/app-go/internal/autenticacion"
	"github.com/Snto666/proyecto-integrador/app-go/internal/auth"
	"github.com/Snto666/proyecto-integrador/app-go/internal/modelo"
	"github.com/Snto666/proyecto-integrador/app-go/internal/registro"
	"github.com/Snto666/proyecto-integrador/app-go/internal/validacion"
	"github.com/Snto666/proyecto-integrador/app-go/internal/vivo"
)

// IntervaloPing es cada cuánto el servidor revisa que un canal en vivo siga abierto.
var IntervaloPing = 30 * time.Second

// MaxBytesCuerpo limita el tamaño de las peticiones JSON (C-06 → HTTP 413).
const MaxBytesCuerpo = 4096

// ManejadoresHTTP agrupa las rutas REST del servidor de chat.
type ManejadoresHTTP struct {
	auth    autenticacion.Autenticador
	repo    almacen.RepositorioMensajes
	guardia *ControlAcceso
	hub     *vivo.HubConexiones
}

// NuevoManejadoresHTTP crea el conjunto de manejadores HTTP.
func NuevoManejadoresHTTP(a autenticacion.Autenticador, repo almacen.RepositorioMensajes) *ManejadoresHTTP {
	return &ManejadoresHTTP{
		auth:    a,
		repo:    repo,
		guardia: NuevoControlAcceso(a),
		hub:     vivo.NuevoHubConexiones(),
	}
}

// RegistrarRutas asocia cada ruta del servidor en el ServeMux indicado.
func (m *ManejadoresHTTP) RegistrarRutas(mux *http.ServeMux) {
	mux.HandleFunc("/api/login", m.iniciarSesion)
	mux.HandleFunc("/api/logout", m.guardia.RequiereSesion(m.cerrarSesion))
	mux.HandleFunc("/api/mensajes", m.guardia.RequiereSesion(m.enviarMensaje))
	mux.HandleFunc("/api/mensajes/pendientes", m.guardia.RequiereSesion(m.mensajesPendientes))
	mux.HandleFunc("/api/vivo", m.guardia.RequiereSesion(m.canalEnVivo))
	mux.HandleFunc("/api/historial", m.guardia.RequiereSesion(m.obtenerHistorial))
	mux.HandleFunc("/api/admin/sesiones", m.guardia.RequiereAdmin(m.listarSesionesAdmin))
	mux.HandleFunc("/api/admin/sesiones/{usuario}", m.guardia.RequiereAdmin(m.cerrarSesionesDeUsuario))
}

func (m *ManejadoresHTTP) iniciarSesion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	var req struct {
		Usuario    string `json:"usuario"`
		Contrasena string `json:"contrasena"`
		Clave      string `json:"clave"`
	}
	if !leerJSONLimitado(w, r, &req) {
		return
	}
	clave := req.Contrasena
	if clave == "" {
		clave = req.Clave
	}
	usuario := strings.TrimSpace(req.Usuario)
	if usuario == "" || clave == "" {
		responderError(w, http.StatusBadRequest, "Usuario y contraseña obligatorios")
		return
	}
	if _, err := validacion.NombreUsuario(usuario); err != nil {
		responderError(w, http.StatusBadRequest, "Nombre de usuario inválido")
		return
	}

	ip := ipRealCliente(r)
	ses, usr, err := m.auth.IniciarSesion(r.Context(), usuario, clave, ip)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrCredencialesInvalidas):
			responderError(w, http.StatusUnauthorized, "Credenciales inválidas")
		case errors.Is(err, auth.ErrCuentaBloqueada):
			responderError(w, http.StatusLocked, "Cuenta bloqueada temporalmente")
		case errors.Is(err, auth.ErrAutenticacionCaida):
			responderError(w, http.StatusServiceUnavailable, "Servicio de autenticación no disponible")
		default:
			responderError(w, http.StatusInternalServerError, "Error interno del servidor")
		}
		return
	}

	responderJSON(w, http.StatusOK, map[string]any{
		"token":         ses.Token(),
		"usuarioID":     usr.ID(),
		"nombreUsuario": usr.NombreUsuario(),
		"rol":           usr.Rol(),
	})
}

func (m *ManejadoresHTTP) cerrarSesion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	token := tokenDesdeContexto(r.Context())
	if err := m.auth.CerrarSesion(r.Context(), token, ipRealCliente(r)); err != nil {
		if errors.Is(err, auth.ErrAutenticacionCaida) {
			responderError(w, http.StatusServiceUnavailable, "Servicio de autenticación no disponible")
			return
		}
		responderError(w, http.StatusUnauthorized, "Sesión inválida o vencida")
		return
	}
	if id, err := strconv.ParseInt(usuarioDesdeContexto(r.Context()).ID(), 10, 64); err == nil {
		m.hub.CerrarUsuario(id)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *ManejadoresHTTP) enviarMensaje(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	var req struct {
		Para         string `json:"para"`
		Destinatario string `json:"destinatario"`
		Contenido    string `json:"contenido"`
	}
	if !leerJSONLimitado(w, r, &req) {
		return
	}
	destNombre := strings.TrimSpace(req.Para)
	if destNombre == "" {
		destNombre = strings.TrimSpace(req.Destinatario)
	}
	if destNombre == "" {
		responderError(w, http.StatusBadRequest, "Destinatario obligatorio")
		return
	}
	if _, err := validacion.NombreUsuario(destNombre); err != nil {
		responderError(w, http.StatusBadRequest, "Nombre de destinatario inválido")
		return
	}

	usr := usuarioDesdeContexto(r.Context())
	if _, err := modelo.NuevoMensaje("tmp", usr.ID(), destNombre, req.Contenido, time.Now()); err != nil {
		responderError(w, http.StatusBadRequest, "Mensaje inválido: debe tener entre 1 y 1000 caracteres")
		return
	}

	ip := ipRealCliente(r)
	destID, err := m.auth.BuscarUsuarioID(r.Context(), destNombre, ip)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrUsuarioNoEncontrado):
			responderError(w, http.StatusNotFound, "Destinatario no encontrado")
		case errors.Is(err, auth.ErrAutenticacionCaida):
			responderError(w, http.StatusServiceUnavailable, "Servicio de autenticación no disponible")
		default:
			responderError(w, http.StatusInternalServerError, "Error interno del servidor")
		}
		return
	}

	remID, err := strconv.ParseInt(usr.ID(), 10, 64)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "Error interno del servidor")
		return
	}

	idMsg, enviadoEn, err := m.repo.GuardarMensajeDe(r.Context(), remID, usr.NombreUsuario(), destID, req.Contenido)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "No se pudo guardar el mensaje")
		return
	}

	entregado := m.difundir(r, almacen.MensajeGuardado{
		ID:             idMsg,
		RemitenteID:    remID,
		Remitente:      usr.NombreUsuario(),
		DestinatarioID: destID,
		Contenido:      req.Contenido,
		EnviadoEn:      enviadoEn.Unix(),
	})

	registro.Evento("mensaje_enviado", fmt.Sprintf("id=%d remitente=%d destinatario=%d en_vivo=%t", idMsg, remID, destID, entregado))
	responderJSON(w, http.StatusCreated, map[string]any{
		"id":              idMsg,
		"remitenteID":     remID,
		"destinatarioID":  destID,
		"enviadoEn":       enviadoEn.Unix(),
		"entregadoEnVivo": entregado,
	})
}

// difundir es ServidorChat.Difundir del diseño: si el destinatario tiene el canal en vivo
// abierto le entrega el mensaje y lo marca como entregado; si no, queda pendiente.
func (m *ManejadoresHTTP) difundir(r *http.Request, msg almacen.MensajeGuardado) bool {
	datos, err := json.Marshal(msg)
	if err != nil {
		return false
	}
	if m.hub.Difundir(msg.DestinatarioID, datos) == 0 {
		return false
	}
	if err := m.repo.MarcarEntregado(r.Context(), msg.ID); err != nil {
		registro.Evento("error_marcar_entregado", fmt.Sprintf("id=%d", msg.ID))
	}
	return true
}

// mensajesPendientes atiende GET /api/mensajes/pendientes (RF-SW-02.2): devuelve los
// mensajes que llegaron mientras el usuario no tenía el canal en vivo abierto.
func (m *ManejadoresHTTP) mensajesPendientes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	miID, err := strconv.ParseInt(usuarioDesdeContexto(r.Context()).ID(), 10, 64)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "Error interno del servidor")
		return
	}
	pendientes, err := m.repo.TomarPendientes(r.Context(), miID)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "Error al consultar los mensajes pendientes")
		return
	}
	responderJSON(w, http.StatusOK, pendientes)
}

// canalEnVivo atiende GET /api/vivo (RF-SW-02.2): cambia la conexión HTTPS a WebSocket
// (wss) y la deja registrada para recibir los mensajes nuevos mientras esté abierta.
func (m *ManejadoresHTTP) canalEnVivo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	usr := usuarioDesdeContexto(r.Context())
	miID, err := strconv.ParseInt(usr.ID(), 10, 64)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "Error interno del servidor")
		return
	}
	conexion, err := vivo.Aceptar(w, r)
	if err != nil {
		if errors.Is(err, vivo.ErrNoEsWebSocket) {
			responderError(w, http.StatusBadRequest, "El canal en vivo requiere una conexión WebSocket")
		}
		return
	}
	m.hub.Registrar(miID, conexion)
	ip := ipRealCliente(r)
	registro.Evento("canal_vivo_abierto", fmt.Sprintf("usuario=%s ip=%s", usr.NombreUsuario(), ip))

	fin := make(chan struct{})
	go func() {
		t := time.NewTicker(IntervaloPing)
		defer t.Stop()
		for {
			select {
			case <-fin:
				return
			case <-t.C:
				if conexion.Ping() != nil {
					_ = conexion.Cerrar()
					return
				}
			}
		}
	}()
	for {
		if _, err := conexion.Leer(); err != nil {
			break
		}
	}
	close(fin)
	m.hub.Quitar(miID, conexion)
	_ = conexion.Cerrar()
	registro.Evento("canal_vivo_cerrado", fmt.Sprintf("usuario=%s ip=%s", usr.NombreUsuario(), ip))
}

func (m *ManejadoresHTTP) obtenerHistorial(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	conNombre := strings.TrimSpace(r.URL.Query().Get("con"))
	if conNombre == "" {
		responderError(w, http.StatusBadRequest, "Parámetro 'con' obligatorio")
		return
	}
	if _, err := validacion.NombreUsuario(conNombre); err != nil {
		responderError(w, http.StatusBadRequest, "Nombre de usuario inválido")
		return
	}

	ip := ipRealCliente(r)
	otroID, err := m.auth.BuscarUsuarioID(r.Context(), conNombre, ip)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrUsuarioNoEncontrado):
			responderError(w, http.StatusNotFound, "Usuario no encontrado")
		case errors.Is(err, auth.ErrAutenticacionCaida):
			responderError(w, http.StatusServiceUnavailable, "Servicio de autenticación no disponible")
		default:
			responderError(w, http.StatusInternalServerError, "Error interno del servidor")
		}
		return
	}

	usr := usuarioDesdeContexto(r.Context())
	miID, err := strconv.ParseInt(usr.ID(), 10, 64)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "Error interno del servidor")
		return
	}

	mensajes, err := m.repo.ObtenerHistorial(r.Context(), miID, otroID)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "Error al consultar el historial")
		return
	}
	responderJSON(w, http.StatusOK, mensajes)
}

func (m *ManejadoresHTTP) listarSesionesAdmin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	datos, err := m.auth.SesionesActivas(r.Context(), tokenDesdeContexto(r.Context()), ipRealCliente(r))
	if err != nil {
		responderError(w, http.StatusServiceUnavailable, "Servicio de autenticación no disponible")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(datos)
}

// cerrarSesionesDeUsuario atiende DELETE /api/admin/sesiones/{usuario} (RF-SW-02.6):
// el administrador cierra todas las sesiones activas de otro usuario.
func (m *ManejadoresHTTP) cerrarSesionesDeUsuario(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		responderError(w, http.StatusMethodNotAllowed, "Método no permitido")
		return
	}
	objetivo, err := validacion.NombreUsuario(r.PathValue("usuario"))
	if err != nil {
		responderError(w, http.StatusBadRequest, "Nombre de usuario inválido")
		return
	}
	admin := usuarioDesdeContexto(r.Context())
	ip := ipRealCliente(r)
	err = m.auth.CerrarSesionesDe(r.Context(), tokenDesdeContexto(r.Context()), objetivo, ip)
	switch {
	case err == nil:
		if id, errID := m.auth.BuscarUsuarioID(r.Context(), objetivo, ip); errID == nil {
			m.hub.CerrarUsuario(id)
		}
		registro.Evento("sesiones_cerradas_por_admin", fmt.Sprintf("admin=%s usuario=%s ip=%s", admin.NombreUsuario(), objetivo, ip))
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, auth.ErrSinSesionActiva):
		responderError(w, http.StatusNotFound, "El usuario no tiene sesión activa")
	case errors.Is(err, auth.ErrSesionInvalida):
		responderError(w, http.StatusUnauthorized, "Sesión inválida o vencida")
	default:
		responderError(w, http.StatusServiceUnavailable, "Servicio de autenticación no disponible")
	}
}

func leerJSONLimitado(w http.ResponseWriter, r *http.Request, destino any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytesCuerpo)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(destino); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			responderError(w, http.StatusRequestEntityTooLarge, "Cuerpo de la petición demasiado grande")
			return false
		}
		responderError(w, http.StatusBadRequest, "Formato JSON inválido")
		return false
	}
	return true
}

func responderJSON(w http.ResponseWriter, codigo int, datos any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(codigo)
	_ = json.NewEncoder(w).Encode(datos)
}

func responderError(w http.ResponseWriter, codigo int, mensaje string) {
	responderJSON(w, codigo, map[string]string{"error": mensaje})
}
