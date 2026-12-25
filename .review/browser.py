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
assert len(rows) == 56, len(rows)
good = {"student_id": "1", "class_id": "3", "full_name": "A", "score": "5", "status": "open", "held_on": "2026-12-25", "seen_at": "2026-12-25T09:00:00+09:00", "active": "true", "weight": "1.5", "ratio": "1", "clock": "10:00"}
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
            box(col).press("Backspace"); show(box(col).evaluate("e=>e.validity.valid"), col, repr(raw), "released", repr(box(col).input_value())); continue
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
    b.close()
sys.exit(bad and 1)
