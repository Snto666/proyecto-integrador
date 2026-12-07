# Cierre Fase 3 — Seguridad Informática (Grupo 11)

## Controles y Pruebas de Seguridad Implementados

| Control / Prueba | Responsable | Entorno de Ejecución | Estado | Evidencia en Repositorio |
| :--- | :--- | :--- | :--- | :--- |
| **C-03 / C-04 / C-07 / C-08 / C-09** (FastAPI Auth: TLS, JWT, Argon2id, Rate Limiting, `X-Service-Key` y origen permitido) | Esteban Trujillo (`EsTr2007`) | Local / Host (`auth-service`) | **PASA** | `auth-service/` |
| **C-10 / PS-14** (Firewall perimetral R1 — ACL extendida `USUARIOS-A-ENTRADA` en `GigabitEthernet0/0`) | Esteban Trujillo (`EsTr2007`) | Simulación Cisco Packet Tracer (Plan B por ausencia de hardware físico) | **PASA** | `network/firewall_R1_pt.txt`, `docs/evidencias/ev_ps14_pt_acl.png`, `docs/evidencias/ev_ps14_pt_pruebas_pc.png`, `docs/evidencias/ev_r1_running_config_1.png`, `docs/evidencias/ev_r1_running_config_2.png` |
| **C-11** (Revisión cruzada de acceso SSH en R1 desde subred de usuarios `10.10.0.0/25`) | Esteban Trujillo (`EsTr2007`) | Simulación Cisco Packet Tracer (Plan B) | **PARCIAL / OBSERVACIÓN** | `docs/evidencias/ev_c11_revision_esteban.png`, `docs/evidencias/ev_c11_revision_esteban.txt` |
| **PS-09** (Revisión de captura Wireshark Tramo 2 Go ↔ FastAPI TLS 1.3) | Santiago Yambay / Revisión: Esteban Trujillo | Host Linux (`ps09_tramo2.pcapng`) | **PASA** | `docs/evidencias/ps09_tramo2_filtro_servicekey.png`, `docs/evidencias/ps09_tramo2_filtro_password.png` |

## Notas Técnicas de Cierre (Esteban Trujillo)

1. **Sustento de simulación (Plan B — C-10 / PS-14):** Debido a la indisponibilidad de routers físicos en laboratorio, la política de firewall de Sede A se implementó y verificó en Cisco Packet Tracer sobre `R1` (`GigabitEthernet0/0` entrada), confirmando mediante `show access-lists` el bloqueo de tráfico no autorizado hacia puertos administrativos (`TCP 8000` en `10.10.0.195` con 12 coincidencias) y hacia la subred de administración (`10.10.0.224/28` con 8 coincidencias), permitiendo únicamente tráfico autorizado hacia el gateway Go (`TCP 8080` en `10.10.0.194`) e ICMP diagnóstico.
2. **Resultado de revisión cruzada (C-11):** Desde `PC-A1` (`10.10.0.0/25`), los intentos de autenticación SSH con credenciales por defecto (`admin`/`admin`, `admin`/`cisco`) son rechazados (`% Login invalid`). Se deja documentado que `line vty 0 4` en `R1` mantiene acceso abierto desde la red de usuarios hasta que Daniel aplique la ACL `SOLO-ADMIN` (restringiendo VTY exclusivamente a VLAN 99).
3. **Verificación de confidencialidad en tránsito (PS-09):** Revisadas las capturas de Wireshark y `tshark` del tramo 2 (`ps09_tramo2.pcapng`), se confirma negociación `TLSv1.3` (`0x0304`) y **0 paquetes** en texto claro para los filtros `frame contains "X-Service-Key"` y `frame contains "Prueba-Wireshark"`.
