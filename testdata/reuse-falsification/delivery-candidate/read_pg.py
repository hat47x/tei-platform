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


d = g.with_rule("a")
out_dir = os.path.join(tempfile.mkdtemp(prefix="tei-pg-"), "g")
rc, out = g.tei("target", "-workspace", d, "-out", out_dir, "-module", "example.com/deliv", "-reader", g.CFG["a"][2], "-build")
exe = os.path.join(out_dir, "target-app")
say("GENERATE", rc == 0 and os.path.exists(exe), "宣言した reader で生成・ビルド")

DDL = "DROP TABLE IF EXISTS public.customers; CREATE TABLE public.customers (customer_id varchar PRIMARY KEY, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar);"
SEED = "INSERT INTO public.customers VALUES ('C-1','Hanako','100-0001',NULL,NULL,NULL),('C-2','Hanako','200-0002',NULL,NULL,NULL),('C-5','Jiro',NULL,NULL,NULL,NULL);"
rc, _ = sql(DDL + SEED)
say("SEED", rc == 0, "persistence 宣言どおりの表（主キー）と合成 seed")
rc, o = sql("INSERT INTO public.customers(customer_id,name) VALUES ('C-1','X');")
say("SEED", rc != 0 and "customers_pkey" in o, "同じ主キーの2行目は PRIMARY KEY 制約で作れない（複数件になりえない根拠）")


def read(**kv):
    env = dict(os.environ, TEI_TARGET_PG_DSN=DSN)
    p = subprocess.run([exe, "-read", *[f"{k}={v}" for k, v in kv.items()]], capture_output=True, text=True, env=env)
    return p.returncode, p.stdout.strip(), p.stderr.strip()


R = "sale.customer.postal_code_present"
# 期待（導出）: C-1 は郵便番号あり -> 1行 satisfied / C-5 は NULL -> 1行 not-satisfied / 未解決の鍵・表示名・郵便番号は0行
say("ARTIFACT", read(customer_id="C-1") == (0, f"1\t{R}\tsatisfied", ""), "TEI生成物: 鍵 C-1 -> 1行、satisfied（宣言→生成→生成物で読取り）")
say("ARTIFACT", read(customer_id="C-2") == (0, f"1\t{R}\tsatisfied", ""), "鍵 C-2（同名 Hanako の別顧客）-> 1行。名称で C-1 と取り違えない")
say("ARTIFACT", read(customer_id="C-5") == (0, f"1\t{R}\tnot-satisfied", ""), "鍵 C-5（郵便番号NULL）-> 1行、not-satisfied。NULL を値あり扱いしない")
for k in ("C-9", "Hanako", "100-0001"):
    rc_, o_, e_ = read(customer_id=k)
    say("ARTIFACT", rc_ == 0 and o_ == "" and e_ == "reader returned no rows", f"鍵 {k!r} -> 0行（先頭行・表示名・郵便番号で代用しない）")
rc_, o_, e_ = read()
say("ARTIFACT", rc_ != 0 and "needs the input" in e_, "鍵を渡さなければ読まずに終了する")
# 複数件: 宣言（主キー）に反する物理表（制約なし）に重複行を作ると、生成物は拒否せず全行を評価する
sql("DROP TABLE public.customers; CREATE TABLE public.customers (customer_id varchar, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar); INSERT INTO public.customers VALUES ('C-1','A','100-0001',NULL,NULL,NULL),('C-1','B',NULL,NULL,NULL,NULL);")
rc_, o_, e_ = read(customer_id="C-1")
say("ARTIFACT", rc_ == 0 and o_.splitlines() == [f"1\t{R}\tsatisfied", f"2\t{R}\tnot-satisfied"], "（宣言に反する物理表）同じ鍵が2行 -> 生成物は2行とも評価し拒否しない = 一行の保証は DB 制約だけが担う")
sql(DDL)
print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
sys.exit(1 if fails else 0)
