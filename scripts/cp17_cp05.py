"""CP-17 (sesión vencida por inactividad) y CP-05 (fin del bloqueo tras 5 min) contra el servidor Go.
Uso: INACTIVIDAD_MIN=1 python3 cp17_cp05.py   (FastAPI arrancado con INACTIVIDAD_MINUTOS igual)"""
import os, time, httpx
URL = os.environ.get("SERVIDOR_URL", "https://127.0.0.1:8080"); CA = os.environ.get("SERVIDOR_CA", "certs/go.pem")
C = os.environ["PRUEBA_CLAVE"]; esperar = float(os.environ.get("INACTIVIDAD_MIN", "1")) * 60 + 10
cli = httpx.Client(base_url=URL, verify=CA, timeout=10)
r = cli.post("/api/login", json={"usuario": "carlos.m", "contrasena": C}); tok = r.json()["token"]
h = {"Authorization": "Bearer " + tok}
print("CP-17 antes de la espera:", cli.get("/api/historial", params={"con": "empleado1"}, headers=h).status_code)
print(f"CP-17 esperando {esperar:.0f} s sin actividad..."); time.sleep(esperar)
cs = [cli.get("/api/historial", params={"con": "empleado1"}, headers=h) for _ in range(10)]
print(f"CP-17 después: {sum(1 for x in cs if x.status_code == 401)}/10 con 401 «{cs[0].json().get('error')}»")
if os.environ.get("CP05_DESBLOQUEO"):
    r = cli.post("/api/login", json={"usuario": "empleado2", "contrasena": C})
    print(f"CP-05 login de empleado2 después del bloqueo ({time.strftime('%H:%M:%S')}): {r.status_code}")
