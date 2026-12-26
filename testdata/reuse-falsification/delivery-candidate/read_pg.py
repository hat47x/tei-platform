#!/usr/bin/env python3
"""生成物（Aの reader）が実PostgreSQLで 鍵 -> 一行 を読むことの確認。使い捨てのローカルDB専用・合成データのみ。

    TEI=<tei> TEI_TARGET_PG_DSN=<使い捨てDBのDSN> PSQL="<そのDBへSQLを標準入力で渡すコマンド>" \
      GOTOOLCHAIN=local GOPROXY=off python -I read_pg.py
    例 PSQL="wsl.exe -e docker exec -i tei-lookup-pg psql -U postgres -d sale_core -v ON_ERROR_STOP=1 -q"

宣言（generate.py と同じ Workspace + presence Rule 1件）-> `tei target -build` -> 生成物の `-read`。
期待は persistence 宣言（主キー）と seed から導出する。直SQLで読んだ値は成功扱いにしない（seed と制約の確認にだけ使う）。
"""
import json, os, subprocess, sys, tempfile
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import generate as g

PSQL = os.environ["PSQL"].split()
DSN = os.environ["TEI_TARGET_PG_DSN"]
fails = []


def say(tier, ok, msg):
    print(f"{tier:9} {'PASS' if ok else 'FAIL'}  {msg}")
    if not ok:
        fails.append(msg)


def sql(text):
    p = subprocess.run(PSQL, input=text, capture_output=True, text=True, encoding="utf-8")
    return p.returncode, p.stdout + p.stderr


# 配置ごとの物理表。A/B は同じ意味を別名で書いた（表・列・鍵・Rule 名が違う）
T = {
    "a": dict(table="public.customers", cols="customer_id varchar PRIMARY KEY, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar",
              nopk="customer_id varchar, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar",
              rows=[("C-1", "Hanako", "100-0001"), ("C-2", "Hanako", "200-0002"), ("C-5", "Jiro", None)], dup=("C-1", "X"), pkname="customers_pkey",
              schema="public", col_key="customer_id", col_name="name", col_postal="postal_code", ins=lambda r: f"({q(r[0])},{q(r[1])},{q(r[2])},NULL,NULL,NULL)"),
    "b": dict(table="app.clients", cols="cref varchar PRIMARY KEY, bld varchar, tel varchar, zip varchar, st varchar",
              nopk="cref varchar, bld varchar, tel varchar, zip varchar, st varchar",
              rows=[("K-1", "Hanako", "100-0001"), ("K-2", "Hanako", "200-0002"), ("K-5", "Jiro", None)], dup=("K-1", "X"), pkname="clients_pkey",
              schema="app", col_key="cref", col_name="bld", col_postal="zip", ins=lambda r: f"({q(r[0])},{q(r[1])},NULL,{q(r[2])},NULL)"),
}


def q(v):
    return "NULL" if v is None else "'" + v + "'"


def run(name):
    t = T[name]
    ns, attr, reader, inp, _ = g.CFG[name]
    d = g.with_rule(name)
    out_dir = os.path.join(tempfile.mkdtemp(prefix="tei-pg-"), "g")
    rc, out = g.tei("target", "-workspace", d, "-out", out_dir, "-module", "example.com/deliv", "-reader", reader, "-build")
    exe = os.path.join(out_dir, "target-app")
    say("GENERATE", rc == 0 and os.path.exists(exe), f"{name}: 宣言した reader で生成・ビルド")
    ddl = f"DROP TABLE IF EXISTS {t['table']}; CREATE SCHEMA IF NOT EXISTS {t['schema']}; CREATE TABLE {t['table']} ({t['cols']});"
    rc, _ = sql(ddl + f"INSERT INTO {t['table']} VALUES " + ",".join(t["ins"](r) for r in t["rows"]) + ";")
    say("SEED", rc == 0, f"{name}: persistence 宣言どおりの表（主キー）と合成 seed")
    rc, o = sql(f"INSERT INTO {t['table']}({t['col_key']},{t['col_name']}) VALUES ('{t['dup'][0]}','{t['dup'][1]}');")
    say("SEED", rc != 0 and t["pkname"] in o, f"{name}: 同じ主キーの2行目は PRIMARY KEY 制約で作れない（複数件になりえない根拠）")

    def read(**kv):
        env = dict(os.environ, TEI_TARGET_PG_DSN=DSN)
        p = subprocess.run([exe, "-read", *[f"{k}={v}" for k, v in kv.items()]], capture_output=True, text=True, env=env)
        return p.returncode, p.stdout.strip(), p.stderr.strip()

    R = attr + "_present"
    (k1, n1, _), (k2, _, _), (k5, _, _) = t["rows"]
    say("ARTIFACT", read(**{inp: k1}) == (0, f"1\t{R}\tsatisfied", ""), f"{name}: 鍵 {k1} -> 1行、satisfied（宣言→生成→生成物で読取り）")
    say("ARTIFACT", read(**{inp: k2}) == (0, f"1\t{R}\tsatisfied", ""), f"{name}: 鍵 {k2}（同名 {n1} の別顧客）-> 1行。名称で取り違えない")
    say("ARTIFACT", read(**{inp: k5}) == (0, f"1\t{R}\tnot-satisfied", ""), f"{name}: 鍵 {k5}（郵便番号NULL）-> 1行、not-satisfied")
    for k in ("X-9", n1, "100-0001"):
        rc_, o_, e_ = read(**{inp: k})
        say("ARTIFACT", rc_ == 0 and o_ == "" and e_ == "reader returned no rows", f"{name}: 鍵 {k!r} -> 0行（先頭行・表示名・郵便番号で代用しない）")
    rc_, o_, e_ = read()
    say("ARTIFACT", rc_ != 0 and "needs the input" in e_, f"{name}: 鍵を渡さなければ読まずに終了する")
    sql(f"DROP TABLE {t['table']}; CREATE TABLE {t['table']} ({t['nopk']}); INSERT INTO {t['table']} VALUES " + ",".join(t["ins"]((k1, "A", "100-0001")) if i == 0 else t["ins"]((k1, "B", None)) for i in range(2)) + ";")
    rc_, o_, e_ = read(**{inp: k1})
    say("ARTIFACT", rc_ == 0 and o_.splitlines() == [f"1\t{R}\tsatisfied", f"2\t{R}\tnot-satisfied"], f"{name}: （宣言に反する物理表）同じ鍵が2行 -> 生成物は2行とも評価し拒否しない")
    sql(f"DROP TABLE {t['table']};")


for n in ("a", "b"):
    run(n)
print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
sys.exit(1 if fails else 0)
