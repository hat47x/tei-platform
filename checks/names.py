"""Expectation, written first: no plan that runs to the end may remove data a declaration names."""
import json,os,subprocess,sys,tempfile
TEI=os.path.abspath(sys.argv[1]); bad=0
def psql(db,sql,*a):
    r=subprocess.run(["psql","-h","127.0.0.1","-U","postgres","-d",db,"-v","ON_ERROR_STOP=1","-v","VERBOSITY=verbose","-AtqX",*a],input=sql,capture_output=True,text=True)
    return r.returncode,r.stdout.strip(),r.stderr.strip()
def tei(*a):
    r=subprocess.run([TEI,*a],capture_output=True,text=True); return r.returncode,r.stdout,r.stderr
def m(i,data,table,cols,pk):
    return f"persist sales_core.{i} {{\n    database sales_core\n    semantic sales.{data}\n    table {table}\n\n"+"\n".join(f"    column sales.{data}.{a} -> {p} storage {t} required" for a,p,t in cols)+"\n"+(f"\n    primary-key sales.{data}.id\n" if pk else "")+"}\n"
O=[("id","id","int64"),("code","code","text")]; L=[("code","xcode","text")]
FULL="CREATE TABLE public.orders(id int8 PRIMARY KEY, code text NOT NULL, xcode text NOT NULL); INSERT INTO public.orders VALUES (1,'a','keep');"
PLAIN="CREATE TABLE public.orders(id int8 PRIMARY KEY, code text NOT NULL); INSERT INTO public.orders VALUES (1,'a');"
two=[m("a","orders","public.orders",O,True),m("b","lines","orders",L,False)]
same=[m("a","lines","public.orders",L,False),m("b","orders","public.orders",O,True)]
one=[m("a","orders","orders",O,True)]
US="CREATE SCHEMA postgres;"
for n,(name,maps,ddl) in enumerate([
  ("public.orders + public.orders",same,FULL),
  ("public.orders + orders",two,FULL),
  ("public.orders + orders, a schema named like the user",two,US+FULL),
  ("only orders",one,PLAIN),
  ("only orders, a schema named like the user",one,US+PLAIN)]):
    db=f"c02_{n}"; psql("postgres",f"CREATE DATABASE {db}"); c,_,e=psql(db,ddl); assert c==0,e
    d=tempfile.mkdtemp()
    def w(p,s):
        p=os.path.join(d,p); os.makedirs(os.path.dirname(p),exist_ok=True); open(p,"w").write(s); return p
    w("ws/tei.workspace.yaml","workspace: c02\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
    for x in("orders","lines"): w(f"ws/semantic/sales/{x}.tei",f"namespace sales\n\ndata {x.capitalize()} {{\n    candidate-key K{x} {{\n        field sales.{x}.id\n    }}\n    attribute id type std.integer\n    attribute code type std.text\n}}\n")
    w("ws/databases/sales-core/database.tei","database sales_core {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n")
    for i,t in enumerate(maps): w(f"ws/databases/sales-core/persistence/{'ab'[i]}.tei",t)
    c,o,e=tei("db-introspect","-provider","postgres","-dsn",f"postgres://postgres:{os.environ['PGPASSWORD']}@127.0.0.1:5432/{db}?sslmode=disable","-database","sales_core"); assert c==0,e
    a=w("actual.json",o)
    print(f"\n## {name}: validate={tei('validate','-workspace',d+'/ws')[0]}")
    c,o,e=tei("plan-migration","-workspace",d+"/ws","-database","sales_core","-provider","postgres","-actual",a,"-version","1")
    print("  plan exit",c,e.strip()[:300])
    if c: continue
    sql=[s for r in json.loads(o).get("realizations",[]) for s in r.get("statements") or []]
    for s in sql: print("   "," ".join(s.split()))
    before=psql(db,"select * from public.orders")[1]
    c,_,e=psql(db,"\n".join(sql),"-1"); after=psql(db,"select * from public.orders"); 
    print("  run in one transaction: exit",c,e[:160]); print("  row before:",before,"| after:",after[1] or after[2][:120])
    if after[1]!=before: bad+=1; print("  DATA LOST")
# Every pair of the eight storage types TEI declares. Expected to work: the same type, varchar/text, date/timestamptz, and int8 -> numeric.
T={"int64":"int8","varchar":"varchar","text":"text","datetime-tz":"timestamptz","date":"date","decimal":"numeric","json":"jsonb","boolean":"bool"}
ok={(k,k) for k in T}|{("varchar","text"),("text","varchar"),("date","datetime-tz"),("datetime-tz","date"),("int64","decimal")}
psql("postgres","CREATE DATABASE c02_fk"); wrong=0; codes={}
for c in T:
    for p in T:
        r,_,e=psql("c02_fk",f"DROP TABLE IF EXISTS c,p; CREATE TABLE p(k pg_catalog.{T[p]} PRIMARY KEY); CREATE TABLE c(k pg_catalog.{T[c]}); ALTER TABLE c ADD FOREIGN KEY(k) REFERENCES p(k);")
        code="ok" if r==0 else e.split("ERROR:")[1].split(":")[0].strip(); codes[code]=codes.get(code,0)+1
        if (r==0)!=((c,p) in ok): wrong+=1; print("UNEXPECTED child",c,"parent",p,code)
print("\n## foreign key child x parent:",codes,"unexpected",wrong)
sys.exit(1 if bad or wrong else 0)
