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
reads a complete snapshot through its own connection; the Host and this script never share
a pool with it.
"""

from decimal import Decimal
import json
import subprocess
import sys
from urllib.parse import urlparse


OPERATION = "roster.create.school.student"
UPDATE = "roster.update.school.student"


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


def open_operation_form(browser, base_url, operation=OPERATION):
    """Drive the real form panel to one bound write and return the page with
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
    page.locator("#operation-id").fill(operation)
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
        ["workspace-1", "roster", operation],
    ) in calls, calls[-5:]
    page.wait_for_selector(f'[data-execute-operation="{operation}"]', timeout=10_000)
    return page


def fill_execute(page, values, operation=OPERATION):
    """Fill the real inputs and press the real submit button, then read the
    rendered result line once the panel stops saying 実行中."""
    for attribute, value in values.items():
        page.locator(f'input[data-attribute="{attribute}"]').fill(value)
    page.locator(f'button[data-execute-operation="{operation}"]').click()
    page.wait_for_function(
        "() => { const el = document.querySelector("
        f"'[data-execute-result=\"{operation}\"]');"
        " return el && el.textContent && !el.textContent.includes('実行中…'); }",
        timeout=15_000,
    )
    return page.locator(f'[data-execute-result="{operation}"]').inner_text()


def set_status(dsn, value):
    """Set the row another writer left, outside the Host. None is SQL NULL."""
    literal = "NULL" if value is None else f"'{value}'"
    subprocess.run(["psql", dsn, "-X", "-q", "-v", "ON_ERROR_STOP=1", "-c",
                    f"update public.school_students set status = {literal} where student_id = 1"], check=True)


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate JSON field: {key}")
        result[key] = value
    return result


def read_snapshot(reader_exe, dsn):
    """Read the complete fixture through a fresh independent process."""
    out = subprocess.run([reader_exe, "-dsn", dsn, "-all"],
                         capture_output=True, text=True, timeout=30)
    assert out.returncode == 0, out.stderr
    rows = json.loads(out.stdout, object_pairs_hook=unique_object)
    assert isinstance(rows, list), rows
    snapshot = {}
    for row in rows:
        assert isinstance(row, dict), row
        assert set(row) == {"student_id", "class_id", "full_name", "score", "status"}, row
        key = row["student_id"]
        assert isinstance(key, str) and key and key not in snapshot, row
        assert all(value is None or isinstance(value, str) for value in row.values()), row
        if row["score"] is not None:
            row["score"] = Decimal(row["score"])
            assert row["score"].is_finite(), row
        snapshot[key] = row
    return snapshot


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

    initial = read_snapshot(reader_exe, dsn)
    assert "1" not in initial, "fixture requires student 1 to be absent"
    expected = dict(initial)
    expected["1"] = dict(student_id="1", class_id="3", full_name="Ada Lovelace",
                         score=Decimal("91.5"), status="enrolled")

    from playwright.sync_api import sync_playwright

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
            assert read_snapshot(reader_exe, dsn) == expected, "create snapshot mismatch"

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
            assert read_snapshot(reader_exe, dsn) == expected, "duplicate changed snapshot"
            page.close()

            # -4- Two windows read the same row. The one that saves second still
            # states the old value, so it must not overwrite the first save.
            status, read = "school.student.status", "expected:school.student.status"
            first, second = (open_operation_form(browser, base_url, UPDATE) for _ in range(2))
            save = lambda window, new, old: fill_execute(window, {
                "school.student.student_id": "1", status: new, read: old}, UPDATE)
            for window, new, old, word, stored in (
                (first, "suspended", "enrolled", "saved", "suspended"),
                (second, "graduated", "enrolled", "conflict", "suspended"),
                # Nothing said about the read value: refused before the save.
                (second, "graduated", "", "PRECONDITION_REQUIRED", "suspended"),
                (second, "graduated", "suspended", "saved", "graduated"),
            ):
                result = save(window, new, old)
                assert word in result, (new, old, result)
                expected["1"]["status"] = stored
                assert read_snapshot(reader_exe, dsn) == expected, (new, old, result)
                print(f"Update {old!r} -> {new!r}: {result!r}")
            # The read box stays blank. What the reader says about it decides.
            for said, stored, word in (
                ("null", "graduated", "conflict"),
                ("empty", "graduated", "conflict"),
                (None, "", "PRECONDITION_REQUIRED"),
                ("null", "", "conflict"),
                ("empty", "", "saved"),
                ("empty", None, "conflict"),
                ("null", None, "saved"),
            ):
                set_status(dsn, stored)
                expected["1"]["status"] = stored
                assert read_snapshot(reader_exe, dsn) == expected, "the fixture row was not set"
                window = open_operation_form(browser, base_url, UPDATE)
                if said:
                    window.locator(f'input[data-read-{said}="{read}"]').check()
                    assert window.locator(f'input[data-attribute="{read}"]').is_disabled()
                result = fill_execute(window, {"school.student.student_id": "1", status: "enrolled"}, UPDATE)
                assert word in result, (said, stored, result)
                if word == "saved":
                    expected["1"]["status"] = "enrolled"
                assert read_snapshot(reader_exe, dsn) == expected, (said, stored, result)
                print(f"Read value said as {said!r}, stored {stored!r}: {result!r}")
                window.close()
        finally:
            browser.close()

    print("Independent snapshots: create, duplicate and stale update boundaries verified")


if __name__ == "__main__":
    main()
