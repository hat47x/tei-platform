"""Expectation: plan-migration refuses exactly the declared pairs whose plan PostgreSQL refuses with 42804."""
import json,os,subprocess,sys,tempfile,concurrent.futures as cf
TEI=os.path.abspath(sys.argv[1]); DB=len(sys.argv)<3
T={"int64":"std.integer","varchar":"std.text","text":"std.text","datetime-tz":"std.datetime","date":"std.date","decimal":"std.decimal","json":"std.json","boolean":"std.boolean"}
def go(p):
    c,r=p; d=tempfile.mkdtemp()
    def w(n,s):
        n=os.path.join(d,n); os.makedirs(os.path.dirname(n),exist_ok=True); open(n,"w").write(s); return n
    w("ws/tei.workspace.yaml","workspace: fk\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
    w("ws/semantic/s/o.tei",f"namespace s\n\ndata O {{\n    candidate-key K {{\n        field s.o.id\n    }}\n    attribute id type {T[r]}\n}}\n")
    w("ws/semantic/s/l.tei",f"namespace s\n\ndata L {{\n    candidate-key K {{\n        field s.l.id\n    }}\n    attribute id type std.integer\n    attribute r type {T[c]}\n}}\n")
    w("ws/databases/db/database.tei","database db {\n    kind relational\n    ownership managed-here\n    uses semantic s\n}\n")
    w("ws/databases/db/persistence/o.tei",f"persist db.o {{\n    database db\n    semantic s.o\n    table public.o\n\n    column s.o.id -> id storage {r} required\n\n    primary-key s.o.id\n}}\n")
    w("ws/databases/db/persistence/l.tei",f"persist db.l {{\n    database db\n    semantic s.l\n    table public.l\n\n    column s.l.id -> id storage int64 required\n    column s.l.r -> r storage {c} required\n\n    primary-key s.l.id\n\n    foreign-key l_o {{\n        source s.l.r\n        references db.o\n        target s.o.id\n    }}\n}}\n")
    a=w("a.json",'{"database":"db","tables":[]}')
    x=subprocess.run([TEI,"plan-migration","-workspace",d+"/ws","-database","db","-provider","postgres","-actual",a,"-version","1"],capture_output=True,text=True)
    if x.returncode: return p,("refused 42804" if "42804" in x.stderr else "OTHER "+x.stderr[:200]),""
    if not DB: return p,"planned",""
    sql=[s for z in json.loads(x.stdout)["realizations"] for s in z["statements"]]; n="fk_%s_%s"%(list(T).index(c),list(T).index(r))
    q=lambda db,s,*o: subprocess.run(["psql","-h","127.0.0.1","-U","postgres","-d",db,"-v","ON_ERROR_STOP=1","-v","VERBOSITY=verbose","-AtqX",*o],input=s,capture_output=True,text=True)
    y=q("postgres",f"CREATE DATABASE {n} TEMPLATE template0"); assert y.returncode==0,y.stderr
    y=q(n,"\n".join(sql),"-1"); return p,"planned","ran" if y.returncode==0 else y.stderr.split("ERROR:")[1].split(":")[0].strip()
with cf.ThreadPoolExecutor(4) as e: R=list(e.map(go,[(c,r) for c in T for r in T]))
n={}
for p,a,b in R: n[(a,b)]=n.get((a,b),0)+1
for k,v in sorted(n.items()): print(v,*k)
print("planned:",[p for p,a,b in R if a=="planned" and b in("ran","")] if len(R) else "")
sys.exit(1 if any(a.startswith("OTHER") or b not in("","ran") for _,a,b in R) else 0)
