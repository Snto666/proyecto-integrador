#!/bin/bash
# PS-14: pruebas de conexión. Se ejecuta DESDE el equipo que se quiere probar (invitado, usuario o admin).
# Uso:  bash ps14_pruebas.sh invitado|usuario|admin   > ps14_<rol>.txt
# Cada línea dice "PASA" si el resultado coincide con lo esperado y "FALLA" si no.
# Requiere: bash, timeout, curl, ping. No necesita instalar nada más (usa /dev/tcp).
ROL="$1"
SRV_CHAT=10.10.0.194; SRV_AUTH=10.10.0.195
# Sede A (por defecto). Para probar desde la sede B ejecute, por ejemplo:
#   USR_GW=10.10.1.1 ROUTER_ADMIN=10.10.1.113 bash ps14_pruebas.sh usuario
ROUTER_ADMIN=${ROUTER_ADMIN:-10.10.0.225}   # router, interfaz de la VLAN 99
USR_GW=${USR_GW:-10.10.0.1}                  # router, interfaz de la VLAN 10

abre() { timeout 3 bash -c "exec 3<>/dev/tcp/$1/$2" 2>/dev/null; }   # 0 = conectó
prueba() {  # prueba "descripcion" esperado(conecta|bloquea) host puerto
  if abre "$3" "$4"; then real=conecta; else real=bloquea; fi
  if [ "$real" = "$2" ]; then r=PASA; else r=FALLA; fi
  printf "%-62s esperado=%-8s real=%-8s %s\n" "$1" "$2" "$real" "$r"
}
echo "PS-14 · rol=$ROL · $(date '+%F %T') · equipo $(hostname) · IP $(hostname -I 2>/dev/null)"
case "$ROL" in
 invitado)
  prueba "Invitado → servidor de chat $SRV_CHAT:8080" bloquea $SRV_CHAT 8080
  prueba "Invitado → FastAPI $SRV_AUTH:8000"           bloquea $SRV_AUTH 8000
  prueba "Invitado → SSH del router (VLAN 99) :22"     bloquea $ROUTER_ADMIN 22
  prueba "Invitado → SSH del router de usuarios :22"   bloquea $USR_GW 22
  if timeout 5 curl -sI https://www.google.com >/dev/null 2>&1; then r=conecta; else r=bloquea; fi
  printf "%-62s esperado=%-8s real=%-8s %s\n" "Invitado → Internet (https://www.google.com)" conecta $r $([ $r = conecta ] && echo PASA || echo FALLA)
  if timeout 3 ping -c1 -W2 $SRV_CHAT >/dev/null 2>&1; then r=conecta; else r=bloquea; fi
  printf "%-62s esperado=%-8s real=%-8s %s\n" "Invitado → ping al servidor de chat" bloquea $r $([ $r = bloquea ] && echo PASA || echo FALLA);;
 usuario)
  prueba "Usuario → servidor de chat $SRV_CHAT:8080 (control positivo)" conecta $SRV_CHAT 8080
  prueba "Usuario → FastAPI $SRV_AUTH:8000 (regla 2)"  bloquea $SRV_AUTH 8000
  prueba "Usuario → SSH del router de usuarios :22"    bloquea $USR_GW 22
  prueba "Usuario → SSH del router (VLAN 99) :22"      bloquea $ROUTER_ADMIN 22;;
 admin)
  prueba "Admin → SSH del router (VLAN 99) :22 (control positivo)" conecta $ROUTER_ADMIN 22;;
 *) echo "Uso: bash ps14_pruebas.sh invitado|usuario|admin"; exit 1;;
esac
echo "Nota: el ping al servidor y el SSH con credenciales por defecto se prueban a mano (ver guía)."
