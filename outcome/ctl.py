import json, os, shutil, subprocess, sys
TEI, SRC = sys.argv[1], sys.argv[2]
def find(o, key):
    if isinstance(o, dict):
        if key in o: return o[key]
        o = list(o.values())
    if isinstance(o, list):
        for v in o:
            r = find(v, key)
            if r is not None: return r
def run(ws, cmd, kind, i):
    p = subprocess.run([TEI, cmd, "-workspace", ws, "-subject-kind", kind, "-subject-id", i], capture_output=True, text=True)
    try: d = json.loads(p.stdout)
    except ValueError: d = {}
    return p.returncode, d, p
def show(ws, cmd, kind, i):
    rc, d, p = run(ws, cmd, kind, i)
    refs = find(d, "references") or []
    arts = find(d, "artifacts")
    print(f"count {cmd} {kind} {i} rc={rc} status={find(d,'sourceStatus')} refs={len(refs)} artifacts={None if arts is None else len(arts)}")
    if rc or not refs:
        print("count    out", (p.stdout + p.stderr).strip().replace("\n", " ")[:300])
    for r in refs:
        path, o = r["artifactPath"], None
        rg = r.get("range")
        if not rg:
            print("count    keys", sorted(r), json.dumps(r)[:300]); continue
        line = open(os.path.join(ws, path), encoding="utf-8").read().split("\n")[rg["start"]["line"] - 1]
        raw = open(os.path.join(ws, path), "rb").read()
        text = (line[rg["start"]["column"] - 1 : rg["end"]["column"] - 1], raw[rg["start"]["offset"] : rg["end"]["offset"]].decode())
        print(f"count    {r.get('subject',{}).get('id')} @ {path}:{rg['start']['line']}:{rg['start']['column']}-{rg['end']['column']} text={text!r}")
cases = [("migration", "20260826_001"), ("application-release", "order_entry"), ("database-release", "sales_core"),
         ("solution-release", "order_rollout"), ("solution-release", "order_rollout_fix"), ("solution-release", "order_roll"), ("application-release", "order")]
print("count == reference")
for c in cases:
    for cmd in ("inspect", "source-index"):
        show(SRC, cmd, *c)
W = "/tmp/dup"
shutil.copytree(SRC, W)
d = W + "/databases/master-data/migrations/20260826_001"
os.makedirs(d)
open(d + "/migration.tei", "w").write("migration 20260826_001 {\n    database master_data\n    recovery forward-fix\n\n    schema sql postgres {\n        CREATE INDEX x ON public.y (z);\n    }\n\n    verify sql postgres {\n        SELECT 0;\n    }\n}\n")
import re
f = W + "/databases/master-data/database.tei"
own = re.search(r"ownership\s+(\S+)", open(W + "/databases/sales-core/database.tei").read()).group(1)
t = open(f).read(); open(f, "w").write(t.replace("external-observed", own))
print("count == same local migration id in two databases; ownership", own)
for cmd in ("inspect", "source-index"):
    show(W, cmd, "migration", "20260826_001")
for w in (SRC, W):
    p = subprocess.run([TEI, "validate", "-workspace", w], capture_output=True, text=True)
    print(f"count validate {'reference' if w == SRC else 'dup'} rc={p.returncode} {[l[:250] for l in (p.stdout+p.stderr).splitlines() if not l.startswith('warning')][:8]}")
for i in ("sales_core/20260826_001", "master_data/20260826_001"):
    for cmd in ("inspect", "source-index"):
        show(W, cmd, "migration", i)
