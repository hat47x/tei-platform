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
print("## postgres, plan -> version -> apply")
apply_case("table",AUD,["public.legacy_audit"])
apply_case("view on the mapped table","CREATE VIEW v AS SELECT id FROM o;",["public.v"],"select id from v","7")
apply_case("materialized view","CREATE MATERIALIZED VIEW mv AS SELECT id FROM o;",[],"select id from mv","7")
apply_case("table that references the mapped one","CREATE TABLE legacy_audit(id bigint PRIMARY KEY, o_id bigint REFERENCES o(id), memo text); INSERT INTO legacy_audit VALUES(1,7,'keep me');",["public.legacy_audit"])
apply_case("table in another schema","CREATE SCHEMA old; CREATE TABLE old.t(memo text); INSERT INTO old.t VALUES('keep me');",[],"select memo from old.t")
apply_case("partitioned table","CREATE TABLE legacy_audit(id bigint, memo text) PARTITION BY RANGE (id); CREATE TABLE legacy_p PARTITION OF legacy_audit FOR VALUES FROM (0) TO (10); INSERT INTO legacy_audit VALUES(1,'keep me');",["public.legacy_audit"])
print("## postgres, others")
db=pg("CREATE TABLE o(id bigint PRIMARY KEY, note text);"+AUD); w=ws(); g=plan2("postgres",w[0],dsn(db)); ck("nothing to change: no statement",g[0]==0 and g[1]==[] and "kept public.legacy_audit:" in g[2],g); g=plan2("postgres",w[0],dsn(db),"-write-version"); rec("nothing to change, -write-version",g)
db=pg(T0+"".join(f"CREATE TABLE legacy_{i}(id bigint);" for i in range(300))); t=time.time(); g=plan2("postgres",ws()[0],dsn(db)); ck("300 undeclared tables",only_add(g),(g[0],g[1],"%.1fs"%(time.time()-t)))
db=pg("CREATE TABLE o(id bigint PRIMARY KEY, note varchar(5)); CREATE VIEW v AS SELECT note FROM o;"); w=ws(); g=plan2("postgres",w[0],dsn(db),"-write-version"); rec("a view on a column whose type changes: plan",g); g=run(B,db,w,V(1),"-allow-destructive",V(1)); ck("a view on a column whose type changes: refused by the database, unchanged",g.startswith("REFUSED") and "STATE IS WRONG" not in g,g)
db=pg(T0+AUD+"ALTER TABLE o ADD CONSTRAINT o_fk FOREIGN KEY (id) REFERENCES legacy_audit(id) NOT VALID;"); w=ws(); g=plan2("postgres",w[0],dsn(db)); ck("a foreign key of the mapped table to an undeclared one is kept",only_add(g) and "kept foreign key o_fk on public.o:" in g[2],g); plan2("postgres",w[0],dsn(db),"-write-version"); g=run(B,db,w,V(1)); ck("it is still there after apply",g=="applied" and psql(db,"select count(*) from pg_constraint where conname='o_fk'")=="1",g)
db,w=pg(T0+"CREATE TABLE p(id bigint);"),ws(); d=w[0]
h=d+"/hist.json"; open(h,"w").write('{"database":"sales_core","tool":"native","entries":[]}'); plan2("postgres",d,dsn(db))
for b in (M,B):
    r=subprocess.run([b,"database-reconcile","-workspace",d,"-database","sales_core","-provider","postgres","-actual",d+"/actual.json","-history",h],capture_output=True,text=True); ck("reconcile still reports the table "+("(main)" if b==M else "(fix)"),r.returncode==0 and "drop-table" in r.stdout,(r.returncode,r.stderr[:200]))
w=ws(); d=w[0]
import glob
src=glob.glob(d+"/**/persistence/*.tei",recursive=True)[0]; sem=[f for f in glob.glob(d+"/semantic/**/*.tei",recursive=True)][0]
print("rec workspace files",src[len(d):],sem[len(d):]); print("rec mapping",repr(open(src).read())); print("rec semantic",repr(open(sem).read()))
db=pg("CREATE TABLE o(id bigint PRIMARY KEY, legacy bigint UNIQUE, up bigint REFERENCES o(legacy)); INSERT INTO o VALUES(7,1,NULL);"); g=plan2("postgres",d,dsn(db)); ck("self reference to an unmapped column is kept",only_add(g) and "kept foreign key" in g[2],g)
db=pg("CREATE TABLE o(id bigint PRIMARY KEY, legacy bigint UNIQUE); ALTER TABLE o ADD CONSTRAINT o_fk FOREIGN KEY (id) REFERENCES o(legacy) NOT VALID;"); w=ws(); g=plan2("postgres",w[0],dsn(db)); ck("a foreign key from a mapped column to an unmapped one is kept",only_add(g) and "kept foreign key o_fk on public.o:" in g[2],g); print("rec main =>",plan2("postgres",w[0],dsn(db),b=M)[:2]); plan2("postgres",w[0],dsn(db),"-write-version"); g=run(B,db,w,V(1)); ck("it is still there after apply",g=="applied" and psql(db,"select count(*) from pg_constraint where conname='o_fk'")=="1",g)
db=pg("CREATE TABLE o(id bigint PRIMARY KEY); CREATE UNIQUE INDEX u ON o(id); CREATE TABLE audit(oid bigint); ALTER TABLE audit ADD FOREIGN KEY (oid) REFERENCES o(id);"); w=ws(); rec("kept table, unmapped unique index beside the key",plan2("postgres",w[0],dsn(db)))
db=pg("CREATE TABLE o(id bigint NOT NULL); CREATE UNIQUE INDEX u ON o(id); CREATE TABLE audit(oid bigint REFERENCES o(id)); ALTER TABLE o ADD PRIMARY KEY (id);"); w=ws(); g=plan2("postgres",w[0],dsn(db)); ck("pg: the unique index a kept table references is kept",only_add(g) and "kept index u on public.o" in g[2],g); plan2("postgres",w[0],dsn(db),"-write-version"); g=run(B,db,w,V(1)); ck("pg: applied, index and key left",g=="applied" and psql(db,"select (select count(*) from pg_indexes where indexname='u')||'|'||(select count(*) from pg_constraint where contype='f')")=="1|1",g)
print("## sqlite")
def lite(sql):
    global n; n+=1; p=f"/tmp/u{n}.db"; c=sqlite3.connect(p); c.executescript("CREATE TABLE o(id INTEGER NOT NULL, PRIMARY KEY(id)); INSERT INTO o VALUES(7);"+sql); c.close(); return p
for label,sql,k in (("table",AUD,"main.legacy_audit"),("view","CREATE VIEW v AS SELECT id FROM o;","main.v"),("table that references the mapped one","CREATE TABLE legacy_audit(id INTEGER PRIMARY KEY, o_id INTEGER REFERENCES o(id), memo TEXT); INSERT INTO legacy_audit VALUES(1,7,'keep me');","main.legacy_audit")):
    p=lite(sql); g=plan2("sqlite",ws()[0],p); ck(label+": plan",only_add(g) and ("kept "+k+":") in g[2],g); print("rec",label+": main","=>",plan2("sqlite",ws()[0],p,b=M)[:2])
    c=sqlite3.connect(p); [c.executescript(s) for s in g[1]]; ck(label+": still there after the plan is run",c.execute("select count(*) from "+k.split(".")[1]).fetchone()[0]==1,c.execute("select name from sqlite_master where type in ('table','view') order by 1").fetchall()); c.close()
n+=1; p=f"/tmp/u{n}.db"; c=sqlite3.connect(p); c.executescript("CREATE TABLE legacy_audit(id INTEGER PRIMARY KEY); CREATE TABLE o(id INTEGER NOT NULL REFERENCES legacy_audit(id), PRIMARY KEY(id));"); c.close(); g=plan2("sqlite",ws()[0],p); ck("a foreign key of the mapped table to an undeclared one is kept",only_add(g) and "kept foreign key" in g[2],g)
PREV=os.path.abspath(BIN["prev"])
OT="CREATE TABLE o(id INTEGER NOT NULL, note TEXT%s, PRIMARY KEY(id)); INSERT INTO o(id,note) VALUES(7,'k');"; AU="CREATE TABLE audit(n TEXT REFERENCES o(note)); INSERT INTO audit VALUES('k');"; UI="CREATE UNIQUE INDEX u ON o(note);"
def db2(sql):
    global n; n+=1; p=f"/tmp/u{n}.db"; c=sqlite3.connect(p); c.executescript(sql); c.close(); return p
def usable(c,t,col):
    def ins(v):
        try: c.execute(f"INSERT INTO {t}({col}) VALUES(?)",(v,)); return "ok"
        except sqlite3.Error as e: return str(e)
        finally: c.rollback()
    c.execute("PRAGMA foreign_keys=ON"); return ins("k"),ins("absent"),c.execute("select count(*) from o").fetchone()[0],c.execute(f"select count(*) from {t}").fetchone()[0]
GOOD=("ok","FOREIGN KEY constraint failed",1,1)
for label,sql,t,col,brk in (("unique index",OT%""+AU+UI,"audit","n",True),("unique constraint",OT%" UNIQUE"+AU,"audit","n",False),("two columns, other order",OT%""+"CREATE TABLE audit(n TEXT, i INTEGER DEFAULT 7, FOREIGN KEY(i,n) REFERENCES o(id,note)); INSERT INTO audit(n) VALUES('k'); CREATE UNIQUE INDEX u ON o(note,id);","audit","n",True)):
    for who,b2 in (("before",PREV),("after",B)):
        p=db2(sql); c=sqlite3.connect(p); a0=usable(c,t,col); c.close(); g=plan2("sqlite",ws()[0],p,b=b2); c=sqlite3.connect(p)
        if g[0]==0: [c.executescript(s) for s in g[1]]
        a1=usable(c,t,col); c.close(); lab=f"sqlite, {label} a kept table references, {who} this change"
        if who=="before": print("rec",lab,"=>",g[:2],a0,a1,g[2][-150:])
        else: ck(lab,a0==GOOD and a1==GOOD and g[0]==0 and g[1]==[] and "a foreign key that is kept references it" in g[2],(g,a0,a1))
        if who=="before" and brk: ck("... the counterexample is real","mismatch" in a1[0],a1)
p=db2("CREATE TABLE o(id INTEGER NOT NULL, note TEXT NOT NULL PRIMARY KEY); INSERT INTO o VALUES(7,'k');"+AU); g=plan2("sqlite",ws()[0],p); ck("sqlite, primary key change under a kept table writes no plan",g[0]!=0,g)
p=db2(OT%""+UI); g=plan2("sqlite",ws()[0],p); ck("sqlite control: an unreferenced unique index is still dropped",g[0]==0 and len(g[1])==1 and "DROP INDEX" in g[1][0],g)
p=lite("CREATE TABLE tei_migration_history(version TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL, tool TEXT NOT NULL);"); g=plan2("sqlite",ws()[0],p); ck("TEI's own history is not listed as kept",only_add(g) and "history" not in g[2],g)
print("NG:",bad); sys.exit(bool(bad))
