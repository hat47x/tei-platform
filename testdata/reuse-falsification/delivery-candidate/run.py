#!/usr/bin/env python3
"""顧客選択 -> 配送先候補 の再利用性反証。合成データのみ・標準ライブラリのみ。

    TEI=<tei実行ファイル> python -I run.py

証拠を3段に分けて出力する。各行の頭が段:
  DECLARE  : 現行CLIの validate / view / target-readers が宣言をどう読んだか
  SQL-ONLY : CLIが返した宣言済みSQLを SQLite で走らせた結果（TEIの実行経路・PostgreSQLではない）
  ORACLE   : 契約が求める期待値を、このファイルの小さな関数で計算したもの（TEIの実行ではない）
  GAP      : 守りたい意味に対し、現行CLIが今は止めない/届かない箇所。失敗ではなく観測の記録
SKIP/GAP は PASS ではない。終了コードは DECLARE/SQL-ONLY/ORACLE の不一致だけで非0にする。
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


def tei(*args, cwd=None):
    p = subprocess.run([TEI, *args], capture_output=True, text=True, encoding="utf-8", cwd=cwd)
    return p.returncode, p.stdout


# 意味上の役割 -> 各配置での属性ID。名前・配置は違っても役割は同じ。
ROLES = {
    "a": {
        "key": "sale.customer.customer_id", "name": "sale.customer.name",
        "postal": "sale.customer.postal_code", "phone": "sale.customer.phone",
        "addr1": "sale.customer.address_line1", "addr2": "sale.customer.address_line2",
        "dest_key": "sale.order.customer_id", "dest_postal": "sale.order.ship_postal",
        "dest_phone": "sale.order.ship_phone", "dest_addr": "sale.order.ship_address",
        "app": "sale_entry", "record": "sale_entry.order_record", "ref": "sale_entry.customer_reference",
        "persist": "databases/sale_core/persistence/customer.tei",
    },
    "b": {
        "key": "crm.client.client_ref", "name": "crm.client.label",
        "postal": "crm.client.zip", "phone": "crm.client.tel",
        "addr1": "crm.client.street", "addr2": "crm.client.building",
        "dest_key": "fulfil.purchase.buyer", "dest_postal": "fulfil.purchase.recipient_zip",
        "dest_phone": "fulfil.purchase.recipient_tel", "dest_addr": "fulfil.purchase.recipient_place",
        "app": "fulfil_desk", "record": "fulfil_desk.purchase_form", "ref": "fulfil_desk.buyer_lookup",
        "persist": "databases/crm_store/persistence/client.tei",
    },
}
CANDIDATE_ROLES = ["key", "postal", "phone", "addr1", "addr2"]


def ws(name):
    return os.path.join(HERE, name)


# ---------------------------------------------------------------- DECLARE
def declare(name):
    r, w = ROLES[name], ws(name)
    rc, out = tei("validate", "-workspace", w)
    say("DECLARE", rc == 0 and out.strip().endswith("ok"), f"{name}: validate ok")
    rc, out = tei("target-readers", "-workspace", w)
    readers = json.loads(out)["result"]["readers"]
    say("DECLARE", len(readers) == 1, f"{name}: 宣言された reader は1本")
    rd = readers[0]
    inv = {v: k for k, v in r.items() if k in CANDIDATE_ROLES}
    roles = sorted(inv[a] for a in rd["attributes"])
    say("DECLARE", roles == sorted(CANDIDATE_ROLES), f"{name}: reader が埋める役割 = {sorted(CANDIDATE_ROLES)}")
    say("DECLARE", [(i["nullable"]) for i in rd["inputs"]] == [False], f"{name}: 入力は鍵1つ・null不可（名称入力なし）")
    rc, out = tei("view", "-workspace", w, "-application", r["app"], "-pattern", r["record"], "-format", "json")
    items = json.loads(out)["result"]["items"]
    look = [i for i in items if "lookup" in i]
    say("DECLARE", len(look) == 1 and look[0]["attribute"] == r["dest_key"]
        and look[0]["lookup"]["targetAttribute"] == r["key"] and look[0]["lookup"]["kind"] == "reference",
        f"{name}: 選択項目は鍵属性から参照Patternへ。対象は {r['key']}")
    say("DECLARE", look[0]["type"] == look[0]["lookup"]["targetType"], f"{name}: 選択項目と参照先の型が同一")
    return rd


def declare_equivalence(ra, rb):
    norm = lambda rd, n: {"inputs": [i["nullable"] for i in rd["inputs"]], "n_attr": len(rd["attributes"]),
                          "sel": sorted(k for k, v in ROLES[n].items() if v in rd["attributes"])}
    say("DECLARE", norm(ra, "a") == norm(rb, "b"), "a/b: 名前・項目順・Binding・物理名が違っても reader の形は役割で同じ")


# ---------------------------------------------------------------- 負例: 宣言
def variant(src, edits):
    d = tempfile.mkdtemp(prefix="tei-reuse-")
    shutil.copytree(ws(src), d, dirs_exist_ok=True)
    for rel, pairs in edits.items():
        p = os.path.join(d, rel)
        t = open(p, encoding="utf-8").read()
        for old, new in pairs:
            assert old in t, (rel, old)
            t = t.replace(old, new)
        open(p, "w", encoding="utf-8", newline="\n").write(t)
    return d


def negatives():
    code = lambda out: sorted(set(re.findall(r"\t(?:error|warning)\t([A-Z_]+)\t", out)))
    d = variant("a", {"semantic/sale/order.tei": [("attribute customerId type sale.customer_id", "attribute customerId type std.text")]})
    rc, out = tei("validate", "-workspace", d)
    say("DECLARE", rc != 0 and code(out) == ["APPLICATION_PATTERN_INTERACTION_LOOKUP_TYPE_MISMATCH", "SEMANTIC_RELATION_KEY_TYPE_MISMATCH"],
        "負例 型の違う選択項目は拒否 (LOOKUP_TYPE_MISMATCH。relationのキー型不一致も併発)")
    d = variant("a", {"applications/sale_entry/patterns/customer-reference.tei": [("input sale.customer.customer_id -> customer_id", "input sale.customer.name -> customer_id")]})
    rc, out = tei("validate", "-workspace", d)
    say("DECLARE", rc != 0 and code(out) == ["REFERENCE_CONTRACT_QUERY_BINDING_TARGET_NOT_RELATION_KEY", "REFERENCE_CONTRACT_QUERY_INPUT_TYPE_MISMATCH", "REFERENCE_CONTRACT_QUERY_RELATION_KEY_NOT_BOUND"],
        "負例 名称属性を読取り入力へ束縛すると拒否 (…TARGET_NOT_RELATION_KEY。他2件が併発)")
    lookup_key_cases()


# 守りたい意味: 選択はRelationが宣言した key 対応でしか決まらない。同型の別属性は選択キーではない。
# 代替キーは、Relation が key 対応として宣言していれば通す（主キーだけに制限しない）。
# 以下はすべて宣言（validate）の段。SQL・実行・生成物は見ていない。
NOT_KEY = "APPLICATION_PATTERN_INTERACTION_LOOKUP_NOT_RELATION_KEY"

# A/B の同じ意味を別名で書く。attr_*: 同型の別属性を足す編集。alt: key 対応そのものを別属性へ替える編集。
CASES = {
    "a": {
        "record": "applications/sale_entry/patterns/order-record.tei",
        "add_target": {
            "semantic/sale/customer.tei": [("attribute name type std.text", "attribute name type std.text\n    attribute customerCode type sale.customer_id")],
            "databases/sale_core/persistence/customer.tei": [("    primary-key", "    column sale.customer.customer_code -> customer_code storage varchar optional\n\n    primary-key")],
        },
        "add_item": {
            "semantic/sale/order.tei": [("attribute shipPostal type std.code", "attribute shipPostal type std.code\n    attribute customerCode type sale.customer_id")],
            "databases/sale_core/persistence/order.tei": [("    primary-key", "    column sale.order.customer_code -> customer_code storage varchar optional\n\n    primary-key")],
        },
        "lookup": ("item sale.order.customer_id lookup sale_entry.customer_reference sale.customer.customer_id",
                   "item sale.order.{item} lookup sale_entry.customer_reference sale.customer.{target}"),
        "item_alt": "customer_code", "target_alt": "customer_code",
        "alt": {
            "semantic/sale/order.tei": [("key sale.order.customer_id -> sale.customer.customer_id", "key sale.order.customer_code -> sale.customer.customer_code")],
            "applications/sale_entry/patterns/customer-reference.tei": [("input sale.customer.customer_id -> customer_id", "input sale.customer.customer_code -> customer_id")],
        },
    },
    "b": {
        "record": "applications/fulfil_desk/patterns/purchase-record.tei",
        "add_target": {
            "semantic/crm/client.tei": [("attribute label type std.text", "attribute label type std.text\n    attribute clientAlias type crm.client_ref")],
            "databases/crm_store/persistence/client.tei": [("    primary-key", "    column crm.client.client_alias -> calias storage varchar optional\n\n    primary-key")],
        },
        "add_item": {
            "semantic/fulfil/purchase.tei": [("attribute buyer type crm.client_ref", "attribute buyer type crm.client_ref\n    attribute buyerAlias type crm.client_ref")],
            "databases/crm_store/persistence/purchase.tei": [("    primary-key", "    column fulfil.purchase.buyer_alias -> buyer_alias storage varchar optional\n\n    primary-key")],
        },
        "lookup": ("item fulfil.purchase.buyer lookup fulfil_desk.buyer_lookup crm.client.client_ref",
                   "item fulfil.purchase.{item} lookup fulfil_desk.buyer_lookup crm.client.{target}"),
        "item_alt": "buyer_alias", "target_alt": "client_alias",
        "item_key": "buyer", "target_key": "client_ref",
        "alt": {
            "semantic/fulfil/purchase.tei": [("key fulfil.purchase.buyer -> crm.client.client_ref", "key fulfil.purchase.buyer_alias -> crm.client.client_alias")],
            "applications/fulfil_desk/patterns/client-reference.tei": [("input crm.client.client_ref -> client_ref", "input crm.client.client_alias -> client_ref")],
        },
    },
}
CASES["a"].update(item_key="customer_id", target_key="customer_id")


def merge(*parts):
    out = {}
    for part in parts:
        for rel, pairs in part.items():
            out.setdefault(rel, []).extend(pairs)
    return out


def lookup_key_cases():
    code = lambda out: sorted(set(re.findall(r"\t(?:error|warning)\t([A-Z_]+)\t", out)))
    for n, c in CASES.items():
        old, new = c["lookup"]
        relock = lambda item, target: {c["record"]: [(old, new.format(item=item, target=target))]}
        # 同型だが Relation が参照していない対象属性
        d = variant(n, merge(c["add_target"], relock(c["item_key"], c["target_alt"])))
        rc, out = tei("validate", "-workspace", d)
        say("DECLARE", rc != 0 and code(out) == [NOT_KEY] and os.path.basename(c["record"]) + ":" in out,
            f"{n}: 負例 同型だが relation が参照しない対象属性への lookup を拒否し、宣言した Pattern の位置を示す ({NOT_KEY})")
        # 同型だが Relation が参照していない選択項目
        d = variant(n, merge(c["add_item"], relock(c["item_alt"], c["target_key"])))
        rc, out = tei("validate", "-workspace", d)
        say("DECLARE", rc != 0 and code(out) == [NOT_KEY],
            f"{n}: 負例 同型だが relation が参照しない選択項目の lookup を拒否 ({NOT_KEY})")
        # 正例: Relation が宣言した代替の key 対応を選ぶ lookup は通る（主キー限定にしない）
        d = variant(n, merge(c["add_target"], c["add_item"], c["alt"], relock(c["item_alt"], c["target_alt"])))
        rc, out = tei("validate", "-workspace", d)
        say("DECLARE", rc == 0 and out.strip().endswith("ok"),
            f"{n}: 正例 relation が key 対応として宣言した代替キーを選ぶ lookup は通る（主キー限定ではない）")
    gap("keyless な relation（key 対応なし）の lookup は対象を制限していない。keyless で何を選択キーとするかの契約が無いため（既存 examples/xtea-lowcode が該当）。決める点は1つ: keyless relation の lookup 対象をどう縛るか")


# ---------------------------------------------------------------- SQL-ONLY
def parse_persist(path):
    t = open(path, encoding="utf-8").read()
    table = re.search(r"table\s+(\S+)\.(\S+)", t).groups()
    cols = {m.group(1): m.group(2) for m in re.finditer(r"column\s+(\S+)\s+->\s+(\S+)\s+storage", t)}
    return table, cols


SEED = [  # 役割で書く。同名の別顧客 C-2 / 住所2が NULL の C-3 / 空文字の C-4
    {"key": "C-1", "name": "Hanako", "postal": "100-0001", "phone": "03-0000-0001", "addr1": "1-1 Alpha St", "addr2": "Bldg 7"},
    {"key": "C-2", "name": "Hanako", "postal": "200-0002", "phone": "045-000-0002", "addr1": "2-2 Beta St", "addr2": "Bldg 9"},
    {"key": "C-3", "name": "Taro", "postal": "300-0003", "phone": "06-0000-0003", "addr1": "3-3 Gamma St", "addr2": None},
    {"key": "C-4", "name": "Jiro", "postal": "", "phone": None, "addr1": "", "addr2": ""},
]


def run_sql(name, rd):
    r = ROLES[name]
    (schema, table), cols = parse_persist(os.path.join(ws(name), r["persist"]))
    role_of = {r[k]: k for k in CANDIDATE_ROLES + ["name"]}
    con = sqlite3.connect(":memory:")
    con.execute(f"ATTACH ':memory:' AS {schema}")
    con.execute(f"CREATE TABLE {schema}.{table} ({', '.join(cols.values())})")
    for row in SEED:
        names = [cols[r[k]] for k in row]
        con.execute(f"INSERT INTO {schema}.{table} ({','.join(names)}) VALUES ({','.join('?'*len(names))})", list(row.values()))
    param = rd["inputs"][0]["parameter"]

    def read(key):
        cur = con.execute(rd["sql"], {param: key})
        names = [d[0] for d in cur.description]
        phys2role = {c: role_of[a] for a, c in cols.items() if a in role_of}
        return [{phys2role[n]: v for n, v in zip(names, row)} for row in cur.fetchall()]

    return read


def sql_only(name, rd):
    read = run_sql(name, rd)
    by_key = lambda k: next(s for s in SEED if s["key"] == k)
    exp = lambda k: {x: by_key(k)[x] for x in CANDIDATE_ROLES}
    say("SQL-ONLY", read("C-1") == [exp("C-1")], f"{name}: 鍵 C-1 は1行、5項目とも原値のまま")
    say("SQL-ONLY", read("C-2") == [exp("C-2")] and read("C-1") != read("C-2"),
        f"{name}: 同じ名称 Hanako の別鍵 C-2 は別の1行（名称では引かない）")
    say("SQL-ONLY", read("C-9") == [], f"{name}: 解決しない鍵は0行（別の顧客を選ばない）")
    say("SQL-ONLY", all(read(v) == [] for v in ("Hanako", "100-0001", "1-1 Alpha St", "03-0000-0001")),
        f"{name}: 名称・郵便番号・住所・電話を鍵として渡しても0行（鍵以外の列では引かない）")
    say("SQL-ONLY", read("C-3")[0]["addr2"] is None and read("C-4")[0]["phone"] is None and read("C-4")[0]["addr1"] == "",
        f"{name}: SQL NULL と空文字を区別したまま返す")
    return read


# ---------------------------------------------------------------- ORACLE
def compose_address(a1, a2):
    """TEI側の意図(未受理): 空でない部分を空白1つで連結。旧実装は無条件に1+' '+2（line2が空だと末尾空白）で、これは契約に含めない。"""
    return " ".join(p for p in (a1, a2) if p)


def candidate(dest, cust):
    """dest: {postal,phone,addr}（現在の入力）。cust: 読取り行 or None。戻り: (提案, 保持)。何も書き込まない。"""
    if cust is None:
        return {}, {f: v for f, v in dest.items() if v}, "unresolved"
    want = {"postal": cust["postal"], "phone": cust["phone"], "addr": compose_address(cust["addr1"], cust["addr2"])}
    prop, kept = {}, {}
    for f, v in want.items():
        if dest.get(f):               # 既存の手入力は上書きしない
            kept[f] = dest[f]
        elif v:                       # NULL/空は「値」ではない
            prop[f] = v
    return prop, kept, "ok"


def oracle(read_by_name):
    empty = {"postal": "", "phone": "", "addr": ""}
    for n, read in read_by_name.items():
        g = lambda k: (read(k) or [None])[0]
        p, k, s = candidate(empty, g("C-1"))
        say("ORACLE", p == {"postal": "100-0001", "phone": "03-0000-0001", "addr": "1-1 Alpha St Bldg 7"} and not k,
            f"{n}: 通常例 3項目を提案")
        p, k, s = candidate({"postal": "999-9999", "phone": "", "addr": ""}, g("C-1"))
        say("ORACLE", "postal" not in p and k == {"postal": "999-9999"} and set(p) == {"phone", "addr"},
            f"{n}: 手入力の郵便番号は保持、残りだけ提案")
        p, k, s = candidate({"postal": "1", "phone": "2", "addr": "3"}, g("C-1"))
        say("ORACLE", p == {} and len(k) == 3, f"{n}: 全項目に手入力があれば何も提案しない")
        p, k, s = candidate({"postal": "888", "phone": "", "addr": ""}, g("C-9"))
        say("ORACLE", p == {} and s == "unresolved" and k == {"postal": "888"}, f"{n}: 鍵が解決しなければ提案なし・入力不変")
        p, k, s = candidate(empty, g("C-2"))
        say("ORACLE", p["postal"] == "200-0002", f"{n}: 同名Hanakoでも C-2 の候補は C-2 の値のみ")
        p, k, s = candidate(empty, g("C-3"))
        say("ORACLE", p["addr"] == "3-3 Gamma St", f"{n}: 住所2がNULLでも末尾空白なし")
        p, k, s = candidate(empty, g("C-4"))
        say("ORACLE", p == {}, f"{n}: 空文字/NULLだけの顧客は何も提案しない")
    gap("候補を『提案』として返す・手入力保持を判定する入口は現行CLI/生成物に無い。上の ORACLE は期待値であり TEI の観測ではない")


# ---------------------------------------------------------------- 実入口の最初の停止点
# これらは現行の不足を固定する試験。CLIが直ればここがFAILする（意図した回帰検知）。
def stops():
    w = ws("a")
    rc, out = tei("view", "-workspace", w, "-application", "sale_entry", "-pattern", "sale_entry.customer_reference",
                  "-environment", "development", "-input", "customer_id=C-1", "-format", "json")
    m = json.loads(out)["error"]["message"] if out.strip().startswith("{") else out
    say("DECLARE", rc != 0 and "header-detailではありません" in m, "停止点1 view -environment は reference Pattern を読まない: " + m[:60])
    rc, out = tei("target", "-workspace", w, "-plan", "-out", os.path.join(tempfile.mkdtemp(prefix="tei-gen-"), "o"))
    m = json.loads(out)["error"]["message"] if out.strip().startswith("{") else out
    say("DECLARE", rc != 0 and "no Rule" in m, "停止点2 target は Rule が無い Workspace から何も生成しない: " + m[:60])
    gap("DB (PostgreSQL) が無い環境のため、TEI の実行経路での読取りは未観測。SQL-ONLY は代替であり同値ではない")


if __name__ == "__main__":
    ra, rb = declare("a"), declare("b")
    declare_equivalence(ra, rb)
    negatives()
    reads = {"a": sql_only("a", ra), "b": sql_only("b", rb)}
    oracle(reads)
    stops()
    print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
    sys.exit(1 if fails else 0)
