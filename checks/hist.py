import sys,subprocess,shutil,os,pathlib,tempfile
from concurrent.futures import ThreadPoolExecutor
repo,new,old=sys.argv[1:4]; A,B,C="20260826_001","20260826_002","20260826_003"
def sql(db,q):
    r=subprocess.run(["psql","-h","localhost","-U","postgres","-d",db,"-XAtqc",q],capture_output=True,text=True)
    if r.returncode: raise RuntimeError(q+": "+r.stderr)
    return r.stdout.strip().replace("\n",",")
def write(ws,v,body,head=""):
    d=ws/"databases/sales-core/migrations"/v; d.mkdir(exist_ok=True)
    (d/"migration.tei").write_text(f"migration {v} {{\n    database sales_core\n{head}    recovery forward-fix\n\n    schema sql postgres {{\n{body}\n    }}\n}}\n",encoding="utf-8")
def apply(tei,ws,db,v):
    e=dict(os.environ,TEI_DATABASE_CREDENTIAL=f"postgres://postgres:{os.environ['PGPASSWORD']}@localhost:5432/{db}?sslmode=disable")
    r=subprocess.run([tei,"migration-apply","-workspace",str(ws),"-version",v,"-instance","sales_core.dev","-apply"],capture_output=True,text=True,env=e); return r.returncode,r.stdout+r.stderr
H="public.tei_migration_history"
# name, change to the workspace or the database after versions A and B ran, text the refusal must show (None: applied), what main did
CASES=[("history matches",lambda w,d:None,None,0),
("undeclared, name sorts before",lambda w,d:sql(d,f"insert into {H} select database,'20250101_001',state,'x',applied_at,tool,description,server_identity from {H} limit 1"),"20250101_001 (this Workspace does not declare it)",0),
("version removed from the workspace",lambda w,d:shutil.rmtree(w/"databases/sales-core/migrations"/B),B+" (this Workspace does not declare it)",0),
("changed after it ran",lambda w,d:write(w,A,"CREATE TABLE public.t (id int, more text);"),A+" (its declaration changed after it ran)",0),
("no checksum",lambda w,d:sql(d,f"update {H} set checksum='' where id='{A}'"),A+" (it is recorded without a checksum)",0),
("failed",lambda w,d:sql(d,f"update {H} set state='failed' where id='{A}'"),A+" (it is recorded as failed)",1),
("undeclared, target has a parent",lambda w,d:(write(w,C,"CREATE TABLE public.c (id int);",f"    parent {B}\n"),sql(d,f"insert into {H} select database,'20270101_001',state,'x',applied_at,tool,description,server_identity from {H} limit 1")),"20270101_001 (this Workspace does not declare it)",0),
("other database's history",lambda w,d:sql(d,f"insert into {H} select 'master_data','20250101_001',state,'x',applied_at,tool,description,server_identity from {H} limit 1"),None,0)]
def case(i,c,tei,tag):
    name,change,text,was=c; db=f"{tag}{i}"
    with tempfile.TemporaryDirectory() as t:
        ws=pathlib.Path(t)/"w"; shutil.copytree(pathlib.Path(repo)/"reference/workspace",ws)
        write(ws,A,"CREATE TABLE public.t (id int);"); write(ws,B,"CREATE TABLE public.b (id int);"); write(ws,C,"CREATE TABLE public.c (id int);")
        sql("postgres",f"create database {db}")
        for v in (A,B):
            rc,o=apply(tei,ws,db,v)
            if rc: return name,False,"setup "+v+": "+o[:700]
        change(ws,db); st=lambda:(sql(db,f"select string_agg(database||id||state||checksum,';' order by database,id) from {H}"),sql(db,"select count(*) from pg_tables where schemaname='public'"))
        b=st(); rc,o=apply(tei,ws,db,C); a=st(); got=(rc,a==b)
        if tag=="o": return name,rc==was,f"exit={rc}"
        ok=got==(1,True) and text in o if text else rc==0 and a!=b
        return name,ok,f"exit={rc} unchanged={a==b}"+("" if ok else " "+o[:900])
with ThreadPoolExecutor(4) as p:
    n=[p.submit(case,i,c,new,"n") for i,c in enumerate(CASES)]; o=[p.submit(case,i,c,old,"o") for i,c in enumerate(CASES)]; bad=0
    for tag,rs in(("change",n),("main",o)):
        for r in rs: x,ok,m=r.result(); bad+=not ok; print("ok" if ok else "NG",tag,"|",x,"|",m.replace("\n"," "))
print("NG total",bad); sys.exit(bad>0)
