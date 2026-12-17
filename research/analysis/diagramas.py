import matplotlib; matplotlib.use('Agg')
import matplotlib.pyplot as plt
from matplotlib.patches import FancyBboxPatch
TX='#191919';T2='#555555';B='#257de0';OR='#f47230';AQ='#00b894'
def box(ax,x,y,w,h,title,lines,fc,ec):
    ax.add_patch(FancyBboxPatch((x,y),w,h,boxstyle='round,pad=0.02,rounding_size=0.15',fc=fc,ec=ec,lw=1.5))
    ax.text(x+w/2,y+h-0.25,title,ha='center',va='top',fontsize=10,fontweight='bold',color=TX)
    ax.text(x+w/2,y+h-0.62,'\n'.join(lines),ha='center',va='top',fontsize=8.3,color=T2,linespacing=1.4)
def arrow(ax,x1,y1,x2,y2,label,color,dy=0.15,both=True,ls='-'):
    ax.annotate('',xy=(x2,y2),xytext=(x1,y1),arrowprops=dict(arrowstyle='<|-|>' if both else '-|>',color=color,lw=1.8,ls=ls))
    ax.text((x1+x2)/2,(y1+y2)/2+dy,label,ha='center',va='bottom',fontsize=8,color=TX,linespacing=1.3)
# Architecture
f,ax=plt.subplots(figsize=(11,4.6)); ax.set_xlim(0,22); ax.set_ylim(0,9.2); ax.axis('off')
box(ax,0.2,4.6,4.2,3.6,'Employee PC',['Web browser','talks only to 127.0.0.1:8090','(local cookie, HttpOnly;','the token never reaches','the browser)'],'#eef4fc',B)
box(ax,0.2,0.3,4.2,3.4,'GUI program (Go)',['app-go/cmd/gui','keeps the session token','checks the role before','showing admin options'],'#eef4fc',B)
box(ax,8.6,2.8,5.2,5.4,'Chat server (Go)',['app-go/cmd/servidor, port 8080','TLS 1.2 or higher','checks the token on every request','role check (admin / employee)','input checks (1-1000 chars,','body max 4096 bytes)','live channel (wss)','pending messages'],'#fff4ec',OR)
box(ax,8.6,0.1,5.2,2.2,'Message store',['SQLite, each message encrypted','with AES-256-GCM','(+ event log, no passwords)'],'#f5f5f5','#999999')
box(ax,17.2,3.6,4.6,4.6,'Auth service (FastAPI)',['login, sessions, users','Argon2id password hashes','lock after 5 failed logins','(HTTP 423, 5 minutes)','rate limits: 20 logins/min,','120 requests/min'],'#eafaf6',AQ)
box(ax,17.2,0.3,4.6,2.4,'User store',['SQLite, only Argon2id','hashes, never passwords'],'#f5f5f5','#999999')
arrow(ax,2.3,4.5,2.3,3.8,'',B)
ax.text(2.5,4.05,'HTTP on the same PC',fontsize=8,color=TX)
arrow(ax,4.5,2.0,8.5,4.6,'HTTPS + JSON (TLS)\nBearer token\nwss live channel',B,dy=0.25)
arrow(ax,13.9,5.6,17.1,5.6,'HTTPS (TLS)\nX-Service-Key\n(service secret)',AQ,dy=0.15)
arrow(ax,11.2,2.7,11.2,2.4,'',T2)
arrow(ax,19.5,3.5,19.5,2.8,'',T2)
f.tight_layout(); f.savefig('research/analysis/architecture.png',dpi=200); plt.close(f)
# Test deployment
f,ax=plt.subplots(figsize=(11,2.7)); ax.set_xlim(0,22); ax.set_ylim(1.0,5.8); ax.axis('off')
box(ax,0.2,1.3,7.2,3.8,"Daniel's laptop (Windows)",['Tailscale IP 100.75.126.47','GUI program (Go) + browser','terminal client','test script: prueba_e2e_tailscale.py','(CP-11, CP-12, CP-18, CP-27)'],'#eef4fc',B)
box(ax,14.4,1.3,7.4,3.8,"Santiago's laptop (Linux Mint)",['Tailscale IP 100.108.2.76','Chat server (Go) :8080 + SQLite','FastAPI auth on 127.0.0.1:8443','(only the Go server can call it)','test script: cp29_disponibilidad_v2.py','(CP-29, 60 min)'],'#fff4ec',OR)
arrow(ax,7.6,2.9,14.3,2.9,'Tailscale VPN tunnel (WireGuard)\nover the Internet\n\nInside it: HTTPS + wss with TLS',T2,dy=-0.7)
ax.text(11,4.9,'Test bridge only. It does not replace\nthe switches and routers of the design.',ha='center',fontsize=8.5,color=TX,style='italic')
f.tight_layout(); f.savefig('research/analysis/deployment.png',dpi=200); plt.close(f)
