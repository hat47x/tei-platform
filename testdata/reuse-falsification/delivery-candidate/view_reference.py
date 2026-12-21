#!/usr/bin/env python3
"""`tei view -environment` が reference Pattern を宣言どおりに実行し、件数契約を実DBで確かめる。使い捨てDB専用・合成データのみ。

    TEI=<tei> TEI_VIEW_PG_DSN=<使い捨てDBのDSN> PSQL="<そのDBへSQLを標準入力で渡すコマンド>" python -I view_reference.py

期待は persistence 宣言（主キー・unique）と result 宣言（one / zero-or-one）から先に導出し、実測と突き合わせる。
  one: ちょうど1行 / zero-or-one: 0行か1行。違反は先頭行を採らずエラー。
各 case で読取り前後の表の内容ハッシュを比べ、DBが変わらないことも確かめる。
"""
import json, os, re, subprocess, sys
HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import resolve as r

TEI = os.environ.get("TEI") or "tei"
PSQL = os.environ["PSQL"].split()
fails = []


def say(tier, ok, msg):
    print(f"{tier:9} {'PASS' if ok else 'FAIL'}  {msg}")
    if not ok:
        fails.append(msg)


def psql(text):
    p = subprocess.run(PSQL, input=text, capture_output=True, text=True, encoding="utf-8")
    return p.returncode, p.stdout + p.stderr


def view(d, name, values, no_dsn=False):
    c = r.CFG[name]
    args = [TEI, "view", "-workspace", d, "-application", {"a": "sale_entry", "b": "fulfil_desk"}[name], "-pattern", c["ref_pat"],
            "-environment", "development", "-format", "json"]
    for k, v in values.items():
        args += ["-input", f"{k}={v}"]
    env = dict(os.environ)
    if no_dsn:
        env.pop("TEI_VIEW_PG_DSN", None)
    p = subprocess.run(args, capture_output=True, text=True, encoding="utf-8", env=env)
    j = json.loads(p.stdout)
    return p.returncode, (j.get("result") if j.get("ok") else j["error"]["message"])


def zero_or_one(d, name):
    f = os.path.join(d, r.CFG[name]["contract"])
    t = open(f, encoding="utf-8").read()
    assert t.count(" one\n") == 1
    open(f, "w", encoding="utf-8", newline="\n").write(t.replace(" one\n", " zero-or-one\n"))


def make_table(d, name, constrained=True, pk=None, uniq=None):
    """persistence 宣言から表を作る。constrained=False は宣言に反する制約なしの表（重複の観測用）。"""
    c = r.CFG[name]
    (schema, table), cols, pks, uniqs = r.parse_persist(r.rd(d, c["cust_persist"]))
    defs = [f"{col} varchar" for col in cols.values()]
    if constrained:
        if pks:
            defs.append("PRIMARY KEY (" + ", ".join(cols[a] for a in pks) + ")")
        for u in uniqs:
            defs.append("UNIQUE (" + ", ".join(cols[a] for a in u) + ")")
    q = f"{schema}.{table}"
    rc, o = psql(f"CREATE SCHEMA IF NOT EXISTS {schema}; DROP TABLE IF EXISTS {q}; CREATE TABLE {q} ({', '.join(defs)});")
    assert rc == 0, o
    return q, cols


def insert(q, cols, **by_attr):
    names = [cols[a] for a in by_attr]
    vals = ",".join("NULL" if v is None else "'" + v + "'" for v in by_attr.values())
    rc, o = psql(f"INSERT INTO {q} ({','.join(names)}) VALUES ({vals});")
    return rc == 0, o


def digest(q):
    rc, o = psql(f"SELECT count(*) || ':' || coalesce(md5(string_agg(t::text, '|' ORDER BY t::text)), '') FROM {q} t;")
    return o.strip()


def fill(q, cols, name, rows):
    """rows: (主キー値, 代替キー値|None, 表示名)。表示名の列が宣言にあるときだけ入れる。"""
    c = r.CFG[name]
    res = []
    for key, alt, label in rows:
        v = {c["base"][0]: key}
        if c["alt"][0] in cols:
            v[c["alt"][0]] = alt
        for a in c["extra_cols"]:
            if a in cols:
                v[a] = label
        res.append(insert(q, cols, **v)[0])
    return res


def expect_row(res, attr, value):
    return isinstance(res, dict) and res["rowCount"] == 1 and res["rows"][0].get(attr) == value


def run(name):
    c = r.CFG[name]
    src_base, src_alt = c["base"][2], c["alt"][2]
    k1, k2 = ("C-1", "C-2") if name == "a" else ("K-1", "K-2")
    postal = {"a": "sale.customer.postal_code", "b": "crm.client.zip"}[name]
    seed = [(k1, "X-1", "Hanako"), (k2, "X-2", "Hanako")]

    # ---- S0 主キー・result one ----
    d = r.build(name, ["base"])
    q, cols = make_table(d, name)
    fill(q, cols, name, seed)
    before = digest(q)
    rc, res = view(d, name, {src_base: k1})
    say("TEI-VIEW", rc == 0 and expect_row(res, c["base"][0], k1) and res["keyBasis"] == "primary-key" and res["resultCardinality"] == "one",
        f"{name}/S0 主キー・one: 鍵 {k1} -> 1行（key basis primary-key）。期待: 1行")
    rc, res2 = view(d, name, {src_base: k2})
    say("TEI-VIEW", rc == 0 and expect_row(res2, c["base"][0], k2), f"{name}/S0 同名 Hanako の別行 {k2} -> その1行（名称で取り違えない）")
    for k, why in (("X-9", "未解決の鍵"), ("Hanako", "表示名"), ("100-0001", "郵便番号")):
        rc, m = view(d, name, {src_base: k})
        say("TEI-VIEW", rc == 1 and isinstance(m, str) and "oneを要求しますが、正常結果は0件" in m, f"{name}/S0 {why} {k!r} -> one の契約違反として拒否（0件を空で返さない・他の行で代用しない）")
    say("TEI-VIEW", digest(q) == before, f"{name}/S0 読取り前後で表の内容が同一")
    ok, o = insert(q, cols, **{c["base"][0]: k1})
    say("TEI-VIEW", (not ok) and ("pkey" in o or "duplicate key" in o), f"{name}/S0 同じ主キーの2行目は主キー制約で作れない（複数件になりえない根拠）")

    # ---- S0z 主キー・zero-or-one ----
    d = r.build(name, ["base"]); zero_or_one(d, name)
    q, cols = make_table(d, name); fill(q, cols, name, seed); before = digest(q)
    rc, res = view(d, name, {src_base: "X-9"})
    say("TEI-VIEW", rc == 0 and isinstance(res, dict) and res["rowCount"] == 0 and res["resultCardinality"] == "zero-or-one", f"{name}/S0z zero-or-one: 未解決の鍵 -> 0行（正常な未検出。他の行で代用しない）")
    rc, res = view(d, name, {src_base: k1})
    say("TEI-VIEW", rc == 0 and expect_row(res, c["base"][0], k1), f"{name}/S0z zero-or-one: 鍵 {k1} -> 1行")
    say("TEI-VIEW", digest(q) == before, f"{name}/S0z 読取り前後で表の内容が同一")

    # ---- S7 複数件: 宣言（主キー）に反する制約なしの表に同じ鍵を2行 ----
    for card in ("one", "zero-or-one"):
        d = r.build(name, ["base"])
        if card == "zero-or-one":
            zero_or_one(d, name)
        q, cols = make_table(d, name, constrained=False)
        fill(q, cols, name, [(k1, "X-1", "First"), (k1, "X-1", "Second")])
        before = digest(q)
        rc, m = view(d, name, {src_base: k1})
        say("TEI-VIEW", rc == 1 and isinstance(m, str) and f"{card}を要求しますが、正常結果は2件" in m, f"{name}/S7 {card}: 同じ鍵が2行 -> 契約違反として拒否（先頭行を採らない）。期待: 拒否")
        say("TEI-VIEW", digest(q) == before, f"{name}/S7 {card} 読取り前後で表の内容が同一")

    # ---- S1 一意な代替キー / S2 一意でない代替キー ----
    for unique in (True, False):
        d = r.build(name, ["alt"], alt_unique=unique)
        q, cols = make_table(d, name)
        tag = "S1 一意な代替キー" if unique else "S2 一意でない代替キー"
        res = fill(q, cols, name, [(k1, "X-1", "Hanako"), (k2, "X-2", "Hanako")])
        rc, got = view(d, name, {src_alt: "X-1"})
        basis = "unique-constraint" if unique else "undeclared"
        say("TEI-VIEW", rc == 0 and expect_row(got, c["base"][0], k1) and got["keyBasis"] == basis, f"{name}/{tag}: 代替キー X-1 -> 1行、key basis {basis}")
        if unique:
            dup = insert(q, cols, **{c["base"][0]: "Z-9", c["alt"][0]: "X-1"})
            say("TEI-VIEW", not dup[0] and "unique" in dup[1].lower(), f"{name}/{tag}: 代替キーの重複は UNIQUE 制約で作れない（複数件になりえない根拠）")
        else:
            q2, cols2 = make_table(d, name, constrained=True)  # 制約はあるが代替キーには無い
            fill(q2, cols2, name, [(k1, "X-1", "Hanako"), (k2, "X-1", "Hanako")])
            before = digest(q2)
            rc, m = view(d, name, {src_alt: "X-1"})
            say("TEI-VIEW", rc == 1 and isinstance(m, str) and "oneを要求しますが、正常結果は2件" in m, f"{name}/{tag}: 代替キーが重複 -> 契約違反として拒否（実行前には止まらない。basis undeclared を報告）")
            say("TEI-VIEW", digest(q2) == before, f"{name}/{tag}: 読取り前後で表の内容が同一")

    # ---- S3 複合キー全成分 / S4 一部欠落 ----
    d = r.build(name, ["base", "alt"], composite_pk=True)
    q, cols = make_table(d, name)
    fill(q, cols, name, [(k1, "X-1", "A"), (k1, "X-2", "B")])
    # 結果に代替キー列は載らないので、どの行が返ったかは郵便番号で見分ける
    psql(f"UPDATE {q} SET {cols[postal]} = 'P-' || {cols[c['alt'][0]]};")
    before = digest(q)
    rc, got = view(d, name, {src_base: k1, src_alt: "X-2"})
    say("TEI-VIEW", rc == 0 and isinstance(got, dict) and got["rowCount"] == 1 and got["rows"][0].get(postal) == "P-X-2" and got["keyBasis"] == "primary-key",
        f"{name}/S3 複合キー全成分 -> 1行（id だけでは2行ある表で組で1行に絞る）")
    rc, m = view(d, name, {src_base: k1})
    say("TEI-VIEW", rc == 2 and isinstance(m, str) and src_alt in m, f"{name}/S3 複合キーの -input が一部欠落 -> 拒否（引数エラー。欠けた属性を名指し）")
    d2 = r.build(name, ["base", "alt"], composite_pk=True, bind=["base"])
    rc, m = view(d2, name, {src_base: k1, src_alt: "X-2"}, no_dsn=True)
    say("TEI-VIEW", rc == 1 and isinstance(m, str) and "bindingがありません" in m and "TEI_VIEW_PG_DSN" not in m,
        f"{name}/S4 宣言の key 対応が一部欠落（参照 Pattern が全成分を束縛しない）-> 接続前に拒否: {m[:70] if isinstance(m, str) else m}")
    say("TEI-VIEW", digest(q) == before, f"{name}/S3 読取り前後で表の内容が同一")

    # ---- S5 keyless ----
    for contract_query in (True, False):
        d = r.build(name, ["base"], relation_keys=False, contract_query=contract_query)
        rc, m = view(d, name, {src_base: k1}, no_dsn=True)
        if contract_query:
            ok = rc != 0 and isinstance(m, str) and "declares no key" in m and "TEI_VIEW_PG_DSN" not in m
        else:
            ok = rc != 0 and isinstance(m, str) and "TEI_VIEW_PG_DSN" not in m
        say("TEI-VIEW", ok, f"{name}/S5 keyless{'（問合せあり）' if contract_query else '（参照Patternに問合せ無し）'} -> 接続前に拒否: {m[:90] if isinstance(m, str) else m}")
        # 読み込み・検証は従来どおり
    d = r.build(name, ["base"], relation_keys=False, contract_query=False)
    rc, out = r.validate(d)
    say("DECLARE", rc == 0 and out.strip().endswith("ok"), f"{name}/S6 keyless・問合せ無し: 読み込み・検証は従来どおり ok")

    # ---- 入力の拒否 ----
    d = r.build(name, ["base"])
    rc, m = view(d, name, {}, no_dsn=True)
    say("TEI-VIEW", rc == 2 and src_base in m, f"{name}/S8 -input 無し -> 拒否（引数エラー）")
    rc, m = view(d, name, {src_base: k1, "x.y.z": "1"}, no_dsn=True)
    say("TEI-VIEW", rc == 2 and "not a key attribute" in m, f"{name}/S8 鍵でない -input -> 拒否（表示名などで代用しない）")


if __name__ == "__main__":
    for n in ("a", "b"):
        run(n)
    print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
    sys.exit(1 if fails else 0)
