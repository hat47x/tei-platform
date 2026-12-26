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

def rcn(b,d): return subprocess.run([b,"database-reconcile","-workspace",d,"-database","sales_core","-provider","sqlite","-actual",d+"/actual.json"],capture_output=True,text=True)
def case(col,line,b,uniq=True):
    sql=OT.replace("note TEXT","note "+col)%I+AU
    if not uniq: sql=(OT%I).replace("UNIQUE INDEX","INDEX")
    p=db2(sql); w=iws(line); return plan2("sqlite",w[0],p,b=b),w,p

def fkws():
    w=ws(); d=w[0]
    def f(p,s): open(d+"/"+p,"w").write(s)
    f("semantic/s/o.tei","namespace s\n\ndata O {\n    candidate-key K {\n        field s.o.id\n    }\n    attribute id type std.integer\n    attribute pid type std.integer\n    attribute note type std.text\n}\n")
    f("semantic/s/p.tei","namespace s\n\ndata P {\n    candidate-key PK {\n        field s.p.id\n    }\n    attribute id type std.integer\n}\n")
    f("databases/sales-core/persistence/p.tei","persist sales_core.p {\n    database sales_core\n    semantic s.p\n    table public.p\n\n    column s.p.id -> id storage int64 required\n\n    primary-key s.p.id\n}\n")
    f("databases/sales-core/persistence/o.tei","persist sales_core.o {\n    database sales_core\n    semantic s.o\n    table public.o\n\n    column s.o.id -> id storage int64 required\n    column s.o.pid -> pid storage int64 required\n    column s.o.note -> note storage text optional\n\n    primary-key s.o.id\n\n    foreign-key f_same {\n        source s.o.pid\n        references sales_core.p\n        target s.p.id\n    }\n}\n")
    return w
DB="CREATE TABLE p(id INTEGER NOT NULL, PRIMARY KEY(id)); INSERT INTO p VALUES(5); CREATE TABLE o(id INTEGER NOT NULL, pid INTEGER NOT NULL%s, PRIMARY KEY(id), CONSTRAINT f_same FOREIGN KEY(pid) REFERENCES p%s); INSERT INTO o VALUES(7,5%s);"
AB={"main":M,"fix":os.path.abspath(BIN["fix"]),"with #9453":B}
def adopt(x,p):
    w=fkws(); f=w[0]+"/a.json"; r=subprocess.run([x,"db-introspect","-provider","sqlite","-dsn",p,"-database","sales_core","-snapshot-out",f],capture_output=True,text=True); assert r.returncode==0,r.stderr
    r=subprocess.run([x,"adoption-plan","-workspace",w[0],"-observed",f,"-aspect","relations"],capture_output=True,text=True); return r.returncode,re.findall(r'"(toTable|undeclaredOnUpdate)": "([^"]*)"',r.stdout),r.stderr.strip()[-200:]
def effect(p,st=()):
    c=sqlite3.connect(p); [c.executescript(x) for x in st]; c.execute("PRAGMA foreign_keys=ON")
    try: c.execute("UPDATE p SET id=6 WHERE id=5"); r=c.execute("SELECT pid FROM o").fetchall()
    except sqlite3.Error as e: r=str(e)
    c.close(); return r
for act,named,eff in (("",0,"FOREIGN KEY constraint failed"),(" ON UPDATE NO ACTION",0,"FOREIGN KEY constraint failed"),(" ON UPDATE CASCADE",1,[(6,)]),(" ON UPDATE RESTRICT",1,"FOREIGN KEY constraint failed"),(" ON UPDATE CASCADE ON DELETE CASCADE",None,[(6,)])):
    print("## sqlite:",act or "(nothing stated)")
    q=DB%(", note TEXT","(id)"+act,",NULL"); less=DB%("","(id)"+act,"")
    ck("what the database does",effect(db2(q))==eff,effect(db2(q)))
    for who,x in AB.items():
        g=plan2("sqlite",fkws()[0],db2(q),b=x)
        if named is None: ck(who+": on-delete differs, refused",g[0]==2,g); continue
        ck(who+": nothing to change, "+("said" if named and who!="main" else "silent"),g[0]==0 and g[1]==[] and ("foreign-key-on-update" in g[2])==bool(named and who!="main"),g)
        if who=="main": continue
        p=db2(less); w=fkws(); g=plan2("sqlite",w[0],p,"-write-version",b=x); v=[open(os.path.join(a,f)).read() for a,_,fs in os.walk(w[0]+"/databases/sales-core/migrations") for f in fs]
        ck(who+": version adds only the column",g[0]==0 and len(v)==1 and v[0].count("ALTER TABLE")==1 and "ADD COLUMN" in v[0] and "UPDATE" not in v[0],(g[0],g[2],v))
        e=effect(p,['ALTER TABLE "main"."o" ADD COLUMN "note" TEXT;']); ck(who+": the action is still there afterwards",e==eff,e)
print("## the referenced table written in another case")
q=(DB%(", note TEXT","(ID) ON UPDATE CASCADE",",NULL")).replace("REFERENCES p","REFERENCES P")
for who,x in AB.items():
    g=plan2("sqlite",fkws()[0],db2(q),b=x); ck(who+": plan is empty",g[0]==0 and g[1]==[],g); a=adopt(x,db2(q)); ck(who+": adoption-plan",(("toTable","main.p") in a[1] and ("undeclaredOnUpdate","cascade") in a[1]) if who!="main" else ("toTable","main.P") in a[1],a)
print("## postgres")
for act,named in (("",0),(" ON UPDATE CASCADE",1)):
    q="CREATE TABLE p(id bigint PRIMARY KEY); CREATE TABLE o(id bigint PRIMARY KEY, pid bigint NOT NULL, note text, CONSTRAINT f_same FOREIGN KEY(pid) REFERENCES p(id)"+act+");"
    for who,x in AB.items():
        g=plan2("postgres",fkws()[0],dsn(pg(q)),b=x); ck(who+": "+(act or "(nothing stated)"),g[0]==0 and g[1]==[] and ("foreign-key-on-update f_same" in g[2])==bool(named and who!="main"),g)
print("## postgres: the plan drops the key, or keeps it for another reason")
def nofk():
    w=fkws(); a=w[0]+"/databases/sales-core/persistence/o.tei"; t=open(a).read(); i=t.index("    foreign-key"); open(a,"w").write(t[:i].rstrip()+"\n}\n"); return w
G="matching the mapping means dropping the foreign key"; Q="CREATE TABLE p(id bigint PRIMARY KEY); CREATE TABLE q(id bigint PRIMARY KEY); CREATE TABLE o(id bigint PRIMARY KEY, pid bigint NOT NULL, note text, CONSTRAINT f_same FOREIGN KEY(pid) REFERENCES %s(id) ON UPDATE CASCADE%s);"
for who,x in list(AB.items())[1:]:
    g=plan2("postgres",nofk()[0],dsn(pg(Q%("p",""))),b=x); ck(who+": the mapping has no key",g[0]==0 and "DROP CONSTRAINT" in " ".join(g[1]) and G in g[2] and "neither rewrites" not in g[2],g)
    g=plan2("postgres",nofk()[0],dsn(pg(Q%("q",""))),b=x); ck(who+": kept, it references an unmapped table",g[0]==0 and g[1]==[] and G not in g[2] and "kept foreign key f_same" in g[2] and "neither rewrites" in g[2],g)
    g=plan2("postgres",fkws()[0],dsn(pg(Q%("p"," ON DELETE CASCADE"))),b=x); ck(who+": on-delete differs too",G in g[2] and "neither rewrites" not in g[2],g)
    g=plan2("sqlite",fkws()[0],db2(DB%(", note TEXT","(id) ON UPDATE CASCADE",",NULL")),b=x); ck(who+": sqlite names the column","fk_o_0 on main.o (pid)" in g[2],g)
print("## sqlite folds ASCII letters only")
def ref(x,sql):
    p=db2(sql); f=p+".json"; r=subprocess.run([x,"db-introspect","-provider","sqlite","-dsn",p,"-database","sales_core","-snapshot-out",f],capture_output=True,text=True)
    if r.returncode: return r.returncode,r.stderr.strip()[-160:]
    t=[t for t in json.load(open(f))["tables"] if t["name"]=="c"][0]["foreignKeys"][0]; return t["referencedTable"],t["referencedColumns"]
A='CREATE TABLE "Ä"(k1 INTEGER PRIMARY KEY); '; a='CREATE TABLE "ä"(k2 INTEGER PRIMARY KEY); '
for who,x in list(AB.items())[1:]:
    ck(who+": both exist",ref(x,A+a+'CREATE TABLE c(x INTEGER REFERENCES "ä"(k2) ON UPDATE CASCADE);')==("ä",["k2"]),ref(x,A+a+'CREATE TABLE c(x INTEGER REFERENCES "ä"(k2) ON UPDATE CASCADE);'))
    ck(who+": the parent is missing",ref(x,A+'CREATE TABLE c(x INTEGER REFERENCES "ä"(k1));')==("ä",["k1"]),"")
    ck(who+": ASCII",ref(x,'CREATE TABLE p(id INTEGER PRIMARY KEY); CREATE TABLE c(x INTEGER REFERENCES P(id));')==("p",["id"]),"")
ck("with #9453: no columns named",ref(B,A+a+'CREATE TABLE c(x INTEGER REFERENCES "ä");')==("ä",["k2"]),ref(B,A+a+'CREATE TABLE c(x INTEGER REFERENCES "ä");'))
g=ref(B,A+'CREATE TABLE c(x INTEGER REFERENCES "ä");'); ck("with #9453: no columns named, the parent is missing",g[0]==1 and "ä" in g[1],g)
print("NG:",bad); sys.exit(bool(bad))
