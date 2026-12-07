package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type loginRequest struct {
	Usuario    string `json:"usuario"`
	Contrasena string `json:"contrasena"`
}

type loginResponse struct {
	Token         string `json:"token"`
	UsuarioID     any    `json:"usuarioID"`
	NombreUsuario string `json:"nombreUsuario"`
	Rol           string `json:"rol"`
}

type mensajeRequest struct {
	Para      string `json:"para"`
	Contenido string `json:"contenido"`
}

func nuevoClienteHTTPS(rutaCA string) (*http.Client, error) {
	pemData, err := os.ReadFile(rutaCA)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el certificado %s: %w", rutaCA, err)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemData) {
		return nil, fmt.Errorf("certificado PEM inválido en %s", rutaCA)
	}

	tlsCfg := &tls.Config{
		RootCAs:    pool,
		MinVersion: tls.VersionTLS12,
	}

	transport := &http.Transport{
		TLSClientConfig: tlsCfg,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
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
			return 0, nil, fmt.Errorf("el cuerpo excede el límite de 4096 bytes (%d bytes)", len(rawJSON))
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
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, respBytes, nil
}

func leerLinea(reader *bufio.Reader, etiqueta string) string {
	fmt.Print(etiqueta)
	texto, _ := reader.ReadString('\n')
	return strings.TrimSpace(texto)
}

func main() {
	baseURL := os.Getenv("SERVIDOR_URL")
	if baseURL == "" {
		baseURL = "https://127.0.0.1:8080"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	caCert := os.Getenv("GO_CA_CERT")
	if caCert == "" {
		caCert = "certs/go.pem"
	}

	httpClient, err := nuevoClienteHTTPS(caCert)
	if err != nil {
		fmt.Println("Error configurando TLS:", err)
		os.Exit(1)
	}

	reader := bufio.NewReader(os.Stdin)
	var token string

	fmt.Println("Cliente de chat en Go conectado a:", baseURL)
	fmt.Println("Certificado CA:", caCert)

	for {
		fmt.Println("\n1) Login   2) Enviar mensaje   3) Ver historial   4) Sesiones admin   5) Logout   0) Salir")
		op := leerLinea(reader, "Opción: ")

		switch op {
		case "1":
			usuario := leerLinea(reader, "Usuario: ")
			contrasena := leerLinea(reader, "Contraseña: ")

			status, data, err := peticionJSON(httpClient, http.MethodPost, baseURL+"/api/login", "", loginRequest{
				Usuario:    usuario,
				Contrasena: contrasena,
			})
			if err != nil {
				fmt.Println("Error en login:", err)
				continue
			}
			fmt.Printf("HTTP %d -> %s\n", status, string(data))
			if status == http.StatusOK {
				var lr loginResponse
				if json.Unmarshal(data, &lr) == nil && lr.Token != "" {
					token = lr.Token
					fmt.Printf("Sesión iniciada como %s (rol: %s)\n", lr.NombreUsuario, lr.Rol)
				}
			}

		case "2":
			if token == "" {
				fmt.Println("Primero debes iniciar sesión (opción 1).")
				continue
			}
			para := leerLinea(reader, "Para (usuario): ")
			contenido := leerLinea(reader, "Contenido (1-1000 chars): ")
			if len([]rune(contenido)) < 1 || len([]rune(contenido)) > 1000 {
				fmt.Println("El contenido debe tener entre 1 y 1000 caracteres.")
				continue
			}

			status, data, err := peticionJSON(httpClient, http.MethodPost, baseURL+"/api/mensajes", token, mensajeRequest{
				Para:      para,
				Contenido: contenido,
			})
			if err != nil {
				fmt.Println("Error enviando mensaje:", err)
				continue
			}
			fmt.Printf("HTTP %d -> %s\n", status, string(data))

		case "3":
			if token == "" {
				fmt.Println("Primero debes iniciar sesión (opción 1).")
				continue
			}
			con := leerLinea(reader, "Historial con (usuario): ")
			endpoint := fmt.Sprintf("%s/api/historial?con=%s", baseURL, url.QueryEscape(con))

			status, data, err := peticionJSON(httpClient, http.MethodGet, endpoint, token, nil)
			if err != nil {
				fmt.Println("Error consultando historial:", err)
				continue
			}
			fmt.Printf("HTTP %d -> %s\n", status, string(data))

		case "4":
			if token == "" {
				fmt.Println("Primero debes iniciar sesión (opción 1).")
				continue
			}
			status, data, err := peticionJSON(httpClient, http.MethodGet, baseURL+"/api/admin/sesiones", token, nil)
			if err != nil {
				fmt.Println("Error consultando sesiones:", err)
				continue
			}
			fmt.Printf("HTTP %d -> %s\n", status, string(data))

		case "5":
			if token == "" {
				fmt.Println("No hay sesión activa.")
				continue
			}
			status, data, err := peticionJSON(httpClient, http.MethodPost, baseURL+"/api/logout", token, nil)
			if err != nil {
				fmt.Println("Error en logout:", err)
				continue
			}
			fmt.Printf("HTTP %d -> %s\n", status, string(data))
			if status == http.StatusNoContent || status == http.StatusOK {
				token = ""
			}

		case "0":
			return

		default:
			fmt.Println("Opción no válida.")
		}
	}
}
