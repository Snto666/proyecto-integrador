"""CP-29 / RNF-02 (versión 2): disponibilidad del servidor Go y de FastAPI durante 60 minutos,
con una verificación cada 5 s, guardando el CÓDIGO HTTP real de cada respuesta.

Qué se mide en cada verificación:
  1. Servidor Go:  POST /api/login con campos vacíos  -> 400 = vivo (no pasa por FastAPI).
  2. FastAPI a través del servidor Go: POST /api/login con un usuario de sonda que no existe
     -> 401 o 423 = FastAPI respondió; 503 = el servidor Go no pudo hablar con FastAPI.
  3. (Opcional) FastAPI directo, solo en el equipo del servidor: POST /auth/validar con un token
     inventado y sin clave de servicio -> cualquier código menor que 500 = vivo.
     Se activa con FASTAPI_URL y FASTAPI_CA.

Variables de entorno:
  SERVIDOR_URL  https://127.0.0.1:8080     SERVIDOR_CA  certs/go.pem
  FASTAPI_URL   (vacío = no se mide)       FASTAPI_CA   certs/fastapi.pem
  DURACION_S    3600                       INTERVALO_S  5

Uso:  python cp29_disponibilidad_v2.py      (Ctrl+C corta y guarda lo medido hasta ese momento)
Salida: resultados_cp29_v2.csv (una fila por verificación) y resumen_cp29_v2.txt (porcentajes
e interrupciones con hora de inicio y de fin). Solo usa la biblioteca estándar de Python.
"""
import csv
import http.client
import json
import os
import ssl
import time
import urllib.parse
from datetime import datetime, timezone

URL = os.environ.get("SERVIDOR_URL", "https://127.0.0.1:8080")
CA = os.environ.get("SERVIDOR_CA", os.path.join("certs", "go.pem"))
FA_URL = os.environ.get("FASTAPI_URL", "")
FA_CA = os.environ.get("FASTAPI_CA", os.path.join("certs", "fastapi.pem"))
DUR = int(os.environ.get("DURACION_S", "3600"))
INTERVALO = float(os.environ.get("INTERVALO_S", "5"))


def ctx_para(ca):
    c = ssl.create_default_context(cafile=ca)
    c.minimum_version = ssl.TLSVersion.TLSv1_2
    return c


def sondear(base, ctx, ruta, cuerpo):
    """Devuelve (código, ms, error). Código 0 = no hubo respuesta HTTP."""
    u = urllib.parse.urlparse(base)
    t = time.perf_counter()
    try:
        c = http.client.HTTPSConnection(u.hostname, u.port or 443, context=ctx, timeout=5)
        c.request("POST", ruta, body=json.dumps(cuerpo).encode(), headers={"Content-Type": "application/json"})
        r = c.getresponse()
        texto = r.read()[:200]
        c.close()
        err = ""
        try:
            err = json.loads(texto).get("error", "") if texto else ""
        except (ValueError, AttributeError):
            pass
        return r.status, (time.perf_counter() - t) * 1000, err
    except (OSError, http.client.HTTPException) as e:
        return 0, (time.perf_counter() - t) * 1000, type(e).__name__


def ahora():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def interrupciones(filas, col):
    """Lista de (inicio, fin, n verificaciones) donde la columna 'col' estuvo caída."""
    res, ini, n = [], None, 0
    for f in filas:
        if not f[col]:
            ini = ini or f["hora"]
            n += 1
        elif ini:
            res.append((ini, f["hora"], n))
            ini, n = None, 0
    if ini:
        res.append((ini, "fin de la prueba", n))
    return res


def main():
    ctx_go = ctx_para(CA)
    ctx_fa = ctx_para(FA_CA) if FA_URL else None
    filas = []
    print(f"CP-29 v2 | servidor {URL} | FastAPI directo: {FA_URL or 'no se mide'} | {DUR} s | inicio {ahora()}")
    fin = time.time() + DUR
    try:
        while time.time() < fin:
            t0 = time.time()
            go_cod, go_ms, go_err = sondear(URL, ctx_go, "/api/login", {"usuario": "", "contrasena": ""})
            fa_cod, fa_ms, fa_err = sondear(URL, ctx_go, "/api/login",
                                            {"usuario": "sonda.cp29", "contrasena": "sonda-no-valida-cp29"})
            fila = {"hora": ahora(), "go_codigo": go_cod, "go_ms": round(go_ms, 1),
                    "fastapi_via_go_codigo": fa_cod, "fastapi_via_go_ms": round(fa_ms, 1),
                    "fastapi_via_go_error": fa_err, "fastapi_directo_codigo": "", "fastapi_directo_ms": ""}
            fila["go_ok"] = go_cod == 400
            fila["fa_ok"] = fa_cod in (401, 423)
            if ctx_fa:
                d_cod, d_ms, _ = sondear(FA_URL, ctx_fa, "/auth/validar", {"token": "sonda-cp29"})
                fila["fastapi_directo_codigo"], fila["fastapi_directo_ms"] = d_cod, round(d_ms, 1)
                fila["fd_ok"] = 0 < d_cod < 500
            filas.append(fila)
            if len(filas) % 12 == 0 or not (fila["go_ok"] and fila["fa_ok"]):
                print(f"{fila['hora']} n={len(filas)} go={go_cod} fastapi(vía Go)={fa_cod} {fa_err}"
                      + (f" fastapi(directo)={fila['fastapi_directo_codigo']}" if ctx_fa else ""), flush=True)
            time.sleep(max(0, INTERVALO - (time.time() - t0)))
    except KeyboardInterrupt:
        print("\nCortado con Ctrl+C: se guarda lo medido.")
    if not filas:
        return
    columnas = ["hora", "go_codigo", "go_ms", "fastapi_via_go_codigo", "fastapi_via_go_ms",
                "fastapi_via_go_error", "fastapi_directo_codigo", "fastapi_directo_ms"]
    with open("resultados_cp29_v2.csv", "w", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        w.writerow(columnas)
        for fl in filas:
            w.writerow([fl[c] for c in columnas])
    n = len(filas)
    lineas = [f"CP-29 v2 | servidor {URL} | {filas[0]['hora']} a {filas[-1]['hora']} | {n} verificaciones"]
    objetivos = [("Servidor Go", "go_ok"), ("FastAPI a través del servidor Go", "fa_ok")]
    if ctx_fa:
        objetivos.append(("FastAPI directo", "fd_ok"))
    for nombre, col in objetivos:
        ok = sum(1 for f in filas if f[col])
        pct = ok / n * 100
        lineas.append(f"{nombre}: {ok}/{n} = {pct:.2f} % ({'cumple' if pct >= 99 else 'NO cumple'} RNF-02, umbral 99 %)")
        for ini, fin_, k in interrupciones(filas, col):
            lineas.append(f"   interrupción: {ini} -> {fin_} ({k} verificaciones)")
    codigos = {}
    for f in filas:
        codigos[f["fastapi_via_go_codigo"]] = codigos.get(f["fastapi_via_go_codigo"], 0) + 1
    lineas.append(f"Códigos de la sonda de FastAPI (vía Go): {dict(sorted(codigos.items()))}")
    with open("resumen_cp29_v2.txt", "w", encoding="utf-8") as f:
        f.write("\n".join(lineas) + "\n")
    print("\n".join(lineas))
    print("Guardado: resultados_cp29_v2.csv y resumen_cp29_v2.txt")


if __name__ == "__main__":
    main()
