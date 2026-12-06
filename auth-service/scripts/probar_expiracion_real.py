"""Prueba la expiración de sesiones con tiempo REAL (sin adelantar el reloj de la base de datos).
Para no esperar 15 min y 8 h, se arranca el servidor con valores cortos (en .env o exportándolos
en las DOS terminales) y la prueba se ajusta sola a esos valores. Ejemplo (dura unos 4 minutos):
    INACTIVIDAD_MINUTOS=1 SESION_MAX_HORAS=0.03 LIMITE_LOGIN_POR_MIN=100 sh scripts/iniciar_servidor.sh
    INACTIVIDAD_MINUTOS=1 SESION_MAX_HORAS=0.03 python3 -W ignore -m scripts.probar_expiracion_real
La lógica es la misma que con 15 min y 8 h: solo cambian los números."""
import csv, secrets, time
import httpx
from app.config import cfg
from app.db import init_db
from app.servicio import crear_usuario

c = cfg()
inact, maxs = c.inactividad_min * 60, c.sesion_max_h * 3600
print(f"Valores en uso: inactividad = {inact:.0f} s, duración máxima = {maxs:.0f} s")
if inact >= maxs:
    raise SystemExit("La inactividad debe ser menor que la duración máxima para esta prueba.")
init_db()
nombre, clave = f"expira_{secrets.token_hex(2)}", "Lab-" + secrets.token_urlsafe(12)
crear_usuario(nombre, clave, "empleado", "instalacion-local")
cli = httpx.Client(base_url="https://localhost:8443", verify="certs/servidor.pem",
                   headers={"X-Service-Key": c.service_key}, timeout=10)
def login(): return cli.post("/auth/login", json={"usuario": nombre, "contrasena": clave}).json()["token"]
def validar(t): return cli.post("/auth/validar", json={"token": t}).status_code
filas = []
def reg(id_, desc, esperado, obtenido, ok):
    filas.append((id_, desc, esperado, obtenido, "PASA" if ok else "FALLA"))
    print(f"[{'PASA ' if ok else 'FALLA'}] {id_} {desc}\n          esperado: {esperado}\n          obtenido: {obtenido}")

# A) Inactividad: sin usar la sesión, debe vencer
t = login(); antes = validar(t)
print(f"... esperando {inact + 10:.0f} s sin usar la sesión")
time.sleep(inact + 10)
despues = validar(t)
reg("PS-08c", f"Vencimiento por inactividad real ({inact:.0f} s sin usar)", "200 al inicio y 401 después de la espera",
    f"{antes} al inicio y {despues} tras {inact + 10:.0f} s", antes == 200 and despues == 401)

# B) Duración máxima: aunque se use la sesión, debe vencer al llegar al máximo
t = login(); inicio = time.time(); paso = max(1.0, inact / 2); ultimo_ok = None; primer_401 = None
print(f"... usando la sesión cada {paso:.0f} s hasta pasar de {maxs:.0f} s")
while time.time() - inicio < maxs + paso + 5:
    time.sleep(paso)
    est, seg = validar(t), time.time() - inicio
    if est == 200: ultimo_ok = seg
    elif primer_401 is None: primer_401 = seg; break
ok = primer_401 is not None and primer_401 >= maxs - 1 and (ultimo_ok or 0) < maxs + 1
reg("PS-08d", f"Vencimiento por duración máxima real ({maxs:.0f} s, aun usando la sesión)",
    f"200 mientras dure menos de {maxs:.0f} s y 401 al superarlo",
    f"último 200 a los {ultimo_ok:.0f} s; primer 401 a los {primer_401:.0f} s" if primer_401 else "nunca venció", ok)
with open("resultados_expiracion.csv", "w", newline="", encoding="utf-8") as f:
    w = csv.writer(f); w.writerow(["id", "prueba", "esperado", "obtenido", "resultado"]); w.writerows(filas)
print(f"\nRESUMEN: {sum(1 for x in filas if x[4]=='PASA')} de {len(filas)} PASAN. Guardado en resultados_expiracion.csv")
