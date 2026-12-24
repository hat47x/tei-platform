"""An existing foreign key; the declaration changes the type of both sides or of one side.
MAIN has no key check, so running its plan is the truth. NEW may refuse only a plan whose run fails.
Expectation, written first: no FALSE REFUSAL, no key failure among declarable types MISSED, and a failed run leaves the database as it was."""
import json,os,subprocess,sys,tempfile,concurrent.futures as cf
MAIN,NEW=map(os.path.abspath,sys.argv[1:3]); I,K=map(int,sys.argv[3].split("/")); H="postgres://postgres:local_fixture_only@127.0.0.1:5432/%s?sslmode=disable"
T={"int64":"std.integer","varchar":"std.text","text":"std.text","datetime-tz":"std.datetime","date":"std.date","decimal":"std.decimal","boolean":"std.boolean","json":"std.json"}
D={"int64":"int8","varchar":"varchar","text":"text","datetime-tz":"timestamptz","date":"date","decimal":"numeric","boolean":"bool","json":"jsonb"}
V={"int2":"7","int4":"7","int8":"7","numeric":"7","numeric(9,0)":"7","varchar":"'7'","varchar(5)":"'7'","text":"'7'","char(5)":"'7'","date":"'2026-01-02'","timestamp":"'2026-01-02'","timestamptz":"'2026-01-02'","bool":"true","jsonb":"'7'"}
both=[((b,b),(t,t)) for b in V for t in T]+[(b,(t,t)) for b in[("int4","int8"),("int2","int4"),("int8","int4"),("char(5)","varchar(5)"),("int8","numeric"),("varchar","text")] for t in T]
one=[((D[b],D[b]),x) for b in T for t in T if t!=b for x in((t,b),(b,t))]
two=[((D[b],D[b]),(c,p)) for b in T for c in T for p in T if len({b,c,p})==3]
C=[(g,*x,ch) for g,l in(("both sides to one type",both),("one side",one),("two different types",two)) for x in l for ch in("l","z")][I::K]
def q(db,s,*o): return subprocess.run(["psql","-h","127.0.0.1","-U","postgres","-d",db,"-v","ON_ERROR_STOP=1","-AtqX",*o],input=s,capture_output=True,text=True)
def go(a):
    k,(g,(bc,bp),(tc,tp),ch)=a; d=tempfile.mkdtemp(); n="c%d"%k
    def w(n,s):
        n=os.path.join(d,n); os.makedirs(os.path.dirname(n),exist_ok=True); open(n,"w").write(s)
    w("ws/tei.workspace.yaml","workspace: fk\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
    w("ws/semantic/s/o.tei",f"namespace s\n\ndata O {{\n    candidate-key K {{\n        field s.o.id\n    }}\n    attribute id type {T[tp]}\n}}\n")
    w("ws/semantic/s/l.tei",f"namespace s\n\ndata L {{\n    candidate-key K {{\n        field s.l.id\n    }}\n    attribute id type std.integer\n    attribute r type {T[tc]}\n}}\n")
    w("ws/databases/db/database.tei","database db {\n    kind relational\n    ownership managed-here\n    uses semantic s\n}\n")
    w("ws/databases/db/persistence/o.tei",f"persist db.o {{\n    database db\n    semantic s.o\n    table public.o\n\n    column s.o.id -> id storage {tp} required\n\n    primary-key s.o.id\n}}\n")
    w("ws/databases/db/persistence/l.tei",f"persist db.l {{\n    database db\n    semantic s.l\n    table public.{ch}\n\n    column s.l.id -> id storage int64 required\n    column s.l.r -> r storage {tc} required\n\n    primary-key s.l.id\n\n    foreign-key l_o {{\n        source s.l.r\n        references db.o\n        target s.o.id\n    }}\n}}\n")
    A=["-workspace",d+"/ws","-database","db","-provider","postgres"]
    x=subprocess.run([MAIN,"desired-schema",*A],capture_output=True,text=True)
    if x.returncode: return a,"DESIRED "+x.stderr[-160:].strip(),"",False
    fk=[f["name"] for z in json.loads(x.stdout)["tables"] for f in z.get("foreignKeys",[])][0]
    y=q("postgres",f"CREATE DATABASE {n} TEMPLATE template0"); assert y.returncode==0,y.stderr
    try:
        y=q(n,f"CREATE TABLE o(id {bp} PRIMARY KEY); CREATE TABLE {ch}(id int8 PRIMARY KEY, r {bc} NOT NULL, CONSTRAINT \"{fk}\" FOREIGN KEY(r) REFERENCES o(id)); INSERT INTO o VALUES({V[bp]}); INSERT INTO {ch} VALUES(1,{V[bc]});")
        if y.returncode: return a,"SETUP "+y.stderr[:160],"",False
        x=subprocess.run([MAIN,"db-introspect","-provider","postgres","-dsn",H%n,"-database","db","-snapshot-out",d+"/a.json"],capture_output=True,text=True)
        if x.returncode: return a,"INTROSPECT "+x.stderr[:200],"",False
        P=lambda b: subprocess.run([b,"plan-migration",*A,"-actual",d+"/a.json","-version","1"],capture_output=True,text=True)
        o,p=P(MAIN),P(NEW); kept=True
        if o.returncode: run="MAINREFUSE "+o.stderr[-160:].strip()
        else:
            sql=[s for z in json.loads(o.stdout)["realizations"] for s in z.get("statements") or []]
            st=f"select string_agg(attrelid::regclass||attname||format_type(atttypid,atttypmod),',' order by attrelid,attnum) from pg_attribute where attrelid in('o'::regclass,'{ch}'::regclass) and attnum>0; select * from o; select * from {ch}"
            b4=q(n,st).stdout; r=q(n,"\n".join(sql),"-1"); run="ran" if r.returncode==0 else r.stderr.split("ERROR:")[1].strip().split("\n")[0]
            if r.returncode: kept=q(n,st).stdout==b4
            elif q(n,f"select count(*) from o; select count(*) from {ch}").stdout.split()!=["1","1"]: run="RAN-BUT-ROWS-DIFFER"
        return a,run,("refused" if p.returncode and "42804" in p.stderr else "planned" if not p.returncode else "OTHER "+p.stderr[-160:].strip()),kept
    finally: q("postgres",f"DROP DATABASE {n} WITH (FORCE)")
with cf.ThreadPoolExecutor(6) as e: R=list(e.map(go,enumerate(C)))
ok=set(D.values()); n={}; bad=0
for (k,(g,b,t,ch)),r,p,kept in R:
    c="FALSE REFUSAL" if r=="ran" and p=="refused" else "ok ran" if r=="ran" and p=="planned" else "TRUTH UNKNOWN, main refuses too" if r.startswith("MAINREF") else "ok refused, the run fails: "+("no cast" if "cannot be cast" in r else "key" if "cannot be implemented" in r else r) if p=="refused" else "cast fails, not a key matter" if "cannot be cast" in r else ("MISSED declarable" if b[0] in ok and b[1] in ok else "missed, undeclarable type in DB") if "cannot be implemented" in r else "other: %s / %s"%(r,p)
    if not r.startswith(("DESIRED","SETUP","INTRO","MAINREF")) and not kept: c="CHANGED AFTER FAILURE "+c
    if c.startswith(("FALSE","MISSED","other","CHANGED","TRUTH")): bad+=1
    n.setdefault((g,c),[]).append("%s>%s to %s>%s %s"%(*b,*t,"child-first" if ch=="l" else "parent-first"))
for (g,c),v in sorted(n.items()): print("%4d | %s | %s"%(len(v),g,c)); [print("       ",x) for x in (v if c[0] in "FMCo" and not c.startswith("ok") else v[:2])]
print("TOTAL",len(R),"TO LOOK AT",bad)
