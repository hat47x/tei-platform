"""#7154 proposal C, expectation written first: a version with neither parent nor based-on is refused when a version named before it is not applied
or one named after it is; a refusal changes nothing; every other version behaves as before."""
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
def step(label,db,w,v,expect,text=""):
    global bad; got=run(B,db,w,v,"-allow-destructive",v); ok=got.startswith(expect) and "STATE IS WRONG" not in got and text in got; bad+=not ok; print("  ","ok " if ok else "NG ",label,v,"=>",got[:420])
def three(*lines):
    w=ws()
    for i,l in enumerate(lines,1): write(w,V(i),l,VIEW%i)
    return w
BEFORE="comes before it in text order"; AFTER="comes after it in text order"
def run_full(db,w,v):
    r=subprocess.run([B,"migration-apply","-workspace",w[0],"-version",v,"-instance",w[1]+".dev","-apply","-allow-destructive",v],capture_output=True,text=True,env={**os.environ,"TEI_PROBE_CREDENTIAL":dsn(db)}); return r.stdout
print("## 1 by hand, in order, then reversed")
db=new(""); w=three("",""); step("",db,w,V(1),"applied"); step("",db,w,V(2),"applied")
db=new(""); step("reversed",db,w,V(2),"REFUSED",BEFORE); step("",db,w,V(1),"applied"); step("",db,w,V(2),"applied"); assert psql(db,"select n from public.v")=="2"
print("## 2 parent"); db=new(""); w=three("","parent "+V(1)); step("",db,w,V(2),"REFUSED","requires parent"); step("",db,w,V(1),"applied"); step("",db,w,V(2),"applied")
print("## 3 gap"); db=new(""); w=three("","",""); step("",db,w,V(1),"applied"); step("",db,w,V(3),"REFUSED",BEFORE); step("",db,w,V(2),"applied"); step("",db,w,V(3),"applied"); assert psql(db,"select n from public.v")=="3"
print("## 3b the later one names an older parent, then the skipped one"); db=new(""); w=three("","","parent "+V(1)); step("",db,w,V(1),"applied"); step("still skips",db,w,V(3),"applied"); step("would go back",db,w,V(2),"REFUSED",AFTER); assert psql(db,"select n from public.v")=="3"
print("## 4 documented flow: an older version stays, the first version is planned"); db=new(""); w=three(""); c=plan(B,db,w,V(2)); assert c[0]==0,c; step("",db,w,V(2),"applied")
print("## 5 existing database, observed line; then the next by hand"); db=new(NEW); w=three(""); write(w,V(2),"",DATA); c,l=line(db,w); assert c==0,l; write(w,V(2),l,DATA); step("",db,w,V(2),"applied")
write(w,V(3),"",VIEW%3); step("no line",db,w,V(3),"REFUSED",BEFORE); m=run_full(db,w,V(3)); assert "Apply" not in m and "write a new version" in m,m; write(w,V(3),"parent "+V(2),VIEW%3); step("with parent",db,w,V(3),"applied")
print("## 6 existing database without history: the earlier message stays first"); db=new(NEW); w=three("",""); step("",db,w,V(2),"REFUSED","no migration history")
print("## 7 versions of another definition do not count"); db=new(""); w=three("",""); step("",db,w,V(1),"applied"); o=ws("other_core"); write(o,V(2),"",VIEW%9); c,l=line(db,o); assert c==0,l; write(o,V(2),l,"schema sql postgres {\n        CREATE TABLE public.other (id bigint);\n    }"); step("other definition",db,o,V(2),"applied"); step("own next",db,w,V(2),"applied")
print("\nNG:",bad); sys.exit(bool(bad))
