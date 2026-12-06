# Registro de decisiones del equipo

Se registra aquí toda decisión técnica o de alcance (ver contrato de comunicación, sección 4).

| Fecha | Decisión | Motivo | Quién participó |
|---|---|---|---|
| 2026-10-12 | Sistema elegido: Chat Empresarial en Go | Resuelve la comunicación entre sedes, permite operaciones cliente-servidor reales y genera datos medibles | Todo el equipo |
| 2026-10-12 | Licencia preliminar: MIT | Permisiva y compatible con las dependencias previstas | Todo el equipo |
| 2026-10-14 | El cifrado de las credenciales y de las sesiones en tránsito (cliente–servidor y servidor–autenticación) pasa de opcional a requisito mínimo obligatorio (RF-SEC-05). | Riesgos R-01 (interceptación de credenciales) y R-06 (reutilización de sesiones) del análisis de seguridad de la Fase 1. | Todo el equipo |
| 2026-12-06 | El servicio de autenticación solo acepta llamadas del servidor de chat (ORIGENES_PERMITIDOS) y toma de él la IP real del cliente (X-Origen-Cliente); los límites de peticiones se cuentan por cliente. | En la red real todas las llamadas llegarán desde 10.10.0.194 y un límite por IP habría frenado a todos los empleados. | Todo el equipo |
