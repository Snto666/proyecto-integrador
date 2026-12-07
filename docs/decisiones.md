# Registro de decisiones del equipo

Se registra aquí toda decisión técnica o de alcance (ver contrato de comunicación, sección 4).

| Fecha | Decisión | Motivo | Quién participó |
|---|---|---|---|
| 2026-10-12 | Sistema elegido: Chat Empresarial en Go | Resuelve la comunicación entre sedes, permite operaciones cliente-servidor reales y genera datos medibles | Todo el equipo |
| 2026-10-12 | Licencia preliminar: MIT | Permisiva y compatible con las dependencias previstas | Todo el equipo |
| 2026-10-14 | El cifrado de las credenciales y de las sesiones en tránsito (cliente–servidor y servidor–autenticación) pasa de opcional a requisito mínimo obligatorio (RF-SEC-05). | Riesgos R-01 (interceptación de credenciales) y R-06 (reutilización de sesiones) del análisis de seguridad de la Fase 1. | Todo el equipo |
| 2026-12-06 | El servicio de autenticación solo acepta llamadas del servidor de chat (ORIGENES_PERMITIDOS) y toma de él la IP real del cliente (X-Origen-Cliente); los límites de peticiones se cuentan por cliente. | En la red real todas las llamadas llegarán desde 10.10.0.194 y un límite por IP habría frenado a todos los empleados. | Todo el equipo |
| 2026-12-06 | Los mensajes se guardan cifrados con AES-256-GCM; el remitente y el destinatario se usan como datos asociados y la clave vive en la variable `MENSAJES_CLAVE_AES`. | Control C-12 (valor agregado): protege el contenido si alguien obtiene una copia de la base de datos. | Santiago |
| 2026-12-06 | El servidor Go habla con FastAPI solo por HTTPS verificando su certificado, con la clave de servicio y reenviando la IP real del cliente. | Controles C-01, C-09 y el límite de peticiones por cliente. | Santiago, Esteban |
| 2026-12-06 | `Autenticador` pasa a recibir `context` y la IP del cliente; el rol de administrador se llama `administrador` en todo el sistema, y `ExpiraEn` usa `float64` para compatibilidad con marcas de tiempo decimales de Python. | Alinear Go con el contrato real de FastAPI. | Santiago |
