# Evidencia Fase 4: cierre de C-10 y C-11 en Packet Tracer (pasos 1 a 15)

**Grupo 11 · Fundamentos de la Seguridad de los Sistemas Informáticos y de la Información · UIDE**
**Ejecutado por:** Esteban Trujillo (`EsTr2007`) · **Fecha de las pruebas:** 13 y 14 de diciembre de 2026
**Archivo de trabajo:** `Phase4_Prototype.pkt` (copia de `Phase2_Prototype.pkt`) · **Comandos de partida:** `comandos/01_R1.txt` a `06_SW-SHARED.txt` del paquete de Santiago.

Este documento registra lo que se hizo y lo que se obtuvo para cerrar los pendientes de **C-10** (firewall y segmentación) y **C-11** (administración restringida) sobre los routers R1 y R2 y los cuatro switches simulados. Las salidas de consola se copiaron tal como salieron. Por seguridad:

- La contraseña nueva de `enable` **no aparece** en ningún lugar de este documento.
- Los hashes de `enable secret` y `username admin secret` se muestran **recortados** (`$1$mERr$Qis4…`): se muestran solo para comprobar que los dos valores son distintos.
- Las capturas de imagen que acompañan este documento están en la misma carpeta (`fase4_red/`).

## Resumen

| Paso | Qué se hizo | Resultado |
|---|---|---|
| 1 | Copia del archivo de trabajo | `Phase4_Prototype.pkt` |
| 2 | Preparación de los comandos con una contraseña `enable` nueva | Hecho (la contraseña no se publica) |
| 3 | Configuración de R1 | Las dos ACL terminan en `deny ip any any`; secretos distintos |
| 4 | Configuración de R2 | ACL `ADMIN-SSH` en las líneas VTY; secretos distintos |
| 5 a 8 | Configuración de SW-A1, SW-A2, SW-B1 y SW-SHARED | ACL 10 en VTY, VLAN 999, puertos sin uso apagados, port-security |
| 9 | Aprendizaje de las MAC (port-security `sticky`) | 1 MAC aprendida por puerto, 0 violaciones |
| 10 | PS-14 repetida desde Sede A y Sede B (A1 a A4) | 4 de 4 como se esperaba |
| 11 | PS-14 desde el invitado y ping entre sedes (A5 a A8) | 4 de 4 como se esperaba |
| 12 | SSH permitido desde PC-A1 (B1 a B6) | Entra a los 6 equipos |
| 13 | SSH rechazado desde otros orígenes (B7 a B11) | 5 de 5 rechazados |
| 14 | Credenciales por defecto y `enable` (B12 y B13) | Rechazadas; `enable` ya es distinta de `admin` |
| 15 | Port-security: violación | Puerto en `Secure-shutdown` / `err-disabled` |

---

## Paso 1. Copia del archivo de trabajo

Se abrió `Phase2_Prototype.pkt` (el archivo que ya se había compartido con el grupo) y se guardó con **File → Save As** como `Phase4_Prototype.pkt`, para dejar el original intacto. A partir de ese momento todos los cambios se hicieron sobre la copia.

## Paso 2. Preparación de los comandos

En los 6 archivos de `comandos/` se reemplazó el marcador `CAMBIAR-ENABLE-SECRETO` por una contraseña nueva de `enable`:

- Distinta de la contraseña del usuario `admin`.
- Elegida con el criterio de la guía: 12 o más caracteres, sin espacios ni el signo `?`.
- Guardada solo en el equipo de quien ejecutó la configuración. **No se sube al repositorio ni se escribe en el informe.** Los archivos `.txt` modificados se borran al terminar.

En este documento la línea aparece como `enable secret <REDACTED>`.

## Paso 3. R1: ACL con denegar por defecto

**Comandos aplicados** (`comandos/01_R1.txt`, con la contraseña omitida):

```
enable
configure terminal
enable secret <REDACTED>
no ip access-list extended USUARIOS-A-ENTRADA
ip access-list extended USUARIOS-A-ENTRADA
 permit tcp host 10.10.0.5 any eq 22
 permit udp any any eq 67
 permit tcp 10.10.0.0 0.0.0.127 host 10.10.0.194 eq 8080
 deny tcp 10.10.0.0 0.0.0.127 host 10.10.0.195 eq 8000
 permit icmp 10.10.0.0 0.0.0.127 10.10.0.192 0.0.0.31 echo
 deny ip 10.10.0.0 0.0.0.127 10.10.0.224 0.0.0.15
 deny ip 10.10.0.0 0.0.0.127 10.10.0.192 0.0.0.31
 permit icmp 10.10.0.0 0.0.0.127 host 10.10.0.1 echo
 permit icmp 10.10.0.0 0.0.0.127 10.10.1.0 0.0.0.255 echo
 permit icmp 10.10.0.0 0.0.0.127 any echo-reply
 deny ip any any
exit
no ip access-list extended COMPARTIDO-ENTRADA
ip access-list extended COMPARTIDO-ENTRADA
 permit ip host 192.168.100.11 any
 permit tcp 10.10.1.0 0.0.0.255 eq 22 host 10.10.0.5
 permit tcp host 192.168.100.1 eq 22 host 10.10.0.5
 permit tcp 10.10.1.0 0.0.0.255 host 10.10.0.194 eq 8080
 permit icmp 10.10.1.0 0.0.0.255 10.10.0.192 0.0.0.31 echo
 deny tcp 10.10.1.0 0.0.0.255 host 10.10.0.195 eq 8000
 deny ip 10.10.1.0 0.0.0.255 10.10.0.192 0.0.0.31
 deny ip 10.10.1.0 0.0.0.255 10.10.0.224 0.0.0.15
 permit icmp 10.10.1.0 0.0.0.255 10.10.0.0 0.0.0.127 echo
 permit icmp 10.10.1.0 0.0.0.255 any echo-reply
 deny ip 192.168.100.0 0.0.0.255 10.10.0.0 0.0.0.127
 deny ip 192.168.100.0 0.0.0.255 10.10.0.192 0.0.0.31
 deny ip 192.168.100.0 0.0.0.255 10.10.0.224 0.0.0.15
 deny ip 192.168.100.0 0.0.0.255 10.10.1.0 0.0.0.255
 permit icmp 192.168.100.0 0.0.0.255 host 192.168.100.10 echo
 deny ip any any
exit
interface GigabitEthernet0/0
 ip access-group USUARIOS-A-ENTRADA in
exit
interface GigabitEthernet0/2
 ip access-group COMPARTIDO-ENTRADA in
exit
end
write memory
```

**Resultado** (`show access-lists` en R1). Las dos ACL extendidas terminan ahora en `deny ip any any` (antes terminaban en `permit ip any any`) y `ADMIN-SSH` se conservó:

```
R1#show access-lists
Standard IP access list ADMIN-SSH
    10 permit host 10.10.0.5
    20 deny any
Extended IP access list USUARIOS-A-ENTRADA
    10 permit tcp host 10.10.0.5 any eq 22
    20 permit udp any any eq bootps
    30 permit tcp 10.10.0.0 0.0.0.127 host 10.10.0.194 eq 8080
    40 deny tcp 10.10.0.0 0.0.0.127 host 10.10.0.195 eq 8000
    50 permit icmp 10.10.0.0 0.0.0.127 10.10.0.192 0.0.0.31 echo
    60 deny ip 10.10.0.0 0.0.0.127 10.10.0.224 0.0.0.15
    70 deny ip 10.10.0.0 0.0.0.127 10.10.0.192 0.0.0.31
    80 permit icmp 10.10.0.0 0.0.0.127 host 10.10.0.1 echo
    90 permit icmp 10.10.0.0 0.0.0.127 10.10.1.0 0.0.0.255 echo
    100 permit icmp 10.10.0.0 0.0.0.127 any echo-reply
    110 deny ip any any
Extended IP access list COMPARTIDO-ENTRADA
    10 permit ip host 192.168.100.11 any
    20 permit tcp 10.10.1.0 0.0.0.255 eq 22 host 10.10.0.5
    30 permit tcp host 192.168.100.1 eq 22 host 10.10.0.5
    40 permit tcp 10.10.1.0 0.0.0.255 host 10.10.0.194 eq 8080
    50 permit icmp 10.10.1.0 0.0.0.255 10.10.0.192 0.0.0.31 echo
    60 deny tcp 10.10.1.0 0.0.0.255 host 10.10.0.195 eq 8000
    70 deny ip 10.10.1.0 0.0.0.255 10.10.0.192 0.0.0.31
    80 deny ip 10.10.1.0 0.0.0.255 10.10.0.224 0.0.0.15
    90 permit icmp 10.10.1.0 0.0.0.255 10.10.0.0 0.0.0.127 echo
    100 permit icmp 10.10.1.0 0.0.0.255 any echo-reply
    110 deny ip 192.168.100.0 0.0.0.255 10.10.0.0 0.0.0.127
    120 deny ip 192.168.100.0 0.0.0.255 10.10.0.192 0.0.0.31
    130 deny ip 192.168.100.0 0.0.0.255 10.10.0.224 0.0.0.15
    140 deny ip 192.168.100.0 0.0.0.255 10.10.1.0 0.0.0.255
    150 permit icmp 192.168.100.0 0.0.0.255 host 192.168.100.10 echo
    160 deny ip any any
```

**Secretos y ACL aplicadas** (`show running-config | include secret|access-group`). Los dos secretos son **distintos** y las ACL siguen aplicadas a sus interfaces:

```
enable secret 5 $1$mERr$Qis4…        (recortado)
username admin secret 5 $1$mERr$GlLc…   (recortado)
 ip access-group USUARIOS-A-ENTRADA in
 ip access-group COMPARTIDO-ENTRADA in
```

## Paso 4. R2: SSH solo desde la estación de administración

**Comandos aplicados** (`comandos/02_R2.txt`):

```
enable
configure terminal
enable secret <REDACTED>
ip access-list standard ADMIN-SSH
 permit host 10.10.0.5
 deny any
exit
line vty 0 4
 access-class ADMIN-SSH in
 login local
 transport input ssh
exit
end
write memory
```

**Resultado:**

```
R2#show access-lists
Standard IP access list ADMIN-SSH
    10 permit host 10.10.0.5
    20 deny any

R2#show running-config | include secret|access-class
enable secret 5 $1$mERr$Qis4…        (recortado)
username admin secret 5 $1$mERr$GlLc…   (recortado)
 access-class ADMIN-SSH in
```

## Pasos 5 a 8. Switches: SSH restringido, VLAN 999 y port-security

**Comandos aplicados** (`comandos/03_SW-A1.txt` a `06_SW-SHARED.txt`; los tres primeros son iguales y SW-SHARED cambia en los puntos indicados):

```
enable
configure terminal
enable secret <REDACTED>
(solo SW-SHARED: ip default-gateway 192.168.100.10)
access-list 10 permit host 10.10.0.5
access-list 10 deny any
line vty 0 15
 access-class 10 in
 login local
 transport input ssh
exit
vlan 999
 name NO-USADO
exit
interface range FastEthernet0/3 - 24        (SW-SHARED: FastEthernet0/2 - 24)
 switchport mode access
 switchport access vlan 999
 shutdown
exit
interface GigabitEthernet0/2                 (solo SW-A1, SW-A2 y SW-B1)
 switchport mode access
 switchport access vlan 999
 shutdown
exit
interface range FastEthernet0/1 - 2          (SW-SHARED: interface FastEthernet0/1)
 switchport mode access
 switchport port-security
 switchport port-security maximum 1
 switchport port-security mac-address sticky
 switchport port-security violation shutdown
exit
end
write memory
```

### Paso 5. SW-A1 (10.10.0.2, usuarios de Sede A)

```
SW-A1#show access-lists
Standard IP access list 10
    10 permit host 10.10.0.5
    20 deny any

SW-A1#show running-config | include secret|access-class|default-gateway
enable secret 5 $1$mERr$Qis4…        (recortado)
username admin secret 5 $1$mERr$GlLc…   (recortado)
ip default-gateway 10.10.0.1
 access-class 10 in
 access-class 10 in

SW-A1#show vlan brief
1    default                          active    Fa0/1, Fa0/2, Gig0/1
999  NO-USADO                         active    Fa0/3 … Fa0/24, Gig0/2

SW-A1#show interfaces status
Fa0/1     USERS-A hosts (PC-  connected    1     a-full  a-100  10/100BaseTX
Fa0/2     USERS-A hosts (PC-  connected    1     a-full  a-100  10/100BaseTX
Fa0/3 … Fa0/24   UNUSED       disabled     999
Gig0/1    UPLINK to R1 Gi0/0  connected    1     a-full  a-100  10/100/1000BaseTX
Gig0/2    UNUSED              disabled     999
```

### Paso 6. SW-A2 (10.10.0.196, servidores de Sede A)

```
SW-A2#show access-lists
Standard IP access list 10
    10 permit host 10.10.0.5
    20 deny any

SW-A2#show running-config | include secret|access-class|default-gateway
enable secret 5 $1$mERr$Qis4…        (recortado)
username admin secret 5 $1$mERr$GlLc…   (recortado)
ip default-gateway 10.10.0.193
 access-class 10 in
 access-class 10 in

SW-A2#show vlan brief
1    default                          active    Fa0/1, Fa0/2, Gig0/1
999  NO-USADO                         active    Fa0/3 … Fa0/24, Gig0/2

SW-A2#show interfaces status
Fa0/1     SERVERS-A hosts (S  connected    1     a-full  a-100  10/100BaseTX
Fa0/2     SERVERS-A hosts (S  connected    1     a-full  a-100  10/100BaseTX
Fa0/3 … Fa0/24   UNUSED       disabled     999
Gig0/1    UPLINK to R1 Gi0/1  connected    1     a-full  a-100  10/100/1000BaseTX
Gig0/2    UNUSED              disabled     999
```

### Paso 7. SW-B1 (10.10.1.2, usuarios de Sede B)

```
SW-B1#show access-lists
Standard IP access list 10
    10 permit host 10.10.0.5
    20 deny any

SW-B1#show running-config | include secret|access-class|default-gateway
enable secret 5 $1$mERr$Qis4…        (recortado)
username admin secret 5 $1$mERr$GlLc…   (recortado)
ip default-gateway 10.10.1.1
 access-class 10 in
 access-class 10 in

SW-B1#show vlan brief
1    default                          active    Fa0/1, Fa0/2, Gig0/1
999  NO-USADO                         active    Fa0/3 … Fa0/24, Gig0/2

SW-B1#show interfaces status
Fa0/1     USERS-B hosts (PC-  connected    1     a-full  a-100  10/100BaseTX
Fa0/2     USERS-B hosts (PC-  connected    1     a-full  a-100  10/100BaseTX
Fa0/3 … Fa0/24   UNUSED       disabled     999
Gig0/1    UPLINK to R2 Gi0/0  connected    1     a-full  a-100  10/100/1000BaseTX
Gig0/2    UNUSED              disabled     999
```

### Paso 8. SW-SHARED (192.168.100.1, red compartida)

Este switch recibió además `ip default-gateway 192.168.100.10`, necesaria para que pueda contestar el SSH de PC-A1, que está en otra red.

```
SW-SHARED#show access-lists
Standard IP access list 10
    10 permit host 10.10.0.5
    20 deny any

SW-SHARED#show running-config | include secret|access-class|default-gateway
enable secret 5 $1$mERr$Qis4…        (recortado)
username admin secret 5 $1$mERr$GlLc…   (recortado)
ip default-gateway 192.168.100.10
 access-class 10 in
 access-class 10 in

SW-SHARED#show vlan brief
1    default                          active    Fa0/1, Gig0/1, Gig0/2
999  NO-USADO                         active    Fa0/2 … Fa0/24

SW-SHARED#show interfaces status
Fa0/1     PC-INVITADO (segme  connected    1     a-full  a-100  10/100BaseTX
Fa0/2 … Fa0/24   UNUSED       disabled     999
Gig0/1    TO R1 Gi0/2         connected    1     a-full  a-100  10/100/1000BaseTX
Gig0/2    TO R2 Gi0/2         connected    1     a-full  a-100  10/100/1000BaseTX
```

En los 6 equipos los dos secretos (`enable secret` y `username admin`) quedaron **distintos**; antes eran el mismo valor. En los 4 switches los puertos sin uso están `disabled` en la VLAN 999 `NO-USADO`, y los puertos con PC, servidor o enlace al router siguen `connected`.

## Paso 9. Aprendizaje de las MAC (port-security)

Port-security con `sticky` guarda la MAC de cada equipo la primera vez que pasa tráfico. Para eso cada equipo final hizo un ping a su puerta de enlace (PC-A1 y PC-A2 a `10.10.0.1`, SRV-CHAT y SRV-AUTH a `10.10.0.193`, PC-B1 y PC-B2 a `10.10.1.1` y PC-INVITADO a `192.168.100.10`). Todos respondieron **4 de 4** (0 % de pérdida), lo que además confirma que las nuevas ACL de R1 no cortaron la conectividad ni el DHCP. Después se guardó con `write memory` en cada switch.

```
SW-A1#show port-security
Secure Port MaxSecureAddr CurrentAddr SecurityViolation Security Action
               (Count)       (Count)        (Count)
        Fa0/1        1          1                 0         Shutdown
        Fa0/2        1          1                 0         Shutdown

SW-A2#show port-security
        Fa0/1        1          1                 0         Shutdown
        Fa0/2        1          1                 0         Shutdown

SW-B1#show port-security
        Fa0/1        1          1                 0         Shutdown
        Fa0/2        1          1                 0         Shutdown

SW-SHARED#show port-security
        Fa0/1        1          1                 0         Shutdown
```

## Paso 10. PS-14 repetida desde Sede A y Sede B (pruebas A1 a A4)

Como las ACL de R1 se recrearon, se repitieron las pruebas del firewall para comprobar que nada se rompió. Cada prueba se hizo con el navegador (`Desktop → Web Browser`) de PC-A1 (Sede A) y de PC-B1 (Sede B):

| Prueba | Desde | Dirección | Esperado | Obtenido |
|---|---|---|---|---|
| A1 | PC-A1 | `http://10.10.0.195:8000` (SRV-AUTH) | Request Timeout | Request Timeout |
| A2 | PC-A1 | `http://10.10.0.194:8080` (SRV-CHAT) | Server Reset Connection | Server Reset Connection |
| A3 | PC-B1 | `http://10.10.0.195:8000` | Request Timeout | Request Timeout |
| A4 | PC-B1 | `http://10.10.0.194:8080` | Server Reset Connection | Server Reset Connection |

«Server Reset Connection» indica que el tráfico llegó al servidor (en Packet Tracer los servidores escuchan en el puerto 80, por eso cierra el 8080); «Request Timeout» indica que la ACL lo bloqueó.

**Contadores de las ACL en R1** después de estas pruebas (`show access-lists`, solo las reglas con coincidencias):

```
Extended IP access list USUARIOS-A-ENTRADA
    30 permit tcp 10.10.0.0 0.0.0.127 host 10.10.0.194 eq 8080 (1 match(es))
    40 deny tcp 10.10.0.0 0.0.0.127 host 10.10.0.195 eq 8000 (12 match(es))
    80 permit icmp 10.10.0.0 0.0.0.127 host 10.10.0.1 echo (8 match(es))
Extended IP access list COMPARTIDO-ENTRADA
    40 permit tcp 10.10.1.0 0.0.0.255 host 10.10.0.194 eq 8080 (1 match(es))
    60 deny tcp 10.10.1.0 0.0.0.255 host 10.10.0.195 eq 8000 (11 match(es))
    150 permit icmp 192.168.100.0 0.0.0.255 host 192.168.100.10 echo (4 match(es))
```

Los contadores confirman que cada prueba cayó en la regla esperada: el bloqueo del puerto 8000 en las dos sedes (reglas `40` y `60`) y el permiso del 8080 (reglas `30` y `40`). Las coincidencias de las reglas `80` y `150` vienen de los pings del paso 9.

## Paso 11. PS-14 desde el invitado y ping entre sedes (pruebas A5 a A8)

| Prueba | Desde | Comando o dirección | Esperado | Obtenido | Captura |
|---|---|---|---|---|---|
| A5 | PC-INVITADO | `http://10.10.0.194:8080` y `http://10.10.0.195:8000` | Request Timeout en las dos | Request Timeout en las dos | `23a`, `23b` |
| A6 | PC-INVITADO | `ping 10.10.0.194` | Bloqueado | `Destination host unreachable` desde `192.168.100.10`; 4 enviados, 0 recibidos, 100 % de pérdida | `23c` |
| A7 | PC-INVITADO | `ping 192.168.100.10` | Responde | 4 de 4 respuestas, 0 % de pérdida | `23c` |
| A8 | PC-A2 | `ping 10.10.1.1` (Sede B) | Responde | 4 de 4 respuestas, 0 % de pérdida | `24` |

El invitado queda aislado de usuarios, servidores y Sede B, pero conserva la conectividad con su propia puerta de enlace (regla `150`).

![A5: invitado al chat (8080)](23a_invitado_navegador_8080_timeout.png)

![A5: invitado a SRV-AUTH (8000)](23b_invitado_navegador_8000_timeout.png)

![A6 y A7: ping del invitado a los servidores (bloqueado) y a su puerta de enlace](23c_invitado_ping_servidores_bloqueado_y_gateway.png)

![A8: ping de diagnóstico de PC-A2 a Sede B](24_PC-A2_ping_diagnostico_entre_sedes.png)

## Paso 12. SSH permitido desde PC-A1 (pruebas B1 a B6)

Desde el `Command Prompt` de PC-A1 (`10.10.0.5`) se entró por SSH con `ssh -l admin <IP>` a cada uno de los 6 equipos y se cerró la sesión con `exit`:

| Prueba | Destino | Comando | Obtenido |
|---|---|---|---|
| B1 | R1 | `ssh -l admin 10.10.0.1` | Entra a `R1>` |
| B2 | R2 | `ssh -l admin 192.168.100.11` | Entra a `R2>` |
| B3 | SW-A1 | `ssh -l admin 10.10.0.2` | Entra a `SW-A1>` |
| B4 | SW-A2 | `ssh -l admin 10.10.0.196` | Entra a `SW-A2>` |
| B5 | SW-B1 | `ssh -l admin 10.10.1.2` | Entra a `SW-B1>` |
| B6 | SW-SHARED | `ssh -l admin 192.168.100.1` | Entra a `SW-SHARED>` |

En la primera captura, el primer intento a R1 muestra un `% Login invalid` porque la contraseña se escribió mal; el siguiente intento entró normalmente.

![B1 a B4](27a_PC-A1_ssh_permitido_R1_R2_SW-A1_SW-A2.png)

![B4 a B6](27b_PC-A1_ssh_permitido_SW-A2_SW-B1_SW-SHARED.png)

## Paso 13. SSH rechazado desde otros orígenes (pruebas B7 a B11)

| Prueba | Desde | Comando | Esperado | Obtenido |
|---|---|---|---|---|
| B7 | PC-A2 | `ssh -l admin 10.10.0.2` (SW-A1) | Rechazado | `% Connection refused by remote host` |
| B8 | PC-B1 | `ssh -l admin 10.10.1.1` (R2) | Rechazado | `% Connection refused by remote host` |
| B9 | PC-B1 | `ssh -l admin 10.10.1.2` (SW-B1) | Rechazado | `% Connection refused by remote host` |
| B10 | PC-INVITADO | `ssh -l admin 192.168.100.1` (SW-SHARED) | Rechazado | `% Connection refused by remote host` |
| B11 | PC-INVITADO | `ssh -l admin 192.168.100.10` (R1) | Rechazado | `% Connection timed out; remote host not responding` |

En B7 a B10 rechaza la ACL de las líneas VTY del equipo (`access-class`), sin llegar a pedir contraseña. En B11 el rechazo ocurre antes, en la regla `deny ip any any` de `COMPARTIDO-ENTRADA` de R1, por lo que el paquete se descarta y el cliente solo ve el tiempo agotado.

![B7: PC-A2 a SW-A1](28a_PC-A2_ssh_rechazado_SW-A1.png)

![B8 y B9: PC-B1 a R2 y a SW-B1](28b_PC-B1_ssh_rechazado_R2_SW-B1.png)

![B10 y B11: invitado a SW-SHARED y a R1](28c_invitado_ssh_rechazado_SW-SHARED_R1.png)

## Paso 14. Credenciales por defecto y `enable` (pruebas B12 y B13)

**B12. Credenciales por defecto rechazadas.** Desde PC-A1 se intentó `ssh -l admin 192.168.100.11` (R2) con las contraseñas `admin` y `cisco`. Las dos dieron `% Login invalid`; un tercer intento agotó el tiempo (`% Password: timeout expired!`) y la conexión se cerró.

**B13. `enable` ya no usa la contraseña de `admin`.** Se entró a R2 con la contraseña de `admin` (`R2>`) y se escribió `enable` con esa misma contraseña: dio `% Bad secrets`. Con la contraseña nueva de `enable` la consola pasó a `R2#`. Esto demuestra que los dos secretos son independientes.

![B12](29a_ssh_credenciales_por_defecto_rechazadas.png)

![B13](29b_enable_bad_secrets_y_enable_nuevo.png)

## Paso 15. Port-security: violación

Se simuló un equipo no autorizado en un puerto protegido. En PC-A2 (puerto Fa0/2 de SW-A1) se cambió la MAC de `00E0.8FB1.81A1` a `00E0.8FB1.81A2` en **Config → FastEthernet0**.

1. Desde PC-A2, `ping 10.10.0.1` falló: 4 enviados, 0 recibidos, 100 % de pérdida (`Request timed out`).
2. En SW-A1, `show port-security interface FastEthernet0/2` mostró que el puerto se apagó por la violación:

```
SW-A1#show port-security interface FastEthernet0/2
Port Security              : Enabled
Port Status                : Secure-shutdown
Violation Mode             : Shutdown
Aging Time                 : 0 mins
Aging Type                 : Absolute
SecureStatic Address Aging : Disabled
Maximum MAC Addresses      : 1
Total MAC Addresses        : 1
Configured MAC Addresses   : 0
Sticky MAC Addresses       : 1
Last Source Address:Vlan   : 00E0.8FB1.81A2:1
Security Violation Count   : 1
```

3. `show interfaces status` mostró Fa0/1 `connected` y **Fa0/2 `err-disabled`**.

`Last Source Address` es la MAC modificada (`…81A2`), no la original (`…81A1`), y `Security Violation Count` pasó de 0 a 1.

![PC-A2: el ping falla con la MAC cambiada](32a_PC-A2_ping_falla_con_MAC_cambiada.png)

![SW-A1: port-security en Secure-shutdown](32b_SW-A1_port-security_secure-shutdown.png)

![SW-A1: Fa0/2 en err-disabled](32c_SW-A1_interfaces_status_err-disabled.png)

La restauración (volver a poner la MAC original `00E0.8FB1.81A1` en PC-A2 y reactivar el puerto con `shutdown` y `no shutdown`) se registra por separado cuando se complete.

---

## Notas y limitaciones

- **Simulación.** Todo se probó en Cisco Packet Tracer; no se probó sobre los routers OpenWrt ni los equipos reales de la red de dos sedes.
- **Sin registro de bloqueos.** Packet Tracer no acepta el parámetro `log` en las ACL, por lo que el tráfico bloqueado no queda registrado como evento. La evidencia son los contadores de `show access-lists` (acumulados) y las respuestas de los equipos.
- **Sin VLAN 99.** El prototipo conecta cada switch al router con un único puerto de acceso por red, sin troncales ni subinterfaces. Una VLAN 99 de gestión necesitaría rediseñar esas conexiones y mover las ACL ya probadas. Como control equivalente, la gestión de los 6 equipos solo se acepta desde la estación fija PC-A1 (`10.10.0.5`), en dos capas: la ACL de la interfaz de R1 y la ACL de las líneas VTY de cada equipo. La VLAN 99 queda como recomendación para una red real.
- **Contraseñas.** Este documento no contiene contraseñas ni hashes completos. La contraseña nueva de `enable` no se publica.
- **Capturas de navegador A1 a A4.** El resultado de estas cuatro pruebas se registró y se confirmó con los contadores de R1; sus capturas de navegador no forman parte de este documento.
