"""Mide cuánto tarda Argon2id en crear y verificar un hash (pendiente de la Fase 3).
Objetivo de diseño: cerca de 0,2 s por verificación y login completo <= 1 s (RNF-01).
Uso:  python3 -W ignore -m scripts.calibrar_argon2"""
import statistics, time
from app import seguridad as seg

clave = "Clave-de-medicion-0123456789"  # ficticia
N = 10
crear, verificar = [], []
for _ in range(N):
    t = time.perf_counter(); h = seg.hashear(clave); crear.append(time.perf_counter() - t)
    t = time.perf_counter(); assert seg.verificar(h, clave); verificar.append(time.perf_counter() - t)
p = seg._ph
print(f"Parámetros: memoria={p.memory_cost // 1024} MiB, iteraciones={p.time_cost}, hilos={p.parallelism}")
print(f"Crear hash   ({N} veces): promedio {statistics.mean(crear)*1000:.0f} ms, máx {max(crear)*1000:.0f} ms")
print(f"Verificar    ({N} veces): promedio {statistics.mean(verificar)*1000:.0f} ms, máx {max(verificar)*1000:.0f} ms")
prom = statistics.mean(verificar)
if prom < 0.1:
    print("Resultado: MUY RÁPIDO (<0,1 s). Se puede subir iteraciones o memoria para más protección.")
elif prom <= 0.5:
    print("Resultado: ADECUADO (cerca del objetivo de 0,2 s y muy por debajo del límite de 1 s del login).")
else:
    print("Resultado: LENTO (>0,5 s). Conviene bajar memoria o iteraciones para no pasar de 1 s en el login.")
