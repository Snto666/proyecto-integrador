#!/bin/sh
# Certificados de laboratorio para la red real (C-01). Se ejecuta UNA vez; no se suben a Git.
# Servidor Go: 10.10.0.194 · FastAPI: 10.10.0.195
set -e
mkdir -p certs
openssl req -x509 -newkey rsa:2048 -nodes -days 60 \
  -keyout certs/go.key -out certs/go.pem -subj "/CN=chat-grupo11" \
  -addext "subjectAltName=IP:10.10.0.194,DNS:localhost,IP:127.0.0.1"
openssl req -x509 -newkey rsa:2048 -nodes -days 60 \
  -keyout certs/fastapi.key -out certs/fastapi.pem -subj "/CN=auth-grupo11" \
  -addext "subjectAltName=IP:10.10.0.195,DNS:localhost,IP:127.0.0.1"
echo "Listo: certs/go.pem (lo copian los clientes) y certs/fastapi.pem (lo copia el servidor Go)"
