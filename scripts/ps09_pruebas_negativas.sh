#!/bin/bash
# PS-09 (parte negativa): conexión sin cifrar y con TLS 1.1 contra el servidor Go y FastAPI.
# Uso:  bash ps09_pruebas_negativas.sh <IP:puerto>    ej.  bash ps09_pruebas_negativas.sh 10.10.0.194:8080
# Se ejecuta desde el equipo cliente (para el servidor Go) y desde el servidor Go (para FastAPI).
DEST="$1"; [ -z "$DEST" ] && { echo "Uso: bash $0 IP:puerto"; exit 1; }
echo "PS-09 negativa · destino $DEST · $(date '+%F %T')"
echo; echo "--- 1. Texto plano (HTTP sin TLS): debe rechazarse ---"
curl -sS -m 5 -i "http://$DEST/" 2>&1 | head -5
echo; echo "--- 2. TLS 1.1: debe fallar el handshake ---"
echo | openssl s_client -connect "$DEST" -tls1_1 -cipher 'DEFAULT:@SECLEVEL=0' 2>&1 | grep -E "alert|error|Protocol|Cipher|handshake" | head -5
echo; echo "--- 3. TLS 1.2: debe funcionar ---"
echo | openssl s_client -connect "$DEST" -tls1_2 2>&1 | grep -E "Protocol|Cipher is|Verify return" | head -5
