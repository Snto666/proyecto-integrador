# Ejecutar desde la raiz del repositorio: python3 research/analysis/charts.py  (requiere matplotlib)
import csv,datetime as dt
import matplotlib; matplotlib.use('Agg')
import matplotlib.pyplot as plt
E='docs/evidencias/'; O='research/analysis/'
B,OR,AQ='#257de0','#f47230','#00b894'; TX='#191919'; T2='#666666'; GR='#e5e5e5'
plt.rcParams.update({'font.family':'DejaVu Sans','font.size':10,'axes.edgecolor':'#bbbbbb','axes.labelcolor':TX,'xtick.color':T2,'ytick.color':T2,'axes.spines.top':False,'axes.spines.right':False,'axes.grid':True,'grid.color':GR,'grid.linewidth':0.8,'axes.axisbelow':True})
def save(f,n): f.tight_layout(); f.savefig(O+n,dpi=200); plt.close(f)
rows=list(csv.DictReader(open(E+'resultados_e2e_tailscale.csv')))
cp11=[float(r['duracion_ms']) for r in rows if r['prueba']=='CP-11' and r['paso'].startswith('mensaje ')]
p95=sorted(cp11)[94]; print('p95 nearest rank',p95)
# Fig: histogram CP-11
f,ax=plt.subplots(figsize=(7,3.4))
bins=list(range(0,1201,50))
ax.hist(cp11,bins=bins,color=B,edgecolor='white',linewidth=2)
ax.axvline(500,color=TX,ls='--',lw=1.5); ax.text(510,ax.get_ylim()[1]*0.9,'Limit: 500 ms',color=TX)
ax.axvline(p95,color=OR,lw=2); ax.text(p95+10,ax.get_ylim()[1]*0.6,f'95th percentile: {p95:.0f} ms',color=TX)
ax.set_xlabel('Delivery time from send to receive (ms)'); ax.set_ylabel('Number of messages'); ax.grid(axis='x',visible=False)
save(f,'cp11_hist.png')
# Fig: per message line
f,ax=plt.subplots(figsize=(7,3.0))
ax.plot(range(1,101),cp11,color=B,lw=2,marker='o',ms=3)
ax.axhline(500,color=TX,ls='--',lw=1.5); ax.text(2,520,'Limit: 500 ms',color=TX)
ax.set_xlabel('Message number (1 to 100)'); ax.set_ylabel('Delivery time (ms)')
save(f,'cp11_line.png')
# Fig: CP-29 timeline
rows=list(csv.DictReader(open(E+'resultados_cp29_v2.csv')))
t0=dt.datetime.fromisoformat(rows[0]['hora'])
m=[(dt.datetime.fromisoformat(r['hora'])-t0).total_seconds()/60 for r in rows]
f,ax=plt.subplots(figsize=(7,3.4))
ax.plot(m,[float(r['fastapi_via_go_ms']) for r in rows],color=B,lw=1.5,label='Login check (Go server + FastAPI)')
ax.plot(m,[float(r['fastapi_directo_ms']) for r in rows],color=OR,lw=1.5,label='FastAPI direct')
ax.plot(m,[float(r['go_ms']) for r in rows],color=AQ,lw=1.5,label='Go server only')
ax.set_xlabel('Minutes from start of test (one check every 5 s, 720 checks)'); ax.set_ylabel('Response time (ms)')
ax.set_ylim(0,190); ax.legend(frameon=False,loc='upper right',fontsize=9)
save(f,'cp29_timeline.png')
# Fig: E2E per operation boxplot
rows=list(csv.DictReader(open(E+'resultados_e2e_tailscale.csv')))
import collections; g=collections.defaultdict(list)
for r in rows:
    if not r['duracion_ms']: continue
    p=r['paso']
    if r['prueba']=='CP-11' and p.startswith('mensaje'): continue
    k='Log in' if p.startswith('login') else 'Log out' if p.startswith('logout') else 'History' if p.startswith('historial') else 'Send' if ('envía' in p or 'responde' in p or p.startswith('enviar')) else 'Pending' if ('pendientes' in p or 'consulta' in p) else None
    if k: g[k].append(float(r['duracion_ms']))
order=['Log in','Send','Pending','History','Log out']
f,ax=plt.subplots(figsize=(7,3.4))
bp=ax.boxplot([g[k] for k in order],patch_artist=True,widths=0.5,medianprops=dict(color=TX,lw=2),flierprops=dict(marker='o',ms=5,markerfacecolor=OR,markeredgecolor='white'))
for b in bp['boxes']: b.set_facecolor('#bcd7f6'); b.set_edgecolor(B)
ax.set_xticks(range(1,6)); ax.set_xticklabels([f'{k}\n(n={len(g[k])})' for k in order])
ax.set_ylabel('Response time (ms)'); ax.grid(axis='x',visible=False)
save(f,'e2e_box.png')
# Fig: CP-32 histogram
rows=list(csv.DictReader(open(E+'resultados_cp32.csv')))
v=[float(r['duracion_ms']) for r in rows if r['tipo']=='envio']
f,ax=plt.subplots(figsize=(7,3.2))
ax.hist([min(x,40) for x in v],bins=range(0,42,2),color=B,edgecolor='white',linewidth=2)
ax.set_xlabel('Time to accept and store one message (ms); values over 40 ms shown in the last bar'); ax.set_ylabel('Number of messages')
ax.grid(axis='x',visible=False)
save(f,'cp32_hist.png')
# Fig: usability
f,ax=plt.subplots(figsize=(7,3.0))
names=['Person 1','Person 2','Person 3']; login=[18,32,45]; task=[43,70,100]
y=[0,1,2]
ax.barh([i+0.2 for i in y],task,height=0.36,color=B,label='Log in + send a message')
ax.barh([i-0.2 for i in y],login,height=0.36,color=OR,label='Log in only')
for i in y:
    ax.text(task[i]+2,i+0.2,f'{task[i]} s',va='center',color=TX,fontsize=9); ax.text(login[i]+2,i-0.2,f'{login[i]} s',va='center',color=TX,fontsize=9)
ax.axvline(120,color=TX,ls='--',lw=1.5); ax.text(122,1,'Limit:\n120 s',ha='left',va='center',color=TX,fontsize=9)
ax.set_yticks(y); ax.set_yticklabels(names); ax.invert_yaxis(); ax.set_xlim(0,140); ax.set_xlabel('Time (seconds)')
ax.legend(frameon=False,loc='lower center',bbox_to_anchor=(0.5,1.0),ncol=2,fontsize=9); ax.grid(axis='y',visible=False)
save(f,'usability.png')
