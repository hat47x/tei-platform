#!/usr/bin/env python3
"""design.md の参照行読取り契約を、任意の tei バイナリに対して実PostgreSQLで判定する。stdlib のみ。

env: TEI, TEI_VIEW_PG_DSN, PSQL(コマンド前置), EVIDENCE, BASELINE_TEI(任意)
"""
import json, os, random, re, shlex, shutil, subprocess, sys, tempfile
from pathlib import Path
from urllib.parse import urlsplit

ALLOWED_DB = {"tei_reference_read_e2e", "tei_reference_read_e2e_b"}
HERE = Path(__file__).resolve().parent
WS = HERE / "workspace"
APP, ENV = "library_desk", "development"
CLOSED = "postgres://closed:closed@127.0.0.1:1/closed?sslmode=disable&connect_timeout=3"
MARK = re.compile(r"MEMO-[A-Z0-9-]+|TITLE-[A-Z0-9-]+|LABEL-[A-Z0-9-]+")

TEI = os.environ["TEI"]
DSN = os.environ["TEI_VIEW_PG_DSN"]
PSQL = shlex.split(os.environ["PSQL"])
EVIDENCE = Path(os.environ["EVIDENCE"])
BASELINE = os.environ.get("BASELINE_TEI")

def dsn_db():
    if "://" in DSN:
        return urlsplit(DSN).path.lstrip("/")
    m = re.search(r"(?:^|\s)dbname=(\S+)", DSN)
    return m.group(1) if m else ""

def scrub(s):
    s = s.replace(DSN, "<DSN>")
    pw = urlsplit(DSN).password if "://" in DSN else None
    return s.replace(pw, "<redacted>") if pw else s

def psql(sql):
    p = subprocess.run(PSQL + ["-X", "-At", "-v", "ON_ERROR_STOP=1"], input=sql,
                       capture_output=True, text=True, timeout=60)
    if p.returncode:
        sys.exit("psql failed: " + scrub(p.stderr))
    return p.stdout.strip()

SYS = "('pg_catalog','information_schema','pg_toast')"
FINGERPRINT = f"""
SELECT * FROM (
 SELECT 'rows '||table_schema||'.'||table_name||' '||(xpath('/row/h/text()', query_to_xml(format(
   'select count(*)||'':''||md5(coalesce(string_agg(t::text, ''|'' order by t::text),'''')) as h from %I.%I t',
   table_schema, table_name), false, true, '')))[1]::text AS line
 FROM information_schema.tables WHERE table_schema NOT IN {SYS} AND table_type='BASE TABLE'
 UNION ALL SELECT 'schema '||nspname FROM pg_namespace WHERE nspname NOT LIKE 'pg\\_temp%' AND nspname NOT LIKE 'pg\\_toast%'
 UNION ALL SELECT 'relation '||n.nspname||'.'||c.relname||' '||c.relkind::text FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname NOT IN {SYS}
 UNION ALL SELECT 'constraint '||n.nspname||'.'||c.conname||' '||pg_get_constraintdef(c.oid) FROM pg_constraint c JOIN pg_namespace n ON n.oid=c.connamespace WHERE n.nspname NOT IN {SYS}
 UNION ALL SELECT 'function '||n.nspname||'.'||p.proname||' '||md5(coalesce(p.prosrc,'')) FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname NOT IN {SYS}
 UNION ALL SELECT 'sequence '||schemaname||'.'||sequencename||' '||coalesce(last_value::text,'-') FROM pg_sequences
) f ORDER BY line;
"""

def seed():
    psql((HERE / "seed.sql").read_text(encoding="utf-8"))

checks, records = [], []

def check(case, name, ok, expected, actual):
    checks.append({"case": case, "check": name, "pass": bool(ok), "expected": expected, "actual": actual})
    print(f"{'PASS' if ok else 'FAIL'} {case}: {name}" + ("" if ok else f" (expected {expected!r}, actual {actual!r})"))

def run(case, argv, dsn=DSN, label=None):
    """CLI を1回実行し、独立接続で前後の指紋を比べる。"""
    before = psql(FINGERPRINT)
    p = subprocess.run(argv, env={**os.environ, "TEI_VIEW_PG_DSN": dsn}, capture_output=True, text=True, timeout=90)
    after = psql(FINGERPRINT)
    out, err = scrub(p.stdout), scrub(p.stderr)
    try:
        parsed = json.loads(out)
    except ValueError:
        parsed = None
    records.append({"case": case, "argv": argv, "connection": label or ("closed-port" if dsn == CLOSED else "fixture-db"),
                    "exit": p.returncode, "stdout": parsed if parsed is not None else out, "stderr": err,
                    "dbUnchanged": before == after})
    if before != after:
        check(case, "database unchanged", False, "same fingerprint", "changed")
    err_obj = parsed.get("error") if isinstance(parsed, dict) else None
    return {"exit": p.returncode, "text": out + err, "json": parsed, "error": err_obj or {}}

def view(case, pattern, inputs=(), ws=WS, fmt="json", dsn=DSN, binary=None):
    argv = [binary or TEI, "view", "-workspace", str(ws), "-application", APP, "-pattern", f"{APP}.{pattern}",
            "-environment", ENV]
    for i in inputs:
        argv += ["-input", i]
    return run(case, argv + ["-format", fmt], dsn=dsn)

def summary(r):
    return {"exit": r["exit"], "code": r["error"].get("code"), "message": r["error"].get("message")}

def expect_rows(case, r, count, present=(), key=None):
    """key: 返るはずの行の全キー属性と値。seed.sql から手で決め、CLI の出力から写さない。"""
    assert bool(count) == bool(key)
    j = r["json"] if isinstance(r["json"], dict) else {}
    result = j.get("result") if isinstance(j.get("result"), dict) else {}
    check(case, "exit 0 and ok", r["exit"] == 0 and j.get("ok") is True, "exit 0 ok:true", summary(r))
    check(case, f"rowCount {count}", result.get("rowCount") == count, count, result.get("rowCount"))
    rows = result.get("rows")
    check(case, "rows holds rowCount rows", isinstance(rows, list) and len(rows) == count, count, rows)
    if key:
        got = {k: rows[0].get(k, "<absent>") for k in key} if rows else {}
        check(case, "the row carries the complete selected key", got == key, key, got)
        flags = [k.get("matchedInRow") for k in result.get("keys", [])]
        check(case, "every key is reported as matched", flags == [True] * len(flags) and flags, "all true", flags)
    seen = sorted(set(MARK.findall(r["text"])))
    check(case, "exactly the expected rows' values", seen == sorted(present), sorted(present), seen)

def expect_refusal(case, r, exits=(1,), code=None):
    j = r["json"] if isinstance(r["json"], dict) else {}
    check(case, f"refused with exit {'/'.join(map(str, exits))}", r["exit"] in exits and j.get("ok") is not True,
          list(exits), summary(r))
    if code:
        check(case, f"code {code}", r["error"].get("code") == code, code, r["error"].get("code"))
    check(case, "no row value in output", not MARK.findall(r["text"]), [], sorted(set(MARK.findall(r["text"]))))
    check(case, "no raw database error", not re.search(r"SQLSTATE|cannot execute|ERROR:", r["text"]), "no driver text", r["text"][-300:])

def expect_preconnect(case, pattern, inputs, reason, connfail, ws=WS, code=None):
    """接続前の拒否: 閉じたポートでも同じ理由で拒否し、接続失敗の文言にならないこと。"""
    real = view(case, pattern, inputs, ws=ws)
    expect_refusal(case, real, (2,), code)
    closed = view(case, pattern, inputs, ws=ws, dsn=CLOSED)
    msg = closed["error"].get("message") or ""
    check(case, "same refusal without a database", summary(closed) == summary(real), summary(real), summary(closed))
    check(case, "not a connection failure", msg != connfail and "connection failed" not in msg.lower(), "declared reason", msg)
    check(case, f"message states the reason /{reason}/", re.search(reason, msg, re.I), reason, msg)

def validate(case, ws, want_ok):
    p = subprocess.run([TEI, "validate", "-workspace", str(ws)], capture_output=True, text=True, timeout=90)
    records.append({"case": case, "argv": [TEI, "validate", "-workspace", str(ws)], "exit": p.returncode,
                    "stdout": scrub(p.stdout), "stderr": scrub(p.stderr)})
    check(case, "validate " + ("ok" if want_ok else "rejects"), (p.returncode == 0) == want_ok,
          "exit 0" if want_ok else "exit != 0", p.returncode)

def variant(tmp, name, rel, edit):
    ws = Path(tmp) / name
    shutil.copytree(WS, ws)
    f = ws / rel
    old = f.read_text(encoding="utf-8")
    new = edit(old)
    if new == old:
        sys.exit(f"variant {name}: edit did not apply")
    f.write_text(new, encoding="utf-8")
    return ws

def dup_member(constraint, row):
    seed()
    psql(f"ALTER TABLE public.members DROP CONSTRAINT {constraint}; INSERT INTO public.members VALUES ({row});")

def cases(tmp):
    member = "lib.loan.member_id="
    branch, no = "lib.loan.copy_branch=", "lib.loan.copy_no="
    validate("workspace", WS, True)

    # 接続失敗そのものの文言(接続前拒否の対照)。
    control = view("control-closed-port", "member_one", [member + "m-001"], dsn=CLOSED)
    check("control-closed-port", "positive read fails when the database is unreachable", control["exit"] != 0, "exit != 0", summary(control))
    connfail = control["error"].get("message")

    for pattern in ("member_one", "member_optional"):
        expect_rows(f"{pattern}-found", view(f"{pattern}-found", pattern, [member + "m-001"]), 1, ["MEMO-ALPHA"], {"lib.member.member_id": "m-001"})
    expect_rows("same-name-other-key", view("same-name-other-key", "member_one", [member + "m-002"]), 1, ["MEMO-BRAVO"], {"lib.member.member_id": "m-002"})
    r = view("one-zero-rows", "member_one", [member + "m-999"])
    expect_refusal("one-zero-rows", r, code="SUBJECT_NOT_FOUND")
    r = view("zero-or-one-zero-rows", "member_optional", [member + "m-999"])
    expect_rows("zero-or-one-zero-rows", r, 0)
    # 任意属性 memo: NULL はキーありの null、空文字は ""、値は文字列のまま。行なしは上の rowCount 0。
    for case, key, memo, present in (("memo-value", "m-001", "MEMO-ALPHA", ["MEMO-ALPHA"]),
                                     ("memo-null", "m-005", None, []), ("memo-empty", "m-006", "", [])):
        r = view(case, "member_optional", [member + key])
        expect_rows(case, r, 1, present, {"lib.member.member_id": key})
        rows = ((r["json"] or {}).get("result") or {}).get("rows") or [{}]
        got = rows[0].get("lib.member.memo", "<absent>")
        check(case, f"memo is {memo!r}", got == memo, memo, got)
    r = view("text-format", "member_one", [member + "m-001"], fmt="text")
    # text は値を出さず行キーだけの場合がある(header-detail と同様)。どちらかで選択行を確認する。
    check("text-format", "exit 0 with only the selected row",
          r["exit"] == 0 and re.search(r"MEMO-ALPHA|\bm-001\b", r["text"]) and not re.search(r"MEMO-BRAVO|\bm-002\b", r["text"]),
          "m-001 only", r["text"][-300:])

    dup_member("members_pkey", "'m-001','card-z','ph-9','Sato Hanako','MEMO-DUP'")
    for pattern in ("member_one", "member_optional"):
        expect_refusal(f"{pattern}-multiple", view(f"{pattern}-multiple", pattern, [member + "m-001"]), code="SUBJECT_AMBIGUOUS")
    dup_member("members_card_code_key", "'m-004','card-b','ph-9','Sato Hanako','MEMO-DUP'")
    expect_refusal("unique-alternate-multiple", view("unique-alternate-multiple", "card_holder", ["lib.loan.card_code=card-b"]))
    seed()

    expect_rows("composite-east", view("composite-east", "copy_full", [branch + "br-east", no + "1"]), 1, ["TITLE-EAST-ONE"],
                {"lib.copy.branch_code": "br-east", "lib.copy.copy_no": 1})
    expect_rows("composite-west", view("composite-west", "copy_full", [branch + "br-west", no + "1"]), 1, ["TITLE-WEST-ONE"],
                {"lib.copy.branch_code": "br-west", "lib.copy.copy_no": 1})
    for case, inputs in (
        ("composite-missing", [branch + "br-west"]),
        ("composite-bad-int64", [branch + "br-west", no + "abc"]),
        ("composite-int64-overflow", [branch + "br-west", no + "9223372036854775808"]),
        ("composite-extra", [branch + "br-west", no + "1", "lib.loan.loan_id=loan-1"]),
        ("no-input", []),
    ):
        pattern = "member_one" if case == "no-input" else "copy_full"
        expect_refusal(case, view(case, pattern, inputs), (2,), "INVALID_ARGUMENT")
    unbound = variant(tmp, "unbound", "applications/library_desk/patterns/copy-full.tei",
                      lambda s: re.sub(r"\n\s*input lib\.copy\.copy_no -> copy_no", "", s))
    validate("composite-unbound", unbound, False)
    expect_preconnect("composite-unbound", "copy_full", [branch + "br-west", no + "1"], r"lib\.copy\.copy_no.*binding", connfail, ws=unbound)
    expect_preconnect("partial-relation", "copy_branch_only", [branch + "br-west"], r"unique|primary|一意|主キー", connfail)

    expect_rows("unique-alternate", view("unique-alternate", "card_holder", ["lib.loan.card_code=card-b"]), 1, ["MEMO-BRAVO"],
                {"lib.member.card_code": "card-b"})
    # ph-3 は今は1件だけ。それでも宣言上の一意性がないので拒否する。
    check("non-unique-alternate", "data holds exactly one match",
          psql("SELECT count(*) FROM public.members WHERE phone_code='ph-3'") == "1", "1", "other")
    expect_preconnect("non-unique-alternate", "phone_holder", ["lib.loan.phone_code=ph-3"], r"unique|primary|一意|主キー", connfail)

    r = view("name-as-key-optional", "member_optional", [member + "Sato Hanako"])
    expect_rows("name-as-key-optional", r, 0)
    expect_refusal("name-as-key-one", view("name-as-key-one", "member_one", [member + "Sato Hanako"]))
    expect_refusal("name-as-extra-input", view("name-as-extra-input", "member_one",
                   [member + "m-001", "lib.member.display_name=Sato Hanako"]), (2,), "INVALID_ARGUMENT")

    validate("keyless", WS, True)
    expect_preconnect("keyless", "reviewer", [], r"key|キー", connfail, code="VIEW_EXECUTION_FAILED")
    cq = ("    contract-query {\n        contract lib_core.member\n        query find_one\n"
          "        input lib.member.member_id -> member_id\n    }\n}")
    keyless = variant(tmp, "keyless-cq", "applications/library_desk/patterns/reviewer.tei",
                      lambda s: s.rstrip()[:-1] + cq + "\n")
    validate("keyless-with-contract-query", keyless, False)
    r = view("keyless-with-contract-query", "reviewer", [], ws=keyless, dsn=CLOSED)
    expect_refusal("keyless-with-contract-query", r, (1, 2))
    check("keyless-with-contract-query", "not a connection failure", r["error"].get("message") != connfail, "declared reason", summary(r))

    expect_preconnect("many", "branch_copies", [branch + "br-west"], r"many|collection|集合", connfail)

    write = ("INSERT INTO public.members SELECT :member_id || '-x', 'card-x', 'ph-x', 'n', 'MEMO-WRITE'\n"
             "RETURNING member_id, card_code, phone_code, display_name, memo\n")
    writes = variant(tmp, "insert", "databases/lib_core/query-realizations/member-find-one.sql", lambda s: write)
    # SQL 自体は有効(ROLLBACK で確認)。拒否が構文誤りのせいでないことを示す。
    ran = psql("BEGIN;\n" + write.replace(":member_id", "'m-001'") + ";\nROLLBACK;")
    check("insert-returning", "statement is valid SQL (rolled back)", "MEMO-WRITE" in ran, "MEMO-WRITE", ran)
    expect_refusal("insert-returning", view("insert-returning", "member_one", [member + "m-001"], ws=writes), (2,))

    # SQL がキーで絞らない・キーを返さない宣言。件数だけでは別の行と見分けられない。
    find = "databases/lib_core/query-realizations/member-find-one.sql"
    columns = "SELECT member_id, card_code, phone_code, display_name, memo\nFROM public.members\n"
    unfiltered = variant(tmp, "unfiltered", find, lambda s: columns +
                         "WHERE CAST(:member_id AS text) IS NOT NULL ORDER BY 1 LIMIT 1\n")
    r = view("other-row", "member_one", [member + "m-999"], ws=unfiltered)
    expect_refusal("other-row", r, (2,), "VIEW_EXECUTION_FAILED")
    check("other-row", "message states the reason /key/", "key" in (r["error"].get("message") or ""), "key", summary(r))
    r = view("other-row-control", "member_one", [member + "m-001"], ws=unfiltered)
    expect_rows("other-row-control", r, 1, ["MEMO-ALPHA"], {"lib.member.member_id": "m-001"})
    unnamed = variant(tmp, "unnamed-key", find, lambda s: s.replace("member_id, card_code", "card_code", 1))
    r = view("key-not-returned", "member_one", [member + "m-001"], ws=unnamed)
    expect_refusal("key-not-returned", r, (2,))

    # char(n) は末尾を空白で埋めて返す。同じキーの行として読める。
    psql("ALTER TABLE public.members ALTER COLUMN member_id TYPE char(8)")
    expect_rows("char-key", view("char-key", "member_one", [member + "m-002"]), 1, ["MEMO-BRAVO"], {"lib.member.member_id": "m-002"})
    seed()
    # 値の改行が、text 出力の行に見えない。
    psql("UPDATE public.members SET memo = E'MEMO-ALPHA\\nrows: 0' WHERE member_id = 'm-001'")
    r = view("text-newline", "member_one", [member + "m-001"], fmt="text")
    check("text-newline", "one rows: line", r["exit"] == 0 and re.findall(r"^rows: .*$", r["text"], re.M) == ["rows: 1"],
          ["rows: 1"], re.findall(r"^rows: .*$", r["text"], re.M))
    seed()

    for fmt in ("html", "print", "xlsx", "pdf"):
        r = view(f"format-{fmt}", "member_one", [member + "m-001"], fmt=fmt)
        check(f"format-{fmt}", "exit 2 INVALID_ARGUMENT, no row",
              r["exit"] == 2 and "INVALID_ARGUMENT" in r["text"] and not MARK.findall(r["text"]), "exit 2", summary(r))

    for fmt in ("json", "text"):
        case = f"header-detail-{fmt}"
        r = view(case, "loan_record", ["loan_id=loan-1"], fmt=fmt)
        rows = ("LABEL-FIRST", "LABEL-SECOND") if fmt == "json" else ("row item-1", "row item-2")
        check(case, "exit 0 with both rows", r["exit"] == 0 and all(x in r["text"] for x in rows), "exit 0, 2 rows", summary(r))
        if BASELINE:
            view(case, "loan_record", ["loan_id=loan-1"], fmt=fmt, binary=BASELINE)
            mine, base = records[-2], records[-1]
            check(case, "identical exit and stdout to baseline",
                  (mine["exit"], mine["stdout"]) == (base["exit"], base["stdout"]), base["exit"], mine["exit"])
        else:
            print(f"SKIP {case}: BASELINE_TEI not set (not a pass)")

def main():
    name = dsn_db()
    if name not in ALLOWED_DB:
        sys.exit(f"refusing to run: DSN database name must be one of {sorted(ALLOWED_DB)}")
    if psql("SELECT current_database()") != name:
        sys.exit("refusing to run: PSQL and TEI_VIEW_PG_DSN point to different database names")
    seed()
    # DB 名の一致だけでは、同名の別サーバーを指していても気付けない。
    # PSQL で書いた乱数を CLI で読み、両方が同じ DB だと確かめる。
    mark = "MEMO-" + "".join(random.choices("ABCDEFGHJKLMNPQRSTUVWXYZ", k=16))
    psql(f"UPDATE public.members SET memo = '{mark}' WHERE member_id = 'm-001'")
    if mark not in view("same-database", "member_one", ["lib.loan.member_id=m-001"])["text"]:
        sys.exit("refusing to run: the CLI does not read the database PSQL writes")
    seed()
    initial = psql(FINGERPRINT)
    try:
        with tempfile.TemporaryDirectory() as tmp:
            cases(tmp)
        seed()
        check("end", "re-seeded database equals the initial one", psql(FINGERPRINT) == initial, "same", "changed")
    finally:
        failed = sum(not c["pass"] for c in checks)
        EVIDENCE.write_text(json.dumps({
            "tei": TEI, "baselineTei": BASELINE, "database": name,
            "serverVersion": psql("SHOW server_version"), "fingerprint": initial.splitlines(),
            "total": len(checks), "failed": failed, "checks": checks, "runs": records,
        }, ensure_ascii=False, indent=1), encoding="utf-8")
    print(f"RESULT {len(checks) - failed}/{len(checks)} passed, {failed} failed")
    sys.exit(1 if failed else 0)

main()
