import sys,subprocess,shutil,os,pathlib,tempfile
from concurrent.futures import ThreadPoolExecutor
repo,new,old=sys.argv[1:4]
V1,V2="20260826_001","20260826_002"
def sql(db,q):
    r=subprocess.run(["psql","-h","localhost","-U","postgres","-d",db,"-XAtqc",q],capture_output=True,text=True)
    if r.returncode: raise RuntimeError(q+": "+r.stderr)
    return r.stdout.strip().replace("\n",",")
FN="CREATE FUNCTION public.wipe_old() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN DELETE FROM public.t WHERE id < 3; RETURN NEW; END $$;"
TR="CREATE TRIGGER t_wipe AFTER INSERT ON public.t FOR EACH ROW EXECUTE FUNCTION public.wipe_old();"
PRE="CREATE FUNCTION public.wipe() RETURNS int LANGUAGE sql AS $$ DELETE FROM public.t; SELECT 1 $$;"
# name, version 2, must be named, rows after it ran, set up outside the migration
C=[("function+trigger+insert",FN+TR+"INSERT INTO public.t VALUES (3);",1,"3",""),
("trigger only",TR,1,"1,2",FN),
("function",PRE,1,"1,2",""),
("procedure","CREATE PROCEDURE public.p() LANGUAGE sql AS $$ DELETE FROM public.t $$;",1,"1,2",""),
("rule","CREATE RULE r AS ON INSERT TO public.t DO ALSO DELETE FROM public.t WHERE id = 1;",1,"1,2",""),
("event trigger","CREATE EVENT TRIGGER e ON ddl_command_end EXECUTE FUNCTION public.ev();",1,"1,2","CREATE FUNCTION public.ev() RETURNS event_trigger LANGUAGE plpgsql AS $$ BEGIN END $$;"),
("schema holding a trigger","CREATE SCHEMA s CREATE TABLE q (id int) CREATE TRIGGER z AFTER INSERT ON q FOR EACH ROW EXECUTE FUNCTION public.wipe_old();",1,"1,2",FN),
("or replace view","CREATE OR REPLACE VIEW public.v AS SELECT id FROM public.t;",1,"1,2",""),
("extension","CREATE EXTENSION pgcrypto;",1,"1,2",""),
("lower case trigger",TR.lower(),1,"1,2",FN),
("comment before trigger","/* CREATE TABLE */ -- x\n"+TR,1,"1,2",FN),
("delete","DELETE FROM public.t WHERE id = 1;",1,"2",""),
("update","UPDATE public.t SET id = 9 WHERE id = 2;",1,"1,9",""),
("truncate","TRUNCATE public.t;",1,"",""),
("drop","DROP TABLE public.gone;",1,"1,2","CREATE TABLE public.gone (id int);"),
("do block","DO $$ BEGIN DELETE FROM public.t; END $$;",1,"",""),
("table","CREATE TABLE public.n (id int);",0,"1,2",""),
("unlogged table","CREATE UNLOGGED TABLE public.n (id int);",0,"1,2",""),
("temporary table","CREATE TEMPORARY TABLE n (id int);",0,"1,2",""),
("indexes","CREATE INDEX i1 ON public.t (id); CREATE UNIQUE INDEX i2 ON public.t (id);",0,"1,2",""),
("views","CREATE VIEW public.v AS SELECT id FROM public.t; CREATE MATERIALIZED VIEW public.m AS SELECT id FROM public.t;",0,"1,2",""),
("schema sequence type domain","CREATE SCHEMA s; CREATE SEQUENCE s.q; CREATE TYPE s.k AS ENUM ('a'); CREATE DOMAIN s.d AS int;",0,"1,2",""),
("add column","ALTER TABLE public.t ADD COLUMN note text;",0,"1,2",""),
("insert","INSERT INTO public.t VALUES (3);",0,"1,2,3",""),
("LIMIT select of an existing function","SELECT public.wipe();",0,"",PRE),
("LIMIT insert under an existing trigger","INSERT INTO public.t VALUES (3);",0,"3",FN+TR)]
def write(ws,v,body):
    d=ws/"databases/sales-core/migrations"/v; d.mkdir(exist_ok=True)
    (d/"migration.tei").write_text("migration "+v+" {\n    database sales_core\n    recovery forward-fix\n\n    schema sql postgres {\n"+body+"\n    }\n}\n",encoding="utf-8")
def apply(tei,ws,db,v,*a):
    e=dict(os.environ,TEI_DATABASE_CREDENTIAL=f"postgres://postgres:{os.environ['PGPASSWORD']}@localhost:5432/{db}?sslmode=disable")
    r=subprocess.run([tei,"migration-apply","-workspace",str(ws),"-version",v,"-instance","sales_core.dev","-apply",*a],capture_output=True,text=True,env=e)
    return r.returncode,r.stdout+r.stderr
BASE="CREATE TABLE public.t (id int);\nINSERT INTO public.t VALUES (1), (2);"
state=lambda db:(sql(db,"select id from public.t order by id"),sql(db,"select count(*) from public.tei_migration_history"),
  sql(db,"select (select count(*) from pg_class where relnamespace<>'pg_catalog'::regnamespace)||'/'||(select count(*) from pg_proc)||'/'||(select count(*) from pg_trigger)||'/'||(select count(*) from pg_namespace where nspname not like 'pg_t%')||'/'||(select count(*) from pg_extension)"))
def case(i,c,tei,tag):
    name,body,named,rows,pre=c; db=f"{tag}{i}"; out=[]; ng=0
    with tempfile.TemporaryDirectory() as t:
        ws=pathlib.Path(t)/"w"; shutil.copytree(pathlib.Path(repo)/"reference/workspace",ws)
        write(ws,V1,BASE); sql("postgres",f"create database {db}")
        rc,o=apply(tei,ws,db,V1)
        if rc: return name,1,["v1 failed "+o[:900]]
        if pre: sql(db,pre)
        write(ws,V2,body); b=state(db); rc,o=apply(tei,ws,db,V2); a=state(db)
        if named:
            ok=rc==1 and "-allow-destructive "+V2 in o and a==b; out.append(f"unnamed exit={rc} unchanged={a==b}"+("" if ok else " NG "+o[:500])); ng+=not ok
            if ok:
                rc,o=apply(tei,ws,db,V2,"-allow-destructive",V2); a=state(db)
                ok=rc==0 and a[:2]==(rows,"2"); out.append(f"named exit={rc} rows=[{a[0]}] history={a[1]}"+("" if ok else " NG "+o[:500])); ng+=not ok
        else:
            ok=rc==0 and a[:2]==(rows,"2"); out.append(f"unnamed exit={rc} rows=[{a[0]}] history={a[1]}"+("" if ok else " NG "+o[:500])); ng+=not ok
    return name,ng,out
def empty():
    with tempfile.TemporaryDirectory() as t:
        ws=pathlib.Path(t)/"w"; shutil.copytree(pathlib.Path(repo)/"reference/workspace",ws)
        write(ws,V1,BASE+"\nDELETE FROM public.t WHERE id = 1;\n"+FN); sql("postgres","create database emp"); rc,o=apply(new,ws,"emp",V1)
        ok=rc==0 and state("emp")[:2]==("2","1"); return "R2 empty database, destructive first version",int(not ok),[f"unnamed exit={rc}"+("" if ok else " NG "+o[:500])]
with ThreadPoolExecutor(6) as p:
    rs=[p.submit(case,i,c,new,"n") for i,c in enumerate(C)]+[p.submit(empty)]
    ctl=[p.submit(case,i,C[i],old,"o") for i in (0,2,4)]
    bad=0
    for r in rs:
        n,g,o=r.result(); bad+=g; print("NG" if g else "ok",n,"|"," ; ".join(o))
    print("-- control: main before the change must fail these")
    for r in ctl:
        n,g,o=r.result(); hit=g and "exit=0" in o[0]; bad+=not hit; print("ok" if hit else "NG",n,"|",o[0][:200])
print("NG total",bad); sys.exit(bad>0)
