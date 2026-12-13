// Package vivo implementa el canal en vivo de RF-SW-02.2: una conexión WebSocket
// (RFC 6455) sobre el mismo HTTPS del servidor Go (wss) y el registro de las
// conexiones abiertas por usuario (HubConexiones).
//
// Solo se usan mensajes de texto, ping/pong y cierre; no hace falta una librería externa.
package vivo

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const guidWebSocket = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// MaxBytesTrama limita el tamaño de un mensaje recibido por el canal.
const MaxBytesTrama = 64 * 1024

const (
	opTexto  = 0x1
	opCierre = 0x8
	opPing   = 0x9
	opPong   = 0xA
)

// ErrNoEsWebSocket indica que la petición HTTP no pide cambiar a WebSocket.
var ErrNoEsWebSocket = errors.New("la petición no solicita una conexión WebSocket")

// ErrRespuestaServidor se devuelve cuando el servidor no acepta abrir el canal.
type ErrRespuestaServidor struct {
	Codigo  int
	Mensaje string
}

func (e *ErrRespuestaServidor) Error() string {
	return fmt.Sprintf("el servidor rechazó el canal en vivo: %d %s", e.Codigo, e.Mensaje)
}

// Conexion es un canal WebSocket abierto. Enviar puede llamarse desde varias gorutinas;
// Leer debe usarse desde una sola.
type Conexion struct {
	red       net.Conn
	lector    *bufio.Reader
	esCliente bool
	muEnvio   sync.Mutex
	cerrada   bool
}

// Aceptar responde 101 Switching Protocols y toma la conexión de la petición.
// Si la petición no es WebSocket devuelve ErrNoEsWebSocket sin escribir nada.
func Aceptar(w http.ResponseWriter, r *http.Request) (*Conexion, error) {
	if r.Method != http.MethodGet ||
		!contieneToken(r.Header.Get("Connection"), "upgrade") ||
		!contieneToken(r.Header.Get("Upgrade"), "websocket") ||
		r.Header.Get("Sec-WebSocket-Version") != "13" ||
		r.Header.Get("Sec-WebSocket-Key") == "" {
		return nil, ErrNoEsWebSocket
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("la conexión HTTP no permite cambiar de protocolo")
	}
	red, rw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	// El servidor HTTP deja plazos de lectura y escritura en la conexión; el canal
	// es de larga duración, así que se quitan.
	_ = red.SetDeadline(time.Time{})
	respuesta := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + claveAceptacion(r.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"
	if _, err := rw.WriteString(respuesta); err != nil {
		red.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		red.Close()
		return nil, err
	}
	return &Conexion{red: red, lector: rw.Reader}, nil
}

// Conectar abre el canal en vivo contra direccion (https://host:puerto/api/vivo)
// enviando el token de sesión en la cabecera Authorization.
func Conectar(ctx context.Context, direccion, token string, confTLS *tls.Config) (*Conexion, error) {
	u, err := url.Parse(direccion)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if u.Port() == "" {
		if u.Scheme == "https" {
			host = net.JoinHostPort(u.Hostname(), "443")
		} else {
			host = net.JoinHostPort(u.Hostname(), "80")
		}
	}
	var red net.Conn
	switch u.Scheme {
	case "https":
		conf := &tls.Config{MinVersion: tls.VersionTLS12}
		if confTLS != nil {
			conf = confTLS.Clone()
		}
		conf.NextProtos = []string{"http/1.1"}
		if conf.ServerName == "" {
			conf.ServerName = u.Hostname()
		}
		d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: conf}
		red, err = d.DialContext(ctx, "tcp", host)
	case "http":
		d := &net.Dialer{Timeout: 10 * time.Second}
		red, err = d.DialContext(ctx, "tcp", host)
	default:
		return nil, fmt.Errorf("esquema no soportado: %s", u.Scheme)
	}
	if err != nil {
		return nil, err
	}

	crudo := make([]byte, 16)
	if _, err := rand.Read(crudo); err != nil {
		red.Close()
		return nil, err
	}
	clave := base64.StdEncoding.EncodeToString(crudo)
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		red.Close()
		return nil, err
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", clave)
	req.Header.Set("Authorization", "Bearer "+token)

	_ = red.SetDeadline(time.Now().Add(10 * time.Second))
	if err := req.Write(red); err != nil {
		red.Close()
		return nil, err
	}
	lector := bufio.NewReader(red)
	resp, err := http.ReadResponse(lector, req)
	if err != nil {
		red.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		cuerpo, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		red.Close()
		return nil, &ErrRespuestaServidor{Codigo: resp.StatusCode, Mensaje: strings.TrimSpace(string(cuerpo))}
	}
	if resp.Header.Get("Sec-WebSocket-Accept") != claveAceptacion(clave) {
		red.Close()
		return nil, errors.New("el servidor respondió con una clave WebSocket incorrecta")
	}
	_ = red.SetDeadline(time.Time{})
	return &Conexion{red: red, lector: lector, esCliente: true}, nil
}

// EnviarTexto manda un mensaje de texto completo.
func (c *Conexion) EnviarTexto(datos []byte) error {
	return c.escribirTrama(opTexto, datos)
}

// Ping manda un ping de control; sirve para detectar conexiones muertas.
func (c *Conexion) Ping() error {
	return c.escribirTrama(opPing, nil)
}

// Leer espera el siguiente mensaje de texto. Responde los ping automáticamente.
// Devuelve io.EOF cuando el otro extremo cierra el canal.
func (c *Conexion) Leer() ([]byte, error) {
	for {
		op, datos, err := c.leerTrama()
		if err != nil {
			return nil, err
		}
		switch op {
		case opTexto:
			return datos, nil
		case opPing:
			if err := c.escribirTrama(opPong, datos); err != nil {
				return nil, err
			}
		case opPong:
		case opCierre:
			_ = c.escribirTrama(opCierre, nil)
			c.red.Close()
			return nil, io.EOF
		default:
			c.Cerrar()
			return nil, fmt.Errorf("tipo de trama no soportado: %#x", op)
		}
	}
}

// Cerrar envía la trama de cierre (si todavía se puede) y libera la conexión.
func (c *Conexion) Cerrar() error {
	_ = c.escribirTrama(opCierre, nil)
	c.muEnvio.Lock()
	c.cerrada = true
	c.muEnvio.Unlock()
	return c.red.Close()
}

func (c *Conexion) escribirTrama(op byte, datos []byte) error {
	c.muEnvio.Lock()
	defer c.muEnvio.Unlock()
	if c.cerrada {
		return net.ErrClosed
	}
	cabecera := []byte{0x80 | op, 0}
	n := len(datos)
	var marca byte
	if c.esCliente {
		marca = 0x80
	}
	switch {
	case n < 126:
		cabecera[1] = marca | byte(n)
	case n <= 0xFFFF:
		cabecera[1] = marca | 126
		cabecera = binary.BigEndian.AppendUint16(cabecera, uint16(n))
	default:
		cabecera[1] = marca | 127
		cabecera = binary.BigEndian.AppendUint64(cabecera, uint64(n))
	}
	cuerpo := datos
	if c.esCliente {
		mascara := make([]byte, 4)
		if _, err := rand.Read(mascara); err != nil {
			return err
		}
		cabecera = append(cabecera, mascara...)
		cuerpo = make([]byte, n)
		for i := range datos {
			cuerpo[i] = datos[i] ^ mascara[i%4]
		}
	}
	_ = c.red.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.red.Write(append(cabecera, cuerpo...)); err != nil {
		return err
	}
	return nil
}

func (c *Conexion) leerTrama() (byte, []byte, error) {
	var mensaje []byte
	var opMensaje byte
	for {
		cab := make([]byte, 2)
		if _, err := io.ReadFull(c.lector, cab); err != nil {
			return 0, nil, err
		}
		fin := cab[0]&0x80 != 0
		op := cab[0] & 0x0F
		enmascarada := cab[1]&0x80 != 0
		largo := uint64(cab[1] & 0x7F)
		switch largo {
		case 126:
			ext := make([]byte, 2)
			if _, err := io.ReadFull(c.lector, ext); err != nil {
				return 0, nil, err
			}
			largo = uint64(binary.BigEndian.Uint16(ext))
		case 127:
			ext := make([]byte, 8)
			if _, err := io.ReadFull(c.lector, ext); err != nil {
				return 0, nil, err
			}
			largo = binary.BigEndian.Uint64(ext)
		}
		if largo > MaxBytesTrama || uint64(len(mensaje))+largo > MaxBytesTrama {
			c.Cerrar()
			return 0, nil, errors.New("mensaje del canal en vivo demasiado grande")
		}
		var mascara []byte
		if enmascarada {
			mascara = make([]byte, 4)
			if _, err := io.ReadFull(c.lector, mascara); err != nil {
				return 0, nil, err
			}
		}
		datos := make([]byte, largo)
		if _, err := io.ReadFull(c.lector, datos); err != nil {
			return 0, nil, err
		}
		for i := range datos {
			if enmascarada {
				datos[i] ^= mascara[i%4]
			}
		}
		if op >= opCierre {
			return op, datos, nil
		}
		if op != 0 {
			opMensaje = op
		}
		mensaje = append(mensaje, datos...)
		if fin {
			return opMensaje, mensaje, nil
		}
	}
}

func claveAceptacion(clave string) string {
	h := sha1.Sum([]byte(clave + guidWebSocket))
	return base64.StdEncoding.EncodeToString(h[:])
}

func contieneToken(valor, token string) bool {
	for _, parte := range strings.Split(valor, ",") {
		if strings.EqualFold(strings.TrimSpace(parte), token) {
			return true
		}
	}
	return false
}
