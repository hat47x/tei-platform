"""#7154: SQLite ignores the case of a table name. What is a history table spelled otherwise, and what does a plan do to it?
main = tei as merged; fold = tei whose history check ignores the case of the name (a trial, not a product change). Expectations are written before the run."""
import os,shutil,sqlite3,subprocess,sys,json
TOOL="tools/reference-application-binary"; bad=0; n=0; FULL="/tmp/ws"; WS="/tmp/wsm"
def sh(*a,**k): return subprocess.run(a,capture_output=True,text=True,**k)
shutil.copytree("reference/workspace",FULL); shutil.copytree(FULL,WS); MIG=WS+"/databases/sales-core/migrations"
SQL=sh("/tmp/tei-main","desired-schema","-workspace",FULL,"-database","sales_core","-provider","sqlite","-format","sql").stdout.replace('"main".',""); assert SQL.count("CREATE TABLE")==2,SQL  # main before #9411 misreads "main"."t"
def app(*versions):
    global n; n+=1; shutil.rmtree(MIG,ignore_errors=True)
    for i,(kind,sql) in enumerate(versions,1):
        d=f"{MIG}/20261225_00{i}"; os.makedirs(d); open(d+"/migration.tei","w").write(f"migration 20261225_00{i} {{\n    database sales_core\n    recovery forward-fix\n\n    {kind} sql sqlite {{\n{sql}\n    }}\n}}\n")
    r=sh("/tmp/gen","-workspace",WS,"-application","order_entry","-out",f"/tmp/out{n}","-binary",f"/tmp/app{n}",cwd=TOOL); assert r.returncode==0,r.stderr+r.stdout; return f"/tmp/app{n}"
def run(p,*sql):
    c=sqlite3.connect(p); out=[c.execute(s).fetchall() for s in sql]; c.commit(); c.close(); return out
def db(*sql):
    global n; n+=1; p=f"/tmp/d{n}.db"; run(p,*(sql or ("select 1",))); return p
def migrate(a,p):
    r=sh(a,"migrate",env={**os.environ,"TEI_DSN":p}); return (str(r.returncode)+" "+(r.stdout+r.stderr).strip().replace("\n"," "))[:170]
def plan(p,which,ws=FULL):
    r=sh("/tmp/tei-"+which,"db-introspect","-provider","sqlite","-dsn",p,"-database","sales_core","-snapshot-out","/tmp/a.json"); assert r.returncode==0,r.stderr
    r=sh("/tmp/tei-"+which,"plan-migration","-workspace",ws,"-database","sales_core","-provider","sqlite","-actual","/tmp/a.json","-version","20261225_009")
    if r.returncode: return "exit %d %s"%(r.returncode,(r.stderr+r.stdout).strip()[:200])
    return sum((x.get("statements") or [] for x in json.loads(r.stdout).get("realizations",[])),[])
def check(label,got,want):
    global bad; ok=want(got) if callable(want) else got==want; bad+=not ok; print("ok " if ok else "NG ",label,"=>",got)
L="tei_migration_history"; U=L.upper(); COLS="(version TEXT PRIMARY KEY, checksum TEXT NOT NULL, applied_at TEXT NOT NULL, tool TEXT NOT NULL)"
tables=lambda p:[r[0] for r in run(p,"select name from sqlite_master where type='table' order by 1")[0]]
drop=lambda _:[f'DROP TABLE "main"."{L}";']  # the plan prints every name in lower case
a=app(("schema",SQL))
print("## A the usual history"); p=db(); check("migrate",migrate(a,p),lambda g:g.startswith("0 applied")); check("main",plan(p,"main"),[]); check("fix",plan(p,"fold"),[])
print("## B in capitals, table and columns (fixed before)"); p=db(f"CREATE TABLE {U}{COLS.upper()}"); check("migrate uses it",migrate(a,p),lambda g:g.startswith("0 applied")); check("main",plan(p,"main"),[]); check("fix",plan(p,"fold"),[])
print("## E one more column, added later or there from the start")
for label,t in (("later",L),("from the start, in capitals",U)):
    if t==L: p=db(); migrate(a,p); run(p,f"ALTER TABLE {L} ADD COLUMN note TEXT")
    else: p=db(f"CREATE TABLE {U}{COLS.upper()[:-1]}, NOTE TEXT)"); check(label+": migrate uses it",migrate(a,p),lambda g:g.startswith("0 applied"))
    check(label+": main",plan(p,"main"),drop(t)); check(label+": fix",plan(p,"fold"),[]); check(label+": migrate again",migrate(a,p),lambda g:"up to date" in g)
print("## M one of the four columns is missing")
for gone in ("version","checksum","applied_at","tool"):
    p=db(f"CREATE TABLE {L}("+", ".join(c+" TEXT" for c in ("version","checksum","applied_at","tool","note") if c!=gone)+")"); check("without "+gone+": migrate cannot use it",migrate(a,p),lambda g:g.startswith("1 "))
    one,two=[x for x in plan(p,"main") if "DROP" in x],[x for x in plan(p,"fold") if "DROP" in x]; check("without "+gone+": still in the plan",(one,two),(drop(L),drop(L)))
print("## V views")
for name in (L,U):
    p=db("CREATE TABLE src"+COLS[:-1]+", note TEXT)",f"CREATE VIEW {name} AS SELECT * FROM src"); check(name+": the plan is the same before and after",plan(p,"fold"),plan(p,"main"))
print("## F after somebody runs the printed DROP")
for label,create,want,rows in (("plain CREATE","CREATE TABLE c(n INTEGER);",lambda g:g.startswith("1 ") and "already exists" in g,1),("CREATE IF NOT EXISTS","CREATE TABLE IF NOT EXISTS c(n INTEGER);",lambda g:g.startswith("0 applied"),2)):
    b=app(("schema",create),("data","INSERT INTO c VALUES(1);")); p=db(f"CREATE TABLE {U}{COLS[:-1]}, note TEXT)"); migrate(b,p); check(label+": rows before",run(p,"select count(*) from c")[0][0][0],1)
    check(label+": the fix prints none",[x for x in plan(p,"fold") if L in x],[]); check(label+": migrate again",migrate(b,p),lambda g:"up to date" in g); s=[x for x in plan(p,"main") if L in x]; check(label+": printed",s,drop(U)); run(p,*s); check(label+": tables after it",tables(p),["c"]); check(label+": migrate after it",migrate(b,p),want); check(label+": rows after",run(p,"select count(*) from c")[0][0][0],rows)
print("## D the model declares a table of that name")
def declared(tag,*cols):
    w="/tmp/ws_"+tag; shutil.copytree(FULL,w); os.makedirs(w+"/semantic/hist")
    f=w+"/databases/sales-core/database.tei"; t=open(f).read(); assert t.count("uses semantic sales\n")==1,t; open(f,"w").write(t.replace("uses semantic sales\n","uses semantic sales\n    uses semantic hist\n"))
    camel=lambda c:"".join(x if i==0 else x.title() for i,x in enumerate(c.split("_")))
    open(w+"/semantic/hist/hist.tei","w").write("namespace hist\n\ndata Entry {\n"+"".join(f"    attribute {camel(c)} type {t}\n" for c,t,_,_ in cols)+"}\n")
    open(w+"/databases/sales-core/persistence/hist.tei","w").write("persist sales_core.hist {\n    database sales_core\n    semantic hist.entry\n    table public.tei_migration_history\n\n"+"".join(f"    column hist.entry.{c} -> {c} storage {s} {r}\n" for c,_,s,r in cols)+f"\n    primary-key hist.entry.{cols[0][0]}\n}}\n")
    return w
def ddl(w):
    r=sh("/tmp/tei-fold","desired-schema","-workspace",w,"-database","sales_core","-provider","sqlite","-format","sql"); assert r.returncode==0,r.stderr; return [x for x in r.stdout.split(";") if x.strip()]
T=lambda c,r="required":(c,"std.text","varchar",r)
four=declared("four",*map(T,("version","checksum","applied_at","tool"))); five=declared("five",*map(T,("version","checksum","applied_at","tool")),T("note","optional")); number=declared("number",("version","std.integer","int64","required"),*map(T,("checksum","applied_at","tool"))); other=declared("other",("id","std.integer","int64","required"),T("note","optional"))
refused=lambda g:isinstance(g,str) and "is the migration history" in g
same=db(*ddl(four)); more=db(*ddl(four),f"ALTER TABLE {L} ADD COLUMN note TEXT"); usual=db(); migrate(a,usual); none=db(SQL.split(";")[0])
def three(label,p,w,want):
    for which in ("main","prev"): print("rec",label,which,"=>",str(plan(p,which,w))[:420])
    check(label+" fix",plan(p,"fold",w),want)
three("D1 declared the same",same,four,[]); three("D2 declares note, DB four",same,five,refused); three("D3 declares four, DB has note",more,four,refused)
three("D4 another type",same,number,refused); three("D5 business table, DB has note",more,other,refused); three("D6 declares four, DB from migrate",usual,four,lambda g:g==[] or refused(g))
print("history from migrate:",run(usual,f"select sql from sqlite_master where name='{L}'")[0])
three("D7 declares four, no history in the DB",none,four,lambda g:g==plan(none,"main",four) and any(L in x for x in g))
print("NG:",bad); sys.exit(bool(bad))
