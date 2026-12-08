# CP-30 / RNF-04: instalación siguiendo solo el README (secciones 3.1 a 3.3), 2026-12-08 02:10 UTC
# Copia limpia del repositorio (main c83d7a7 + correcciones de Fase 4), entorno virtual de Python nuevo y caché de módulos de Go vacía.
# El script ejecuta los mismos comandos del README en orden; no incluye el tiempo de una persona leyendo y copiando.

$ sh instalar.sh
[3.1] certificados
[3.2] FastAPI
[3.3] servidor Go
Listo: 2026/12/08 02:10:01 Servidor de chat escuchando en https://127.0.0.1:8080 (TLS 1.2+)
Comprobación: login con clave incorrecta -> HTTP 401 (401 = el servidor Go llega a FastAPI)
Tiempo total de los comandos: 31 s

--- instalar.sh ---
#!/bin/sh
# Ejecuta, en orden, los comandos de las secciones 3.1 a 3.3 del README en una copia limpia.
set -e
export PATH=$PATH:/usr/local/go/bin GOMODCACHE=/tmp/inst/gomod GOCACHE=/tmp/inst/gocache
cd /tmp/inst/repo
T0=$(date +%s)
echo "[3.1] certificados"; sh scripts/certificados_red.sh >/dev/null 2>&1
echo "[3.2] FastAPI"; cd auth-service
python3 -m venv .venv && . .venv/bin/activate
pip install -q -r requirements.txt
cp .env.example .env
K=$(python3 -c "import secrets;print(secrets.token_urlsafe(32))"); sed -i "s|^SERVICE_KEY=.*|SERVICE_KEY=$K|" .env
mkdir -p certs && cp ../certs/fastapi.pem certs/servidor.pem && cp ../certs/fastapi.key certs/servidor.key
ADMIN_PASSWORD=$(python3 -c "import secrets;print(secrets.token_urlsafe(16))") python3 -m app.crear_admin admin_demo >/dev/null
(sh scripts/iniciar_servidor.sh > /tmp/inst/fastapi.log 2>&1 &)
cd ../app-go
echo "[3.3] servidor Go"
cp .env.example .env
mkdir -p certs && cp ../certs/go.pem ../certs/go.key ../certs/fastapi.pem certs/
A=$(openssl rand -base64 32); sed -i "s|^MENSAJES_CLAVE_AES=.*|MENSAJES_CLAVE_AES=$A|; s|^SERVICE_KEY=.*|SERVICE_KEY=$K|; s|^SERVIDOR_DIRECCION=.*|SERVIDOR_DIRECCION=127.0.0.1:8080|; s|^FASTAPI_URL=.*|FASTAPI_URL=https://127.0.0.1:8443|" .env
set -a; . ./.env; set +a
(go run ./cmd/servidor > /tmp/inst/go.log 2>&1 &)
until grep -q "escuchando" /tmp/inst/go.log 2>/dev/null; do sleep 1; done
until grep -q "startup complete" /tmp/inst/fastapi.log 2>/dev/null; do sleep 1; done
T1=$(date +%s)
echo "Listo: $(tail -1 /tmp/inst/go.log)"
code=$(curl -s -o /dev/null -w "%{http_code}" --cacert certs/go.pem https://127.0.0.1:8080/api/login -H "Content-Type: application/json" -d '{"usuario":"admin_demo","contrasena":"incorrecta-123"}')
echo "Comprobación: login con clave incorrecta -> HTTP $code (401 = el servidor Go llega a FastAPI)"
echo "Tiempo total de los comandos: $((T1-T0)) s"
