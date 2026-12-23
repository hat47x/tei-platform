"""Both sides of an existing foreign key change type. OLD plans and runs; NEW must refuse only plans whose run fails."""
import json,os,subprocess,sys,tempfile,concurrent.futures as cf
OLD,NEW=map(os.path.abspath,sys.argv[1:3]); H="postgres://postgres:local_fixture_only@127.0.0.1:5432/%s?sslmode=disable"
T={"int64":"std.integer","varchar":"std.text","text":"std.text","datetime-tz":"std.datetime","date":"std.date","decimal":"std.decimal"}
V={"int2":"7","int4":"7","int8":"7","numeric(9,0)":"7","varchar(5)":"'7'","text":"'7'","char(5)":"'7'","date":"'2026-01-02'","timestamp":"'2026-01-02'","timestamptz":"'2026-01-02'"}
B=[(b,b) for b in V]+[("int4","int8"),("int2","int4"),("int8","int4"),("char(5)","varchar(5)")]
def q(db,s,*o): return subprocess.run(["psql","-h","127.0.0.1","-U","postgres","-d",db,"-v","ON_ERROR_STOP=1","-AtqX",*o],input=s,capture_output=True,text=True)
def go(a):
    k,(bc,bp),t,ch,drop=a; d=tempfile.mkdtemp(); n="c%d"%k
    def w(n,s):
        n=os.path.join(d,n); os.makedirs(os.path.dirname(n),exist_ok=True); open(n,"w").write(s)
    w("ws/tei.workspace.yaml","workspace: fk\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
    w("ws/semantic/s/o.tei",f"namespace s\n\ndata O {{\n    candidate-key K {{\n        field s.o.id\n    }}\n    attribute id type {T[t]}\n}}\n")
    w("ws/semantic/s/l.tei",f"namespace s\n\ndata L {{\n    candidate-key K {{\n        field s.l.id\n    }}\n    attribute id type std.integer\n"+("" if drop else f"    attribute r type {T[t]}\n")+"}\n")
    w("ws/databases/db/database.tei","database db {\n    kind relational\n    ownership managed-here\n    uses semantic s\n}\n")
    w("ws/databases/db/persistence/o.tei",f"persist db.o {{\n    database db\n    semantic s.o\n    table public.o\n\n    column s.o.id -> id storage {t} required\n\n    primary-key s.o.id\n}}\n")
    w("ws/databases/db/persistence/l.tei",f"persist db.l {{\n    database db\n    semantic s.l\n    table public.{ch}\n\n    column s.l.id -> id storage int64 required\n"+("" if drop else f"    column s.l.r -> r storage {t} required\n")+"\n    primary-key s.l.id\n"+("" if drop else "\n    foreign-key l_o {\n        source s.l.r\n        references db.o\n        target s.o.id\n    }\n")+"}\n")
    A=["-workspace",d+"/ws","-database","db","-provider","postgres"]; fk="x"
    if not drop:
        x=subprocess.run([OLD,"desired-schema",*A],capture_output=True,text=True)
        if x.returncode: return a,"DESIRED "+x.stderr[:150],"",""
        fk=[f["name"] for z in json.loads(x.stdout)["tables"] for f in z.get("foreignKeys",[])][0]
    y=q("postgres",f"CREATE DATABASE {n} TEMPLATE template0"); assert y.returncode==0,y.stderr
    y=q(n,f"CREATE TABLE o(id {bp} PRIMARY KEY); CREATE TABLE {ch}(id int8 PRIMARY KEY, r {bc} NOT NULL, CONSTRAINT \"{fk}\" FOREIGN KEY(r) REFERENCES o(id)); INSERT INTO o VALUES({V[bp]}); INSERT INTO {ch} VALUES(1,{V[bc]});")
    if y.returncode: return a,"SETUP "+y.stderr[:150],"",""
    x=subprocess.run([OLD,"db-introspect","-provider","postgres","-dsn",H%n,"-database","db","-snapshot-out",d+"/a.json"],capture_output=True,text=True)
    if x.returncode: return a,"INTROSPECT "+x.stderr[:200],"",""
    P=lambda b: subprocess.run([b,"plan-migration",*A,"-actual",d+"/a.json","-version","1"],capture_output=True,text=True)
    o,p=P(OLD),P(NEW)
    if o.returncode: run="oldrefuse "+o.stderr[:160]; sql=[]
    else:
        sql=[s for z in json.loads(o.stdout)["realizations"] for s in z.get("statements") or []]
        r=q(n,"\n".join(sql),"-1"); run="ran" if r.returncode==0 else r.stderr.split("ERROR:")[1].strip().split("\n")[0]
        if not r.returncode and not drop and q(n,f"select count(*) from o join {ch} on o.id={ch}.r").stdout.strip()!="1": run="RAN-BUT-ROWS-DIFFER"
    return a,run,("refused" if p.returncode and "42804" in p.stderr else "planned" if not p.returncode else "OTHER "+p.stderr[:160]),"; ".join(sql)
C=[(b,t,ch,dr) for dr in(False,True) for b in B for t in T for ch in("l","z")]
with cf.ThreadPoolExecutor(4) as e: R=list(e.map(go,[(i,*c) for i,c in enumerate(C)]))
for dr in(False,True):
    print("### child column dropped" if dr else "### both sides changed"); n={}
    for a,r,p,s in R:
        if a[4]!=dr: continue
        c="FALSE REFUSAL" if r=="ran" and p=="refused" else "ok ran" if r=="ran" else "ok refused" if p=="refused" else "cast (not a key matter)" if "cannot be cast" in r else "MISSED" if "cannot be implemented" in r else "other: %s / %s"%(r,p)
        n.setdefault(c,[]).append("%s>%s to %s %s"%(*a[1],a[2],"child-first" if a[3]=="l" else "parent-first"))
    for c,v in sorted(n.items()): print(len(v),c); [print("   ",x) for x in (v if c[0] in "FM" else v[:3])]
print([s for a,r,p,s in R if a[1]==("int4","int4") and a[2]=="int64"][:3])
