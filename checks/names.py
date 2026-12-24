"""Expectation, written first: a table declared once without a schema and once with one is refused before any SQL; everything else behaves as on main."""
import json,os,subprocess,sys,tempfile
BIN=dict(x.split("=") for x in sys.argv[1:])
def psql(db,sql): r=subprocess.run(["psql","-h","127.0.0.1","-U","postgres","-d",db,"-v","ON_ERROR_STOP=1","-AtqX"],input=sql,capture_output=True,text=True); assert r.returncode==0,r.stderr; return r.stdout.strip()
def m(i,data,table,cols,pk): return f"persist sales_core.{i} {{\n    database sales_core\n    semantic sales.{data}\n    table {table}\n\n"+"\n".join(f"    column sales.{data}.{a} -> {p} storage {t} required" for a,p,t in cols)+"\n"+(f"\n    primary-key sales.{data}.id\n" if pk else "")+"}\n"
O=[("id","id","int64"),("code","code","text")]; L=[("code","xcode","text")]
full=lambda t:f"CREATE TABLE {t}(id int8 PRIMARY KEY, code text NOT NULL, xcode text NOT NULL);"
plain=lambda t:f"CREATE TABLE {t}(id int8 PRIMARY KEY, code text NOT NULL);"
X=[("public.orders + orders",[("orders","public.orders",O,1),("lines","orders",L,0)],full("public.orders")),
 ("orders + public.orders",[("lines","orders",L,0),("orders","public.orders",O,1)],full("public.orders")),
 ("orders + s2.orders",[("orders","orders",O,1),("lines","s2.orders",O,1)],"CREATE SCHEMA s2;"+plain("public.orders")+plain("s2.orders")),
 ("orders + public.lines",[("orders","orders",O,1),("lines","public.lines",O,1)],plain("public.orders")+plain("public.lines")),
 ("public.orders + s2.orders",[("orders","public.orders",O,1),("lines","s2.orders",O,1)],"CREATE SCHEMA s2;"+plain("public.orders")+plain("s2.orders")),
 ("public.orders",[("orders","public.orders",O,1)],plain("public.orders"))]
for n,(name,maps,ddl) in enumerate(X):
    db=f"n{n}"; psql("postgres",f"CREATE DATABASE {db}"); psql(db,ddl); d=tempfile.mkdtemp()
    def w(p,s):
        p=os.path.join(d,p); os.makedirs(os.path.dirname(p),exist_ok=True); open(p,"w").write(s); return p
    w("ws/tei.workspace.yaml","workspace: c02\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
    for x in("orders","lines"): w(f"ws/semantic/sales/{x}.tei",f"namespace sales\n\ndata {x.capitalize()} {{\n    candidate-key K{x} {{\n        field sales.{x}.id\n    }}\n    attribute id type std.integer\n    attribute code type std.text\n}}\n")
    w("ws/databases/sales-core/database.tei","database sales_core {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n")
    for i,t in enumerate(maps): w(f"ws/databases/sales-core/persistence/{'ab'[i]}.tei",m("ab"[i],*t))
    print("\n##",name)
    for b,p in BIN.items():
        t=lambda *a:subprocess.run([os.path.abspath(p),*a],capture_output=True,text=True)
        r=t("db-introspect","-provider","postgres","-dsn",f"postgres://postgres:local_fixture_only@127.0.0.1:5432/{db}?sslmode=disable","-database","sales_core"); assert r.returncode==0,r.stderr
        a=w("actual.json",r.stdout); r=t("plan-migration","-workspace",d+"/ws","-database","sales_core","-provider","postgres","-actual",a,"-version","1")
        sql=[] if r.returncode else [s for z in json.loads(r.stdout).get("realizations",[]) for s in z.get("statements") or []]
        print(f"  {b}: exit {r.returncode} statements {len(sql)} {r.stderr.strip()[-230:]}")
