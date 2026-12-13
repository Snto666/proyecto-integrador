# app-go – Chat Empresarial (Go)

Aplicación cliente-servidor del chat empresarial. Cada entidad o servicio es un `struct` con métodos encapsulados; **no se usa herencia** (se emplea composición) y el polimorfismo se logra mediante interfaces (`autenticacion.Autenticador`).

## Estructura del paquete

```text
cmd/servidor            # Servidor HTTPS (TLS 1.2+) y punto de entrada principal
cmd/cliente             # Cliente de terminal del chat
cmd/gui                 # Interfaz gráfica: aplicación web local servida por Go
cmd/demo_ps16           # Demostración de cifrado AES-256-GCM y detección de alteración
cmd/probar_fastapi      # Verificación en vivo por TLS contra el servicio FastAPI
internal/modelo         # Entidades del dominio (Usuario, Mensaje, Sesion) y validación
internal/autenticacion  # Interfaz Autenticador (contrato polimórfico)
internal/auth           # Cliente HTTPS hacia FastAPI (X-Service-Key, X-Origen-Cliente)
internal/almacen        # Cifrador AES-256-GCM (C-12) y repositorio SQLite cifrado
internal/registro       # Bitácora de auditoría de eventos de seguridad (C-07)
internal/seguridadtls   # Configuración TLS 1.2+ y validación estricta de certificados (C-01)
internal/servidor       # Control de acceso/roles (C-05), límites de entrada (C-06) y rutas REST
internal/vivo           # Canal en vivo (WebSocket sobre TLS) y HubConexiones (RF-SW-02.2)
internal/gui            # ClienteAPI, AplicacionGUI y pantallas embebidas (web/)
internal/validacion     # Formato de nombres de usuario compartido con FastAPI
```

## Configuración y ejecución

Requiere Go 1.26 o superior (`go.mod`). La guía completa paso a paso (certificados, FastAPI, usuarios de prueba y pruebas con `curl`) está en el [README principal](../README.md#3-instalación-y-ejecución).

1. Copiar la plantilla de entorno y completar los secretos locales (nunca subir `.env` ni `certs/*.key`):
   ```bash
   cp .env.example .env
   ```
2. Generar los certificados con `sh ../scripts/certificados_red.sh` (ejecutado desde `app-go/` los deja en `certs/`). Ahí deben quedar el certificado y llave privada del servidor (`go.pem`, `go.key`) y el certificado público del servicio de autenticación (`fastapi.pem`).
3. Ejecutar las pruebas unitarias y de seguridad:
   ```bash
   go test ./... -v
   ```
4. Iniciar el servidor HTTPS:
   ```bash
   set -a; . ./.env; set +a
   go run ./cmd/servidor
   ```

5. Abrir la interfaz gráfica en el equipo del usuario (necesita una copia de `certs/go.pem`):
   ```bash
   SERVIDOR_URL=https://<IP del servidor>:8080 GO_CA_CERT=certs/go.pem go run ./cmd/gui
   ```
   y entrar a `http://127.0.0.1:8090`. Detalle de pantallas, avisos y accesibilidad en la sección 4 del [README principal](../README.md#4-interfaz-gráfica).

Diagrama de clases: `../docs/04_Diagrama_UML_Clases.png`.
Convención: identificadores en mayúscula = públicos (`+`); en minúscula = privados (`−`).
