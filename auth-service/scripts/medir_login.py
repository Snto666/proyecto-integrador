"""Mide el tiempo del inicio de sesión completo por HTTPS (RNF-01: promedio <= 1 s con 30 intentos).
Requiere el servidor en marcha. Para no chocar con el límite de peticiones (C-13), arranque el servidor con:
    LIMITE_LOGIN_POR_MIN=100 sh scripts/iniciar_servidor.sh
Uso:  python3 -W ignore -m scripts.medir_login"""
import csv, secrets, statistics, time
import httpx
from app.config import cfg
from app.db import init_db
from app.servicio import crear_usuario

N = 30
init_db()
nombre, clave = f"medicion_{secrets.token_hex(2)}", "Lab-" + secrets.token_urlsafe(12)
crear_usuario(nombre, clave, "empleado", "instalacion-local")
cli = httpx.Client(base_url="https://localhost:8443", verify="certs/servidor.pem",
                   headers={"X-Service-Key": cfg().service_key}, timeout=10)
tiempos, errores = [], 0
for _ in range(N):
    t = time.perf_counter()
    r = cli.post("/auth/login", json={"usuario": nombre, "contrasena": clave})
    dt = time.perf_counter() - t
    if r.status_code == 200: tiempos.append(dt)
    else: errores += 1
if not tiempos:
    raise SystemExit("Ningún inicio de sesión funcionó (¿límite de peticiones o servidor apagado?)")
tiempos.sort()
prom, p95 = statistics.mean(tiempos), tiempos[int(len(tiempos) * 0.95) - 1]
print(f"Inicios de sesión correctos: {len(tiempos)} de {N} (errores: {errores})")
print(f"Promedio: {prom*1000:.0f} ms | percentil 95: {p95*1000:.0f} ms | máximo: {max(tiempos)*1000:.0f} ms")
ok = prom <= 1.0 and errores == 0
print(f"RNF-01 (promedio <= 1000 ms): {'PASA' if ok else 'FALLA'}")
with open("resultados_login.csv", "w", newline="") as f:
    w = csv.writer(f); w.writerow(["n", "ms"]); w.writerows((i + 1, round(t * 1000, 1)) for i, t in enumerate(tiempos))
