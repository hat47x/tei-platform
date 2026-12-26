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


def go(prov,label,ddl,line="unique-index u on s.o.note",want=None):
    p=db2(ddl) if prov=="sqlite" else dsn(pg(ddl)); w=iws(line)
    try: g=plan2(prov,w[0],p)
    except AssertionError as e: print("rec",prov,label,"=> OBSERVE FAILS",str(e).strip()[-250:]); return
    act=open(w[0]+"/actual.json").read(); r=subprocess.run([B,"database-reconcile","-workspace",w[0],"-database","sales_core","-provider",prov,"-actual",w[0]+"/actual.json"],capture_output=True,text=True)
    v=re.findall(r'"verdict": "([^"]*)"',r.stdout)
    print("rec",prov,label,"=> plan",g[0],g[1],"| says:",g[2][:260],"| reconcile",r.returncode,v,r.stderr.strip()[-160:],"| in the observation:",[k for k in ("check","CHECK","twice","trigger","trg","NOCASE","view","STRICT","DEFERR","deferr") if k in act])
for prov,I in (("sqlite","INTEGER"),("postgres","bigint")):
    X="CREATE UNIQUE INDEX u ON o(note);"
    T="CREATE TABLE o(id "+I+" NOT NULL, pid "+I+"%s, note TEXT%s, PRIMARY KEY(id)%s);"+X
    go(prov,"plain",T%("","",""))
    go(prov,"CHECK",T%(" CHECK (pid > 0)","",""))
    go(prov,"CHECK, column missing","CREATE TABLE o(id "+I+" NOT NULL, note TEXT CHECK (length(note)>1), PRIMARY KEY(id));"+X)
    go(prov,"generated column","CREATE TABLE o(id "+I+" NOT NULL, pid "+I+", note TEXT, twice "+I+" GENERATED ALWAYS AS (pid*2) STORED, PRIMARY KEY(id));"+X)
    go(prov,"mapped column is generated","CREATE TABLE o(id "+I+" NOT NULL, pid "+I+" GENERATED ALWAYS AS (id*2) STORED, note TEXT, PRIMARY KEY(id));"+X)
    go(prov,"view",T%("","","")+"CREATE VIEW v AS SELECT id FROM o;")
    go(prov,"trigger",T%("","","")+("CREATE TRIGGER trg AFTER INSERT ON o BEGIN UPDATE o SET note='x' WHERE id=new.id; END;" if prov=="sqlite" else "CREATE FUNCTION f() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NEW; END'; CREATE TRIGGER trg BEFORE INSERT ON o FOR EACH ROW EXECUTE FUNCTION f();"))
go("sqlite","column COLLATE NOCASE","CREATE TABLE o(id INTEGER NOT NULL, pid INTEGER, note TEXT COLLATE NOCASE, PRIMARY KEY(id)); CREATE UNIQUE INDEX u ON o(note COLLATE BINARY);")
go("sqlite","virtual generated","CREATE TABLE o(id INTEGER NOT NULL, pid INTEGER AS (id*2) VIRTUAL, note TEXT, PRIMARY KEY(id)); CREATE UNIQUE INDEX u ON o(note);")
# Changes that need a table rebuild in SQLite, on a table with what the reader does not report.
FULL="CREATE TABLE o(id INTEGER NOT NULL, pid %s CHECK (pid > 0), note TEXT%s, twice INTEGER GENERATED ALWAYS AS (pid*2) STORED, PRIMARY KEY(id)); INSERT INTO o(id,pid,note) VALUES(7,1,'k'); CREATE UNIQUE INDEX u ON o(note); CREATE TABLE log(n); CREATE TRIGGER trg AFTER INSERT ON o BEGIN INSERT INTO log VALUES(new.id); END;"
for label,x in (("type differs",("TEXT","")),("nullability differs",("INTEGER NOT NULL","")),("extra unique constraint",("INTEGER"," UNIQUE"))):
    ddl=FULL%x; go("sqlite","rebuild: "+label,ddl)
    p=db2(ddl); w=iws("unique-index u on s.o.note"); g=plan2("sqlite",w[0],p)
    if g[0]==0 and g[1]:
        c=sqlite3.connect(p); q="select type,name,sql from sqlite_master where tbl_name='o' order by 1,2"; c.executescript("\n".join(g[1])); print("rec    after applying it:",c.execute(q).fetchall()); c.close()
    r=subprocess.run([B,"plan-migration","-workspace",w[0],"-database","sales_core","-provider","sqlite","-actual",w[0]+"/actual.json","-version",V(1),"-write-version"],capture_output=True,text=True); print("rec    -write-version:",r.returncode,r.stderr.strip()[-300:])
r=subprocess.run([B,"db-introspect","-provider","sqlite","-dsn","/nonexistent/dir/x.db","-database","sales_core"],capture_output=True,text=True); print("rec missing file =>",r.returncode,r.stdout[:200],r.stderr.strip()[-250:])
