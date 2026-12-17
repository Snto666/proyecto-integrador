# research/analysis · Análisis estadístico (Grupo 11)

Esta carpeta guarda **cómo se hicieron los gráficos y las cifras** del informe final (Grupo11_Final_Report.docx, sección 6.5).
Nada aquí inventa datos: los scripts solo leen los archivos CSV de pruebas que ya están en `docs/evidencias/`.

| Archivo | Qué hace | Figuras / tablas del informe |
|---|---|---|
| `stats.py` | Calcula media, mediana, desviación, p95, máximo e intervalo de confianza 95 % | Tabla 14 |
| `charts.py` | Dibuja los gráficos estadísticos | Figuras 11 a 15 |
| `diagramas.py` | Dibuja los diagramas de arquitectura y del montaje de prueba | Figuras 2 y 4 |
| `cp11_hist.png` | Tiempos de entrega de 100 mensajes entre dos laptops (CP-11) | Figura 11 |
| `e2e_box.png` | Tiempo por operación entre dos laptops | Figura 12 |
| `cp29_timeline.png` | Disponibilidad de 60 minutos, 720 verificaciones (CP-29) | Figura 13 |
| `cp32_hist.png` | Carga con 20 clientes, 6000 mensajes (CP-32) | Figura 14 |
| `usability.png` | Prueba de usabilidad con 3 personas | Figura 15 |
| `architecture.png`, `deployment.png` | Diagramas | Figuras 2 y 4 |
| `cp11_line.png` | Extra (no usado en el informe) | — |

Cómo volver a generarlos, desde la raíz del repositorio:

```bash
pip install matplotlib
python3 research/analysis/stats.py
python3 research/analysis/charts.py
python3 research/analysis/diagramas.py
```
