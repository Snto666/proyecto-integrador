"""CP-32 / RNF-06: 20 clientes simultáneos, 1 mensaje por segundo cada uno, durante DURACION_S segundos (300 = 5 min).
Mide mensajes aceptados (201) frente a filas nuevas en la base SQLite del servidor (MENSAJES_DB) y el percentil 95
del envío. Se cuenta en la base y no en el historial porque el historial devuelve solo los últimos 50 (CP-13).
Se ejecuta en el equipo del servidor, sin otros envíos durante la prueba.
Usuarios ficticios cliente01..cliente20 con la contraseña PRUEBA_CLAVE; cada uno envía a ana.lopez."""
import os, time, threading, statistics, csv, sqlite3, httpx
from datetime import datetime, timezone
URL = os.environ.get("SERVIDOR_URL", "https://127.0.0.1:8080"); CA = os.environ.get("SERVIDOR_CA", "certs/go.pem")
C = os.environ["PRUEBA_CLAVE"]; DUR = int(os.environ.get("DURACION_S", "300"))
DB = os.environ.get("MENSAJES_DB", "datos/mensajes.db")
def filas_en_base():
    con = sqlite3.connect(DB, timeout=10)
    try: return con.execute("SELECT COUNT(*) FROM mensajes").fetchone()[0]
    finally: con.close()
lat, ok, fallos, lock = [], [0], {}, threading.Lock()
filas = []
def cliente(n):
    cli = httpx.Client(base_url=URL, verify=CA, timeout=10)
    u = f"cliente{n:02d}"
    tok = cli.post("/api/login", json={"usuario": u, "contrasena": C}).json()["token"]
    h = {"Authorization": "Bearer " + tok}
    fin = time.time() + DUR; enviados = 0
    while time.time() < fin:
        t0 = time.perf_counter()
        r = cli.post("/api/mensajes", json={"para": "ana.lopez", "contenido": f"{u} carga {enviados}"}, headers=h)
        dt = time.perf_counter() - t0
        with lock:
            lat.append(dt); filas.append([datetime.now(timezone.utc).isoformat(), "CP-32", "envio", round(dt*1000,1), "OK" if r.status_code == 201 else f"FALLA {r.status_code}"])
            if r.status_code == 201: ok[0] += 1; enviados += 1
            else: fallos[r.status_code] = fallos.get(r.status_code, 0) + 1
        time.sleep(max(0, 1 - dt))
    with lock: filas.append([datetime.now(timezone.utc).isoformat(), "CP-32", "conteo", "", f"{u} aceptados={enviados}"])
antes = filas_en_base()
hs = [threading.Thread(target=cliente, args=(i,)) for i in range(1, 21)]
t = time.time(); [h.start() for h in hs]; [h.join() for h in hs]
guardados = filas_en_base() - antes
p95 = sorted(lat)[int(len(lat)*0.95)-1]*1000
print(f"CP-32: {len(hs)} clientes, {time.time()-t:.0f} s, aceptados {ok[0]}, rechazos {fallos or 0}, filas nuevas en la base {guardados}, perdidos {ok[0] - guardados}, p95 envío {p95:.0f} ms, promedio {statistics.mean(lat)*1000:.0f} ms")
with open("resultados_cp32.csv", "w", newline="") as f:
    w = csv.writer(f); w.writerow(["marca_tiempo","prueba","tipo","duracion_ms","resultado"]); w.writerows(filas)
