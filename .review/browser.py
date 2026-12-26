"""Review only: type every row of the value table into the real Studio, one key at a time."""
import json, re, subprocess, sys
from playwright.sync_api import sync_playwright
url, dsn, rows_go = sys.argv[1:4]
OP = "roster.create.school.student"
def sql(q):
    r = subprocess.run(["psql", dsn, "-v", "ON_ERROR_STOP=1", "-Atc", q], capture_output=True, text=True); assert r.returncode == 0, r.stderr
    return r.stdout.rstrip("\n")
src = open(rows_go, encoding="utf-8").read().split("var review05Rows", 1)[1]
lit = r'"((?:[^"\\]|\\.)*)"'
un = lambda s: json.loads('"' + re.sub(r"\\U0001F600", "\U0001F600", s) + '"')
rows = [tuple(map(un, m)) for m in re.findall(r"\{" + ", ".join([lit] * 5) + r"\}", src)]
assert len(rows) == 60, len(rows)
good = {"student_id": "1", "class_id": "3", "full_name": "A", "score": "5", "status": "open", "held_on": "2026-12-25", "seen_at": "2026-12-25T09:00:00+09:00", "active": "true", "weight": "1.5", "ratio": "1", "clock": "10:00", "memo": "A", "note": "A"}
bad = 0
with sync_playwright() as p:
    b = p.chromium.launch(channel="chrome"); c = b.new_context(permissions=["clipboard-read", "clipboard-write"]); page = c.new_page()
    page.goto(url, wait_until="load")
    page.wait_for_function("document.querySelector('#workspace option')?.value === 'workspace-1'")
    page.locator("#application-id").fill("roster"); page.locator("#operation-id").fill(OP)
    page.wait_for_function("!document.querySelector('#view-operation-form').disabled")
    page.locator("#view-operation-form").click(); page.wait_for_selector(f'button[data-execute-operation="{OP}"]')
    box = lambda k: page.locator(f'input[data-attribute="school.student.{k}"]')
    def show(ok, *a):
        global bad
        bad += not ok; print("REVIEW", "ok" if ok else "DIFF", *a, sep="\t")
    for null, col, raw, want, _ in rows:
        if null: continue
        sql("TRUNCATE public.school_students")
        for k, v in good.items(): box(k).click(); box(k).fill(v)
        box(col).fill(""); box(col).press_sequentially(raw)
        typed = box(col).input_value()
        if typed != raw:
            said = box(col).evaluate("e=>e.validationMessage")
            page.locator(f'button[data-execute-operation="{OP}"]').click(); page.wait_for_timeout(300)
            left = sql("SELECT count(*) FROM public.school_students")
            show(want == "refused" and raw.startswith(typed) and said and left == "0", col, repr(raw), "stopped at", repr(typed), "rows", left, said)
            box(col).click(); box(col).press("Home"); box(col).press("Backspace") if typed else None; box(col).press("End")
            page.locator(f'button[data-execute-operation="{OP}"]').click(); page.wait_for_timeout(200)
            left = sql("SELECT count(*) FROM public.school_students")
            show(left == "0" and box(col).input_value() == typed and not box(col).evaluate("e=>e.validity.valid"), col, repr(raw), "click and an empty Backspace", "rows", left)
            box(col).press("End"); box(col).press("Backspace"); show(box(col).evaluate("e=>e.validity.valid"), col, repr(raw), "released", repr(box(col).input_value())); continue
        page.evaluate("()=>{const e=document.querySelector('[data-execute-result]'); if(e) e.textContent=''}")
        page.locator(f'button[data-execute-operation="{OP}"]').click()
        page.wait_for_function("()=>{const e=document.querySelector('[data-execute-result]'); return (e&&e.textContent&&!e.textContent.includes('実行中'))||document.querySelector('form[aria-label=\"実行入力\"] input:invalid')}", timeout=15000)
        read = "to_char(seen_at at time zone 'UTC','YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"')" if col == "seen_at" else col + "::text"
        stored = sql(f"SELECT coalesce('['||{read}||']','NULL') FROM public.school_students") or "refused"
        said = box(col).evaluate("e=>e.validationMessage")
        show(stored == want and (want != "refused" or said), col, repr(raw), stored, want, said)
    # paste, an IME, and an old value that no longer fits
    box("weight").fill(""); page.evaluate("()=>navigator.clipboard.writeText('1.2345')"); box("weight").focus(); page.keyboard.press("Control+V")
    show(box("weight").input_value() == "", "paste 1.2345", repr(box("weight").input_value()))
    page.evaluate("()=>navigator.clipboard.writeText('1.234')"); page.keyboard.press("Control+V")
    show(box("weight").input_value() == "1.234", "paste 1.234", repr(box("weight").input_value()))
    cdp = c.new_cdp_session(page)
    for text, left in (("あいうえお", "あいうえお"), ("あいうえおか", "")):
        box("full_name").click(); box("full_name").fill(""); box("full_name").focus()
        cdp.send("Input.imeSetComposition", {"text": text, "selectionStart": len(text), "selectionEnd": len(text)}); cdp.send("Input.insertText", {"text": text})
        show(box("full_name").input_value() == left, "IME", text, repr(box("full_name").input_value()))
    box("weight").evaluate("e=>{e.value='1.23456'}"); box("weight").focus(); page.keyboard.press("End"); page.keyboard.press("Backspace")
    show(box("weight").input_value() == "1.2345", "shorten an old value", repr(box("weight").input_value()))
    # an edit after a stop saves exactly what the field then holds, and nothing before it
    ID = lambda t: (cdp.send("Input.imeSetComposition", {"text": t, "selectionStart": len(t), "selectionEnd": len(t)}), cdp.send("Input.insertText", {"text": t}))
    def save(): page.locator(f'button[data-execute-operation="{OP}"]').click(); page.wait_for_timeout(700)
    rows_now = lambda c: sql(f"SELECT coalesce(string_agg('['||{c}::text||']',','),'none') FROM public.school_students")
    def fresh():
        sql("TRUNCATE public.school_students")
        for k, v in good.items(): box(k).press("Backspace"); box(k).fill(v)
        left = page.evaluate("()=>[...document.querySelectorAll('form[aria-label=\"実行入力\"] input:invalid')].map(e=>e.name)"); assert not left, left
    for col, first, more, fix, final in (
        ("class_id", "1", ".0", lambda x: (x.press("Backspace"), x.press_sequentially("10")), "10"),
        ("class_id", "1", ".0", lambda x: (x.press("Control+A"), x.press_sequentially("7")), "7"),
        ("class_id", "1", ".0", lambda x: (x.press("Control+A"), x.press("Control+X"), x.press("Control+V")), "1"),
        ("full_name", "12345", "6", lambda x: (x.press("Backspace"), x.press_sequentially("9")), "12349"),
        ("weight", "1.234", "5", lambda x: (x.press("ArrowLeft"), x.press("Delete"), x.press_sequentially("6")), "1.236")):
        fresh(); x = box(col); x.fill(""); x.press_sequentially(first + more); save(); none = rows_now(col)
        x.press("End"); fix(x); save()
        show(none == "none" and rows_now(col) == f"[{final}]", "stop, correct, save", col, none, rows_now(col), final)
    fresh(); x = box("full_name"); x.fill("12345"); x.focus(); x.press("End"); ID("あ"); save()
    show(rows_now("full_name") == "none" and x.input_value() == "12345", "IME past the end", x.input_value(), rows_now("full_name"))
    x.focus(); cdp.send("Input.imeSetComposition", {"text": "い", "selectionStart": 1, "selectionEnd": 1}); cdp.send("Input.imeSetComposition", {"text": "", "selectionStart": 0, "selectionEnd": 0}); save()
    show(rows_now("full_name") == "none", "a cancelled composition", x.input_value(), rows_now("full_name"))
    fresh(); x = box("weight"); x.fill(""); ID("１２"); save(); show(rows_now("weight") == "none" and x.input_value() == "", "full-width digits", x.input_value(), rows_now("weight"))
    fresh(); x = box("class_id"); x.fill("1"); x.press("End"); x.press_sequentially("."); x.press("Control+Z"); save()
    show(rows_now("class_id") in ("none", f"[{x.input_value()}]"), "undo", x.input_value(), rows_now("class_id"))
    fresh(); x = box("class_id"); x.fill("8"); x.press("Enter"); page.wait_for_timeout(700); show(rows_now("class_id") == "[8]", "Enter submits", rows_now("class_id"))
    b.close()
sys.exit(bad and 1)
