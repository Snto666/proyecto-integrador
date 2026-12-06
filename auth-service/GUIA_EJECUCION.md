# Guía de ejecución y captura de evidencias (Fase 3 – Seguridad)

Funciona igual en GitHub Codespaces, VS Code o GoLand (terminal integrada). Python 3.10 o superior.
Todos los comandos se ejecutan dentro de la carpeta `auth-service/`.

## A. Preparación (una sola vez)
```bash
cd auth-service
python3 -m venv .venv && . .venv/bin/activate      # en Windows: .venv\Scripts\activate
pip install -r requirements.txt
cp .env.example .env
```
Edite `.env` y cambie SERVICE_KEY por una clave larga inventada (no la comparta ni la suba a Git):
```bash
python3 -c "import secrets;print(secrets.token_urlsafe(32))"   # copie el resultado en SERVICE_KEY=
sh scripts/generar_certificado.sh                               # certificado de laboratorio (C-01)
```

## B. Evidencia 1 — pruebas automáticas (captura la terminal completa)
```bash
python3 -m pytest -v
```
Debe terminar con `15 passed`.

## C. Evidencia 2 — servicio en vivo por HTTPS
Terminal 1 (déjela abierta, es el servidor):
```bash
sh scripts/iniciar_servidor.sh
```
Terminal 2 (mismo entorno virtual: `. .venv/bin/activate`):
```bash
python3 -W ignore -m scripts.evidencias_vivo      # CAPTURA: la salida completa (17 pruebas)
python3 -W ignore -m scripts.mostrar_hashes       # CAPTURA: cómo se guardan contraseñas y tokens
tail -n 15 logs/eventos.log                       # CAPTURA: registros de eventos
```
Genera además `resultados_vivo.csv` (envíemelo junto con las capturas).

## D. Evidencia 3 — secretos y Git
```bash
cd ..                                  # raíz del repositorio
sh auth-service/scripts/buscar_secretos.sh
git status                             # CAPTURA: .env, certs/ y *.db NO aparecen
```

## E. Qué me envían para armar el informe (Word)
1. Texto de cada salida (copiar y pegar) o las capturas: B, C (las 3 salidas) y D.
2. `resultados_vivo.csv`.
3. El enlace del repositorio con `auth-service/` subido.
4. Quién ejecutó cada parte (para la tabla de contribuciones).
Si algo falla, péguenme el error tal cual.

## Reglas
- No suban `.env`, `certs/`, `*.db` ni `logs/` (ya están en `.gitignore`).
- Las contraseñas de prueba se generan al azar y no se imprimen.

---

# Cierre de pendientes de la Fase 3 (puntos 5 y 6)

Todo dentro de `auth-service/`, con el entorno virtual activo. Son 4 comandos y unos 8 minutos.

## F1. Pruebas automáticas nuevas (PS-19, PS-20, PS-20b, PS-21)
```bash
python3 -m pytest -v        # ahora deben salir 19 passed
```
**Qué prueban:** (PS-19) el servicio solo acepta llamadas de las IP de `ORIGENES_PERMITIDOS`, por ejemplo la del servidor de chat; (PS-20) el servidor de chat puede pasar la IP real del empleado en la cabecera `X-Origen-Cliente`, y así los registros y los límites se cuentan por empleado y no por la IP del servidor; (PS-20b) esa cabecera no sirve para falsear el origen desde otro equipo.
(PS-21) buscar un usuario funciona solo con la clave de servicio, sin sesión, como define el contrato de POO, y devuelve solo identificador y nombre.
**Por qué:** en la red real todas las llamadas llegarán desde 10.10.0.194; sin esto el límite de peticiones habría frenado a todos los empleados a la vez.

## F2. Calibrar Argon2id (pendiente 6)
```bash
python3 -W ignore -m scripts.calibrar_argon2
```
Captura la salida. Mide cuánto tarda en crear y verificar un hash (objetivo: cerca de 0,2 s).

## F3. Medir el inicio de sesión completo (RNF-01: promedio ≤ 1 s)
Terminal 1 (servidor, con límite más alto para que la medición no choque con C-13):
```bash
LIMITE_LOGIN_POR_MIN=100 sh scripts/iniciar_servidor.sh
```
Terminal 2:
```bash
python3 -W ignore -m scripts.medir_login
```
Captura la salida. Genera `resultados_login.csv`. Apague el servidor con Ctrl + C.

## F4. Expiración con tiempo real (15 min y 8 h, con valores cortos; dura unos 4 minutos)
Terminal 1:
```bash
INACTIVIDAD_MINUTOS=1 SESION_MAX_HORAS=0.03 LIMITE_LOGIN_POR_MIN=100 sh scripts/iniciar_servidor.sh
```
Terminal 2:
```bash
INACTIVIDAD_MINUTOS=1 SESION_MAX_HORAS=0.03 python3 -W ignore -m scripts.probar_expiracion_real
```
Captura la salida. Genera `resultados_expiracion.csv`. La lógica es idéntica con 15 min y 8 h; solo cambian los números (se ven en la primera línea de la salida).

## F5. Subir al repositorio
```bash
git add auth-service
git commit -m "Agrega origen permitido, origen del cliente y scripts de calibración y expiración real"
git push
```
No suba `.env`, `certs/`, `*.db` ni `logs/`.
