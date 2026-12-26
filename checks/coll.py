"""#7154, after the change: the Workspace adds one optional column to public.o. What does the database's own, undeclared table do to the plan?
Expected of a useful tool: ADD COLUMN only, the undeclared table reported as kept, its row untouched (as for an undeclared column, #9328). Expectations are written before the run. main = before the change."""
import json,os,re,shutil,subprocess,sys,tempfile
SRC=sys.argv[1]; BIN=dict(x.split("=") for x in sys.argv[2:]); n=0
def psql(db,s):
    r=subprocess.run(["psql","-h","127.0.0.1","-U","postgres","-d",db,"-v","ON_ERROR_STOP=1","-AtqX"],input=s,capture_output=True,text=True); assert r.returncode==0,r.stderr; return r.stdout.strip()
def ws(core="sales_core"):
    d=tempfile.mkdtemp(); u=core.replace("_","-")
    def w(p,s): p=os.path.join(d,p); os.makedirs(os.path.dirname(p),exist_ok=True); open(p,"w").write(s)
    w("tei.workspace.yaml","workspace: probe\nformatVersion: 1\nsources:\n  - plugins\n  - bundles\n  - semantic\n  - databases\n  - environments\n")
    w(f"databases/{u}/database.tei",f"database {core} {{\n    kind relational\n    ownership managed-here\n    uses semantic s\n}}\n")
    w("semantic/s/o.tei","namespace s\n\ndata O {\n    candidate-key K {\n        field s.o.id\n    }\n    attribute id type std.integer\n    attribute note type std.text\n}\n")
    w(f"databases/{u}/persistence/o.tei",f"persist {core}.o {{\n    database {core}\n    semantic s.o\n    table public.o\n\n    column s.o.id -> id storage int64 required\n    column s.o.note -> note storage text optional\n\n    primary-key s.o.id\n}}\n")
    w("environments/development/environment.tei",f"environment development {{\n    bundle tei.reference.providers ^1\n    database-instance {core}.dev {{\n        definition {core}\n        provider postgres\n    }}\n\n    resource secret database-credential -> development.{core}.migration_credential inject environment \"TEI_PROBE_CREDENTIAL\" refresh live\n}}\n")
    for x in("plugins","bundles"): shutil.copytree(f"{SRC}/reference/workspace/{x}",f"{d}/{x}")
    def hand(v,sql): w(f"databases/{u}/migrations/{v}/migration.tei",f"migration {v} {{\n    database {core}\n    recovery forward-fix\n\n    schema sql postgres {{\n        {sql}\n    }}\n}}\n")
    return d,core,hand
def dsn(db): return f"postgres://postgres:local_fixture_only@127.0.0.1:5432/{db}?sslmode=disable"
STATE="select n.nspname,c.relname,c.relkind,(select string_agg(attname||':'||atttypid::regtype,',' order by attnum) from pg_attribute where attrelid=c.oid and attnum>0 and not attisdropped) from pg_class c join pg_namespace n on n.oid=c.relnamespace where n.nspname not like 'pg_%' and n.nspname<>'information_schema' order by 1,2"
def state(db):
    s=psql(db,STATE)
    for t in("o","tei_migration_history"):
        if f"public|{t}|" in s: s+="\n"+psql(db,f"select * from public.{t} order by 1")
    return s
def run(b,db,w,v,*a):
    d,core,_=w; before=state(db)
    r=subprocess.run([b,"migration-apply","-workspace",d,"-version",v,"-instance",core+".dev","-apply",*a],capture_output=True,text=True,env={**os.environ,"TEI_PROBE_CREDENTIAL":dsn(db)})
    try: m=(json.loads(r.stdout).get("error") or {}).get("message","")
    except ValueError: m=r.stdout+r.stderr
    same=state(db)==before
    return ("applied" if r.returncode==0 else "REFUSED")+("" if same==(r.returncode!=0) else " BUT STATE IS WRONG")+(" | "+" ".join(m.split())[:330] if r.returncode else "")
def plan(b,db,w,v):
    d,core,_=w; a=d+"/actual.json"
    r=subprocess.run([b,"db-introspect","-provider","postgres","-dsn",dsn(db),"-database",core,"-snapshot-out",a],capture_output=True,text=True); assert r.returncode==0,r.stderr
    r=subprocess.run([b,"plan-migration","-workspace",d,"-database",core,"-provider","postgres","-actual",a,"-version",v,"-write-version"],capture_output=True,text=True)
    return r.returncode,(r.stderr or r.stdout).strip()[-200:]
OLD="CREATE TABLE public.o(id int8 PRIMARY KEY); INSERT INTO public.o VALUES(1);"; NEW="CREATE TABLE public.o(id int8 PRIMARY KEY, note text); INSERT INTO public.o VALUES(1,NULL);"
ADD="CREATE TABLE public.extra (id bigint);"; UPD="UPDATE public.o SET note = 'x';"

B=os.path.abspath(BIN["pr"]); bad=0
def new(setup):
    global n; n+=1; db=f"a{n}"; psql("postgres",f"CREATE DATABASE {db} TEMPLATE template0"); psql(db,setup); return db
def line(db,w,database=None):
    d,core,_=w; a=d+"/actual.json"
    r=subprocess.run([B,"db-introspect","-provider","postgres","-dsn",dsn(db),"-database",core,"-snapshot-out",a],capture_output=True,text=True); assert r.returncode==0,r.stderr
    r=subprocess.run([B,"migration-fingerprint","-workspace",d,"-database",database or core,"-actual",a],capture_output=True,text=True); return r.returncode,(r.stdout+r.stderr).strip()
def write(w,v,based,body):
    d,core,_=w; p=f"{d}/databases/{core.replace('_','-')}/migrations/{v}/migration.tei"; os.makedirs(os.path.dirname(p),exist_ok=True)
    open(p,"w").write(f"migration {v} {{\n    database {core}\n    recovery forward-fix\n    {based}\n    {body}\n}}\n")


DATA="data sql postgres {\n        UPDATE public.o SET note = 'x';\n    }"
VIEW="schema sql postgres {\n        CREATE OR REPLACE VIEW public.v AS SELECT %d AS n;\n    }"
V=lambda i:f"20261224_00{i}"


import sqlite3
B=os.path.abspath(BIN["pr"]); M=os.path.abspath(BIN["main"])
def ck(label,ok,got):
    global bad; bad+=not ok; print("ok " if ok else "NG ",label,"=>",got)
def rec(label,got): print("rec",label,"=>",got)
def plan2(prov,d,where,*a,b=None):
    b=b or B
    act=d+"/actual.json"; r=subprocess.run([b,"db-introspect","-provider",prov,"-dsn",where,"-database","sales_core","-snapshot-out",act],capture_output=True,text=True); assert r.returncode==0,r.stderr
    r=subprocess.run([b,"plan-migration","-workspace",d,"-database","sales_core","-provider",prov,"-actual",act,"-version",V(1),*a],capture_output=True,text=True)
    out=(sum((x.get("statements") or [] for x in json.loads(r.stdout).get("realizations",[])),[]) if r.returncode==0 and not a else r.stdout.strip()[-300:])
    return r.returncode,out," ".join(r.stderr.split())

import time
T0="CREATE TABLE o(id bigint PRIMARY KEY); INSERT INTO o VALUES(7);"; AUD="CREATE TABLE legacy_audit(id bigint PRIMARY KEY, memo text); INSERT INTO legacy_audit VALUES(1,'keep me');"
def pg(sql): db=new(sql); return db
def only_add(g): return g[0]==0 and len(g[1])==1 and "ADD COLUMN" in g[1][0]
def apply_case(label,extra,kept,rows="select memo from legacy_audit",want="keep me"):
    db=pg(T0+extra); w=ws(); g=plan2("postgres",w[0],dsn(db)); ck(label+": plan",only_add(g) and all(("kept "+k+":") in g[2] for k in kept),g)
    m=plan2("postgres",ws()[0],dsn(db),b=M); print("rec",label+": main","=>",m[0],m[1],m[2][:120])
    g=plan2("postgres",w[0],dsn(db),"-write-version"); ck(label+": version written",g[0]==0,g[:2]); g=run(B,db,w,V(1)); ck(label+": applied",g=="applied",g)
    ck(label+": column there, rows kept",psql(db,"select id||'|'||coalesce(note,'-') from o")=="7|-" and psql(db,rows)==want,psql(db,rows)); return db,w
def db2(sql):
    global n; n+=1; p=f"/tmp/u{n}.db"; c=sqlite3.connect(p); c.executescript(sql); c.close(); return p
def usable(c,t,col):
    def ins(v):
        try: c.execute(f"INSERT INTO {t}({col}) VALUES(?)",(v,)); return "ok"
        except sqlite3.Error as e: return str(e)
        finally: c.rollback()
    c.execute("PRAGMA foreign_keys=ON"); return ins("k"),ins("absent"),c.execute("select count(*) from o").fetchone()[0],c.execute(f"select count(*) from {t}").fetchone()[0]

import glob
def iws(line):
    w=ws(); d=w[0]
    open(d+"/semantic/s/o.tei","w").write("namespace s\n\ndata O {\n    candidate-key K {\n        field s.o.id\n    }\n    attribute id type std.integer\n    attribute pid type std.integer\n    attribute note type std.text\n}\n")
    open(d+"/databases/sales-core/persistence/o.tei","w").write("persist sales_core.o {\n    database sales_core\n    semantic s.o\n    table public.o\n\n    column s.o.id -> id storage int64 required\n    column s.o.pid -> pid storage int64 optional\n    column s.o.note -> note storage text optional\n\n    primary-key s.o.id\n\n    "+line+"\n}\n"); return w
OT="CREATE TABLE o(id %s NOT NULL, pid %s, note TEXT, PRIMARY KEY(id)); INSERT INTO o VALUES(7,1,'k'); CREATE UNIQUE INDEX u ON o(note);"; AU="CREATE TABLE audit(n TEXT REFERENCES o(note)); INSERT INTO audit VALUES('k');"
MSG="index u on %s.o: the mapping replaces it, but a foreign key that is kept references it"

def ux(name,col,*opts): return "unique-index "+name+" {\n        key attribute s.o."+col+" {\n"+"".join("            "+o+"\n" for o in opts)+"        }\n    }"
NC='collation "NOCASE"'; P="unique-index u on s.o.pid"; N="unique-index u2 on s.o.note"
I=("INTEGER","INTEGER"); OK=("ok","FOREIGN KEY constraint failed",1,1)
def lite(line,x,col="TEXT"):
    p=db2(OT.replace("note TEXT","note "+col)%I+AU); w=iws(line); g=plan2("sqlite",w[0],p,b=x); c=sqlite3.connect(p)
    if g[0]==0: [c.executescript(s) for s in g[1]]
    a=usable(c,"audit","n"); c.close(); return g,a,w,p
print("## counterexamples: main plans them and the kept table breaks; the candidate refuses by name")
for label,line in (("u moves, u2 takes the column with NOCASE",P+"\n    "+ux("u2","note",NC)),("u itself becomes NOCASE",ux("u","note",NC)),("u itself becomes NOCASE desc, no second index",ux("u","note",NC,"order desc"))):
    g,a,_,_=lite(line,M); ck("main: "+label,g[0]==0 and "mismatch" in a[0],(g,a))
    g,a,w,p=lite(line,B); ck("fix: "+label,g[0]==2 and MSG%"main" in g[2] and a==OK,(g,a))
    g=plan2("sqlite",w[0],p,"-write-version"); ck("fix: no version is written",g[0]==2 and not glob.glob(w[0]+"/databases/sales-core/migrations/**/*.tei",recursive=True),g[0])
print("## controls: same result before and after, the kept table works")
for label,line,col in (("u moves, u2 plain",P+"\n    "+N,"TEXT"),("u itself desc",ux("u","note","order desc"),"TEXT"),("NOCASE under another name",ux("u2","note",NC),"TEXT"),("column is NOCASE, u2 plain",P+"\n    "+N,"TEXT COLLATE NOCASE"),("column is NOCASE, u2 states NOCASE",P+"\n    "+ux("u2","note",NC),"TEXT COLLATE NOCASE")):
    r=[lite(line,x,col)[:2] for x in (M,B)]; ck(label,r[0]==r[1] and r[0][0][0]==0 and r[0][1][0]=="ok",r[1])
print("## recorded, no expectation")
for label,line,col in (("u2 states BINARY",P+"\n    "+ux("u2","note",'collation "BINARY"'),"TEXT"),):
    for who,x in (("main",M),("fix",B)): rec(label+": "+who,lite(line,x,col)[:2])
for label,line,col,idx in (("UNCHANGED plain u","unique-index u on s.o.note","TEXT","note"),("UNCHANGED NOCASE u on a NOCASE column",ux("u","note",NC),"TEXT COLLATE NOCASE","note"),("CONTROL unchanged non-unique u","index u on s.o.note","TEXT","plain")):
    for who,x in (("main",M),("fix",B)):
        sql=OT.replace("note TEXT","note "+col)%I; sql=sql.replace("UNIQUE INDEX","INDEX") if idx=="plain" else sql+AU
        p=db2(sql); rec(label+": "+who,plan2("sqlite",iws(line)[0],p,b=x)[:2])
print("## postgres")
line=P+"\n    "+ux("u2","note",'collation "pg_catalog.C"')
db=pg(OT%("bigint","bigint")+AU); w=iws(line); g=plan2("postgres",w[0],dsn(db),"-write-version",b=M); rec("main plans",g[:2]); rec("main applies",run(M,db,w,V(1)))
g=plan2("postgres",iws(line)[0],dsn(db)); ck("fix: refused by name",g[0]==2 and MSG%"public" in g[2],g)
line=P+"\n    "+N; w=iws(line); g=plan2("postgres",w[0],dsn(db),"-write-version",b=M); rec("control, plain u2: main plans",g[:2]); rec("control, plain u2: main applies",run(M,db,w,V(1)))
db=pg("CREATE TABLE o(id bigint NOT NULL, pid bigint, note TEXT, PRIMARY KEY(id)); CREATE UNIQUE INDEX u ON o(note);"); rec("postgres UNCHANGED plain u: main",plan2("postgres",iws("unique-index u on s.o.note")[0],dsn(db),b=M)[:2])
print("NG:",bad); sys.exit(bool(bad))
