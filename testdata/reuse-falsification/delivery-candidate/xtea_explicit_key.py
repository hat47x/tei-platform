#!/usr/bin/env python3
"""examples/xtea-lowcode の作業コピーに、明示した key 対応だけを足したときの前後比較。本体の例は変更しない。

    TEI=<tei> python -I xtea_explicit_key.py

比べるもの: validate の出力（行番号のずれを除く）、view の項目と lookup、target-readers、relation の inspect。
差が出てよいのは relation の keys と、定義が変わったことによる各 fingerprint だけ。
"""
import json, os, re, shutil, subprocess, sys, tempfile

TEI = os.environ.get("TEI") or "tei"
SRC = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..", "examples", "xtea-lowcode")
fails = []


def tei(*a):
    p = subprocess.run([TEI, *a], capture_output=True, text=True, encoding="utf-8")
    return p.returncode, p.stdout + p.stderr


def say(ok, msg):
    print(f"{'DECLARE':9} {'PASS' if ok else 'FAIL'}  {msg}")
    if not ok:
        fails.append(msg)


def copy(with_key):
    d = tempfile.mkdtemp(prefix="tei-xl-")
    shutil.copytree(SRC, d, dirs_exist_ok=True)
    if with_key:
        p = os.path.join(d, "semantic", "sales", "order.tei")
        t = open(p, encoding="utf-8").read()
        old = "    relation customer to customer.customer one\n"
        assert t.count(old) == 1
        open(p, "w", encoding="utf-8", newline="\n").write(t.replace(old, old + "        key sales.order.customer_id -> customer.customer.customer_id\n"))
    return d


def norm(out):  # 行番号は key 行の挿入で1行ずれる
    return re.sub(r":(\d+):(\d+)\t", ":L:C\t", out)


base, keyed = copy(False), copy(True)
(rb, vb), (rk, vk) = tei("validate", "-workspace", base), tei("validate", "-workspace", keyed)
say(rb == 0 and rk == 0 and norm(vb) == norm(vk), "validate: 追加前後で同じ（診断コード・件数とも同一。行番号のずれのみ）")


def view(d):
    rc, out = tei("view", "-workspace", d, "-application", "order_entry", "-pattern", "order_entry.order_record", "-format", "json")
    r = json.loads(out)["result"]
    return {k: r[k] for k in ("items", "commands", "unused", "hooks")}


say(view(base) == view(keyed), "view（order_record）: 項目・lookup・commands・hooks が同一（fingerprint は定義が変わるので除く）")
say(json.loads(tei("target-readers", "-workspace", base)[1])["result"]["readers"] == [] == json.loads(tei("target-readers", "-workspace", keyed)[1])["result"]["readers"],
    "target-readers: 前後とも 0 本（この例は読取り問合せの宣言を持たない。追加は読取りの実行可否を変えない）")
ib = json.loads(tei("inspect", "-workspace", base, "-subject-kind", "semantic-relation", "-subject-id", "sales.order.customer")[1])["result"]["canonical"]
ik = json.loads(tei("inspect", "-workspace", keyed, "-subject-kind", "semantic-relation", "-subject-id", "sales.order.customer")[1])["result"]["canonical"]
say("keys" not in ib and ik.get("keys") == [{"sourceAttribute": "sales.order.customer_id", "targetAttribute": "customer.customer.customer_id"}],
    "inspect: 前は keyless、後は明示した1対応だけが relation に載る（対象の主キーからの補完ではない）")
print("\nRESULT:", "FAIL" if fails else "no mismatch", f"({len(fails)} mismatches)")
sys.exit(1 if fails else 0)
