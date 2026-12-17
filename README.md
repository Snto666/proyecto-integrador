# Proyecto Integrador – Tercer Nivel · Chat Empresarial distribuido (Grupo 11)

> Plataforma empresarial distribuida entre dos sedes que integra **Redes, Desarrollo de Software (Go) y Seguridad Informática**, con validación estadística y análisis socio-tecnológico.
> UIDE · Escuela de Ciencias de la Computación · Ingeniería en Sistemas de Información · Periodo Septiembre 2026 – Enero 2027.

**Estado actual:** entrega final. El servidor de chat en Go y el servicio de autenticación FastAPI se comunican por HTTPS. Se puede usar el chat desde el cliente de terminal (`app-go/cmd/cliente`) o desde la interfaz gráfica (`app-go/cmd/gui`, sección 4). Los mensajes llegan en vivo por un canal WebSocket sobre TLS y, si el destinatario no está conectado, quedan como pendientes (RF-SW-02.2).

## Video de presentación (Fase 1)

**Enlace VIDEO EXPLICATIVO SOLICITADO PARA LA FASE 1:** _https://youtu.be/DPoNVu9Z1W0_
**Enlace VIDEO DEMOSTRATIVO SOBRE EL TRABAJO FINAL:** _[https://youtu.be/DPoNVu9Z1W0](https://youtu.be/xKtYnSeFK8k)_


## 1. Descripción del proyecto y arquitectura

Una empresa abrió una segunda sede y necesita comunicar a su personal de forma **segura, controlada y medible**. El equipo desarrolla un **Chat Empresarial** cliente-servidor en **Go**. Los empleados se identifican contra un servicio **FastAPI** y el servidor de chat solo acepta operaciones con una sesión válida. Todo corre sobre una red de dos sedes con VLAN y OSPF.

```text
 Cliente (empleado / admin)                 Servidor de chat (Go)                    Servicio de autenticación (FastAPI)
 cmd/cliente o cmd/gui       ── HTTPS ──▶   10.10.0.194:8080           ── HTTPS ──▶  10.10.0.195:8000
 Authorization: Bearer <token> ◀── wss ───  Canal en vivo (HubConexiones)            Argon2id, sesiones, bloqueo,
                                            ControlAcceso (roles, C-05)
                                            Validación de entrada (C-06)              límites de peticiones
                                            Mensajes cifrados AES-256-GCM             X-Service-Key + X-Origen-Cliente
                                            en SQLite (C-12)
```

- **Aplicación (`app-go`):** servidor HTTPS en Go con TLS 1.2 o superior. Cada entidad es un `struct` con métodos; no hay herencia, se usa composición, y el polimorfismo viene de la interfaz `autenticacion.Autenticador`. Los mensajes se guardan cifrados con AES-256-GCM (el remitente y el destinatario van como datos asociados, así que si alguien cambia el destinatario en la base el descifrado falla).
- **Autenticación (`auth-service`):** FastAPI registra usuarios, guarda las contraseñas con hash **Argon2id** (nunca en texto plano ni con cifrado reversible), emite el token de sesión, bloquea la cuenta tras 5 intentos fallidos y cierra sesiones por inactividad (15 min) o duración máxima (8 h). Solo atiende llamadas que traen la clave de servicio `X-Service-Key`.
- **Red (`network`):** dos sedes con routers OpenWrt (OSPF), VLAN/VLSM sobre 10.10.0.0/16, EtherChannel, RSTP, DHCP, NAT y firewall.
- **Investigación (`research`):** instrumento, datos y análisis estadístico.
- **Documentación (`docs`):** entregables por fase, diagramas UML, evidencias y registro de decisiones.

### Rutas del servidor de chat

| Método | Ruta | Quién puede usarla | Qué hace |
|---|---|---|---|
| POST | `/api/login` | Cualquiera | Recibe `{"usuario","contrasena"}`, consulta a FastAPI y devuelve `token`, `usuarioID`, `nombreUsuario` y `rol`. |
| POST | `/api/logout` | Con sesión | Cierra la sesión del token (204). |
| POST | `/api/mensajes` | Con sesión | Envía `{"para","contenido"}`; el contenido debe tener entre 1 y 1000 caracteres. |
| GET | `/api/historial?con=<usuario>` | Con sesión | Devuelve solo la conversación entre el usuario de la sesión y `con`. |
| GET | `/api/mensajes/pendientes` | Con sesión | Devuelve los mensajes que llegaron mientras el usuario no tenía el canal en vivo abierto y los marca como entregados (RF-SW-02.2). |
| GET | `/api/vivo` | Con sesión | Cambia la conexión a WebSocket (`wss`, respuesta 101). Mientras esté abierta, cada mensaje nuevo para el usuario llega por ahí (RF-SW-02.2). |
| GET | `/api/admin/sesiones` | Rol `administrador` | Lista las sesiones activas (sin mostrar tokens). Un empleado recibe 403. |
| DELETE | `/api/admin/sesiones/{usuario}` | Rol `administrador` | Cierra todas las sesiones de otro usuario y su canal en vivo (204). |

Cuerpos de más de 4096 bytes se rechazan con 413.

## 2. Requisitos de software y hardware

| Componente | Requisito |
|---|---|
| Go | **1.26** o superior (lo exige `app-go/go.mod`). Con una versión anterior, `GOTOOLCHAIN=auto` descarga la correcta automáticamente. |
| Python | 3.10 o superior (servicio FastAPI) |
| OpenSSL | Para generar los certificados de laboratorio |
| curl | Opcional, para probar las rutas del servidor a mano (sección 3.4) |
| Navegador | Cualquier navegador actual (Chrome, Edge, Firefox) para la interfaz gráfica |
| Git | 2.x |
| Red | Routers OpenWrt (Raspberry Pi o equivalente autorizado) y switches. Servidor de chat en `10.10.0.194` y FastAPI en `10.10.0.195`. |

No se necesita instalar SQLite: el driver `modernc.org/sqlite` está escrito en Go puro.

## 3. Instalación y ejecución

Los pasos de 3.1 a 3.4 se probaron de principio a fin en una sola máquina (con `127.0.0.1`) el 7-dic-2026. En la red real se usan las mismas instrucciones cambiando las direcciones (sección 3.5).

### 3.1 Certificados de laboratorio (una sola vez)

Desde la raíz del repositorio:

```bash
sh scripts/certificados_red.sh
```

Crea `certs/go.pem`, `certs/go.key`, `certs/fastapi.pem` y `certs/fastapi.key`, válidos para `10.10.0.194`, `10.10.0.195`, `localhost` y `127.0.0.1`. La carpeta `certs/` está en `.gitignore` y nunca se sube.

### 3.2 Servicio de autenticación (FastAPI)

```bash
cd auth-service
python3 -m venv .venv && . .venv/bin/activate      # en Windows: .venv\Scripts\activate
pip install -r requirements.txt
cp .env.example .env
python3 -c "import secrets;print(secrets.token_urlsafe(32))"   # copie el resultado en SERVICE_KEY= de .env
mkdir -p certs && cp ../certs/fastapi.pem certs/servidor.pem && cp ../certs/fastapi.key certs/servidor.key
python3 -m app.crear_admin admin_demo              # pide la contraseña del administrador (mínimo 12 caracteres)
sh scripts/iniciar_servidor.sh                     # HTTPS en https://127.0.0.1:8443
```

### 3.3 Servidor de chat (Go)

En otra terminal:

```bash
cd app-go
cp .env.example .env
mkdir -p certs && cp ../certs/go.pem ../certs/go.key ../certs/fastapi.pem certs/
openssl rand -base64 32                            # copie el resultado en MENSAJES_CLAVE_AES= de .env
```

Edite `app-go/.env`: `SERVICE_KEY` debe ser **la misma** que en `auth-service/.env`. Para la prueba local cambie también `SERVIDOR_DIRECCION=127.0.0.1:8080` y `FASTAPI_URL=https://127.0.0.1:8443`. Luego:

```bash
set -a; . ./.env; set +a
go run ./cmd/servidor
# 2026/12/07 ... Servidor de chat escuchando en https://127.0.0.1:8080 (TLS 1.2+)
```

### 3.4 Probar el chat (con curl)

Primero el administrador crea dos empleados en FastAPI (ver sección 5.2). Después, desde `app-go/`:

```bash
# Inicio de sesión de un empleado: devuelve el token
curl --cacert certs/go.pem -H "Content-Type: application/json" \
  https://127.0.0.1:8080/api/login -d '{"usuario":"ana_demo","contrasena":"<contraseña de ana_demo>"}'

TOKEN=<token de la respuesta anterior>
curl --cacert certs/go.pem -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  https://127.0.0.1:8080/api/mensajes -d '{"para":"luis_demo","contenido":"Hola Luis, reunión a las 10"}'   # 201
curl --cacert certs/go.pem -H "Authorization: Bearer $TOKEN" "https://127.0.0.1:8080/api/historial?con=luis_demo"   # 200
curl --cacert certs/go.pem -H "Authorization: Bearer $TOKEN" https://127.0.0.1:8080/api/admin/sesiones             # 403 (es empleado)
curl --cacert certs/go.pem -X POST -H "Authorization: Bearer $TOKEN" https://127.0.0.1:8080/api/logout             # 204
```

**Cliente de terminal (`go run ./cmd/cliente`):** se conecta por HTTPS y valida el certificado del servidor. Necesita dos variables (ejemplo en PowerShell):

```powershell
$env:SERVIDOR_URL="https://<IP del servidor>:8080"
$env:GO_CA_CERT="certs\go.pem"
go run ./cmd/cliente
```

La contraseña no se muestra al escribirla, el token nunca se imprime y la opción de sesiones activas solo aparece para el rol `administrador`. Responsable: Daniel Villarreal.

### 3.5 Despliegue en la red de dos sedes

| Equipo | Dirección | Qué corre |
|---|---|---|
| Servidor de chat | `10.10.0.194:8080` | `go run ./cmd/servidor` con los valores de `app-go/.env.example` |
| Servicio de autenticación | `10.10.0.195:8000` | `python3 -m uvicorn app.main:app --host 10.10.0.195 --port 8000 --ssl-keyfile certs/servidor.key --ssl-certfile certs/servidor.pem` |

En la red real, `ORIGENES_PERMITIDOS=10.10.0.194` en `auth-service/.env`, para que FastAPI solo atienda al servidor de chat. Los clientes necesitan una copia de `certs/go.pem` para verificar el servidor. Las pruebas de conectividad y firewall por rol están en `scripts/ps14_pruebas.sh` y `scripts/ps09_pruebas_negativas.sh`.

## 4. Interfaz gráfica

La interfaz gráfica es una aplicación web local servida por un programa en Go (`app-go/cmd/gui`). No necesita instalar nada aparte de Go: las pantallas (HTML, CSS y JavaScript propios) van dentro del ejecutable con `embed`, sin librerías externas ni dependencias de C. El navegador solo habla con este programa en `127.0.0.1`; el programa hace cada operación contra el servidor Go por HTTPS, y el servidor Go consulta a FastAPI. El token de sesión nunca llega al navegador (queda en el programa, el navegador solo recibe una cookie local `HttpOnly`).

Documento de la interfaz (pantallas, clases y pruebas): [`docs/Interfaz_POO_Grupo11.pdf`](docs/Interfaz_POO_Grupo11.pdf)

### 4.1 Cómo ejecutarla

Con el servidor de chat encendido (sección 3.3) y la copia de `certs/go.pem` en el equipo del usuario, desde `app-go/`:

```powershell
# Windows (PowerShell)
$env:SERVIDOR_URL="https://<IP del servidor>:8080"
$env:GO_CA_CERT="certs\go.pem"
go run ./cmd/gui
```

```bash
# Linux / macOS
SERVIDOR_URL=https://<IP del servidor>:8080 GO_CA_CERT=certs/go.pem go run ./cmd/gui
```

Luego abrir `http://127.0.0.1:8090` en el navegador. Para usar otro puerto se define `GUI_DIRECCION` (por ejemplo `127.0.0.1:8095`); el programa se niega a escuchar en una dirección que no sea local. También se puede compilar una sola vez con `go build -o chat-gui ./cmd/gui` (en Windows `chat-gui.exe`).

### 4.2 Pantallas

| Pantalla | Operación | Ruta del servidor Go |
|---|---|---|
| Iniciar sesión | Usuario y contraseña (campo oculto) | `POST /api/login` |
| Enviar mensaje | Destinatario y texto de 1 a 1000 caracteres, con contador | `POST /api/mensajes` |
| Ver historial | Últimos 50 mensajes con otro usuario | `GET /api/historial` |
| Mensajes en vivo | Mensajes que llegan mientras la pantalla está abierta y botón **Ver mensajes pendientes** | `GET /api/vivo` y `GET /api/mensajes/pendientes` |
| Ver sesiones activas | Solo aparece para el rol `administrador`; permite cerrar las sesiones de otro usuario | `GET` y `DELETE /api/admin/sesiones` |
| Cerrar sesión | Botón fijo en la cabecera | `POST /api/logout` |

### 4.3 Mensajes de error y de éxito

Los avisos aparecen arriba de la pantalla, sin cerrar ni bloquear la aplicación:

| Caso | Aviso |
|---|---|
| Contraseña incorrecta | «Usuario o contraseña incorrectos.» |
| Sesión vencida o cerrada por el administrador | «Su sesión venció o fue cerrada. Inicie sesión de nuevo.» y vuelve a la pantalla de inicio |
| Servidor Go sin respuesta | «El servidor de chat no responde. Revise que esté encendido, la red o la VPN, y vuelva a intentar.» |
| FastAPI sin respuesta | «El servicio de autenticación (FastAPI) no responde. Intente más tarde.» |
| Dato inválido | Explica qué campo está mal y marca el campo |
| Operación exitosa | Confirma lo que se hizo, por ejemplo «Mensaje enviado y entregado en vivo a beto.» |

Si una operación tarda más de un segundo aparece el aviso «Conectando con el servidor, espere un momento». Si el servidor Go está apagado el aviso de error sale al instante; si su equipo no responde, a los 12 segundos como máximo. La pantalla nunca queda esperando sin respuesta.

### 4.4 Accesibilidad (RNF-05)

- Todo se usa con teclado: `Tab` para moverse, `Enter` para enviar formularios y activar botones, `Esc` para cerrar un aviso. Hay un enlace «Saltar al contenido» al inicio.
- El foco se ve siempre (borde amarillo con contorno negro) y, al cambiar de pantalla, pasa al título de la pantalla nueva.
- Cada campo tiene su etiqueta `<label for>` asociada; los avisos usan `role="alert"` para que los lectores de pantalla los anuncien.
- Texto oscuro sobre fondo blanco y botones azul oscuro con texto blanco (contraste mayor a 7:1).
- Los botones se llaman igual en el menú y en el formulario de cada pantalla («Enviar mensaje», «Ver historial», «Ver sesiones activas», «Cerrar sesión»).

## 5. Variables de entorno y datos de prueba seguros

Las credenciales y secretos **nunca** se suben al repositorio: `.env`, `certs/`, `*.key`, `*.pem`, `*.db`, `datos/` y `logs/` están en `.gitignore`. Cada carpeta trae un `.env.example` con valores ficticios.

### 5.1 Variables

**`app-go/.env`** (servidor de chat)

| Variable | Ejemplo | Uso |
|---|---|---|
| `SERVIDOR_DIRECCION` | `10.10.0.194:8080` | Dirección y puerto HTTPS del servidor. Obligatoria. |
| `TLS_CERT` / `TLS_KEY` | `certs/go.pem` / `certs/go.key` | Certificado y llave del servidor. Obligatorias. |
| `FASTAPI_URL` | `https://10.10.0.195:8000` | Dirección del servicio de autenticación. Debe ser `https://`. |
| `FASTAPI_CERT` | `certs/fastapi.pem` | Certificado público de FastAPI; Go rechaza cualquier otro (C-01). |
| `SERVICE_KEY` | _(secreto)_ | Clave compartida con FastAPI, se envía en `X-Service-Key`. |
| `MENSAJES_CLAVE_AES` | _(secreto)_ | 32 bytes en base64 (`openssl rand -base64 32`) para AES-256-GCM. |
| `MENSAJES_DB` | `datos/mensajes.db` | Archivo SQLite de mensajes cifrados; la carpeta se crea sola. |
| `PRUEBA_USUARIO` / `PRUEBA_CONTRASENA` | _(solo para `cmd/probar_fastapi`)_ | Cuenta usada en la verificación en vivo contra FastAPI. |

**`auth-service/.env`** (servicio de autenticación)

| Variable | Valor por defecto | Uso |
|---|---|---|
| `SERVICE_KEY` | _(obligatoria)_ | Clave que debe traer toda llamada. |
| `DB_PATH` | `auth.db` | Base SQLite de usuarios y sesiones. |
| `LOG_PATH` | `logs/eventos.log` | Bitácora de eventos de seguridad. |
| `MAX_INTENTOS` / `BLOQUEO_MINUTOS` | `5` / `5` | Bloqueo de cuenta por intentos fallidos. |
| `INACTIVIDAD_MINUTOS` / `SESION_MAX_HORAS` | `15` / `8` | Vencimiento de sesiones. |
| `LIMITE_LOGIN_POR_MIN` / `LIMITE_GENERAL_POR_MIN` | `20` / `120` | Límite de peticiones por cliente. |
| `ORIGENES_PERMITIDOS` | _(vacío = cualquiera)_ | IPs que pueden llamar al servicio; en la red real, `10.10.0.194`. |

### 5.2 Usuarios de prueba ficticios

El repositorio **no** trae usuarios ni contraseñas: cada equipo los crea en su propia base local. Estos son los que usamos en las pruebas y demostraciones; los nombres son ficticios y las contraseñas las elige quien instala (mínimo 12 caracteres).

| Usuario | Rol | Cómo se crea |
|---|---|---|
| `admin_demo` | `administrador` | `python3 -m app.crear_admin admin_demo` (paso 3.2). También acepta la contraseña por la variable `ADMIN_PASSWORD`. |
| `ana_demo` | `empleado` | El administrador la crea con `POST /admin/usuarios` en FastAPI (comando abajo). |
| `luis_demo` | `empleado` | Igual que `ana_demo`. |

```bash
cd auth-service
K=<SERVICE_KEY de .env>
TOKEN_ADMIN=$(curl -s --cacert certs/servidor.pem -H "X-Service-Key: $K" -H "Content-Type: application/json" \
  https://127.0.0.1:8443/auth/login -d '{"usuario":"admin_demo","contrasena":"<contraseña del admin>"}' \
  | python3 -c "import sys,json;print(json.load(sys.stdin)['token'])")
for u in ana_demo luis_demo; do
  curl -s --cacert certs/servidor.pem -H "X-Service-Key: $K" -H "Authorization: Bearer $TOKEN_ADMIN" \
    -H "Content-Type: application/json" https://127.0.0.1:8443/admin/usuarios \
    -d "{\"nombre\":\"$u\",\"contrasena\":\"<contraseña de prueba>\",\"rol\":\"empleado\"}"
done
```

El script `auth-service/scripts/evidencias_vivo.py` crea sus propios usuarios temporales con sufijo aleatorio y contraseñas generadas al azar que no se imprimen.

## 6. Estructura de carpetas

```text
proyecto-integrador/
├── app-go/                    # Aplicación cliente-servidor en Go
│   ├── cmd/
│   │   ├── servidor/          #   Servidor HTTPS del chat (punto de entrada principal)
│   │   ├── cliente/           #   Cliente de terminal
│   │   ├── gui/               #   Interfaz gráfica (aplicación web local)
│   │   ├── demo_ps16/         #   Demostración de cifrado AES-256-GCM (PS-16)
│   │   └── probar_fastapi/    #   Verificación en vivo contra FastAPI por TLS
│   ├── internal/
│   │   ├── modelo/            #   Usuario, Mensaje, Sesion y validación
│   │   ├── autenticacion/     #   Interfaz Autenticador
│   │   ├── auth/              #   Cliente HTTPS de FastAPI y adaptador al dominio
│   │   ├── almacen/           #   Cifrador AES-256-GCM y repositorio SQLite
│   │   ├── registro/          #   Bitácora de auditoría
│   │   ├── seguridadtls/      #   Configuración TLS 1.2+
│   │   ├── servidor/          #   ControlAcceso, validación y manejadores HTTP
│   │   ├── vivo/              #   Canal en vivo: WebSocket sobre TLS y HubConexiones
│   │   ├── gui/               #   ClienteAPI, AplicacionGUI y pantallas (web/)
│   │   └── validacion/        #   Formato de nombres de usuario
│   └── .env.example
├── auth-service/              # Servicio de autenticación FastAPI
│   ├── app/                   #   main, servicio, seguridad, db, límites, eventos
│   ├── scripts/               #   Certificado, arranque, evidencias, mediciones
│   ├── tests/                 #   pytest (19 pruebas)
│   └── .env.example
├── scripts/                   # Certificados de la red y pruebas de conectividad/firewall
├── network/                   # Diseño y configuraciones de red
├── research/                  # Investigación cuantitativa
├── docs/                      # Entregables por fase, UML, evidencias y decisiones
├── LICENSE
└── README.md
```

## 7. Cómo ejecutar las pruebas

```bash
cd app-go && go test ./... -v          # 34 pruebas (C-05, C-06, PS-16, TLS, canal en vivo, pendientes, GUI e integración con FastAPI simulado)
go run ./cmd/demo_ps16                 # demostración de cifrado y detección de alteración (no necesita .env)

cd auth-service && python3 -m pytest -v   # 19 pruebas
```

Resultado al 12-dic-2026: **34/34** pruebas de Go pasan (`go build ./...` y `go vet ./...` sin errores). Las 19 de pytest pasaron el 7-dic-2026. Capturas en [`docs/evidencias/`](docs/evidencias/).

Qué cubren las pruebas de Go:

| Paquete | Pruebas |
|---|---|
| `internal/almacen` | PS-16: el contenido guardado es ilegible, se descifra bien, un byte alterado se detecta, cambiar el destinatario se detecta, clave de longitud incorrecta se rechaza. |
| `internal/auth` | Login por TLS con clave de servicio; rechazo de HTTP sin cifrar; certificado no confiable da 503; FastAPI caído da 503. |
| `internal/seguridadtls` | El servidor rechaza TLS 1.1. |
| `internal/servidor` | C-05 control de acceso y roles; C-06 validación y tamaño de entrada; flujo de mensaje cifrado e historial; CP-11 mensaje entregado por el canal en vivo; CP-12 mensajes pendientes entregados una sola vez; canal en vivo rechazado sin sesión. |
| `internal/almacen` (pendientes) | Los pendientes salen en orden, con el nombre del remitente, y no se repiten. |
| `internal/gui` | Con el servidor Go real y FastAPI simulado: contraseña incorrecta, sesión vencida, servidor Go caído, FastAPI caído, datos inválidos, envío e historial, sesiones solo para administrador, pendientes y mensaje en vivo hasta el navegador, rechazo de peticiones de otro sitio. |

Con ambos servicios arriba, `go run ./cmd/probar_fastapi` (con `PRUEBA_USUARIO` y `PRUEBA_CONTRASENA` definidas) verifica la integración en vivo.

## 8. Licencia

Licencia Open Source **MIT**. Ver [`LICENSE`](LICENSE). Es compatible con las licencias de todas las librerías usadas (sección 9).

## 9. Créditos, atribuciones y uso de IA

**Código propio:** todo el código de `app-go/` y `auth-service/` fue escrito por el equipo. No se copió código de terceros.

**Librerías de terceros:**

| Librería | Uso | Licencia |
|---|---|---|
| Biblioteca estándar de Go (`crypto/aes`, `crypto/cipher`, `crypto/tls`, `net/http`, `database/sql`, `embed`) | Servidor HTTPS, TLS, AES-256-GCM, canal WebSocket e interfaz gráfica | BSD-3-Clause |
| [`golang.org/x/term`](https://pkg.go.dev/golang.org/x/term) v0.48.0 | Leer la contraseña sin eco en el cliente de terminal | BSD-3-Clause |
| [`modernc.org/sqlite`](https://gitlab.com/cznic/sqlite) v1.64.0 (y sus dependencias indirectas en `go.mod`) | Driver SQLite en Go puro | BSD-3-Clause |
| [FastAPI](https://fastapi.tiangolo.com/) | Servicio de autenticación | MIT |
| [Uvicorn](https://www.uvicorn.org/) | Servidor ASGI con TLS | BSD-3-Clause |
| [argon2-cffi](https://github.com/hynek/argon2-cffi) | Hash Argon2id de contraseñas | MIT |
| [HTTPX](https://www.python-httpx.org/) | Cliente HTTP en scripts y pruebas | BSD-3-Clause |
| [pytest](https://pytest.org/) | Pruebas automáticas | MIT |

La interfaz gráfica no agrega librerías: el HTML, el CSS y el JavaScript son propios y el canal WebSocket está escrito con la biblioteca estándar (`internal/vivo`).

**Imágenes y diagramas:** elaborados por el equipo con PlantUML y draw.io.

**Asistencia de IA:** se utilizó **asistentes de inteligencia artificial** como apoyo para:
- estructurar y redactar borradores de los documentos de cada fase y de este README;
- proponer borradores de los diagramas UML y la estructura del repositorio;
- proponer borradores de código del servidor Go (cifrado AES-256-GCM, configuración TLS, cliente HTTPS hacia FastAPI, control de acceso) y de sus pruebas, y guías de ejecución para el equipo;
- proponer borradores de la interfaz gráfica y del canal en vivo con mensajes pendientes, que el equipo probó contra su servidor.

Todo lo generado con IA fue revisado, ejecutado y ajustado por el equipo, que puede explicar y defender cada parte (contrato de comunicación, sección 7). Declaración completa en la sección 8 de [`docs/01_Contexto_y_Seleccion_del_Sistema.pdf`](docs/01_Contexto_y_Seleccion_del_Sistema.pdf) y en cada informe de fase. Los cambios asistidos se marcan con la etiqueta `asistido-por-ia`.

## 10. Autores y contribuciones

| Integrante | GitHub | Aportes en la Fase 4 |
|---|---|---|
| Edison Santiago Yambay Fajardo (líder) | [@Snto666](https://github.com/Snto666) | Servidor Go completo (`cmd/servidor`, `internal/servidor`, `internal/modelo`, `internal/registro`), cifrado AES-256-GCM y repositorio SQLite (C-12, PS-16), control de acceso por roles (C-05), validación de entrada (C-06), configuración TLS 1.2+ (C-01), servicio de autenticación FastAPI (`auth-service`, todos sus commits salvo la dependencia argon2-cffi), pruebas unitarias e integración del repositorio. |
| Esteban Trujillo | [@EsTr2007](https://github.com/EsTr2007) | Firewall R1 en simulación (C-10, PS-14), evidencias PS-14 y C-11, cierre de controles de seguridad de la Fase 3 (`docs/Cierre_Fase3_Seguridad.md`), diagramas de secuencia de login y operación protegida, red e infraestructura de las dos sedes. |
| Daniel Villarreal | [@D4n13lV1ll4rr34l](https://github.com/D4n13lV1ll4rr34l) | Cliente de terminal en Go (`app-go/cmd/cliente`), interfaz gráfica (`app-go/cmd/gui`, `internal/gui`), canal en vivo y mensajes pendientes (`internal/vivo`, RF-SW-02.2), dependencia argon2-cffi de `auth-service` y pruebas de integración. Probado desde otro equipo por Tailscale. |

Las contribuciones individuales se verifican con el historial de commits (`git shortlog -sne`), los pull requests y el [tablero de tareas](https://github.com/users/Snto666/projects/1).

## 11. Documentación por fase

### Fase 4: Prototipo y desarrollo inicial (POO)

Documento principal: [`docs/Fase4_POO_Grupo11.pdf`](docs/Fase4_POO_Grupo11.pdf)

Incluye las operaciones implementadas, la integración con el servicio de autenticación, las observaciones y decisiones, las pruebas con sus resultados y la bitácora. Evidencias de esta fase:

| Evidencia | Archivo |
|---|---|
| Pruebas unitarias de Go | [`ev_go_tests.png`](docs/evidencias/ev_go_tests.png) |
| Control de acceso (C-05) y validación (C-06) | [`ev_go_c05_c06.png`](docs/evidencias/ev_go_c05_c06.png) |
| Integración Go ↔ FastAPI por TLS | [`ev_integracion_go_fastapi.png`](docs/evidencias/ev_integracion_go_fastapi.png) |
| Demostración PS-16 (cifrado) | [`ev_ps16_demo.png`](docs/evidencias/ev_ps16_demo.png) |
| Mensajes cifrados en SQLite | [`ev_ps16_sqlite.png`](docs/evidencias/ev_ps16_sqlite.png) |
| Cliente: inicio de sesión de empleado (otro equipo, Tailscale) | [`ev_cliente_01_login_empleado.png`](docs/evidencias/ev_cliente_01_login_empleado.png) |
| Cliente: envío de mensaje e historial | [`ev_cliente_02_mensaje_historial.png`](docs/evidencias/ev_cliente_02_mensaje_historial.png) |
| Cliente: el empleado no ve opciones de administrador | [`ev_cliente_03_empleado_sin_admin.png`](docs/evidencias/ev_cliente_03_empleado_sin_admin.png) |
| Cliente: administrador consulta sesiones activas | [`ev_cliente_04_admin_sesiones.png`](docs/evidencias/ev_cliente_04_admin_sesiones.png) |
| Cliente: mensajes de error | [`ev_cliente_05_errores.png`](docs/evidencias/ev_cliente_05_errores.png) |
| Cliente: servicio de autenticación caído | [`ev_cliente_06_fastapi_caido.png`](docs/evidencias/ev_cliente_06_fastapi_caido.png) |
| Servidor: registro con la IP del cliente remoto | [`ev_servidor_07_origen_tailscale.png`](docs/evidencias/ev_servidor_07_origen_tailscale.png) |

Registro de decisiones técnicas: [`docs/decisiones.md`](docs/decisiones.md).

### Fase 3: Diseño de la solución (POO)

Documento principal: [`docs/Fase3_POO_Grupo11.pdf`](docs/Fase3_POO_Grupo11.pdf) · Seguridad: [`docs/Fase3_Seguridad_Grupo11.pdf`](docs/Fase3_Seguridad_Grupo11.pdf)

| Diagrama | Imagen (PNG) | Fuente editable |
|---|---|---|
| Arquitectura | [01_arquitectura.png](docs/uml/01_arquitectura.png) | [01_arquitectura.puml](docs/uml/01_arquitectura.puml) |
| Componentes | [02_componentes.png](docs/uml/02_componentes.png) | [02_componentes.puml](docs/uml/02_componentes.puml) |
| Clases (vista general) | [03_clases_general.png](docs/uml/03_clases_general.png) | [03_clases_general.drawio](docs/uml/03_clases_general.drawio) |
| Clases del cliente | [04_clases_cliente.png](docs/uml/04_clases_cliente.png) | [04_clases_cliente.drawio](docs/uml/04_clases_cliente.drawio) |
| Modelo compartido | [05_clases_modelo.png](docs/uml/05_clases_modelo.png) | [05_clases_modelo.drawio](docs/uml/05_clases_modelo.drawio) |
| Clases del servidor | [06_clases_servidor.png](docs/uml/06_clases_servidor.png) | [06_clases_servidor.drawio](docs/uml/06_clases_servidor.drawio) |
| Autenticación, almacén, registro y validación | [07_clases_servicios.png](docs/uml/07_clases_servicios.png) | [07_clases_servicios.drawio](docs/uml/07_clases_servicios.drawio) |
| Secuencia: inicio de sesión | [08_secuencia_login.png](docs/uml/08_secuencia_login.png) | [08_secuencia_login.puml](docs/uml/08_secuencia_login.puml) |
| Secuencia: operación protegida | [09_secuencia_operacion_protegida.png](docs/uml/09_secuencia_operacion_protegida.png) | [09_secuencia_operacion_protegida.puml](docs/uml/09_secuencia_operacion_protegida.puml) |

### Fase 2: Análisis de requisitos (POO)

Documento: [`docs/Fase2_POO_Grupo11.pdf`](docs/Fase2_POO_Grupo11.pdf). Contiene el objetivo de la aplicación, los actores, el alcance, la tabla de requisitos, los casos de uso, la matriz de trazabilidad y la declaración de uso de IA.

- Diagrama de clases UML: [`04_Diagrama_UML_Clases_Fase2.pdf`](docs/04_Diagrama_UML_Clases_Fase2.pdf) (fuente: [`chat_empresarial.puml`](docs/uml/chat_empresarial.puml))
- Diagrama de casos de uso: [`05_Diagrama_Casos_de_Uso.png`](docs/05_Diagrama_Casos_de_Uso.png)

### Fase 1: Contexto, planificación y organización

| Entregable | Archivo |
|---|---|
| Documento de contexto y selección del sistema | [`01_Contexto_y_Seleccion_del_Sistema.pdf`](docs/01_Contexto_y_Seleccion_del_Sistema.pdf) |
| Matriz de actores, roles y responsabilidades | [`02_Matriz_Actores_Roles_Responsabilidades.pdf`](docs/02_Matriz_Actores_Roles_Responsabilidades.pdf) |
| Contrato de comunicación del equipo | [`03_Contrato_de_Comunicacion.pdf`](docs/03_Contrato_de_Comunicacion.pdf) |
| Diagrama de clases UML inicial | [`04_Diagrama_UML_Clases.png`](docs/04_Diagrama_UML_Clases.png) |
| Tablero de seguimiento | https://github.com/users/Snto666/projects/1 |
