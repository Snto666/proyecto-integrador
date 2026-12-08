// Command cliente es el cliente de consola del chat corporativo (Grupo 11).
// Se conecta al servidor Go por HTTPS y valida su certificado con GO_CA_CERT.
package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

const maxCaracteresMensaje = 1000

type loginRequest struct {
	Usuario    string `json:"usuario"`
	Contrasena string `json:"contrasena"`
}

type loginResponse struct {
	Token         string          `json:"token"`
	UsuarioID     json.RawMessage `json:"usuarioID"` // el servidor lo envía como texto ("3")
	NombreUsuario string          `json:"nombreUsuario"`
	Rol           string          `json:"rol"`
}

// idUsuario acepta el ID como número (3) o como texto ("3").
func (l loginResponse) idUsuario() int64 {
	id, _ := strconv.ParseInt(strings.Trim(string(l.UsuarioID), `"`), 10, 64)
	return id
}

type mensajeRequest struct {
	Para      string `json:"para"`
	Contenido string `json:"contenido"`
}

type mensajeHistorial struct {
	ID             int64  `json:"id"`
	RemitenteID    int64  `json:"remitenteID"`
	DestinatarioID int64  `json:"destinatarioID"`
	Contenido      string `json:"contenido"`
	EnviadoEn      int64  `json:"enviadoEn"`
	Error          string `json:"error"`
}

type sesionActiva struct {
	Usuario string  `json:"usuario"`
	Inicio  float64 `json:"inicio"`
	Origen  string  `json:"origen"`
}

// sesion guarda en memoria los datos de la sesión actual. El token nunca se imprime.
type sesion struct {
	token         string
	usuarioID     int64
	nombreUsuario string
	rol           string
}

func (s *sesion) activa() bool  { return s.token != "" }
func (s *sesion) esAdmin() bool { return s.activa() && s.rol == "administrador" }
func (s *sesion) cerrar()       { *s = sesion{} }

var errEntradaCerrada = errors.New("entrada cerrada")

func nuevoClienteHTTPS(rutaCA string) (*http.Client, error) {
	pemData, err := os.ReadFile(rutaCA)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el certificado %s: %w", rutaCA, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemData) {
		return nil, fmt.Errorf("el archivo %s no contiene un certificado PEM válido", rutaCA)
	}
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		},
		Timeout: 10 * time.Second,
	}, nil
}

func peticionJSON(client *http.Client, metodo, rawURL, token string, bodyObj any) (int, []byte, error) {
	var bodyReader io.Reader
	if bodyObj != nil {
		rawJSON, err := json.Marshal(bodyObj)
		if err != nil {
			return 0, nil, err
		}
		if len(rawJSON) > 4096 {
			return 0, nil, fmt.Errorf("el mensaje es demasiado grande (%d bytes, máximo 4096)", len(rawJSON))
		}
		bodyReader = bytes.NewReader(rawJSON)
	}
	req, err := http.NewRequest(metodo, rawURL, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	if bodyObj != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	return resp.StatusCode, respBytes, err
}

func leerLinea(reader *bufio.Reader, etiqueta string) (string, error) {
	fmt.Print(etiqueta)
	texto, err := reader.ReadString('\n')
	if err != nil && (texto == "" || !errors.Is(err, io.EOF)) {
		return "", errEntradaCerrada
	}
	return strings.TrimSpace(texto), nil
}

// leerContrasena lee la contraseña sin mostrarla en pantalla cuando hay una terminal.
func leerContrasena(reader *bufio.Reader, etiqueta string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return leerLinea(reader, etiqueta)
	}
	fmt.Print(etiqueta)
	b, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return "", errEntradaCerrada
	}
	return strings.TrimSpace(string(b)), nil
}

// mostrarError traduce la respuesta del servidor a un mensaje claro para el usuario.
func mostrarError(status int, data []byte) {
	var cuerpo struct {
		Error  string `json:"error"`
		Detail any    `json:"detail"`
	}
	_ = json.Unmarshal(data, &cuerpo)
	motivo := cuerpo.Error
	if motivo == "" {
		motivo = http.StatusText(status)
	}
	sugerencias := map[int]string{
		http.StatusBadRequest:            "Revise los datos ingresados.",
		http.StatusUnauthorized:          "Inicie sesión de nuevo (opción 1).",
		http.StatusForbidden:             "Su usuario no tiene permiso para esta opción.",
		http.StatusNotFound:              "Revise el nombre del usuario.",
		http.StatusRequestEntityTooLarge: "Escriba un mensaje más corto.",
		http.StatusLocked:                "La cuenta está bloqueada por intentos fallidos; espere 5 minutos.",
		http.StatusTooManyRequests:       "Demasiados intentos; espere un minuto.",
		http.StatusServiceUnavailable:    "El servicio de autenticación no responde; intente más tarde o avise al administrador.",
	}
	fmt.Printf("ERROR: %s. %s\n", motivo, sugerencias[status])
}

func errorDeConexion(err error) {
	fmt.Println("ERROR: No se pudo conectar con el servidor. Revise SERVIDOR_URL, la red y el certificado.")
	fmt.Println("Detalle técnico:", err)
}

func mostrarMenu(s *sesion) {
	fmt.Println()
	if !s.activa() {
		fmt.Println("1) Iniciar sesión   0) Salir")
		return
	}
	fmt.Printf("Usuario: %s (%s)\n", s.nombreUsuario, s.rol)
	fmt.Println("2) Enviar mensaje   3) Ver historial   5) Cerrar sesión   0) Salir")
	if s.esAdmin() {
		fmt.Println("4) Ver sesiones activas (administrador)   6) Cerrar sesiones de un usuario (administrador)")
	}
}

func iniciarSesion(c *http.Client, base string, r *bufio.Reader, s *sesion) error {
	usuario, err := leerLinea(r, "Usuario: ")
	if err != nil {
		return err
	}
	contrasena, err := leerContrasena(r, "Contraseña: ")
	if err != nil {
		return err
	}
	if usuario == "" || contrasena == "" {
		fmt.Println("ERROR: Usuario y contraseña son obligatorios.")
		return nil
	}
	status, data, err := peticionJSON(c, http.MethodPost, base+"/api/login", "", loginRequest{usuario, contrasena})
	if err != nil {
		errorDeConexion(err)
		return nil
	}
	if status != http.StatusOK {
		mostrarError(status, data)
		return nil
	}
	var lr loginResponse
	if json.Unmarshal(data, &lr) != nil || lr.Token == "" {
		fmt.Println("ERROR: Respuesta inesperada del servidor.")
		return nil
	}
	*s = sesion{token: lr.Token, usuarioID: lr.idUsuario(), nombreUsuario: lr.NombreUsuario, rol: lr.Rol}
	fmt.Printf("OK: Sesión iniciada. Bienvenido, %s (rol: %s).\n", lr.NombreUsuario, lr.Rol)
	return nil
}

func enviarMensaje(c *http.Client, base string, r *bufio.Reader, s *sesion) error {
	para, err := leerLinea(r, "Para (usuario): ")
	if err != nil {
		return err
	}
	if para == "" {
		fmt.Println("ERROR: Debe escribir el usuario destinatario.")
		return nil
	}
	contenido, err := leerLinea(r, "Mensaje (1-1000 caracteres): ")
	if err != nil {
		return err
	}
	n := len([]rune(contenido))
	if n < 1 || n > maxCaracteresMensaje {
		fmt.Printf("ERROR: El mensaje debe tener entre 1 y %d caracteres (tiene %d).\n", maxCaracteresMensaje, n)
		return nil
	}
	status, data, err := peticionJSON(c, http.MethodPost, base+"/api/mensajes", s.token, mensajeRequest{para, contenido})
	if err != nil {
		errorDeConexion(err)
		return nil
	}
	if status != http.StatusCreated && status != http.StatusOK {
		revisarSesion(status, s)
		mostrarError(status, data)
		return nil
	}
	fmt.Printf("OK: Mensaje enviado a %s.\n", para)
	return nil
}

func verHistorial(c *http.Client, base string, r *bufio.Reader, s *sesion) error {
	con, err := leerLinea(r, "Historial con (usuario): ")
	if err != nil {
		return err
	}
	if con == "" {
		fmt.Println("ERROR: Debe escribir el nombre de un usuario.")
		return nil
	}
	endpoint := fmt.Sprintf("%s/api/historial?con=%s", base, url.QueryEscape(con))
	status, data, err := peticionJSON(c, http.MethodGet, endpoint, s.token, nil)
	if err != nil {
		errorDeConexion(err)
		return nil
	}
	if status != http.StatusOK {
		revisarSesion(status, s)
		mostrarError(status, data)
		return nil
	}
	var mensajes []mensajeHistorial
	if json.Unmarshal(data, &mensajes) != nil {
		fmt.Println("ERROR: Respuesta inesperada del servidor.")
		return nil
	}
	if len(mensajes) == 0 {
		fmt.Printf("No hay mensajes con %s.\n", con)
		return nil
	}
	fmt.Printf("--- Conversación con %s (%d mensajes) ---\n", con, len(mensajes))
	for _, m := range mensajes {
		quien := con
		if m.RemitenteID == s.usuarioID {
			quien = "yo"
		}
		texto := m.Contenido
		if m.Error != "" {
			texto = "[mensaje no disponible]"
		}
		fecha := time.Unix(m.EnviadoEn, 0).Format("02/01 15:04")
		fmt.Printf("[%s] %s: %s\n", fecha, quien, texto)
	}
	return nil
}

func verSesiones(c *http.Client, base string, s *sesion) {
	status, data, err := peticionJSON(c, http.MethodGet, base+"/api/admin/sesiones", s.token, nil)
	if err != nil {
		errorDeConexion(err)
		return
	}
	if status != http.StatusOK {
		revisarSesion(status, s)
		mostrarError(status, data)
		return
	}
	var lista []sesionActiva
	if json.Unmarshal(data, &lista) != nil {
		fmt.Println("ERROR: Respuesta inesperada del servidor.")
		return
	}
	fmt.Printf("--- Sesiones activas: %d ---\n", len(lista))
	fmt.Printf("%-16s %-17s %s\n", "USUARIO", "INICIO", "ORIGEN")
	for _, x := range lista {
		inicio := time.Unix(int64(x.Inicio), 0).Format("02/01 15:04:05")
		fmt.Printf("%-16s %-17s %s\n", x.Usuario, inicio, x.Origen)
	}
}

// cerrarSesionesDe permite al administrador cerrar todas las sesiones de otro usuario (RF-SW-02.6).
func cerrarSesionesDe(c *http.Client, base string, r *bufio.Reader, s *sesion) error {
	usuario, err := leerLinea(r, "Usuario cuyas sesiones se cerrarán: ")
	if err != nil {
		return err
	}
	if usuario == "" {
		fmt.Println("ERROR: Debe escribir el nombre de un usuario.")
		return nil
	}
	if usuario == s.nombreUsuario {
		fmt.Println("ERROR: Para cerrar su propia sesión use la opción 5.")
		return nil
	}
	status, data, err := peticionJSON(c, http.MethodDelete, base+"/api/admin/sesiones/"+url.PathEscape(usuario), s.token, nil)
	if err != nil {
		errorDeConexion(err)
		return nil
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		revisarSesion(status, s)
		mostrarError(status, data)
		return nil
	}
	fmt.Printf("OK: Se cerraron las sesiones de %s.\n", usuario)
	return nil
}

func cerrarSesion(c *http.Client, base string, s *sesion) {
	status, data, err := peticionJSON(c, http.MethodPost, base+"/api/logout", s.token, nil)
	if err != nil {
		errorDeConexion(err)
		return
	}
	if status != http.StatusNoContent && status != http.StatusOK && status != http.StatusUnauthorized {
		mostrarError(status, data)
		return
	}
	s.cerrar()
	fmt.Println("OK: Sesión cerrada.")
}

// revisarSesion borra la sesión local si el servidor indica que ya no es válida.
func revisarSesion(status int, s *sesion) {
	if status == http.StatusUnauthorized {
		s.cerrar()
	}
}

func main() {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SERVIDOR_URL")), "/")
	caCert := strings.TrimSpace(os.Getenv("GO_CA_CERT"))
	if baseURL == "" || caCert == "" {
		fmt.Println("ERROR: Defina SERVIDOR_URL y GO_CA_CERT antes de ejecutar el cliente.")
		fmt.Println(`Ejemplo (PowerShell): $env:SERVIDOR_URL="https://100.64.0.10:8080"; $env:GO_CA_CERT="certs\go.pem"`)
		os.Exit(1)
	}
	if !strings.HasPrefix(baseURL, "https://") {
		fmt.Println("ERROR: SERVIDOR_URL debe empezar con https://")
		os.Exit(1)
	}
	httpClient, err := nuevoClienteHTTPS(caCert)
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}

	reader := bufio.NewReader(os.Stdin)
	var s sesion
	fmt.Println("Cliente de chat (Grupo 11) conectado a:", baseURL)

	for {
		mostrarMenu(&s)
		op, err := leerLinea(reader, "Opción: ")
		if err != nil {
			fmt.Println("\nFin de la entrada. Saliendo.")
			return
		}
		switch {
		case op == "0":
			if s.activa() {
				cerrarSesion(httpClient, baseURL, &s)
			}
			fmt.Println("Hasta luego.")
			return
		case op == "1" && !s.activa():
			err = iniciarSesion(httpClient, baseURL, reader, &s)
		case op == "2" && s.activa():
			err = enviarMensaje(httpClient, baseURL, reader, &s)
		case op == "3" && s.activa():
			err = verHistorial(httpClient, baseURL, reader, &s)
		case op == "4" && s.esAdmin():
			verSesiones(httpClient, baseURL, &s)
		case op == "6" && s.esAdmin():
			err = cerrarSesionesDe(httpClient, baseURL, reader, &s)
		case op == "5" && s.activa():
			cerrarSesion(httpClient, baseURL, &s)
		default:
			fmt.Println("ERROR: Opción no válida. Escriba uno de los números del menú.")
		}
		if err != nil {
			fmt.Println("\nFin de la entrada. Saliendo.")
			return
		}
	}
}
