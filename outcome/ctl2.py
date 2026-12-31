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
import re
def canon(ws, i):
    rc, d, p = run(ws, "inspect", "migration", i)
    c = find(d, "canonical") or {}
    return rc, dict(c), find(d, "references")
a, b = canon(SRC, "20260826_001"), canon(SRC, "sales_core/20260826_001")
print("count bare id=", a[1].pop("id", None), "qualified id=", b[1].pop("id", None), "rc", a[0], b[0])
print("count same canonical", a[1] == b[1], "keys", sorted(a[1]), "same sources", a[2] == b[2])
for i in ("unknown/20260826_001", "sales_core/unknown", "master_data/20260826_001"):
    rc, d, p = run(SRC, "inspect", "migration", i)
    print("count unknown", i, rc, find(d, "code"))
W = "/tmp/dup"
shutil.copytree(SRC, W)
d = W + "/databases/master-data/migrations/20260826_001"
os.makedirs(d)
open(d + "/migration.tei", "w").write("migration 20260826_001 {\n    database master_data\n    recovery forward-fix\n\n    schema sql postgres {\n        CREATE INDEX x ON public.y (z);\n    }\n\n    verify sql postgres {\n        SELECT 0;\n    }\n}\n")
f = W + "/databases/master-data/database.tei"
t = open(f).read(); open(f, "w").write(t.replace("external-observed", "managed-here"))
for i in ("20260826_001", "sales_core/20260826_001", "master_data/20260826_001"):
    for cmd in ("inspect", "source-index"):
        show(W, cmd, "migration", i)
p = subprocess.run([TEI, "world", "-workspace", W], capture_output=True, text=True)
try:
    print("count world rc", p.returncode, [(m.get("database"), m.get("id")) for m in find(json.loads(p.stdout), "migrations")])
except Exception as e:
    print("count world rc", p.returncode, repr(e), (p.stdout + p.stderr)[:300])
