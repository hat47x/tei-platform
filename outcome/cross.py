import json, os, shutil, subprocess, sys
TEI, SRC = sys.argv[1], sys.argv[2]
def decl(ws, directory, db, mid):
    d = f"{ws}/databases/{directory}/migrations/{mid.replace('/', '_')}"
    os.makedirs(d, exist_ok=True)
    open(d + "/migration.tei", "w").write(f"migration {mid} {{\n    database {db}\n    recovery forward-fix\n\n    schema sql postgres {{\n        SELECT 1;\n    }}\n}}\n")
def run(*a):
    p = subprocess.run([TEI, *a], capture_output=True, text=True)
    return p.returncode, " ".join(l for l in (p.stdout + p.stderr).splitlines() if not ("warning" in l))
for name, decls in (("both", [("master-data", "master_data", "v1"), ("sales-core", "sales_core", "master_data/v1")]),
                    ("literal-only", [("sales-core", "sales_core", "master_data/v1")])):
    W = "/tmp/" + name
    shutil.copytree(SRC, W)
    f = W + "/databases/master-data/database.tei"
    t = open(f).read(); open(f, "w").write(t.replace("external-observed", "managed-here"))
    for d in decls: decl(W, *d)
    rc, out = run("validate", "-workspace", W)
    print(f"count {name} validate rc={rc} slash={'MIGRATION_ID_HAS_SLASH' in out}")
    for cmd in ("inspect", "source-index"):
        rc, out = run(cmd, "-workspace", W, "-subject-kind", "migration", "-subject-id", "master_data/v1")
        try:
            j = json.loads(out); c = j.get("result", j).get("canonical", {})
        except ValueError: c = {}
        print(f"count {name} {cmd} rc={rc} database={c.get('database')}", "" if rc == 0 else " ".join(out.split())[:200])
    rc, out = run("migration-apply", "-workspace", W, "-version", "master_data/v1")
    print(f"count {name} apply-plan rc={rc}", " ".join(out.split())[:260])
