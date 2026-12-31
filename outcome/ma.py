import os, shutil, subprocess, sys
TEI, SRC = sys.argv[1], sys.argv[2]
W = "/tmp/dup"
shutil.copytree(SRC, W)
d = W + "/databases/master-data/migrations/20260826_001"
os.makedirs(d)
open(d + "/migration.tei", "w").write("migration 20260826_001 {\n    database master_data\n    recovery forward-fix\n\n    schema sql postgres {\n        CREATE INDEX x ON public.y (z);\n    }\n\n    verify sql postgres expect 0 {\n        SELECT 0;\n    }\n}\n")
f = W + "/databases/master-data/database.tei"
t = open(f).read(); open(f, "w").write(t.replace("external-observed", "managed-here"))
print("count env", [l.strip() for l in open(W + "/environments/development/environment.tei").read().splitlines() if "database" in l][:12])
for extra in ([], ["-instance", "sales_core.dev"], ["-instance", "master_data.dev"]):
    p = subprocess.run([TEI, "migration-apply", "-workspace", W, "-version", "20260826_001"] + extra, capture_output=True, text=True)
    print("count apply-plan", extra, "rc", p.returncode, " ".join((p.stdout + p.stderr).split())[:420])
p = subprocess.run([TEI, "migration-apply", "-workspace", W, "-version", "sales_core/20260826_001"], capture_output=True, text=True)
print("count apply-plan qualified rc", p.returncode, " ".join((p.stdout + p.stderr).split())[:300])
