"""Prueba extremo a extremo por Tailscale: CP-11, CP-12, CP-18 y CP-27.

Se ejecuta en el equipo CLIENTE (Windows o Linux) contra el servidor Go real, que a su vez
usa el FastAPI real. Solo usa la biblioteca estándar de Python 3.10 o superior.

Variables de entorno (todas opcionales; las contraseñas se piden por teclado si faltan):
  SERVIDOR_URL   https://100.108.2.76:8080   dirección del servidor Go (IP de Tailscale)
  SERVIDOR_CA    certs/go.pem                certificado del servidor Go
  USUARIO_A      ana                         empleado que envía
  USUARIO_B      beto                        empleado que recibe
  ADMIN_USUARIO  admin_prueba                administrador (solo para nombrarlo en CP-18)
  CLAVE_A, CLAVE_B                           contraseñas (si no están, se piden sin eco)
  PAUSA_S        0.55                        pausa entre peticiones, para no tocar el límite
                                             de 120 peticiones por minuto de FastAPI (C-13)

Uso:
  python prueba_e2e_tailscale.py            todas (tarda unos 7 minutos)
  python prueba_e2e_tailscale.py cp11       solo una: cp11, cp12, cp18 o cp27

Antes de correrla: cierren la GUI y el cliente de consola de USUARIO_A y USUARIO_B en todos
los equipos (si el destinatario tiene la GUI abierta, se lleva los mensajes de la prueba).

Salida: resultados_e2e_tailscale.csv (una fila por medición) y resumen_e2e_tailscale.txt.
Nunca se imprimen ni se guardan contraseñas ni tokens.
"""
import base64
import csv
import getpass
import http.client
import json
import os
import platform
import socket
import ssl
import statistics
import struct
import sys
import time
import urllib.parse
from datetime import datetime, timezone

URL = os.environ.get("SERVIDOR_URL", "https://100.108.2.76:8080").rstrip("/")
CA = os.environ.get("SERVIDOR_CA", os.path.join("certs", "go.pem"))
USR_A = os.environ.get("USUARIO_A", "ana")
USR_B = os.environ.get("USUARIO_B", "beto")
ADMIN = os.environ.get("ADMIN_USUARIO", "admin_prueba")
PAUSA = float(os.environ.get("PAUSA_S", "0.55"))
CSV_SALIDA = "resultados_e2e_tailscale.csv"
TXT_SALIDA = "resumen_e2e_tailscale.txt"

U = urllib.parse.urlparse(URL)
HOST, PUERTO = U.hostname, U.port or 443
if not os.path.exists(CA):
    sys.exit(f"No encuentro el certificado {CA}. Defina SERVIDOR_CA con la ruta a go.pem.")
CTX = ssl.create_default_context(cafile=CA)
CTX.minimum_version = ssl.TLSVersion.TLSv1_2

filas, resumen = [], []
IP_CLIENTE = "-"


def ahora():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def anotar(prueba, paso, codigo, ms, detalle=""):
    filas.append([ahora(), prueba, paso, codigo, "" if ms is None else round(ms, 1), detalle])


def resultado(cp, paso, obtenido):
    resumen.append((cp, "Sí" if paso else "No", obtenido))
    print(f"{cp:6} | {'PASA ' if paso else 'FALLA'} | {obtenido}", flush=True)


# ---------- HTTPS ----------
def pedir(metodo, ruta, token=None, cuerpo=None):
    """Devuelve (código, json_o_texto, ms). Código 0 = sin conexión."""
    global IP_CLIENTE
    time.sleep(PAUSA)
    cab = {"Accept": "application/json"}
    datos = None
    if cuerpo is not None:
        datos = json.dumps(cuerpo).encode()
        cab["Content-Type"] = "application/json"
    if token:
        cab["Authorization"] = "Bearer " + token
    t = time.perf_counter()
    try:
        c = http.client.HTTPSConnection(HOST, PUERTO, context=CTX, timeout=15)
        c.request(metodo, ruta, body=datos, headers=cab)
        if IP_CLIENTE == "-" and c.sock:
            IP_CLIENTE = c.sock.getsockname()[0]
        r = c.getresponse()
        crudo = r.read()
        codigo = r.status
        c.close()
    except (OSError, http.client.HTTPException) as e:
        return 0, f"sin conexión: {type(e).__name__}", (time.perf_counter() - t) * 1000
    ms = (time.perf_counter() - t) * 1000
    try:
        return codigo, json.loads(crudo) if crudo else None, ms
    except ValueError:
        return codigo, crudo[:80].decode(errors="replace"), ms


def error_de(cuerpo):
    return cuerpo.get("error", "") if isinstance(cuerpo, dict) else str(cuerpo or "")


def login(usuario, clave, prueba):
    cod, cuerpo, ms = pedir("POST", "/api/login", cuerpo={"usuario": usuario, "contrasena": clave})
    anotar(prueba, f"login {usuario}", cod, ms, "" if cod == 200 else error_de(cuerpo))
    if cod != 200:
        pista = " (503: FastAPI apagado o límite de peticiones; espere 1 minuto)" if cod == 503 else ""
        print(f"  ! login de {usuario}: {cod} {error_de(cuerpo)}{pista}")
        return None
    return cuerpo["token"]


def logout(token, usuario, prueba):
    cod, cuerpo, ms = pedir("POST", "/api/logout", token)
    anotar(prueba, f"logout {usuario}", cod, ms)
    return cod


def enviar(token, para, texto, prueba, paso="enviar"):
    cod, cuerpo, ms = pedir("POST", "/api/mensajes", token, {"para": para, "contenido": texto})
    anotar(prueba, paso, cod, ms, "" if cod in (200, 201) else error_de(cuerpo))
    return cod


def pendientes(token, prueba, paso="pendientes"):
    cod, cuerpo, ms = pedir("GET", "/api/mensajes/pendientes", token)
    lista = cuerpo if (cod == 200 and isinstance(cuerpo, list)) else []
    anotar(prueba, paso, cod, ms, f"{len(lista)} mensaje(s)")
    return cod, [m.get("contenido", "") for m in lista], ms


def historial(token, con, prueba):
    cod, cuerpo, ms = pedir("GET", "/api/historial?con=" + urllib.parse.quote(con), token)
    lista = cuerpo if (cod == 200 and isinstance(cuerpo, list)) else []
    anotar(prueba, f"historial con {con}", cod, ms, f"{len(lista)} mensaje(s)")
    return cod, [m.get("contenido", "") for m in lista]


# ---------- WebSocket (wss) mínimo ----------
class CanalEnVivo:
    def __init__(self, token):
        crudo = socket.create_connection((HOST, PUERTO), timeout=10)
        self.s = CTX.wrap_socket(crudo, server_hostname=HOST)
        clave = base64.b64encode(os.urandom(16)).decode()
        self.s.sendall((f"GET /api/vivo HTTP/1.1\r\nHost: {U.netloc}\r\nUpgrade: websocket\r\n"
                        f"Connection: Upgrade\r\nSec-WebSocket-Key: {clave}\r\n"
                        f"Sec-WebSocket-Version: 13\r\nAuthorization: Bearer {token}\r\n\r\n").encode())
        cab = b""
        while b"\r\n\r\n" not in cab:
            trozo = self.s.recv(1024)
            if not trozo:
                break
            cab += trozo
        partes = cab.split(b" ")
        self.codigo = int(partes[1]) if len(partes) > 1 and partes[1].isdigit() else 0
        self.resto = cab.split(b"\r\n\r\n", 1)[1] if b"\r\n\r\n" in cab else b""

    def _leer(self, n):
        while len(self.resto) < n:
            trozo = self.s.recv(4096)
            if not trozo:
                raise ConnectionError("canal cerrado")
            self.resto += trozo
        d, self.resto = self.resto[:n], self.resto[n:]
        return d

    def _enviar_control(self, op, datos=b""):
        mascara = os.urandom(4)
        enmasc = bytes(b ^ mascara[i % 4] for i, b in enumerate(datos))
        self.s.sendall(bytes([0x80 | op, 0x80 | len(datos)]) + mascara + enmasc)

    def recibir(self, espera):
        """Devuelve el siguiente mensaje de texto (dict) o None si no llega en 'espera' s."""
        fin = time.perf_counter() + espera
        while True:
            restante = fin - time.perf_counter()
            if restante <= 0:
                return None
            self.s.settimeout(restante)
            try:
                b0, b1 = self._leer(2)
                largo = b1 & 0x7F
                if largo == 126:
                    largo = struct.unpack(">H", self._leer(2))[0]
                elif largo == 127:
                    largo = struct.unpack(">Q", self._leer(8))[0]
                if b1 & 0x80:
                    self._leer(4)
                datos = self._leer(largo)
            except (socket.timeout, TimeoutError):
                return None
            op = b0 & 0x0F
            if op == 0x9:
                self._enviar_control(0xA, datos)
            elif op == 0x8:
                return None
            elif op == 0x1:
                try:
                    return json.loads(datos)
                except ValueError:
                    return {"contenido": datos.decode(errors="replace")}

    def cerrar(self):
        try:
            self._enviar_control(0x8, struct.pack(">H", 1000))
        except OSError:
            pass
        self.s.close()


# ---------- Pruebas ----------
def cp18(claves):
    """6 operaciones protegidas x (sin token, token inventado, token cerrado) = 18 -> 401."""
    tz = login(USR_B, claves[USR_B], "CP-18")
    if not tz:
        return resultado("CP-18", False, "no se pudo preparar el token cerrado")
    logout(tz, USR_B, "CP-18")
    ops = [("POST", "/api/mensajes", {"para": USR_A, "contenido": "CP-18 no debe guardarse"}),
           ("GET", "/api/mensajes/pendientes", None),
           ("GET", "/api/historial?con=" + USR_A, None),
           ("POST", "/api/logout", None),
           ("GET", "/api/admin/sesiones", None),
           ("DELETE", "/api/admin/sesiones/" + USR_A, None)]
    casos = [("sin token", None), ("token inventado", "token-inventado-cp18"), ("token cerrado", tz)]
    codigos = []
    for metodo, ruta, cuerpo in ops:
        for nombre, tk in casos:
            cod, c, ms = pedir(metodo, ruta, tk, cuerpo)
            codigos.append(cod)
            anotar("CP-18", f"{metodo} {ruta.split('?')[0]} ({nombre})", cod, ms, error_de(c))
    n401 = codigos.count(401)
    otros = sorted({c for c in codigos if c != 401})
    resultado("CP-18", n401 == 18, f"{n401}/18 respuestas 401" + (f"; otros códigos: {otros}" if otros else ""))


def cp12(claves, ta):
    """Destinatario sin canal en vivo: 3 mensajes y luego 20; se entregan una sola vez."""
    marca = f"CP-12 {int(time.time())}"
    ok_total, detalles = True, []
    for ronda, cantidad in (("3 mensajes", 3), ("20 mensajes", 20)):
        tb = login(USR_B, claves[USR_B], "CP-12")
        if not tb:
            return resultado("CP-12", False, f"no se pudo iniciar sesión con {USR_B}")
        pendientes(tb, "CP-12", "vaciar pendientes previos")
        logout(tb, USR_B, "CP-12")
        textos = [f"{marca} {ronda} n{i + 1:02d}" for i in range(cantidad)]
        envios = [enviar(ta, USR_B, t, "CP-12", f"enviar {ronda}") for t in textos]
        t0 = time.perf_counter()
        tb = login(USR_B, claves[USR_B], "CP-12")
        cod1, lista1, _ = pendientes(tb, "CP-12", f"1.a consulta ({ronda})") if tb else (0, [], 0)
        seg = time.perf_counter() - t0 - PAUSA * 2
        cod2, lista2, _ = pendientes(tb, "CP-12", f"2.a consulta ({ronda})") if tb else (0, [], 0)
        recibidos = [t for t in lista1 if t in textos]
        duplicados = len(recibidos) - len(set(recibidos))
        repetidos = sum(1 for t in lista2 if t in textos)
        paso = (all(c == 201 for c in envios) and cod1 == 200 and len(set(recibidos)) == cantidad
                and duplicados == 0 and repetidos == 0 and seg <= 2)
        ok_total &= paso
        detalles.append(f"{ronda}: {len(set(recibidos))}/{cantidad} recibidos en {seg:.2f} s, "
                        f"{duplicados} duplicados, 2.a consulta {repetidos}")
        if tb:
            logout(tb, USR_B, "CP-12")
    resultado("CP-12", ok_total, "; ".join(detalles))


def cp11(claves, ta, n=100):
    """Destinatario con el canal en vivo abierto: n mensajes, latencia envío -> recepción."""
    tb = login(USR_B, claves[USR_B], "CP-11")
    if not tb:
        return resultado("CP-11", False, f"no se pudo iniciar sesión con {USR_B}")
    pendientes(tb, "CP-11", "vaciar pendientes previos")
    canal = CanalEnVivo(tb)
    anotar("CP-11", "abrir canal en vivo GET /api/vivo", canal.codigo, None)
    if canal.codigo != 101:
        logout(tb, USR_B, "CP-11")
        return resultado("CP-11", False, f"GET /api/vivo respondió {canal.codigo} (se esperaba 101)")
    marca = f"CP-11 {int(time.time())}"
    tiempos, perdidos, con_remitente, reintentos = [], 0, 0, 0
    for i in range(n):
        texto = f"{marca} n{i + 1:03d}"
        # cada envío hace 2 llamadas a FastAPI (validar sesión y buscar destinatario): con 1,1 s
        # entre envíos quedan unas 110 por minuto, bajo el límite de 120 (C-13)
        time.sleep(max(PAUSA, 1.1))
        t = time.perf_counter()
        cod, c, ms_post = pedir_sin_pausa("POST", "/api/mensajes", ta, {"para": USR_B, "contenido": texto})
        if cod == 503:  # casi siempre es el límite de 120 peticiones/min de FastAPI (C-13): se espera y se reintenta 1 vez
            reintentos += 1
            anotar("CP-11", f"mensaje {i + 1} (503, reintento en 15 s)", cod, None, error_de(c))
            time.sleep(15)
            t = time.perf_counter()
            cod, c, ms_post = pedir_sin_pausa("POST", "/api/mensajes", ta, {"para": USR_B, "contenido": texto})
        if cod != 201:
            perdidos += 1
            anotar("CP-11", f"mensaje {i + 1}", cod, None, "envío rechazado: " + error_de(c))
            continue
        recibido = None
        while True:
            m = canal.recibir(max(0.1, 5 - (time.perf_counter() - t)))
            if m is None or m.get("contenido") == texto:
                recibido = m
                break
        dt = (time.perf_counter() - t) * 1000
        if recibido is None:
            perdidos += 1
            anotar("CP-11", f"mensaje {i + 1}", cod, None, "no llegó por el canal en 5 s")
        else:
            tiempos.append(dt)
            if recibido.get("remitenteNombre") or recibido.get("remitente_nombre") or recibido.get("remitenteID"):
                con_remitente += 1
            anotar("CP-11", f"mensaje {i + 1} envío->recepción", cod, dt)
    canal.cerrar()
    _, quedaron, _ = pendientes(tb, "CP-11", "pendientes tras el canal (deben ser 0 de la prueba)")
    sobrantes = sum(1 for t in quedaron if t.startswith(marca))
    logout(tb, USR_B, "CP-11")
    if not tiempos:
        return resultado("CP-11", False, f"0 de {n} mensajes llegaron por el canal en vivo")
    p95 = sorted(tiempos)[max(0, int(round(0.95 * len(tiempos))) - 1)]
    paso = perdidos == 0 and p95 <= 500 and sobrantes == 0
    resultado("CP-11", paso, f"{len(tiempos)}/{n} recibidos por wss; p95 {p95:.0f} ms, promedio "
              f"{statistics.mean(tiempos):.0f} ms, máx {max(tiempos):.0f} ms (umbral 500 ms); "
              f"con remitente {con_remitente}/{len(tiempos)}; quedaron pendientes {sobrantes}; "
              f"reintentos por 503: {reintentos}")


def pedir_sin_pausa(*a, **k):
    global PAUSA
    guardada, PAUSA = PAUSA, 0
    try:
        return pedir(*a, **k)
    finally:
        PAUSA = guardada


def cp27(claves, repeticiones=3):
    """Flujo completo con 2 usuarios, 3 veces: login, enviar, recibir, historial, logout."""
    ok_reps = 0
    for rep in range(1, repeticiones + 1):
        p = f"CP-27 rep {rep}"
        cods = []
        ta = login(USR_A, claves[USR_A], p)
        tb = login(USR_B, claves[USR_B], p)
        cods += [200 if ta else 0, 200 if tb else 0]
        if not (ta and tb):
            print(f"  ! {p}: no se pudo iniciar sesión")
            continue
        pendientes(tb, p, "vaciar pendientes previos")
        pendientes(ta, p, "vaciar pendientes previos")
        canal = CanalEnVivo(tb)
        anotar(p, "canal en vivo de " + USR_B, canal.codigo, None)
        cods.append(200 if canal.codigo == 101 else canal.codigo)
        t1 = f"CP-27 rep{rep} {USR_A}->{USR_B} {int(time.time())}"
        cods.append(enviar(ta, USR_B, t1, p, f"{USR_A} envía"))
        m = canal.recibir(5)
        llego_vivo = bool(m and m.get("contenido") == t1)
        anotar(p, f"{USR_B} recibe en vivo", 200 if llego_vivo else 0, None, "" if llego_vivo else "no llegó")
        canal.cerrar()
        t2 = f"CP-27 rep{rep} {USR_B}->{USR_A} {int(time.time())}"
        cods.append(enviar(tb, USR_A, t2, p, f"{USR_B} responde"))
        cod_p, lista, _ = pendientes(ta, p, f"{USR_A} recibe (pendientes)")
        cods.append(cod_p)
        llego_pend = t2 in lista
        cha, ha = historial(ta, USR_B, p)
        chb, hb = historial(tb, USR_A, p)
        cods += [cha, chb]
        en_hist = t1 in ha and t2 in ha and t1 in hb and t2 in hb
        cods.append(logout(ta, USR_A, p))
        cods.append(logout(tb, USR_B, p))
        rep_ok = all(200 <= c < 300 for c in cods) and llego_vivo and llego_pend and en_hist
        ok_reps += rep_ok
        print(f"  {p}: códigos {cods}; en vivo {llego_vivo}; pendiente {llego_pend}; historial {en_hist}")
    resultado("CP-27", ok_reps == repeticiones,
              f"{ok_reps}/{repeticiones} repeticiones sin errores (cliente {IP_CLIENTE} -> servidor {HOST}, por Tailscale)")


def respiro(segundos=60):
    """FastAPI acepta 120 peticiones por minuto por cliente (C-13). Entre pruebas grandes se
    espera un minuto para que el límite no cuente peticiones de la prueba anterior."""
    print(f"  (esperando {segundos} s para no chocar con el límite de peticiones de FastAPI, C-13)", flush=True)
    time.sleep(segundos)


def main():
    quien = sys.argv[1].lower() if len(sys.argv) > 1 else "todas"
    claves = {USR_A: os.environ.get("CLAVE_A") or getpass.getpass(f"Contraseña de {USR_A}: "),
              USR_B: os.environ.get("CLAVE_B") or getpass.getpass(f"Contraseña de {USR_B}: ")}
    print(f"Servidor {URL} | equipo {platform.node()} ({platform.system()}) | inicio {ahora()}")
    ta = None
    if quien in ("todas", "cp11", "cp12"):
        ta = login(USR_A, claves[USR_A], "preparación")
        if not ta:
            sys.exit("No se pudo iniciar sesión con USUARIO_A. Revise contraseña, FastAPI y SERVIDOR_URL.")
    if quien in ("todas", "cp18"):
        cp18(claves)
    if quien in ("todas", "cp12"):
        cp12(claves, ta)
    if quien in ("todas", "cp11"):
        if quien == "todas":
            respiro()
        cp11(claves, ta)
    if ta:
        logout(ta, USR_A, "preparación")
    if quien in ("todas", "cp27"):
        if quien == "todas":
            respiro()
        cp27(claves)

    nuevo = not os.path.exists(CSV_SALIDA)
    with open(CSV_SALIDA, "a", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        if nuevo:
            w.writerow(["marca_tiempo_utc", "prueba", "paso", "codigo_http", "duracion_ms", "detalle"])
        w.writerows(filas)
        for cp, paso, obtenido in resumen:
            w.writerow([ahora(), cp, "RESULTADO", "", "", f"{paso} | {obtenido}"])
    with open(TXT_SALIDA, "a", encoding="utf-8") as f:
        f.write(f"\n=== {ahora()} | servidor {URL} | cliente {IP_CLIENTE} ({platform.node()}, {platform.system()})\n")
        for cp, paso, obtenido in resumen:
            f.write(f"{cp} | {paso} | {obtenido}\n")
    print(f"\nGuardado: {CSV_SALIDA} ({len(filas)} filas) y {TXT_SALIDA}")


if __name__ == "__main__":
    main()
