"""Pruebas de la Fase 4 (plan CP-01..CP-33 de la Fase 3) contra el servidor Go por HTTPS.
Se ejecuta desde el equipo CLIENTE (otro equipo, no localhost en la entrega real).

Variables de entorno:
  SERVIDOR_URL   https://10.10.0.194:8080       (dirección del servidor Go)
  SERVIDOR_CA    certs/go.pem                    (certificado del servidor Go)
  PRUEBA_CLAVE   contraseña de los usuarios ficticios empleado1, ana.lopez, carlos.m, empleado2
  ADMIN_USUARIO  admin1 (opcional)   ADMIN_CLAVE  contraseña de admin1
Uso:
  python3 pruebas_fase4.py               -> pruebas con FastAPI encendido (CP-02..CP-28, CP-30 aparte)
  python3 pruebas_fase4.py caido         -> después de APAGAR FastAPI: CP-06 y CP-23
Las contraseñas y los tokens nunca se imprimen. Genera resultados_fase4.csv.
"""
import csv, json, os, statistics, sys, time, ssl, socket
from datetime import datetime, timezone
import httpx

URL = os.environ.get("SERVIDOR_URL", "https://127.0.0.1:8080").rstrip("/")
CA = os.environ.get("SERVIDOR_CA", "certs/go.pem")
CLAVE = os.environ["PRUEBA_CLAVE"]
ADMIN = os.environ.get("ADMIN_USUARIO", "admin1")
ADMIN_CLAVE = os.environ.get("ADMIN_CLAVE", CLAVE)
TOKFILE = ".token_cp23.tmp"
cli = httpx.Client(base_url=URL, verify=CA, timeout=10)
filas, resumen = [], []

def ahora():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")

def med(prueba, tipo, seg, ok):
    filas.append([ahora(), prueba, tipo, round(seg * 1000, 1), "OK" if ok else "FALLA"])

def rep(cp, obtenido, paso):
    resumen.append((cp, obtenido, "Sí" if paso else "No"))
    print(f"{cp:6} | {'PASA ' if paso else 'FALLA'} | {obtenido}", flush=True)

def req(metodo, ruta, token=None, **kw):
    h = kw.pop("headers", {})
    if token:
        h["Authorization"] = "Bearer " + token
    t = time.perf_counter()
    r = cli.request(metodo, ruta, headers=h, **kw)
    return r, time.perf_counter() - t

def err(r):
    try:
        return r.json().get("error", "")
    except Exception:
        return r.text[:60]

def canal_en_vivo(token, accion, espera=5):
    """Abre GET /api/vivo como WebSocket sobre TLS, ejecuta accion() y lee el primer mensaje."""
    import base64, urllib.parse
    u = urllib.parse.urlparse(URL)
    ctx = ssl.create_default_context(cafile=CA)
    crudo = socket.create_connection((u.hostname, u.port or 443), timeout=espera)
    s = ctx.wrap_socket(crudo, server_hostname=u.hostname)
    clave = base64.b64encode(os.urandom(16)).decode()
    s.sendall((f"GET /api/vivo HTTP/1.1\r\nHost: {u.netloc}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
               f"Sec-WebSocket-Key: {clave}\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer {token}\r\n\r\n").encode())
    cab = b""
    while b"\r\n\r\n" not in cab:
        trozo = s.recv(1024)
        if not trozo:
            break
        cab += trozo
    codigo = int(cab.split(b" ")[1]) if cab else 0
    if codigo != 101:
        s.close()
        return codigo, None, 0
    resto = cab.split(b"\r\n\r\n", 1)[1]
    t = time.perf_counter()
    accion()
    def leer(n):
        nonlocal resto
        while len(resto) < n:
            resto += s.recv(4096)
        d, resto = resto[:n], resto[n:]
        return d
    try:
        while True:
            b0, b1 = leer(2)
            largo = b1 & 0x7F
            if largo == 126:
                largo = int.from_bytes(leer(2), "big")
            elif largo == 127:
                largo = int.from_bytes(leer(8), "big")
            datos = leer(largo)
            if b0 & 0x0F == 1:
                dt = time.perf_counter() - t
                return codigo, json.loads(datos).get("contenido"), dt
    except (socket.timeout, OSError):
        return codigo, None, 0
    finally:
        s.close()

def login(u, c=CLAVE):
    r, dt = req("POST", "/api/login", json={"usuario": u, "contrasena": c})
    return (r.json()["token"] if r.status_code == 200 else None), r, dt

def historial(tok, con):
    r, dt = req("GET", "/api/historial", tok, params={"con": con})
    return (r.json() if r.status_code == 200 else None), r, dt


def ultimo_id(tok, con):
    """Mayor id visible en el historial. Se usa en lugar de contar mensajes porque el historial
    devuelve como máximo los últimos 50 (CP-13): un mensaje nuevo siempre tiene un id mayor."""
    lista = historial(tok, con)[0]
    return max((m.get("id", 0) for m in lista), default=0)

def nuevos(tok, con, desde):
    return sum(1 for m in historial(tok, con)[0] if m.get("id", 0) > desde)

def enviar(tok, para, texto):
    return req("POST", "/api/mensajes", tok, json={"para": para, "contenido": texto})

def modo_normal():
    print(f"Servidor: {URL}  | inicio {ahora()}")
    # CP-01 (variante de la API: 3 inicios de sesión + envío)
    cods = []
    for _ in range(3):
        tok, r, _ = login("empleado1"); cods.append(r.status_code)
        if tok:
            r2, _ = enviar(tok, "ana.lopez", "CP-01 prueba"); cods.append(r2.status_code)
    rep("CP-01", f"códigos {cods} (3 logins + 3 envíos)", cods == [200, 201] * 3)
    t1, _, _ = login("empleado1"); ta, _, _ = login("ana.lopez"); tc, _, _ = login("carlos.m")
    with open(TOKFILE, "w") as f:
        f.write(t1)
    # CP-02 / CP-03
    r2, _ = req("POST", "/api/login", json={"usuario": "empleado1", "contrasena": "incorrecta-xx"})
    r3, _ = req("POST", "/api/login", json={"usuario": "noexiste.cp03", "contrasena": "incorrecta-xx"})
    rep("CP-02", f"{r2.status_code} «{err(r2)}»", r2.status_code == 401 and err(r2) == "Credenciales inválidas")
    a, b = [], []
    # 10 intentos con cuentas existentes repartidos para no provocar el bloqueo de 5 fallos (CP-05)
    existentes = os.environ.get("CP03_USUARIOS", "ana.lopez,carlos.m,admin1").split(",")
    for i in range(10):
        _, d = req("POST", "/api/login", json={"usuario": existentes[i % len(existentes)], "contrasena": "incorrecta-xx"}); a.append(d)
        _, d = req("POST", "/api/login", json={"usuario": f"noexiste{i}.cp03", "contrasena": "incorrecta-xx"}); b.append(d)
    for u in existentes:
        login(u, ADMIN_CLAVE if u == ADMIN else CLAVE)  # reinicia el contador de fallos
    dif = abs(statistics.mean(a) - statistics.mean(b)) * 1000
    rep("CP-03", f"{r3.status_code} «{err(r3)}»; diferencia de tiempo promedio {dif:.0f} ms (10+10 intentos)",
        r3.status_code == 401 and err(r3) == err(r2) and dif < 100)
    # CP-04 (petición directa)
    cs = []
    for cuerpo in ({"usuario": "", "contrasena": ""}, {"usuario": "empleado1", "contrasena": ""},
                   {"usuario": "", "contrasena": "x"}, {"usuario": "emp<script>", "contrasena": "x"}):
        r, _ = req("POST", "/api/login", json=cuerpo); cs.append(r.status_code)
    rep("CP-04", f"directo al servidor: códigos {cs} (vacíos x3, caracteres no permitidos x1)", all(c == 400 for c in cs))
    # CP-05
    cs = []
    for _ in range(5):
        r, _ = req("POST", "/api/login", json={"usuario": "empleado2", "contrasena": "incorrecta-xx"}); cs.append(r.status_code)
    _, r6, _ = login("empleado2")
    rep("CP-05", f"5 fallidos {cs}; intento 6 con la clave correcta: {r6.status_code} «{err(r6)}» (falta medir los 5 min)", r6.status_code == 423)
    # CP-07
    antes = ultimo_id(t1, "ana.lopez")
    cs = []
    for n in (1, 500, 1000):
        r, _ = enviar(t1, "ana.lopez", "x" * n); cs.append(r.status_code)
    n_nuevos = nuevos(t1, "ana.lopez", antes)
    rep("CP-07", f"códigos {cs} para 1, 500 y 1000 caracteres; historial +{n_nuevos}", cs == [201] * 3 and n_nuevos == 3)
    # CP-08
    antes = ultimo_id(t1, "ana.lopez")
    r, _ = enviar(t1, "noexiste", "hola")
    rep("CP-08", f"{r.status_code} «{err(r)}»; historial +{nuevos(t1, 'ana.lopez', antes)}", r.status_code == 404)
    # CP-09
    antes = ultimo_id(t1, "ana.lopez")
    ra, _ = enviar(t1, "ana.lopez", ""); rb, _ = enviar(t1, "ana.lopez", "x" * 1001)
    nuevas = nuevos(t1, "ana.lopez", antes)
    rep("CP-09", f"vacío {ra.status_code}, 1001 car. {rb.status_code} «{err(rb)}»; filas nuevas {nuevas}",
        ra.status_code == 400 and rb.status_code == 400 and nuevas == 0)
    # CP-10
    antes = ultimo_id(t1, "ana.lopez")
    r, _ = req("POST", "/api/mensajes", json={"para": "ana.lopez", "contenido": "sin sesión"})
    nuevas = nuevos(t1, "ana.lopez", antes)
    rep("CP-10", f"{r.status_code} «{err(r)}»; filas nuevas {nuevas}", r.status_code == 401 and nuevas == 0)
    # CP-12: sin canal en vivo, el mensaje queda pendiente y se entrega una sola vez
    req("GET", "/api/mensajes/pendientes", t1)  # vacía lo acumulado por pruebas anteriores
    texto12 = f"CP-12 pendiente {time.time():.0f}"
    enviar(tc, "empleado1", texto12)
    r1, _ = req("GET", "/api/mensajes/pendientes", t1)
    r2, _ = req("GET", "/api/mensajes/pendientes", t1)
    p1 = [m.get("contenido") for m in r1.json()] if r1.status_code == 200 else []
    p2 = [m.get("contenido") for m in r2.json()] if r2.status_code == 200 else []
    rep("CP-12", f"1.a consulta {r1.status_code} con {len(p1)} pendiente(s), incluye el enviado: {texto12 in p1}; "
        f"2.a consulta {len(p2)} pendiente(s)", r1.status_code == 200 and texto12 in p1 and texto12 not in p2)
    # CP-11: con el canal en vivo (wss) abierto, el mensaje llega sin consultar nada
    codigo, recibido, dt = canal_en_vivo(t1, lambda: enviar(tc, "empleado1", "CP-11 en vivo"))
    rep("CP-11", f"GET /api/vivo -> {codigo}; mensaje recibido por wss: {recibido!r} en {dt*1000:.0f} ms",
        codigo == 101 and recibido == "CP-11 en vivo")
    # CP-13: conversación con 60 mensajes
    hist0 = len(historial(tc, "empleado1")[0])
    for i in range(60 - hist0):
        enviar(tc, "empleado1", f"CP-13 mensaje {i+1:02d}")
    h, r, dt = historial(tc, "empleado1")
    orden = all(h[i]["enviadoEn"] <= h[i+1]["enviadoEn"] for i in range(len(h)-1))
    rep("CP-13", f"devolvió {len(h)} mensajes (esperado 50), orden cronológico {'sí' if orden else 'no'}, {dt*1000:.0f} ms",
        len(h) == 50 and orden and dt <= 1)
    # CP-14
    # el usuario de la sesión (carlos.m) no debe recibir mensajes empleado1<->ana.lopez
    h_e1a, _, _ = historial(t1, "ana.lopez")
    ids_e1a = {m["id"] for m in h_e1a}
    fug = 0
    for _ in range(10):
        h, _, _ = historial(tc, "ana.lopez"); fug += len([m for m in h if m["id"] in ids_e1a])
        r, _ = req("GET", "/api/historial", tc, params={"con": "ana.lopez", "usuario": "empleado1"})
        fug += len([m for m in r.json() if m["id"] in ids_e1a])
    rep("CP-14", f"mensajes ajenos devueltos: {fug} en 20 consultas (10 normales + 10 con usuario=empleado1)", fug == 0)
    # CP-15
    r1 = historial(t1, "noexiste")[1]
    h2, r2b, _ = historial(t1, "empleado2")
    rep("CP-15", f"noexiste -> {r1.status_code} «{err(r1)}»; sin conversación -> {r2b.status_code} lista de {len(h2) if h2 is not None else '-'}",
        r1.status_code == 404 and r2b.status_code == 200 and h2 == [])
    # CP-16
    tx, _, _ = login("ana.lopez")
    r, _ = req("POST", "/api/logout", tx)
    cs = [req("GET", "/api/historial", tx, params={"con": "empleado1"})[0].status_code for _ in range(10)]
    rep("CP-16", f"logout {r.status_code}; luego {cs.count(401)}/10 respuestas 401", r.status_code == 204 and cs.count(401) == 10)
    # CP-18
    ops = [("POST", "/api/mensajes", {"para": "ana.lopez", "contenido": "x"}), ("GET", "/api/mensajes/pendientes", None),
           ("GET", "/api/historial?con=ana.lopez", None), ("POST", "/api/logout", None),
           ("GET", "/api/admin/sesiones", None), ("DELETE", "/api/admin/sesiones/ana.lopez", None)]
    tz, _, _ = login("carlos.m"); req("POST", "/api/logout", tz)
    res = []
    for m, ruta, cuerpo in ops:
        for tk in (None, "token-inventado-cp18", tz):
            r, _ = req(m, ruta, tk, json=cuerpo) if cuerpo else req(m, ruta, tk)
            res.append((ruta, r.status_code))
    n401 = sum(1 for _, c in res if c == 401)
    otros = sorted({f"{ru} {c}" for ru, c in res if c != 401})
    rep("CP-18", f"{n401}/18 respuestas 401; otras: {', '.join(otros) or 'ninguna'}", n401 == 18)
    # CP-19 / CP-20
    tadm, ra_, _ = login(ADMIN, ADMIN_CLAVE)
    if tadm:
        r, _ = req("GET", "/api/admin/sesiones", tadm)
        cuerpo = r.text
        rep("CP-19", f"{r.status_code}; campos: {sorted(set(k for s in r.json() for k in s)) if r.status_code==200 else '-'}; contiene 'token': {'token' in cuerpo}",
            r.status_code == 200 and "token" not in cuerpo)
    else:
        rep("CP-19", f"no se pudo iniciar sesión como {ADMIN}: {ra_.status_code}", False)
    cs = [req("GET", "/api/admin/sesiones", t1)[0].status_code for _ in range(10)]
    cd = [req("DELETE", "/api/admin/sesiones/ana.lopez", t1)[0].status_code for _ in range(10)]
    rep("CP-20", f"ver sesiones: {cs.count(403)}/10 con 403; cerrar sesión de otro: códigos {sorted(set(cd))}",
        cs.count(403) == 10 and cd.count(403) == 10)
    # CP-21 / CP-22
    if tadm:
        r, _ = req("DELETE", "/api/admin/sesiones/ana.lopez", tadm)
        rep("CP-21", f"DELETE /api/admin/sesiones/ana.lopez -> {r.status_code}", r.status_code == 204)
        r, _ = req("DELETE", "/api/admin/sesiones/noexiste", tadm)
        rep("CP-22", f"DELETE /api/admin/sesiones/noexiste -> {r.status_code} «{err(r)}»", r.status_code == 404 and "sesión activa" in err(r))
    # CP-24 (parte automática)
    host = URL.split("//")[1].split(":")[0]; puerto = int(URL.rsplit(":", 1)[1])
    try:
        r = httpx.get(URL.replace("https://", "http://") + "/api/login", timeout=5)
        plano = f"respondió {r.status_code} (sin datos de la API)" if r.status_code == 400 else f"respondió {r.status_code}"
    except Exception:
        plano = "conexión cerrada"
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT); ctx.check_hostname = False; ctx.verify_mode = ssl.CERT_NONE
    ctx.minimum_version = ssl.TLSVersion.TLSv1; ctx.maximum_version = ssl.TLSVersion.TLSv1_1
    try:
        ctx.set_ciphers("ALL:@SECLEVEL=0")
        with socket.create_connection((host, puerto), 5) as s, ctx.wrap_socket(s) as t:
            tls11 = f"aceptada ({t.version()})"
    except Exception as e:
        tls11 = "rechazada"
    rep("CP-24", f"http:// sin cifrar: {plano}; TLS 1.1: {tls11} (falta la captura de Wireshark)", "aceptada" not in tls11 and "200" not in plano)
    # CP-25
    cs = []
    malos = ([{"para": "ana.lopez", "contenido": ""}] * 5 + [{"para": "ana.lopez", "contenido": "y" * 1001}] * 5)
    for c in malos:
        cs.append(enviar(t1, "ana.lopez", c["contenido"])[0].status_code)
    for _ in range(5):
        cs.append(req("POST", "/api/mensajes", t1, content=b'{"para": "ana.lopez", "contenido": ', headers={"Content-Type": "application/json"})[0].status_code)
    for _ in range(5):
        cs.append(enviar(t1, "ana.lopez", "z" * 5000)[0].status_code)
    rv, _ = enviar(t1, "ana.lopez", "CP-25 petición válida")
    ok = sum(1 for c in cs if c in (400, 413))
    rep("CP-25", f"{ok}/20 rechazadas con 400/413 (códigos {sorted(set(cs))}); petición válida después: {rv.status_code}", ok == 20 and rv.status_code == 201)
    # CP-28 (RNF-01)
    te, tl, th = [], [], []
    for i in range(100):
        r, dt = enviar(t1, "ana.lopez", ("CP-28 " + "m" * 50)[:50]); te.append(dt); med("CP-28", "envio", dt, r.status_code == 201)
    for i in range(30):
        _, r, dt = login("carlos.m"); tl.append(dt); med("CP-28", "login", dt, r.status_code == 200)
    for i in range(30):
        _, r, dt = historial(t1, "ana.lopez"); th.append(dt); med("CP-28", "historial", dt, r.status_code == 200)
    p95 = sorted(te)[94] * 1000
    rep("CP-28", f"envío p95 {p95:.0f} ms (100); login prom. {statistics.mean(tl)*1000:.0f} ms (30); historial prom. {statistics.mean(th)*1000:.0f} ms, máx {max(th)*1000:.0f} ms (30)",
        p95 <= 500 and statistics.mean(tl) <= 1 and max(th) <= 1)

def modo_caido():
    print(f"Modo FastAPI caído: {URL} | {ahora()}")
    r, dt = req("POST", "/api/login", json={"usuario": "empleado1", "contrasena": CLAVE})
    rep("CP-06", f"{r.status_code} «{err(r)}» en {dt*1000:.0f} ms", r.status_code == 503 and dt <= 5)
    tok = open(TOKFILE).read().strip()
    r, dt = enviar(tok, "ana.lopez", "CP-23 no debe guardarse")
    rep("CP-23", f"{r.status_code} «{err(r)}» en {dt*1000:.0f} ms", r.status_code == 503 and dt <= 5)
    os.remove(TOKFILE)

if __name__ == "__main__":
    (modo_caido if len(sys.argv) > 1 and sys.argv[1] == "caido" else modo_normal)()
    nuevo = not os.path.exists("resultados_fase4.csv")
    with open("resultados_fase4.csv", "a", newline="") as f:
        w = csv.writer(f)
        if nuevo:
            w.writerow(["marca_tiempo", "prueba", "tipo", "duracion_ms", "resultado"])
        w.writerows(filas)
        for cp, ob, p in resumen:
            w.writerow([ahora(), cp, "resultado", "", f"{p} | {ob}"])
