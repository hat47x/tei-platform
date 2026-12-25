"""#9411: a hand-written SQLite version for a new database, and what happens on an existing one. Expectations are in each line, written before the run."""
import os,re,shutil,sqlite3,subprocess,sys,json
TOOL="tools/reference-application-binary"; bad=0; n=0
def sh(*a,**k): return subprocess.run(a,capture_output=True,text=True,**k)
def tei(*a): return sh("/tmp/tei",*a)
FULL="/tmp/ws"; shutil.copytree("reference/workspace",FULL)
SQL=tei("desired-schema","-workspace",FULL,"-database","sales_core","-provider","sqlite","-format","sql").stdout
assert SQL.count("CREATE TABLE")==2,SQL
WS="/tmp/wsm"; shutil.copytree(FULL,WS); MIG=WS+"/databases/sales-core/migrations"
def app(gen,*versions):
    global n; n+=1; shutil.rmtree(MIG,ignore_errors=True)
    for i,sql in enumerate(versions,1):
        d=f"{MIG}/20261225_00{i}"; os.makedirs(d); open(d+"/migration.tei","w").write(f"migration 20261225_00{i} {{\n    database sales_core\n    recovery forward-fix\n\n    schema sql sqlite {{\n{sql}\n    }}\n}}\n")
    r=sh("/tmp/gen-"+gen,"-workspace",WS,"-application","order_entry","-out",f"/tmp/out{n}","-binary",f"/tmp/app{n}",cwd=TOOL); assert r.returncode==0,r.stderr+r.stdout; return f"/tmp/app{n}"
def db(setup=""):
    global n; n+=1; p=f"/tmp/d{n}.db"; c=sqlite3.connect(p); c.executescript(setup); c.close(); return p
def dump(p):
    c=sqlite3.connect(p); s=[l for l in c.iterdump() if "tei_migration_history" not in l]; h=[]
    try: h=[r[0] for r in c.execute("select version from tei_migration_history order by 1")]
    except sqlite3.OperationalError: pass
    return s,h
def step(label,a,p,want,text="",same=None):
    global bad; before=dump(p); r=sh(a,"migrate",env={**os.environ,"TEI_DSN":p}); after=dump(p); msg=(r.stdout+r.stderr).strip().replace("\n"," ")
    ok=(r.returncode==0)==want and text in msg and (before==after if (same if same is not None else not want) else before!=after); bad+=not ok
    print("ok " if ok else "NG ",label,"=> exit",r.returncode,msg[:230],"| history",after[1],"| unchanged" if before==after else "| changed")
def differs(p):
    "What TEI says is still missing: introspect, then plan against the model."
    r=tei("db-introspect","-provider","sqlite","-dsn",p,"-database","sales_core","-snapshot-out","/tmp/a.json")
    if r.returncode: return "introspect exit %d %s"%(r.returncode,(r.stderr+r.stdout)[:200])
    r=tei("plan-migration","-workspace",FULL,"-database","sales_core","-provider","sqlite","-actual","/tmp/a.json","-version","20261225_009")
    if r.returncode: return "plan exit %d %s"%(r.returncode,(r.stderr+r.stdout)[:260])
    j=json.loads(r.stdout); return "statements "+str(sum((x.get("statements") or x.get("Statements") or [] for x in j.get("realizations",[])),[]))[:300]
print("## control: without the one-line change"); step("new database, SQL as printed",app("pr",SQL),db(),False,'table "main"')
print("## with the one-line change"); g="fix"; a=app(g,SQL)
p=db(); step("new database, SQL as printed",a,p,True); step("again",a,p,True,"up to date",True); print("    model against it:",differs(p))
step("the version was edited after it ran",app(g,SQL.replace('"orders" (','"orders" ("extra" TEXT,',1)),p,False,"different definition")
OLD="CREATE TABLE orders(id TEXT);INSERT INTO orders VALUES('keep');"
step("existing database that has its own orders",a,db(OLD),False,"already exists")
step("the same, written IF NOT EXISTS",app(g,re.sub("CREATE TABLE (?!IF)","CREATE TABLE IF NOT EXISTS ",SQL)),db(OLD),False,"has no column")
step("existing database with an unrelated table",a,db("CREATE TABLE other(id TEXT);INSERT INTO other VALUES('keep');"),True)
print("## a mistake in the hand-written SQL")
line=[l for l in SQL.split("\n") if re.match(r'^\s+"\w+" ',l) and "_id" not in l][0]; print("    left out:",line.strip()); p=db(); step("one column left out",app(g,SQL.replace(line+"\n","",1)),p,True); print("    model against it:",differs(p))
print("## a second version"); b=app(g,SQL,'ALTER TABLE orders ADD COLUMN note TEXT;'); p=db(); step("both, new database",b,p,True)
p=db(); step("first only",a,p,True); sqlite3.connect(p).executescript("ALTER TABLE orders ADD COLUMN note TEXT;"); step("second, after somebody added the column",b,p,False,"duplicate column")
p=db(); step("first only",a,p,True); sqlite3.connect(p).executescript("ALTER TABLE orders ADD COLUMN by_hand TEXT;"); step("second, after an unrelated change by hand (nothing compares it)",b,p,True)
print("NG:",bad); sys.exit(bool(bad))
