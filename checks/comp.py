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
ND=os.path.abspath(BIN["nd"]); H='CREATE TABLE tei_migration_history("database" text NOT NULL,"version" text NOT NULL,"state" text NOT NULL,"checksum" text NOT NULL,"applied_at" text NOT NULL,"tool" text NOT NULL,PRIMARY KEY("database","version"));'
DB="CREATE TABLE p(id INTEGER NOT NULL, PRIMARY KEY(id)); INSERT INTO p VALUES(5); CREATE TABLE o(id INTEGER NOT NULL, pid INTEGER NOT NULL%s, PRIMARY KEY(id), CONSTRAINT f_same FOREIGN KEY(pid) REFERENCES p%s); INSERT INTO o VALUES(7,5%s);"
FKB=os.path.abspath(BIN["fk"])
print("## a foreign key in the model, main alone and with the fix")
def sql(x): r=subprocess.run([x,"desired-schema","-workspace",fkws()[0],"-database","sales_core","-provider","sqlite","-format","sql"],capture_output=True,text=True); assert r.returncode==0,r.stderr; return r.stdout
def load(t):
    try: return db2(t)
    except sqlite3.Error as e: return "SQLITE: "+str(e)
r=load(sql(M)); ck("main: its own SQL is a syntax error",r.startswith("SQLITE: near"),(r,[l for l in sql(M).splitlines() if "REFERENCES" in l]))
g=plan2("sqlite",fkws()[0],db2(DB%(", note TEXT","(id)",",NULL")),b=M); ck("main: a matching database is refused",g[0]==2 and "table rebuild" in g[2],g)
for who,x in (("alone",FKB),("composed",B)):
    p=load(sql(x)); assert not p.startswith("SQLITE"),p; g=plan2("sqlite",fkws()[0],p,b=x); ck("its own SQL loads and nothing is left to change: "+who,g[0]==0 and g[1]==[],g)
    c=sqlite3.connect(p); c.execute("PRAGMA foreign_keys=ON"); c.execute("INSERT INTO p VALUES(5)"); c.execute("INSERT INTO o VALUES(7,5,NULL)"); 
    try: c.execute("INSERT INTO o VALUES(8,6,NULL)"); e="accepted"
    except sqlite3.Error as z: e=str(z)
    c.close(); ck("the key is enforced: "+who,e=="FOREIGN KEY constraint failed",e)
def uws():
    w=fkws(); q=w[0]+"/databases/sales-core/persistence/o.tei"; t=open(q).read(); assert t.count("    foreign-key f_same")==1; open(q,"w").write(t.replace("    foreign-key f_same","    unique once {\n        attribute s.o.note\n    }\n\n    foreign-key f_same")); return w
for who,x in (("main",M),("alone",FKB)):
    r=subprocess.run([x,"desired-schema","-workspace",uws()[0],"-database","sales_core","-provider","sqlite","-format","sql"],capture_output=True,text=True); assert r.returncode==0,r.stderr
    g=plan2("sqlite",uws()[0],db2(r.stdout.replace('"main"."p" (','"p" (')),b=x); ck("a named unique constraint: "+who,(g[0]==2 and "table rebuild" in g[2]) if who=="main" else (g[0]==0 and g[1]==[]),g)
g=plan2("sqlite",uws()[0],db2(DB%(", note TEXT","(id)",",NULL")),b=FKB); ck("a missing unique constraint is still a difference",g[0]==2 and "table rebuild" in g[2],g)
print("## the mapped foreign key needs a unique index the mapping drops")
def cws(line,fk=True):
    w=fkws(); a=w[0]+"/semantic/s/p.tei"; t=open(a).read(); open(a,"w").write(t.replace("    attribute id type std.integer\n","    attribute id type std.integer\n    attribute code type std.integer\n    attribute alt type std.integer\n"))
    a=w[0]+"/databases/sales-core/persistence/p.tei"; t=open(a).read(); open(a,"w").write(t.replace("required\n\n    primary-key s.p.id\n","required\n    column s.p.code -> code storage int64 optional\n    column s.p.alt -> alt storage int64 optional\n\n    primary-key s.p.id\n"+(("\n    "+line+"\n") if line else "")))
    a=w[0]+"/databases/sales-core/persistence/o.tei"; t=open(a).read(); t=t.replace("target s.p.id","target s.p.code")
    if not fk: i=t.index("    foreign-key"); t=t[:i].rstrip()+"\n}\n"
    open(a,"w").write(t); return w
PU="CREATE TABLE p(id %s NOT NULL, code %s, alt %s, PRIMARY KEY(id)); CREATE UNIQUE INDEX u ON p(code); INSERT INTO p VALUES(5,5,5); CREATE TABLE o(id %s NOT NULL, pid %s NOT NULL, note TEXT, PRIMARY KEY(id), CONSTRAINT f_same FOREIGN KEY(pid) REFERENCES p(code)); INSERT INTO o VALUES(7,5,NULL);"
for prov,ty in (("sqlite","INTEGER"),("postgres","bigint")):
    def P(line,fk=True):
        q=PU%((ty,)*5); return plan2(prov,cws(line,fk)[0],db2(q) if prov=="sqlite" else dsn(pg(q)),b=FKB)
    g=P("unique-index u on s.p.code"); ck(prov+": stays in the mapping",g[0]==0 and g[1]==[],g)
    g=P(""); ck(prov+": dropped from the mapping, kept and said",g[0]==0 and g[1]==[] and "kept index u on" in g[2],g)
    for label,line in (("moved","unique-index u on s.p.alt"),("not unique","index u on s.p.code")): g=P(line); ck(prov+": "+label+", refused by name",g[0]==2 and "index u on" in g[2],g)
g=plan2("postgres",cws("",False)[0],dsn(pg(PU%(("bigint",)*5))),b=FKB); rec("postgres: the foreign key goes too",g); ck("postgres: the index may go with the key",g[0]==0 and "DROP CONSTRAINT" in " ".join(g[1]) and "DROP INDEX" in " ".join(g[1]),g)
g=plan2("postgres",cws("")[0],dsn(pg(PU%(("bigint",)*5))),b=M); rec("postgres, main",g)
print("## a kept foreign key to a column the mapping does not name")
for prov,ty in (("sqlite","INTEGER"),("postgres","bigint")):
    q="CREATE TABLE p(id %s NOT NULL, code %s, alt %s, legacy %s, PRIMARY KEY(id)); CREATE UNIQUE INDEX u ON p(code,legacy); INSERT INTO p VALUES(5,5,5,5); CREATE TABLE o(id %s NOT NULL, pid %s NOT NULL, note TEXT, PRIMARY KEY(id), FOREIGN KEY(pid,id) REFERENCES p(code,legacy)); INSERT INTO o VALUES(5,5,NULL);"%((ty,)*6)
    for who,x in (("main",M),("fix",FKB)):
        g=plan2(prov,cws("unique-index u on s.p.code",False)[0],db2(q) if prov=="sqlite" else dsn(pg(q)),b=x); rec(f"{prov} narrowed, {who}",g)
        if who=="fix": ck(prov+": narrowed, refused by name",g[0]==2 and "index u on" in g[2],g)
print("## #9453 composed: a key without its columns plans like one that names them")
def pair(label,make,w,want):
    r=[]
    for cols in ("(id)",""):
        p=db2(make(cols)); g=plan2("sqlite",w()[0],p); r.append(g)
    ck(label+": same as the named form",r[0]==r[1],r[1]); ck(label+": plan",want(r[1]),r[1][:2]); return p,r[1]
pair("mapped on both sides, nothing to change",lambda c:DB%(", note TEXT",c,",NULL"),fkws,lambda g:g[0]==0 and g[1]==[])
p,g=pair("one column to add",lambda c:DB%("",c,""),fkws,lambda g:g[0]==0 and len(g[1])==1 and "ADD COLUMN" in g[1][0])
c=sqlite3.connect(p); [c.executescript(x) for x in g[1]]; c.execute("PRAGMA foreign_keys=ON"); ck("applied: rows and the key stay",c.execute("select * from o").fetchall()==[(7,5,None)] and c.execute("PRAGMA foreign_key_check").fetchall()==[] and c.execute("PRAGMA foreign_key_list(o)").fetchone()[2:5]==("p","pid",None),c.execute("PRAGMA foreign_key_list(o)").fetchall()); c.close()
g=plan2("sqlite",fkws()[0],p); ck("the next plan is empty",g[0]==0 and g[1]==[],g[:2])
pair("the applied-history table stays unmentioned",lambda c:DB%("",c,"")+H,fkws,lambda g:g[0]==0 and len(g[1])==1 and "tei_migration_history" not in " ".join(g[1])+g[2])
KEPT="CREATE TABLE audit(x INTEGER REFERENCES o%s); INSERT INTO audit VALUES(7);"
pair("a kept table",lambda c:DB%("","(id)","")+KEPT%c,fkws,lambda g:g[0]==0 and len(g[1])==1 and "kept main.audit" in g[2])
print("## the referenced key is the primary key and a unique index is on it too")
O="CREATE TABLE o(id INTEGER NOT NULL, pid INTEGER, note TEXT, PRIMARY KEY(id)); INSERT INTO o VALUES(7,1,'k'); CREATE UNIQUE INDEX u ON o(id);"
for label,line in (("unchanged","unique-index u on s.o.id"),("u moves","unique-index u on s.o.pid")):
    p,g=pair(label,lambda c:O+KEPT%c,lambda:iws(line),lambda g:(g[0],g[1])==(0,[]) if label=="unchanged" else g[0] in (0,2)); rec(label,g)
p,g=pair("the mapping drops u",lambda c:O+KEPT%c,lambda:iws(""),lambda g:g[0]==0); rec("the mapping drops u",g)
print("## a DROP a person writes in a version is not touched")
w=fkws(); d=w[0]; q=f"{d}/databases/sales-core/migrations/{V(0)}/migration.tei"; os.makedirs(os.path.dirname(q)); open(q,"w").write(f"migration {V(0)} {{\n    database sales_core\n    recovery forward-fix\n\n    schema sql sqlite {{\n        DROP TABLE audit;\n    }}\n}}\n"); was=open(q).read()
g=plan2("sqlite",d,db2(DB%("","(id)","")+KEPT%"")); ck("still planned, file unchanged",g[0]==0 and open(q).read()==was,g[:2])
print("## null-treatment not-distinct")
X="CREATE TABLE o(id INTEGER NOT NULL, pid INTEGER, note TEXT, PRIMARY KEY(id)); INSERT INTO o VALUES(7,1,NULL);"
def nt(v): return "unique-index u {\n        key attribute s.o.note\n"+(f"        null-treatment {v}\n" if v else "")+"    }"
def dup(st):
    p=db2(X); c=sqlite3.connect(p); [c.executescript(x) for x in st]
    try: c.execute("INSERT INTO o VALUES(8,1,NULL)"); return "a second NULL is accepted"
    except sqlite3.Error as e: return str(e)
g=plan2("sqlite",iws(nt("not-distinct"))[0],db2(X),b=M); ck("main plans an ordinary unique index",g[0]==0 and len(g[1])==1 and dup(g[1])=="a second NULL is accepted",(g[:2],dup(g[1])))
for who,x in (("alone",ND),("composed",B)):
    w=iws(nt("not-distinct")); p=db2(X); g=plan2("sqlite",w[0],p,b=x); ck("refused by name: "+who,g[0]==2 and "not-distinct for index u" in g[2],g)
    g=plan2("sqlite",w[0],p,"-write-version",b=x); ck("no version is written: "+who,g[0]==2 and not os.path.exists(w[0]+"/databases/sales-core/migrations"),g[0])
    r=subprocess.run([x,"desired-schema","-workspace",w[0],"-database","sales_core","-provider","sqlite","-format","sql"],capture_output=True,text=True); ck("desired-schema refuses too: "+who,r.returncode!=0 and "not-distinct for index u" in r.stderr,(r.returncode,r.stderr.strip()[-160:]))
    for v in ("distinct",None): g=plan2("sqlite",iws(nt(v))[0],db2(X),b=x); ck(f"control {v}: {who}",g[0]==0 and len(g[1])==1,g[:2])
g=[plan2("postgres",iws(nt("not-distinct"))[0],dsn(pg("CREATE TABLE o(id bigint NOT NULL, pid bigint, note text, PRIMARY KEY(id));")),b=x) for x in (M,ND)]; ck("postgres is unchanged",g[0]==g[1] and "NULLS NOT DISTINCT" in " ".join(g[1][1]),g[1][:2])
print("## a real foreign key difference is still a difference")
other="CREATE TABLE q(id INTEGER NOT NULL, PRIMARY KEY(id)); "+DB%(", note TEXT","(id)",",NULL")
g=plan2("sqlite",fkws()[0],db2(other.replace("REFERENCES p","REFERENCES q").replace("INSERT INTO p","INSERT INTO q VALUES(5); INSERT INTO p"))); ck("another target: refused as before",g[0]==2 and "table rebuild" in g[2],g)
print("NG:",bad); sys.exit(bool(bad))
