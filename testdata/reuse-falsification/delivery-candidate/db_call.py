#!/usr/bin/env python3
"""TEI実行の段: 宣言した Contract Query を `tei db-call`（TEI自身の SQL runner と結果写像、read-only transaction）で実行する。
使い捨てのローカルDB専用・合成データのみ。

    TEI=<tei> TEI_DB_CALL_PG_DSN=<使い捨てDBのDSN> PSQL="<そのDBへSQLを標準入力で渡すコマンド>" python -I db_call.py

`db-call` は既定で DB関数形の realization を実行する。native-sql 形は `-execution-form native-sql` で明示して実行する（宣言から形を推測しない）。
そこで A の native-sql 実現を同じ Contract Query の DB関数形（`sale_api.find_customer`、鍵で1行）に置き換えた作業コピーで確かめる。
関数の body は DB 側の資産（TEI は読まない）。したがって確かめられるのは「TEI が宣言した入力→鍵条件の写像と結果写像で、
鍵から一行を解決する」ことであり、native-sql 形や reference Pattern 経由の実行ではない。
"""
import json, os, shutil, subprocess, sys, tempfile
HERE = os.path.dirname(os.path.abspath(__file__))
TEI, PSQL = os.environ.get("TEI") or "tei", os.environ["PSQL"].split()
fails = []


def say(ok, msg):
    print(f"{'TEI-EXEC':9} {'PASS' if ok else 'FAIL'}  {msg}")
    if not ok:
        fails.append(msg)


def sql(t):
    return subprocess.run(PSQL, input=t, capture_output=True, text=True, encoding="utf-8").returncode


d = tempfile.mkdtemp(prefix="tei-dbcall-")
shutil.copytree(os.path.join(HERE, "a"), d, dirs_exist_ok=True)
qr = os.path.join(d, "databases", "sale_core", "query-realizations")
os.remove(os.path.join(qr, "customer-find-by-key.tei")); os.remove(os.path.join(qr, "customer-find-by-key.sql"))
open(os.path.join(qr, "customer-find-by-key-fn.tei"), "w", encoding="utf-8", newline="\n").write("""contract-query-database-function-realization {
    database sale_core
    contract sale_core.customer
    query find_by_key
    function postgres "sale_api.find_customer"
    input customer_id -> p_customer_id
    result {
        column customer_id -> sale.customer.customer_id
        column postal_code -> sale.customer.postal_code
        column phone -> sale.customer.phone
        column address_line1 -> sale.customer.address_line1
        column address_line2 -> sale.customer.address_line2
    }
}
""")
ok = sql("""DROP SCHEMA IF EXISTS sale_api CASCADE; DROP TABLE IF EXISTS public.customers;
CREATE TABLE public.customers (customer_id varchar PRIMARY KEY, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar);
INSERT INTO public.customers VALUES ('C-1','Hanako','100-0001',NULL,NULL,NULL),('C-2','Hanako','200-0002',NULL,NULL,NULL);
CREATE SCHEMA sale_api;
CREATE FUNCTION sale_api.find_customer(p_customer_id varchar) RETURNS TABLE(customer_id varchar, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar) LANGUAGE sql STABLE AS $f$ SELECT c.customer_id, c.postal_code, c.phone, c.address_line1, c.address_line2 FROM public.customers c WHERE c.customer_id = p_customer_id $f$;""") == 0
say(ok, "DB 側の資産（主キーの表と鍵で1行の関数）を用意")


def call(k):
    f = os.path.join(d, "in.json")
    open(f, "w").write(json.dumps({"customer_id": k}))
    p = subprocess.run([TEI, "db-call", "-workspace", d, "-database", "sale_core", "-query", "find_by_key", "-input-json", f], capture_output=True, text=True, encoding="utf-8", env=dict(os.environ))
    return json.loads(p.stdout)["rows"] if p.returncode == 0 else p.stderr


# 期待（導出）: 主キーで1行 / 同名別顧客は別の1行 / 未解決・表示名・郵便番号は0行
P = "sale.customer.postal_code"
r1, r2 = call("C-1"), call("C-2")
say(isinstance(r1, list) and [x[P] for x in r1] == ["100-0001"], "鍵 C-1 -> 1行（郵便番号 100-0001）")
say(isinstance(r2, list) and [x[P] for x in r2] == ["200-0002"], "鍵 C-2（同名 Hanako の別顧客）-> 別の1行")
for k in ("C-9", "Hanako", "100-0001"):
    say(call(k) == [], f"鍵 {k!r} -> 0行（先頭行・表示名・郵便番号で代用しない）")
sql("DROP SCHEMA sale_api CASCADE; DROP TABLE public.customers;")

# ---- native-sql 形: 宣言を一切置き換えず、元の A/B の native-sql 実現をそのまま `-execution-form native-sql` で実行する
NATIVE = {
    "a": dict(db="sale_core", query="find_by_key", inp="customer_id", table="public.customers", schema=None,
              ddl="CREATE TABLE public.customers (customer_id varchar PRIMARY KEY, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar);",
              ins="INSERT INTO public.customers VALUES ('C-1','Hanako','100-0001',NULL,NULL,NULL),('C-2','Hanako','200-0002',NULL,NULL,NULL);",
              key=("C-1", "C-2", "C-9"), postal="sale.customer.postal_code", name="Hanako"),
    "b": dict(db="crm_store", query="resolve_client", inp="client_ref", table="app.clients", schema="app",
              ddl="CREATE SCHEMA IF NOT EXISTS app; CREATE TABLE app.clients (cref varchar PRIMARY KEY, bld varchar, tel varchar, zip varchar, st varchar);",
              ins="INSERT INTO app.clients VALUES ('K-1','Hanako',NULL,'100-0001',NULL),('K-2','Hanako',NULL,'200-0002',NULL);",
              key=("K-1", "K-2", "K-9"), postal="crm.client.zip", name="Hanako"),
}
for n, c in NATIVE.items():
    ok = sql(f"DROP TABLE IF EXISTS {c['table']}; {c['ddl']} {c['ins']}") == 0
    say(ok, f"{n}/native-sql: 主キーの表と合成 seed")
    def call_native(k, n=n, c=c):
        f = os.path.join(d, "in.json")
        open(f, "w").write(json.dumps({c["inp"]: k}))
        p = subprocess.run([TEI, "db-call", "-workspace", os.path.join(HERE, n), "-database", c["db"], "-query", c["query"], "-execution-form", "native-sql", "-input-json", f],
                           capture_output=True, text=True, encoding="utf-8", env=dict(os.environ))
        if p.returncode != 0:
            return p.stderr
        j = json.loads(p.stdout)
        return j["rows"] if j["form"] == "native-sql" and "callable" not in j else "bad envelope"
    k1, k2, k9 = c["key"]
    r1, r2 = call_native(k1), call_native(k2)
    say(isinstance(r1, list) and [x[c["postal"]] for x in r1] == ["100-0001"], f"{n}/native-sql: 鍵 {k1} -> 1行（宣言した native-sql の SQL が鍵で引く）")
    say(isinstance(r2, list) and [x[c["postal"]] for x in r2] == ["200-0002"], f"{n}/native-sql: 鍵 {k2}（同名の別顧客）-> 別の1行")
    for k in (k9, c["name"], "100-0001"):
        say(call_native(k) == [], f"{n}/native-sql: 鍵 {k!r} -> 0行（先頭行・表示名・郵便番号で代用しない）")
    sql(f"DROP TABLE {c['table']};")
print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
sys.exit(1 if fails else 0)

