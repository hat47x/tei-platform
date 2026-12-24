"""#7154, order of versions with migration-apply -version. Records what the current main does; "A" is what proposal A
(history empty -> only the first version, by name) would answer for the same step. No expectation is asserted except that a refusal changes nothing."""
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

def names(w): d,core,_=w; return sorted(os.listdir(f"{d}/databases/{core.replace('_','-')}/migrations"))
def step(label,db,w,v,first=None):
    has=psql(db,"select to_regclass('public.tei_migration_history') is not null")=="t"
    empty=not has or psql(db,f"select count(*) from public.tei_migration_history where database='{w[1]}'")=="0"
    a="refuse" if empty and names(w)[0]!=v else "allow"
    global bad; got=run(B,db,w,v,"-allow-destructive",v); bad+="STATE IS WRONG" in got; print(f"   {label} [{v}] main={got[:210]} || A={a}")
DATA="data sql postgres {\n        UPDATE public.o SET note = 'x';\n    }"
VIEW="schema sql postgres {\n        CREATE OR REPLACE VIEW public.v AS SELECT %d AS n;\n    }"
def val(db): return psql(db,"select n from public.v")
print("## 1 two versions by hand, no parent: in order, then reversed")
for order in(("20261224_001","20261224_002"),("20261224_002","20261224_001")):
    db=new(""); w=ws(); write(w,"20261224_001","",VIEW%1); write(w,"20261224_002","",VIEW%2)
    for v in order: step("",db,w,v)
    print("   final value",val(db))
print("## 2 the later one names its parent"); db=new(""); w=ws(); write(w,"20261224_001","",VIEW%1); write(w,"20261224_002","parent 20261224_001",VIEW%2); step("",db,w,"20261224_002"); step("",db,w,"20261224_001"); step("",db,w,"20261224_002"); print("   final value",val(db))
print("## 3 a gap when history is not empty"); db=new(""); w=ws()
for i in(1,2,3): write(w,f"20261224_00{i}","",VIEW%i)
for v in("20261224_001","20261224_003","20261224_002"): step("",db,w,v)
print("   final value",val(db))
print("## 4 empty database, the Workspace ships an older version, the new first version is planned (the documented flow)"); db=new(""); w=ws(); write(w,"20261224_001","",VIEW%1)
print("   plan",plan(B,db,w,"20261224_002")[0]); src=open(f"{w[0]}/databases/sales-core/migrations/20261224_002/migration.tei").read(); print("   planned version has parent:", "parent" in src, "based-on:", "based-on" in src); step("",db,w,"20261224_002")
print("## 5 existing database, an older version is declared, first version by hand with the observed line (#9402)"); db=new(NEW); w=ws(); write(w,"20261224_001","",VIEW%1); write(w,"20261224_002","",DATA); c,l=line(db,w); assert c==0,l; write(w,"20261224_002",l,DATA); step("",db,w,"20261224_002")
print("## 6 two planned versions, the later one first"); db=new(""); w=ws(); plan(B,db,w,"20261224_001"); step("",db,w,"20261224_001"); psql(db,"ALTER TABLE public.o DROP COLUMN note"); print("   plan",plan(B,db,w,"20261224_002")[0]); db2=new(""); step("on another empty database",db2,w,"20261224_002")
print("\nstate wrong:",bad); sys.exit(bool(bad))
