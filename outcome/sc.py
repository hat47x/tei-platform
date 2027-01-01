import glob, json, re, shutil, subprocess, sys
TEI, SRC = sys.argv[1], sys.argv[2]
for label, scope in (("same-scope", "database-credential"), ("other-scope", "database-credential-master")):
    W = "/tmp/" + label
    shutil.copytree(SRC, W)
    done = 0
    for f in glob.glob(W + "/**/*.tei", recursive=True):
        t = open(f).read()
        m = re.search(r"[ \t]*resource secret database-credential -> development\.sales_core\.migration_credential[^\n]*\n", t)
        if not m:
            continue
        line = m.group(0).replace("database-credential ->", scope + " ->").replace("sales_core", "master_data").replace("TEI_DATABASE_CREDENTIAL", "TEI_MASTER_CREDENTIAL")
        open(f, "w").write(t[:m.end()] + line + t[m.end():])
        done += 1
    p = subprocess.run([TEI, "validate", "-workspace", W, "-json"], capture_output=True, text=True)
    codes = sorted(set(re.findall(r'"code":\s*"([A-Z_]+)"', p.stdout)))
    print(f"count {label} edited={done} validate rc={p.returncode} codes={codes}")
