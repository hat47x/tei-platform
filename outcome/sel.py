import json, os, re, shutil, subprocess, sys
TEI, SRC = sys.argv[1], sys.argv[2]
def decl(ws, directory, db, mid):
    d = f"{ws}/databases/{directory}/migrations/{mid.replace('/', '_')}"
    os.makedirs(d, exist_ok=True)
    open(d + "/migration.tei", "w").write(f"migration {mid} {{\n    database {db}\n    recovery forward-fix\n\n    schema sql postgres {{\n        SELECT 1;\n    }}\n\n    verify sql postgres expect 0 {{\n        SELECT 0;\n    }}\n}}\n")
def run(*a):
    p = subprocess.run([TEI, *a], capture_output=True, text=True)
    try: return p.returncode, json.loads(p.stdout)
    except ValueError: return p.returncode, {"raw": (p.stdout + p.stderr)[:200]}
def find(o, k):
    if isinstance(o, dict):
        if k in o: return o[k]
        o = list(o.values())
    if isinstance(o, list):
        for v in o:
            r = find(v, k)
            if r is not None: return r
for label, decls in (("crossing", [("sales-core", "sales_core", "v"), ("master-data", "master_data", "sales_core/v")]),
                     ("literal-only", [("master-data", "master_data", "sales_core/v")])):
    W = "/tmp/" + label
    shutil.copytree(SRC, W)
    f = W + "/databases/master-data/database.tei"
    t = open(f).read(); open(f, "w").write(t.replace("external-observed", "managed-here"))
    for d in decls: decl(W, *d)
    print(f"count {label} validate rc={run('validate', '-workspace', W, '-json')[0]}")
    for name in ("v", "sales_core/v", "master_data/sales_core/v", "master_data/v"):
        rc, d = run("inspect", "-workspace", W, "-subject-kind", "migration", "-subject-id", name)
        where = []
        for r in find(d, "references") or []:
            a, b = r["range"]["start"], r["range"]["end"]
            raw = open(os.path.join(W, r["artifactPath"]), "rb").read()
            where.append(f"{a['line']}:{a['column']} {raw[a['offset']:b['offset']].decode()!r}")
        inspected = (find(d, "canonical") or {}).get("database") or find(d, "code")
        rc2, d2 = run("migration-apply", "-workspace", W, "-version", name)
        msg = find(d2, "message") or ""
        m = re.search(r"database-instances for (\w+)", msg)
        planned = m.group(1) if m else (find(d2, "code") or find(d2, "database"))
        print(f"count {label} {name}: inspect={inspected} refs={where} apply={planned}")
