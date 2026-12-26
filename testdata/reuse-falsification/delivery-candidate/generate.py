#!/usr/bin/env python3
"""宣言 -> 生成 -> 生成物 の段別確認（lookup の一行特定）。合成データのみ・標準ライブラリのみ。

    TEI=<tei実行ファイル> python -I generate.py          # 生成まで
    TEI=<tei> BUILD=1 python -I generate.py              # 生成物のビルドと実行まで（go が必要）

`tei target` は Rule が無い Workspace から何も生成しない。そこで、読取りが返す項目に関する Rule を
既存の仕組み（presence 演算子）で1件だけ足す: 「配送先候補に使う郵便番号は、値があるときだけ候補にする」。
この Rule は reader が埋める属性（郵便番号）に掛かる。無関係な Rule を足して通したものではないが、
Rule の評価は lookup の一行特定の検査ではない。段を分けて記録する。
  DECLARE / GENERATE : CLI の validate / target の結果
  ARTIFACT           : 生成物のソース（静的に読んだ内容）と、生成物を実行した結果
  GAP                : 未観測・方針に届かない箇所
"""
import json, os, re, shutil, subprocess, sys, tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
TEI = os.environ.get("TEI") or "tei"
BUILD = os.environ.get("BUILD") == "1"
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


# (namespace, 郵便番号属性, reader id, 入力名, SQL の鍵条件)
CFG = {
    "a": ("sale", "sale.customer.postal_code", "sale_core/sale_core.customer/find_by_key/sql/postgres", "customer_id", "WHERE customer_id = $1"),
    "b": ("crm", "crm.client.zip", "crm_store/crm_store.client/resolve_client/sql/postgres", "client_ref", "WHERE cref = $1"),
}


def with_rule(name):
    ns, attr, _, _, _ = CFG[name]
    d = tempfile.mkdtemp(prefix="tei-gen-")
    shutil.copytree(os.path.join(HERE, name), d, dirs_exist_ok=True)
    m = os.path.join(d, "tei.workspace.yaml")
    open(m, "a", encoding="utf-8", newline="\n").write(f"\nimplementations:\n  - operator: {ns}.is_present\n    use: tei.presence.is-present\n")
    doc = f"# 配送先の郵便番号\n\n配送先候補に使う郵便番号は、値があるときだけ候補にする。\n\n```tei\nnamespace {ns}\n\noperator {ns}.is_present:\n  takes value: presence\n\nrule {attr}_present:\n  {attr} is {ns}.is_present\n```\n"
    open(os.path.join(d, "semantic", "presence.tei.md"), "w", encoding="utf-8", newline="\n").write(doc)
    return d


def run(name):
    ns, attr, reader, inp, where = CFG[name]
    d = with_rule(name)
    rc, out = tei("validate", "-workspace", d)
    say("DECLARE", rc == 0 and out.strip().endswith("ok"), f"{name}: Rule を足しても validate ok")
    # Rule なし（元の Workspace）は生成しない: 停止点2 の切り分け
    rc0, out0 = tei("target", "-workspace", os.path.join(HERE, name), "-plan", "-out", os.path.join(tempfile.mkdtemp(), "o"))
    say("GENERATE", rc0 != 0 and "no Rule" in out0, f"{name}: Rule が無いと target は生成しない（既存仕様。Rule 1件を既存機構で足せば通る）")
    out_dir = os.path.join(tempfile.mkdtemp(prefix="tei-gen-out-"), "g")
    args = ["target", "-workspace", d, "-out", out_dir, "-module", "example.com/deliv", "-reader", reader]
    if BUILD:
        args.append("-build")
    rc, out = tei(*args)
    j = json.loads(out)
    say("GENERATE", rc == 0 and j.get("ok") and [r["id"] for r in j["result"]["rules"]] == [attr + "_present"], f"{name}: 宣言した reader で生成できる。生成した Rule は {attr}_present の1件だけ")
    src = open(os.path.join(out_dir, "reader.go"), encoding="utf-8").read()
    app = open(os.path.join(out_dir, "app.go"), encoding="utf-8").read()
    say("ARTIFACT", where in src and f'var readerInputs = []string{{"{inp}"}}' in src, f"{name}: 生成物（静的）: 宣言済みSQLの鍵条件 `{where}` と入力 `{inp}` がそのまま入る")
    say("ARTIFACT", "for i, row := range rows" in app and not re.search(r"len\(rows\)\s*(>|!=)\s*1", app + src),
        f"{name}: 生成物（静的）: 返った行を全て評価する。1件でない場合の拒否も先頭行の採用も無い")
    gap(f"{name}: 生成器は contract query の `result ... one` を使わない（targetgen に cardinality 参照が無い）。0件は `reader returned no rows`、複数件は全行評価。一行特定の保証は SQL と DB 制約だけが担う")
    if BUILD:
        exe = os.path.join(out_dir, "target-app")
        if os.path.exists(exe):
            rec = lambda v: subprocess.run([exe, _w(json.dumps({attr: v}))], capture_output=True, text=True).stdout.strip()
            say("ARTIFACT", rec("100-0001") == f"{attr}_present:satisfied" and rec(None) == f"{attr}_present:not-satisfied",
                f"{name}: 生成物の実行（Rule の評価のみ。lookup の読取りではない）: 値あり=satisfied / NULL=not-satisfied")
            p = subprocess.run([exe, "-read", f"{inp}=K-1"], capture_output=True, text=True, env={k: v for k, v in os.environ.items() if k != "TEI_TARGET_PG_DSN"})
            say("ARTIFACT", p.returncode != 0 and "TEI_TARGET_PG_DSN" in p.stderr, f"{name}: 生成物の -read は PostgreSQL 接続を要求し、無ければ読まずに終了する（DB無しの拒否を観測。DBでの読取りは read_pg.py）")
        else:
            gap(f"{name}: -build の生成物が無い（go/依存の供給不足）。生成物の実行は未観測")
    else:
        gap(f"{name}: BUILD=1 でないため生成物のビルド・実行は未実施")
    gap(f"{name}: 生成物で鍵 -> 一行を読む段は DB が要る。使い捨てPostgreSQLでの確認は read_pg.py（A のみ）")


def _w(text):
    p = os.path.join(tempfile.mkdtemp(prefix="tei-rec-"), "r.json")
    open(p, "w", encoding="utf-8").write(text)
    return p


if __name__ == "__main__":
    for n in ("a", "b"):
        run(n)
    print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
    sys.exit(1 if fails else 0)
