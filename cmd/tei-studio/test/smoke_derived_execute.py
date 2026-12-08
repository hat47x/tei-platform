"""Exercise the derived-write execution controls through a real browser DOM.

The Studio renderer offers run controls (inputs keyed by the model's attribute
identity and a submit button) only for a write operation whose form carries an
execution binding. This smoke drives that control the way a reader would: click
the real button, read the rendered result line, and then check the database
through a connection the Host never uses.

The reference workspace is reference/model-driven-pattern/workspace, which binds
roster.create.school.student to the capability school.student.register. That
capability declares the outcomes created and duplicate - the adapter's default
vocabulary - so the write runs without any vocabulary configuration.

Usage:
    smoke_derived_execute.py BASE_URL PG_DSN CONFIRM READER_EXE

PG_DSN is the DSN the Host was started with (-write-dsn). CONFIRM must repeat
the database name inside that DSN, so a script handed the wrong DSN refuses to
continue. READER_EXE is a small Go helper (test/derived_execute_reader) that
reads one row through its own connection; the Host and this script never share
a pool with it.
"""

import json
import subprocess
import sys
from urllib.parse import urlparse

from playwright.sync_api import sync_playwright

OPERATION = "roster.create.school.student"


def runtime_call(request):
    if urlparse(request.url).path != "/wails/runtime" or request.method != "POST":
        return None
    body = request.post_data_json
    if not isinstance(body, dict):
        return None
    call = body.get("args")
    if not isinstance(call, dict):
        return None
    method = call.get("methodName")
    if not isinstance(method, str):
        return None
    return method, call.get("args")


def open_operation_form(browser, base_url):
    """Drive the real form panel to the bound create and return the page with
    its execution controls visible."""
    calls = []
    page = browser.new_page()

    def capture_request(request):
        call = runtime_call(request)
        if call is not None:
            calls.append(call)

    page.on("request", capture_request)
    page.goto(base_url, wait_until="load", timeout=10_000)
    page.wait_for_function(
        "document.querySelector('#workspace option')?.value === 'workspace-1'",
        timeout=10_000,
    )

    page.locator("#application-id").fill("roster")
    page.locator("#operation-id").fill(OPERATION)
    page.wait_for_function(
        "!document.querySelector('#view-operation-form').disabled",
        timeout=10_000,
    )
    page.locator("#view-operation-form").click()
    page.wait_for_function(
        "() => document.querySelector('#operations-state').textContent.includes('導出結果')",
        timeout=10_000,
    )
    # The form panel itself ran through the real bridge.
    assert (
        "main.StudioBridge.ViewOperationForm",
        ["workspace-1", "roster", OPERATION],
    ) in calls, calls[-5:]
    page.wait_for_selector(f'[data-execute-operation="{OPERATION}"]', timeout=10_000)
    return page


def fill_execute(page, values):
    """Fill the real inputs and press the real submit button, then read the
    rendered result line once the panel stops saying 実行中."""
    for attribute, value in values.items():
        page.locator(f'input[data-attribute="{attribute}"]').fill(value)
    page.locator(f'button[data-execute-operation="{OPERATION}"]').click()
    page.wait_for_function(
        "() => { const el = document.querySelector("
        f"'[data-execute-result=\"{OPERATION}\"]');"
        " return el && el.textContent && !el.textContent.includes('実行中…'); }",
        timeout=15_000,
    )
    return page.locator(f'[data-execute-result="{OPERATION}"]').inner_text()


def read_row(reader_exe, dsn):
    """Read student 1 through the independent reader process."""
    out = subprocess.run([reader_exe, "-dsn", dsn], capture_output=True, text=True)
    assert out.returncode == 0, out.stderr
    return json.loads(out.stdout)


def main() -> None:
    if len(sys.argv) != 5:
        raise SystemExit(
            "usage: smoke_derived_execute.py BASE_URL PG_DSN CONFIRM READER_EXE"
        )
    base_url, dsn, confirm, reader_exe = sys.argv[1:5]
    base = urlparse(base_url)
    assert base.scheme == "http" and base.hostname == "127.0.0.1", base_url
    # The database name the Host writes through must be named exactly once, in
    # the DSN and in the confirmation, so a script handed the wrong DSN refuses.
    assert f"/{confirm}?" in dsn or dsn.endswith(f"/{confirm}"), (
        "the confirmation must name the database inside the DSN"
    )

    with sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        try:
            page = open_operation_form(browser, base_url)

            # -1- The controls are visible and keyed by the model's attribute identity.
            button = page.locator(f'button[data-execute-operation="{OPERATION}"]')
            assert button.is_visible(), "a bound write must offer its run control"
            for attribute in (
                "school.student.student_id",
                "school.student.full_name",
                "school.student.score",
            ):
                assert page.locator(f'input[data-attribute="{attribute}"]').is_visible(), attribute
            print(
                "Execute controls: visible for roster.create.school.student; "
                "inputs keyed by the model's attribute identity"
            )

            # -2- Run the write. The result line answers with the contract's word.
            result = fill_execute(page, {
                "school.student.student_id": "1",
                "school.student.class_id": "3",
                "school.student.full_name": "Ada Lovelace",
                "school.student.score": "91.5",
                "school.student.status": "enrolled",
            })
            assert "created" in result, result
            assert "school.student.register" in result, result
            print(f"Execute result DOM: {result!r}")

            # -3- The same key again: the declared refusal, shown as an answer.
            result = fill_execute(page, {
                "school.student.student_id": "1",
                "school.student.class_id": "3",
                "school.student.full_name": "Grace Hopper",
                "school.student.score": "88",
                "school.student.status": "enrolled",
            })
            assert "duplicate" in result, result
            print(f"Duplicate result DOM: {result!r}")
            page.close()
        finally:
            browser.close()

    # -4- The independent read is the measurement: a connection the Host never
    # used sees the row the button wrote, and the refused duplicate did not
    # overwrite the first value.
    seen = read_row(reader_exe, dsn)
    assert seen == {"full_name": "Ada Lovelace", "status": "enrolled"}, seen
    print(f"Independent read: {seen}")


if __name__ == "__main__":
    main()
