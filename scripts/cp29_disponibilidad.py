"""CP-29 / RNF-02: verificación cada 5 s del servidor de chat y de FastAPI durante DURACION_S (3600 = 60 min).
Servidor Go: POST /api/login sin datos debe responder 400 (está vivo). FastAPI: el mismo login con usuario
inexistente pasa por FastAPI -> 401 o 423 (vivo); 503 = FastAPI caído. Genera resultados_cp29.csv."""
import os, time, csv, httpx
from datetime import datetime, timezone
URL = os.environ.get("SERVIDOR_URL", "https://127.0.0.1:8080"); CA = os.environ.get("SERVIDOR_CA", "certs/go.pem")
DUR = int(os.environ.get("DURACION_S", "3600"))
cli = httpx.Client(base_url=URL, verify=CA, timeout=5)
filas, ok_go, ok_fa, n = [], 0, 0, 0
fin = time.time() + DUR
while time.time() < fin:
    t0 = time.time(); n += 1
    try: go = cli.post("/api/login", json={"usuario": "", "contrasena": ""}).status_code == 400
    except Exception: go = False
    try: fa = cli.post("/api/login", json={"usuario": "sonda.cp29", "contrasena": "sonda-no-valida"}).status_code in (401, 423)
    except Exception: fa = False
    ok_go += go; ok_fa += fa
    filas.append([datetime.now(timezone.utc).isoformat(), "CP-29", "verificacion", round((time.time()-t0)*1000, 1), f"go={'OK' if go else 'CAIDO'} fastapi={'OK' if fa else 'CAIDO'}"])
    time.sleep(max(0, 5 - (time.time() - t0)))
print(f"CP-29: {n} verificaciones; servidor Go {ok_go/n*100:.2f} %; FastAPI {ok_fa/n*100:.2f} %")
with open("resultados_cp29.csv", "w", newline="") as f:
    w = csv.writer(f); w.writerow(["marca_tiempo","prueba","tipo","duracion_ms","resultado"]); w.writerows(filas)
