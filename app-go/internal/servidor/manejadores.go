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
)

// MaxBytesCuerpo limita el tamaño de las peticiones JSON (C-06 → HTTP 413).
const MaxBytesCuerpo = 4096

// ManejadoresHTTP agrupa las rutas REST del servidor de chat.
type ManejadoresHTTP struct {
	auth    autenticacion.Autenticador
	repo    almacen.RepositorioMensajes
	guardia *ControlAcceso
}

// NuevoManejadoresHTTP crea el conjunto de manejadores HTTP.
func NuevoManejadoresHTTP(a autenticacion.Autenticador, repo almacen.RepositorioMensajes) *ManejadoresHTTP {
	return &ManejadoresHTTP{
		auth:    a,
		repo:    repo,
		guardia: NuevoControlAcceso(a),
	}
}

// RegistrarRutas asocia cada ruta del servidor en el ServeMux indicado.
func (m *ManejadoresHTTP) RegistrarRutas(mux *http.ServeMux) {
	mux.HandleFunc("/api/login", m.iniciarSesion)
	mux.HandleFunc("/api/logout", m.guardia.RequiereSesion(m.cerrarSesion))
	mux.HandleFunc("/api/mensajes", m.guardia.RequiereSesion(m.enviarMensaje))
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

	idMsg, enviadoEn, err := m.repo.GuardarMensaje(r.Context(), remID, destID, req.Contenido)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "No se pudo guardar el mensaje")
		return
	}

	registro.Evento("mensaje_enviado", fmt.Sprintf("id=%d remitente=%d destinatario=%d", idMsg, remID, destID))
	responderJSON(w, http.StatusCreated, map[string]any{
		"id":             idMsg,
		"remitenteID":    remID,
		"destinatarioID": destID,
		"enviadoEn":      enviadoEn.Unix(),
	})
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
