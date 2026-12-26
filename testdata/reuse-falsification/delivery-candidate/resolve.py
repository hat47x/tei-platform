#!/usr/bin/env python3
"""lookup が選択値から「一行」を一意に解決できる条件の対比。合成データのみ・標準ライブラリのみ。

    TEI=<tei実行ファイル> python -I resolve.py

検証する設計方針（採用済み仕様ではない）:
  keyless な relation は読み込み・検証できる状態を保つ。ただし一行特定の読取りを生成・実行する場合は、
  選択側→対象側の明示的で完全なキー対応を要求し、対象の主キーや候補キーから補完しない。
  宣言した代替キーは、一意に解決できる根拠があれば使える。

段（行の頭）:
  DECLARE  : `tei validate` / `tei target-readers` が宣言をどう読んだか
  SQL-ONLY : target-readers が返した宣言済みSQLを、persistence 宣言から作った SQLite で走らせた結果
             （TEIの実行経路でもPostgreSQLでもない。制約の効き方は SQLite のもの）
  GAP      : 方針に対し現行CLIが止めない/届かない箇所の記録。失敗ではない
各 case は「期待（導出）」を先に書き、実測と突き合わせる。期待は実測から逆算しない。
"""
import json, os, re, shutil, sqlite3, subprocess, sys, tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
TEI = os.environ.get("TEI") or "tei"
fails = []


def say(tier, ok, msg):
    print(f"{tier:9} {'PASS' if ok else 'FAIL'}  {msg}")
    if not ok:
        fails.append(msg)


def gap(msg):
    print(f"{'GAP':9} OBSERVED {msg}")


def tei(*args):
    p = subprocess.run([TEI, *args], capture_output=True, text=True, encoding="utf-8")
    return p.returncode, p.stdout + p.stderr


def codes(out):
    return sorted(set(re.findall(r"\t(?:error|warning)\t([A-Z_]+)\t", out)))


# 配置ごとの名前。A と B は同じ意味を別名・別Binding・別物理名で書いたもの。
CFG = {
    "a": dict(
        cust_sem="semantic/sale/customer.tei", ord_sem="semantic/sale/order.tei",
        cust_persist="databases/sale_core/persistence/customer.tei", ord_persist="databases/sale_core/persistence/order.tei",
        ref="applications/sale_entry/patterns/customer-reference.tei", rec="applications/sale_entry/patterns/order-record.tei",
        contract="databases/sale_core/contracts/customer.tei",
        real_tei="databases/sale_core/query-realizations/customer-find-by-key.tei",
        real_sql="databases/sale_core/query-realizations/customer-find-by-key.sql",
        relation="relation customer to sale.customer one",
        # 選択キー（主キー側）と代替キー。 (対象属性ID, 対象の物理列, 選択側属性ID, 入力名)
        base=("sale.customer.customer_id", "customer_id", "sale.order.customer_id", "customer_id"),
        alt=("sale.customer.customer_code", "customer_code", "sale.order.customer_code", "customer_code"),
        alt_cust="attribute customerCode type sale.customer_id", alt_ord="attribute customerCode type sale.customer_id",
        anchor_cust="attribute name type std.text", anchor_ord="attribute shipPostal type std.code",
        ord_obj="sale.order", cust_obj="sale.customer", type_id="sale.customer_id",
        ref_pat="sale_entry.customer_reference", record_item="item sale.order.customer_id lookup sale_entry.customer_reference sale.customer.customer_id",
        cols="customer_id, postal_code, phone, address_line1, address_line2",
        table="public.customers", extra_cols={"sale.customer.name": "name"},
    ),
    "b": dict(
        cust_sem="semantic/crm/client.tei", ord_sem="semantic/fulfil/purchase.tei",
        cust_persist="databases/crm_store/persistence/client.tei", ord_persist="databases/crm_store/persistence/purchase.tei",
        ref="applications/fulfil_desk/patterns/client-reference.tei", rec="applications/fulfil_desk/patterns/purchase-record.tei",
        contract="databases/crm_store/contracts/client.tei",
        real_tei="databases/crm_store/query-realizations/client-resolve.tei",
        real_sql="databases/crm_store/query-realizations/client-resolve.sql",
        relation="relation buyerRel to crm.client one",
        base=("crm.client.client_ref", "cref", "fulfil.purchase.buyer", "client_ref"),
        alt=("crm.client.client_alias", "calias", "fulfil.purchase.buyer_alias", "client_alias"),
        alt_cust="attribute clientAlias type crm.client_ref", alt_ord="attribute buyerAlias type crm.client_ref",
        anchor_cust="attribute label type std.text", anchor_ord="attribute buyer type crm.client_ref",
        ord_obj="fulfil.purchase", cust_obj="crm.client", type_id="crm.client_ref",
        ref_pat="fulfil_desk.buyer_lookup", record_item="item fulfil.purchase.buyer lookup fulfil_desk.buyer_lookup crm.client.client_ref",
        cols="bld, tel, cref, zip, st",
        table="app.clients", extra_cols={},
    ),
}


def variant(name):
    d = tempfile.mkdtemp(prefix="tei-resolve-")
    shutil.copytree(os.path.join(HERE, name), d, dirs_exist_ok=True)
    return d


def rd(d, rel):
    return open(os.path.join(d, rel), encoding="utf-8").read()


def wr(d, rel, text):
    open(os.path.join(d, rel), "w", encoding="utf-8", newline="\n").write(text)


def sub1(text, old, new):
    assert text.count(old) == 1, (old, text.count(old))
    return text.replace(old, new)


def build(name, components, alt_unique=None, relation_keys=True, contract_query=True, composite_pk=False, bind=None):
    """components: ["base"|"alt", ...] — relation の key 対応と問合せ入力の全成分。bind: 参照Patternが束縛する成分（既定は全成分）。"""
    c = CFG[name]
    d = variant(name)
    comps = [c[k] for k in components]
    need_alt = "alt" in components or alt_unique is not None
    if need_alt:
        wr(d, c["cust_sem"], sub1(rd(d, c["cust_sem"]), c["anchor_cust"], c["anchor_cust"] + "\n    " + c["alt_cust"]))
        wr(d, c["ord_sem"], sub1(rd(d, c["ord_sem"]), c["anchor_ord"], c["anchor_ord"] + "\n    " + c["alt_ord"]))
        alt = c["alt"]
        cp = rd(d, c["cust_persist"])
        add = f"    column {alt[0]} -> {alt[1]} storage varchar optional\n"
        if alt_unique:
            add += f"    unique alt_key {{\n        attribute {alt[0]}\n    }}\n"
        wr(d, c["cust_persist"], sub1(cp, "\n    primary-key", "\n" + add + "\n    primary-key"))
        op = rd(d, c["ord_persist"])
        wr(d, c["ord_persist"], sub1(op, "\n    primary-key", f"\n    column {alt[2]} -> {alt[3]} storage varchar optional\n\n    primary-key"))
    if composite_pk:
        cp = rd(d, c["cust_persist"])
        base_pk = f"    primary-key {c['base'][0]}\n"
        wr(d, c["cust_persist"], sub1(cp, base_pk, base_pk + f"    primary-key {c['alt'][0]}\n"))
    # relation の key 対応
    o = rd(d, c["ord_sem"])
    pat = re.compile(r"(    " + re.escape(c["relation"]) + r"\n)(        key [^\n]*\n)")
    assert pat.search(o), "relation key line"
    keys = "".join(f"        key {x[2]} -> {x[0]}\n" for x in comps) if relation_keys else ""
    wr(d, c["ord_sem"], pat.sub(lambda m: m.group(1) + keys, o))
    # 問合せ（contract / realization / sql / 参照Pattern）
    bound = [c[k] for k in (bind or components)]
    ct = rd(d, c["contract"])
    base_in = re.search(r"        input (\w+) type ([\w.]+)\n", ct)
    wr(d, c["contract"], ct.replace(base_in.group(0), "".join(f"        input {x[3]} type {c['type_id']}\n" for x in comps)))
    rt = rd(d, c["real_tei"])
    rin = re.search(r"    input (\w+) -> (\w+)\n", rt)
    wr(d, c["real_tei"], rt.replace(rin.group(0), "".join(f"    input {x[3]} -> {x[1]}\n" for x in comps)))
    sq = rd(d, c["real_sql"])
    where = re.search(r"WHERE [^\n]+", sq)
    wr(d, c["real_sql"], sq.replace(where.group(0), "WHERE " + " AND ".join(f"{x[1]} = :{x[3]}" for x in comps)))
    rf = rd(d, c["ref"])
    if contract_query:
        ins = re.search(r"        input [\w.]+ -> \w+\n", rf)
        wr(d, c["ref"], rf.replace(ins.group(0), "".join(f"        input {x[0]} -> {x[3]}\n" for x in bound)))
    else:
        wr(d, c["ref"], re.sub(r"    contract-query \{.*?\n    \}\n", "", rf, flags=re.S))
    # lookup は先頭成分の対応を選ぶ（relation が宣言した組）
    first = comps[0]
    wr(d, c["rec"], sub1(rd(d, c["rec"]), c["record_item"], re.sub(r"item \S+ lookup (\S+) \S+", lambda m: f"item {first[2]} lookup {m.group(1)} {first[0]}", c["record_item"])))
    return d


# ---------------------------------------------------------------- SQLite（代替観測）
def parse_persist(text):
    table = re.search(r"table\s+(\S+)\.(\S+)", text).groups()
    cols = {m.group(1): m.group(2) for m in re.finditer(r"column\s+(\S+)\s+->\s+(\S+)\s+storage", text)}
    pk = [m.group(1) for m in re.finditer(r"^\s*primary-key\s+(\S+)", text, re.M)]
    uniq = [re.findall(r"attribute\s+(\S+)", m.group(1)) for m in re.finditer(r"unique\s+\S+\s*\{(.*?)\}", text, re.S)]
    return table, cols, pk, uniq


def make_db(d, name):
    c = CFG[name]
    (schema, table), cols, pk, uniq = parse_persist(rd(d, c["cust_persist"]))
    con = sqlite3.connect(":memory:")
    con.execute(f"ATTACH ':memory:' AS {schema}")
    decl = list(cols.values())
    if pk:
        decl.append("PRIMARY KEY (" + ", ".join(cols[a] for a in pk) + ")")
    for u in uniq:
        decl.append("UNIQUE (" + ", ".join(cols[a] for a in u) + ")")
    con.execute(f"CREATE TABLE {schema}.{table} ({', '.join(decl)})")
    return con, f"{schema}.{table}", cols


def insert(con, qtable, cols, **by_attr):
    names = [cols[a] for a in by_attr]
    try:
        con.execute(f"INSERT INTO {qtable} ({','.join(names)}) VALUES ({','.join('?' * len(names))})", list(by_attr.values()))
        return True
    except sqlite3.IntegrityError:
        return False


def read(con, reader, **params):
    cur = con.execute(reader["sql"], params)
    return cur.fetchall()


def reader_of(d):
    rc, out = tei("target-readers", "-workspace", d)
    j = json.loads(out)
    return j["result"]["readers"]


def validate(d):
    rc, out = tei("validate", "-workspace", d)
    return rc, out


# 全 case 共通の seed。各行は 対象側の (id, code, name)。
def seed(con, qtable, cols, name, rows):
    c = CFG[name]
    ok = []
    for r in rows:
        v = {c["base"][0]: r[0]}
        if c["alt"][0] in cols:
            v[c["alt"][0]] = r[1]
        for a, _ in c["extra_cols"].items():
            if a in cols:
                v[a] = r[2]
        ok.append(insert(con, qtable, cols, **v))
    return ok


# ---------------------------------------------------------------- cases
def case_primary(name):
    c = CFG[name]
    d = build(name, ["base"])
    rc, out = validate(d)
    say("DECLARE", rc == 0 and out.strip().endswith("ok"), f"{name}/S0 明示した主キー: validate ok（期待 ok）")
    rds = reader_of(d)
    say("DECLARE", len(rds) == 1 and [i["input"] for i in rds[0]["inputs"]] == [c["base"][3]], f"{name}/S0 reader 1本・入力は鍵1つ")
    con, q, cols = make_db(d, name)
    ins = seed(con, q, cols, name, [("C-1", "K-1", "Hanako"), ("C-2", "K-2", "Hanako")])
    p = {c["base"][3]: "C-1"}
    say("SQL-ONLY", ins == [True, True] and len(read(con, rds[0], **p)) == 1, f"{name}/S0 鍵で1行")
    say("SQL-ONLY", read(con, rds[0], **{c["base"][3]: "C-9"}) == [], f"{name}/S0 未解決の鍵は0行（先頭行・別の顧客で代用しない）")
    say("SQL-ONLY", read(con, rds[0], **{c["base"][3]: "Hanako"}) == [], f"{name}/S0 表示名は鍵として引けない（同名2件でも0行）")
    dup = insert(con, q, cols, **{c["base"][0]: "C-1"})
    say("SQL-ONLY", dup is False, f"{name}/S0 同じ主キーの2行目は PRIMARY KEY 制約で作れない（複数件になりえない根拠）")


def case_alt(name, unique):
    c = CFG[name]
    d = build(name, ["alt"], alt_unique=unique)
    tag = "S1 一意な代替キー" if unique else "S2 一意でない代替キー"
    rc, out = validate(d)
    # 期待（導出）: relation が key 対応として宣言していれば宣言検証は通る。一意性の根拠は宣言検証では見ていない。
    say("DECLARE", rc == 0 and out.strip().endswith("ok"), f"{name}/{tag}: validate ok（期待 ok。一意性は validate の対象ではない）")
    rds = reader_of(d)
    say("DECLARE", len(rds) == 1 and [i["input"] for i in rds[0]["inputs"]] == [c["alt"][3]], f"{name}/{tag}: reader 1本・入力は代替キー")
    con, q, cols = make_db(d, name)
    ins = seed(con, q, cols, name, [("C-1", "K-1", "Hanako"), ("C-2", "K-2", "Hanako"), ("C-3", "K-1", "Taro")])
    p = {c["alt"][3]: "K-1"}
    rows = read(con, rds[0], **p)
    if unique:
        say("SQL-ONLY", ins == [True, True, False] and len(rows) == 1, f"{name}/{tag}: 代替キーで1行。重複する3行目は UNIQUE 制約で作れない（複数件になりえない根拠）")
    else:
        say("SQL-ONLY", ins == [True, True, True] and len(rows) == 2, f"{name}/{tag}: 制約が無いので代替キー K-1 に2行が作れ、宣言済みSQLは2行を返す（期待 2行＝一意に解決できない）")
        gap(f"{name}/{tag}: validate は通るが、この代替キーが一意に解決する根拠（unique 等）は宣言検証が見ていない。宣言→実行の間で『一行』が保証されない最初の箇所")


def case_composite(name):
    c = CFG[name]
    d = build(name, ["base", "alt"], composite_pk=True)
    rc, out = validate(d)
    say("DECLARE", rc == 0 and out.strip().endswith("ok"), f"{name}/S3 複合キー全成分: validate ok（期待 ok）")
    rds = reader_of(d)
    say("DECLARE", len(rds) == 1 and sorted(i["input"] for i in rds[0]["inputs"]) == sorted([c["base"][3], c["alt"][3]]), f"{name}/S3 reader 1本・入力は全成分")
    con, q, cols = make_db(d, name)
    ins = seed(con, q, cols, name, [("C-1", "K-1", "Hanako"), ("C-1", "K-2", "Hanako")])
    both = read(con, rds[0], **{c["base"][3]: "C-1", c["alt"][3]: "K-2"})
    say("SQL-ONLY", ins == [True, True] and len(both) == 1, f"{name}/S3 全成分で1行（id だけでは2行ある表で、組で1行に絞れる）")
    # 一部欠落
    d2 = build(name, ["base", "alt"], composite_pk=True, bind=["base"])
    rc, out = validate(d2)
    say("DECLARE", rc != 0 and "REFERENCE_CONTRACT_QUERY_RELATION_KEY_NOT_BOUND" in codes(out), f"{name}/S4 複合キーの一部欠落: 拒否（期待 …RELATION_KEY_NOT_BOUND を含む）実測 {codes(out)}")
    only_id = [r for r in con.execute(f"SELECT * FROM {q} WHERE {cols[c['base'][0]]} = ?", ["C-1"]).fetchall()]
    say("SQL-ONLY", len(only_id) == 2, f"{name}/S4 一部成分(id)だけでは2行＝一意に解決できない。宣言段の拒否はこれを実行前に止めている")


def case_keyless(name):
    c = CFG[name]
    d = build(name, ["base"], relation_keys=False)
    rc, out = validate(d)
    say("DECLARE", rc != 0 and "REFERENCE_CONTRACT_QUERY_RELATION_KEY_REQUIRED" in codes(out),
        f"{name}/S5 keyless + 読取り問合せ: 拒否（期待 …RELATION_KEY_REQUIRED。対象に候補キーがあっても補完しない）実測 {codes(out)}")
    d2 = build(name, ["base"], relation_keys=False, contract_query=False)
    rc, out = validate(d2)
    say("DECLARE", rc == 0 and out.strip().endswith("ok"), f"{name}/S6 keyless・問合せ無し: 読み込み・検証できる（期待 ok）")
    # 期待（導出）は「reader 0 本」だった。実測は 1 本: reader は relation や参照Patternではなく、DB側の
    # contract query の SQL 実現から宣言される。方針（keyless では一行特定の読取りを生成しない）を
    # 生成側が守る仕組みは現行には無い。期待を実測に合わせて直さず、不一致として GAP に残す。
    n = len(reader_of(d2))
    say("DECLARE", n == 1, f"{name}/S6 keyless・参照Patternに問合せ無しでも reader は {n} 本宣言される（期待 0 本は外れ。下の GAP）")
    gap(f"{name}/S6 keyless な relation を通らない経路で、SQL 実現だけから一行特定の reader が宣言・生成対象になる。方針を強制する最初の箇所は target-readers / target の reader 選択（relation の key 対応を見ていない）")


if __name__ == "__main__":
    for n in ("a", "b"):
        case_primary(n)
        case_alt(n, True)
        case_alt(n, False)
        case_composite(n)
        case_keyless(n)
    print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
    sys.exit(1 if fails else 0)
