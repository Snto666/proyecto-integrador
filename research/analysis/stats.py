# Ejecutar desde la raiz del repositorio: python3 research/analysis/stats.py
import csv,statistics as st,math,collections
E='docs/evidencias/'
def pct(a,p):
    a=sorted(a);k=(len(a)-1)*p/100;f=math.floor(k);c=math.ceil(k);return a[f]+(a[c]-a[f])*(k-f)
def desc(n,a):
    m=st.mean(a);s=st.stdev(a);ci=1.96*s/math.sqrt(len(a))
    print(f"{n}: n={len(a)} mean={m:.1f} median={st.median(a):.1f} sd={s:.1f} min={min(a):.1f} p95={pct(a,95):.1f} max={max(a):.1f} ci95=({m-ci:.1f},{m+ci:.1f})")
rows=list(csv.DictReader(open(E+'resultados_e2e_tailscale.csv')))
cp11=[float(r['duracion_ms']) for r in rows if r['prueba']=='CP-11' and r['paso'].startswith('mensaje ')]
desc('CP11',cp11); print('over500',sum(x>500 for x in cp11))
g=collections.defaultdict(list)
for r in rows:
    if r['duracion_ms']:
        p=r['paso']
        k='login' if p.startswith('login') else 'logout' if p.startswith('logout') else 'history' if p.startswith('historial') else 'send' if ('envía' in p or 'responde' in p or p.startswith('enviar')) else 'pending' if ('pendientes' in p or 'consulta' in p) else None
        if r['prueba']=='CP-11' and p.startswith('mensaje'): k=None
        if k: g[k].append(float(r['duracion_ms']))
for k,v in g.items(): desc('E2E '+k,v)
rows=list(csv.DictReader(open(E+'resultados_cp29_v2.csv')))
for c in ['go_ms','fastapi_via_go_ms','fastapi_directo_ms']: desc('CP29 '+c,[float(r[c]) for r in rows])
print(collections.Counter((r['go_codigo'],r['fastapi_via_go_codigo'],r['fastapi_directo_codigo']) for r in rows))
rows=list(csv.DictReader(open(E+'resultados_cp32.csv')))
print(collections.Counter((r['tipo'],r['resultado']) for r in rows))
desc('CP32',[float(r['duracion_ms']) for r in rows if r['tipo']=='envio'])
rows=list(csv.DictReader(open(E+'resultados_fase4.csv')))
for t in ['envio','login','historial']: desc('CP28 '+t,[float(r['duracion_ms']) for r in rows if r['tipo']==t])
