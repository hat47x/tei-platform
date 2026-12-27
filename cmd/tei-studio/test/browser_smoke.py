"""Exercise the embedded bootstrap and Workbench through a real browser."""

import json
import sys
from urllib.parse import urljoin, urlparse

from playwright.sync_api import sync_playwright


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


def has_runtime_method(response, method):
    call = runtime_call(response.request)
    return call is not None and call[0] == method


def successful_response(response):
    assert response.status == 200, response.status
    envelope = response.json()
    assert envelope.get("ok") is True, envelope
    return envelope


def validation_findings(envelope):
    value = envelope.get("value")
    assert isinstance(value, dict), value
    assert "Direct" in value and "Diagnostics" in value, value
    diagnostics = []
    if value["Direct"] is not None:
        diagnostics.append(value["Direct"])
    projected = value["Diagnostics"]
    assert projected is None or isinstance(projected, list), projected
    for item in projected or []:
        assert (
            isinstance(item, dict)
            and isinstance(item.get("diagnostic"), dict)
        ), item
        diagnostics.append(item["diagnostic"])

    findings = []
    for diagnostic in diagnostics:
        assert isinstance(diagnostic, dict), diagnostic
        severity = diagnostic.get("severity")
        assert severity in ("info", "warning", "error"), diagnostic
        code = diagnostic.get("code")
        message = diagnostic.get("message")
        assert isinstance(code, str) and isinstance(message, str), diagnostic
        findings.append({"severity": severity, "message": f"{code}: {message}"})
    return findings


def validation_counts(findings):
    return {
        severity: sum(finding["severity"] == severity for finding in findings)
        for severity in ("error", "warning")
    }


def assert_displayed_findings(page, findings):
    expected = [
        {
            "severity": finding["severity"],
            "text": f"{finding['severity']}: {finding['message']}",
        }
        for finding in findings
    ]
    page.wait_for_function(
        """(expected) => {
          const actual = Array.from(
            document.querySelectorAll(
              '#commands [aria-label="診断一覧"] li[data-severity]'
            ),
            (node) => ({ severity: node.dataset.severity, text: node.textContent })
          );
          return JSON.stringify(actual) === JSON.stringify(expected);
        }""",
        arg=expected,
        timeout=10_000,
    )
    displayed = page.locator(
        '#commands [aria-label="診断一覧"] li[data-severity]'
    ).evaluate_all(
        "(nodes) => nodes.map((node) => ({ severity: node.dataset.severity, text: node.textContent }))"
    )
    assert displayed == expected, displayed
    return displayed


def smoke_bootstrap(browser, base_url):
    runtime_module = None
    runtime_response = None
    page = browser.new_page()

    def capture_response(response):
        nonlocal runtime_module, runtime_response
        path = urlparse(response.url).path
        if path == "/wails/runtime.js":
            runtime_module = response
        if has_runtime_method(response, "main.StudioBridge.ListWorkspaces"):
            runtime_response = response

    page.on("response", capture_response)
    page.goto(base_url, wait_until="load", timeout=10_000)
    page.wait_for_function(
        "document.querySelector('#workspace option')?.value === 'workspace-1'",
        timeout=10_000,
    )

    assert runtime_module is not None, "bootstrap did not load /wails/runtime.js"
    assert runtime_module.status == 200, runtime_module.status
    assert runtime_response is not None, "bootstrap did not call ListWorkspaces"
    call = runtime_call(runtime_response.request)
    assert call == ("main.StudioBridge.ListWorkspaces", []), call
    envelope = successful_response(runtime_response)
    assert envelope.get("value") == [{"id": "workspace-1", "label": "workspace"}], envelope

    option = page.locator("#workspace option").first
    assert option.get_attribute("value") == "workspace-1"
    assert "workspace (workspace-1)" in option.inner_text()
    assert "Operation応答" in page.locator("#state").inner_text()
    displayed = json.loads(page.locator("#output").inner_text())
    assert displayed == envelope, displayed
    print("Bootstrap browser smoke: ListWorkspaces args=[]; workspace-1 returned")
    page.close()


def smoke_workbench(browser, base_url):
    calls = []
    responses = {}
    assets = {}
    page = browser.new_page()

    def capture_request(request):
        call = runtime_call(request)
        if call is not None:
            calls.append(call)

    def capture_response(response):
        path = urlparse(response.url).path
        if path in {
            "/workbench/main.js",
            "/workbench/style.css",
            "/wails/runtime.js",
        }:
            assets[path] = response
        call = runtime_call(response.request)
        if call is not None:
            responses[call[0]] = response

    page.on("request", capture_request)
    page.on("response", capture_response)
    navigation = page.goto(
        urljoin(base_url, "workbench/"), wait_until="load", timeout=10_000
    )
    assert navigation is not None and navigation.status == 200
    page.wait_for_function(
        """() => document.querySelector("#connection")?.textContent === "実Hostに接続"
        && document.querySelector("#workspace")?.value === "workspace-1"
        && document.querySelector("#subject-title")?.textContent === "sales.order"
        && document.querySelector("#source-status")?.textContent?.startsWith("参照情報：")"""
    )
    page.wait_for_function(
        "document.querySelector('#notice')?.textContent?.includes('検証') === true",
        timeout=10_000,
    )

    for path in ("/workbench/main.js", "/workbench/style.css", "/wails/runtime.js"):
        assert path in assets, "Workbench did not load " + path
        assert assets[path].status == 200, (path, assets[path].status)

    expected_calls = {
        "main.StudioBridge.ListWorkspaces": [],
        "main.StudioBridge.CatalogWorkspace": ["workspace-1", ""],
        "main.StudioBridge.InspectSubject": [
            "workspace-1",
            "semantic-data",
            "sales.order",
        ],
        "main.StudioBridge.ValidateWorkspace": ["workspace-1"],
    }
    envelopes = {}
    for method, args in expected_calls.items():
        assert (method, args) in calls, (method, args, calls)
        assert method in responses, (method, calls)
        envelopes[method] = successful_response(responses[method])

    initial_inspection = envelopes["main.StudioBridge.InspectSubject"]["value"]
    assert initial_inspection["effect"] == "read-only", initial_inspection
    assert initial_inspection["subject"] == {
        "kind": "semantic-data",
        "id": "sales.order",
    }, initial_inspection
    assert isinstance(initial_inspection["canonical"], dict), initial_inspection
    displayed_canonical = json.loads(
        page.locator("#editor .cm-content").inner_text()
    )
    assert displayed_canonical == initial_inspection["canonical"], displayed_canonical

    findings = validation_findings(
        envelopes["main.StudioBridge.ValidateWorkspace"]
    )
    counts = validation_counts(findings)
    displayed_findings = assert_displayed_findings(page, findings)
    expected_summary = f"エラー {counts['error']}・警告 {counts['warning']}"
    assert page.locator("#diagnostic-summary").inner_text() == expected_summary
    expected_notice = (
        f"検証で{counts['error']}件のエラーが見つかりました。"
        if counts["error"]
        else f"検証結果：エラーなし、警告{counts['warning']}件。"
    )
    assert page.locator("#notice").inner_text() == expected_notice

    editor = page.locator("#editor .cm-content")
    assert editor.count() == 1, "CodeMirror editor did not mount"
    assert editor.get_attribute("contenteditable") == "false"
    assert page.locator('#graph svg[aria-label="読取り専用グラフ"]').count() == 1
    assert page.locator("#graph g[role='button']").count() > 1
    initial_subject = {"kind": "semantic-data", "id": "sales.order"}
    catalog_value = envelopes["main.StudioBridge.CatalogWorkspace"]["value"]
    catalog_entries = catalog_value.get("entries")
    assert isinstance(catalog_entries, list), catalog_value
    target_entries = [
        entry
        for entry in catalog_entries
        if entry.get("parent") == initial_subject and entry.get("symbol") == "orderId"
    ]
    assert len(target_entries) == 1, target_entries
    target_entry = target_entries[0]
    target_subject = target_entry["subject"]
    target_node = page.get_by_role(
        "button", name=target_entry["symbol"], exact=True
    )
    assert target_node.count() == 1, "graph does not expose the orderId child node"
    command_ids = page.locator("#commands [data-command-id]").evaluate_all(
        "(nodes) => nodes.map((node) => node.dataset.commandId).sort()"
    )
    assert command_ids == ["inspect", "refresh", "validate"], command_ids

    with page.expect_response(
        lambda response: has_runtime_method(
            response, "main.StudioBridge.InspectSubject"
        ),
        timeout=10_000,
    ) as graph_inspection:
        target_node.click()
    graph_call = runtime_call(graph_inspection.value.request)
    assert graph_call is not None, graph_call
    graph_args = graph_call[1]
    assert graph_args == [
        "workspace-1",
        target_subject["kind"],
        target_subject["id"],
    ], graph_call
    graph_subject = {"kind": graph_args[1], "id": graph_args[2]}
    is_direct_parent_or_child = any(
        (entry.get("subject") == graph_subject and entry.get("parent") == initial_subject)
        or (
            entry.get("subject") == initial_subject
            and entry.get("parent") == graph_subject
        )
        for entry in catalog_entries
    )
    assert is_direct_parent_or_child, (initial_subject, graph_subject)
    graph_envelope = successful_response(graph_inspection.value)
    graph_value = graph_envelope.get("value")
    assert isinstance(graph_value, dict), graph_value
    assert graph_value.get("effect") == "read-only", graph_value
    assert graph_value.get("subject") == graph_subject, graph_value
    page.wait_for_function(
        """(subjectId) =>
          document.querySelector('#subject-title')?.textContent === subjectId
          && document.querySelector('#source-status')?.textContent?.startsWith('参照情報：')""",
        arg=graph_args[2],
        timeout=10_000,
    )
    page.wait_for_function(
        """(expected) => {
          const text = document.querySelector('#editor .cm-content')?.innerText;
          try {
            return JSON.stringify(JSON.parse(text)) === JSON.stringify(expected);
          } catch {
            return false;
          }
        }""",
        arg=graph_value.get("canonical"),
        timeout=10_000,
    )
    displayed_graph_projection = json.loads(editor.inner_text())
    assert (
        displayed_graph_projection == graph_value.get("canonical")
    ), displayed_graph_projection

    validate_button = page.locator(
        '#commands button[data-command-id="validate"]'
    )
    page.wait_for_function(
        """() => {
          const button = document.querySelector(
            '#commands button[data-command-id="validate"]'
          );
          return button && !button.disabled;
        }""",
        timeout=10_000,
    )
    with page.expect_response(
        lambda response: has_runtime_method(
            response, "main.StudioBridge.ValidateWorkspace"
        ),
        timeout=10_000,
    ) as validation:
        validate_button.click()
    validation_envelope = successful_response(validation.value)
    repeated_findings = validation_findings(validation_envelope)
    assert repeated_findings == findings, validation_envelope
    assert validation_counts(repeated_findings) == counts, validation_envelope
    assert_displayed_findings(page, repeated_findings) == displayed_findings

    # Enter the integrated Editor through ordinary Tab navigation. Starting
    # from the final subject-list button keeps the test independent of the
    # number of catalog entries while still exercising the actual tab order.
    text_before_keyboard = editor.inner_text()
    last_subject = page.locator("#subjects button").last
    assert last_subject.count() == 1, "Workbench subject list is empty"
    last_subject.focus()
    page.keyboard.press("Tab")
    assert editor.evaluate("node => document.activeElement === node"), (
        "Tab from the subject list did not focus the Editor"
    )

    page.keyboard.press("Home")
    page.keyboard.press("Shift+End")
    page.wait_for_function(
        "Boolean(window.getSelection()?.toString())",
        timeout=5_000,
    )
    selected_text = page.evaluate("window.getSelection()?.toString() ?? ''")
    assert selected_text, "Shift+End did not create a browser text selection"
    assert editor.evaluate("node => document.activeElement === node"), (
        "Editor lost focus during Shift+End"
    )
    assert editor.inner_text() == text_before_keyboard, (
        "Shift+End changed the read-only Editor text"
    )

    for label, key in (("text input", None), ("Backspace", "Backspace"), ("Delete", "Delete")):
        if key is None:
            page.keyboard.type("x")
        else:
            page.keyboard.press(key)
        assert editor.inner_text() == text_before_keyboard, (
            f"{label} changed the read-only Editor text"
        )

    # The reference Workspace declares no settings tables. A real Host read
    # must display a successful empty result, not a transport/shape error.
    # Keep the expected value independent of the returned JSON.
    settings_method = "main.StudioBridge.SettingsDesignView"
    settings_calls_before = sum(method == settings_method for method, _ in calls)
    assert settings_calls_before == 0, "settings were read without an explicit request"
    assert page.locator("#settings-status").inner_text() == "未取得"
    assert page.locator("#settings-result").inner_text() == ""
    with page.expect_response(
        lambda response: has_runtime_method(response, settings_method),
        timeout=10_000,
    ) as settings_response:
        page.locator("#load-settings").click()
    assert runtime_call(settings_response.value.request) == (
        settings_method, ["workspace-1"]
    )
    settings_view = successful_response(settings_response.value)["value"]
    assert settings_view["tables"] == [], "expected a successful empty settings array"
    page.wait_for_function(
        """document.querySelector('#settings-status')?.textContent
        === '読取完了：設定の表 0件'""",
        timeout=10_000,
    )
    assert page.locator("#settings-result").inner_text() == (
        "この作業領域は設定の表を宣言していません。"
    )
    assert page.locator("#settings-result table").count() == 0
    assert sum(method == settings_method for method, _ in calls) == 1
    print("Settings design view: explicit read, zero declarations, successful empty DOM")

    readonly_methods = {
        "main.StudioBridge.ListWorkspaces",
        "main.StudioBridge.CatalogWorkspace",
        "main.StudioBridge.ValidateWorkspace",
        "main.StudioBridge.InspectSubject",
        "main.StudioBridge.ObserveXead",
        settings_method,
    }
    unexpected_methods = sorted({method for method, _args in calls} - readonly_methods)
    assert not unexpected_methods, (
        f"Workbench invoked a non-read-only or unexpected RPC: {unexpected_methods!r}"
    )
    print(
        "Workbench browser smoke: "
        f"Catalog parent={initial_subject['kind']}:{initial_subject['id']} "
        f"child={target_subject['kind']}:{target_subject['id']} "
        f"symbol={target_entry['symbol']}; "
        f"Inspect args={graph_args!r} effect={graph_value['effect']} "
        f"canonical={graph_value['subject']['kind']}:{graph_value['subject']['id']} "
        "matched editor; "
        f"Validate ok={validation_envelope['ok']} "
        f"errors={counts['error']} warnings={counts['warning']} "
        f"diagnostics={displayed_findings!r} "
        f"summary={page.locator('#diagnostic-summary').inner_text()!r}; "
        "Tab-to-Editor focus and Shift+End selection retained read-only text"
    )
    page.close()




def smoke_operation_panels(browser, base_url):
    """Drive the three derived-operation panels through a real browser DOM.

    The panels are the Studio's read of the derived operation surface, one
    operation's form, and the composed application screen. Each is exercised by
    clicking the real button and reading the rendered DOM, so the assertion is on
    what a reader sees rather than on the JSON the Host returned.

    The expected values are written from the reference workspace's declarations:
    order_entry derives 8 standard operations over sales.order and
    sales.order_line; create sales.order asks for 7 attributes with order_id as
    the business key; the screen composition places 2 maintenance screens and
    offers a list-to-record transition for each.

    The reference workspace declares no capability with a write effect, so the
    surface reports no execution binding for any write. This smoke asserts the
    panel renders the operations without inventing an executor; it does not
    assert a write can run, because it cannot.
    """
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

    # Fill the real inputs so the panels' own listeners run and enable the buttons.
    page.locator("#application-id").fill("order_entry")
    page.locator("#operation-id").fill("order_entry.create.sales.order")
    page.wait_for_function(
        "!document.querySelector('#view-operation-surface').disabled"
        " && !document.querySelector('#view-operation-form').disabled"
        " && !document.querySelector('#view-application-screen').disabled",
        timeout=10_000,
    )

    # -1- Operation surface: one table per target Data, with the derived operation IDs.
    page.locator("#view-operation-surface").click()
    page.wait_for_function(
        "() => document.querySelector('#operations-state').textContent.includes('導出結果')",
        timeout=10_000,
    )
    assert ("main.StudioBridge.ViewOperationSurface", ["workspace-1", "order_entry"]) in calls, calls
    surface_cells = page.locator("#operations-output td").evaluate_all(
        "(cells) => cells.map((cell) => cell.textContent)"
    )
    for want in [
        "order_entry.list.sales.order",
        "order_entry.read.sales.order",
        "order_entry.create.sales.order",
        "order_entry.update.sales.order",
        "order_entry.list.sales.order_line",
        "order_entry.read.sales.order_line",
        "order_entry.create.sales.order_line",
        "order_entry.update.sales.order_line",
    ]:
        assert want in surface_cells, (want, surface_cells)

    # -2- One operation's form: the declared attribute names and the business key.
    page.locator("#view-operation-form").click()
    page.wait_for_function(
        "() => document.querySelector('#operations-state').textContent.includes('入力項目')",
        timeout=10_000,
    )
    assert ("main.StudioBridge.ViewOperationForm", [
        "workspace-1", "order_entry", "order_entry.create.sales.order"]) in calls, calls
    form_cells = page.locator("#operations-output td").evaluate_all(
        "(cells) => cells.map((cell) => cell.textContent)"
    )
    for want in ["customer_id", "external_id", "order_id", "ordered_at", "ordered_on", "status", "total"]:
        assert want in form_cells, (want, form_cells)
    # The business key is marked in the DOM (data-business-key), not only in JSON.
    key_cells = page.locator("#operations-output tr[data-business-key='true'] td").evaluate_all(
        "(cells) => cells.map((cell) => cell.textContent)"
    )
    assert "order_id" in key_cells, key_cells

    # The reference workspace binds no write, so this form must offer no run
    # control: an executor-less operation would only produce a button the Host
    # refuses, which reads to a reader as a broken panel rather than as the
    # state it is.
    assert page.locator("#operations-output button[data-execute-operation]").count() == 0, (
        "an unbound write must not offer a run control"
    )

    # -3- Composed application screen: the per-Data headings and the transitions.
    page.locator("#view-application-screen").click()
    page.wait_for_function(
        "() => document.querySelector('#operations-state').textContent.includes('導出結果')"
        " && document.querySelector('#operations-output').querySelectorAll('h3').length >= 2",
        timeout=10_000,
    )
    assert ("main.StudioBridge.ViewApplicationScreen", ["workspace-1", "order_entry"]) in calls, calls
    headings = page.locator("#operations-output h3").evaluate_all(
        "(nodes) => nodes.map((node) => node.textContent)"
    )
    # The renderer writes "<title> (<target> / <kind>)" for each placed screen.
    screen_headings = [text for text in headings if " / " in text and "maintenance" in text]
    assert len(screen_headings) == 2, (screen_headings, headings)
    assert any("Order (sales.order / maintenance)" == text for text in screen_headings), screen_headings
    assert any("OrderLine (sales.order_line / maintenance)" == text for text in screen_headings), screen_headings
    # Transitions render as label + from -> to paragraphs under a named heading.
    body = page.locator("#operations-output").inner_text()
    assert "画面遷移（定義）" in body, body
    assert "order_entry.list.sales.order → order_entry.read.sales.order" in body, body
    assert "order_entry.list.sales.order_line → order_entry.read.sales.order_line" in body, body

    print(
        "Operation panels: surface=8 derived operations; "
        f"form=7 fields with order_id as key; screen=2 maintenance screens "
        f"({screen_headings[0]!r}, {screen_headings[1]!r}) with list-to-record transitions"
    )
    page.close()


def smoke_recipes(browser, base_url):
    """Drive the standard-recipe composition section through a real browser DOM.

    The section answers two questions, and the CLI answers them with two reads:
    with an Application ID it reports that one Application (`ViewRecipes`),
    and with the field empty it reports the whole Workspace
    (`ViewRecipesWorkspace`). The report itself says which scope it answered:
    a filtered report names its application and a whole-Workspace report names
    none and counts the applications it covers. This smoke clicks the real
    button and reads the rendered DOM, so the assertion is on what a reader
    sees rather than on the JSON the Host returned.

    The expected values are written from the reference workspace's
    declarations: order_entry derives list/read/create/update over sales.order
    and sales.order_line; order_entry and repair_intake each declare a
    reference through sales.order.customer to customer.customer, and master_data
    declares no persistence mapping for it, so both entries reach no Data with
    reason no-persistence; one persistence declaration clears both of them, and
    that is the rank 1 proposal; the capability behind submit_order names no
    effect.

    The section grants no execution authority and the rank is a coverage order,
    not a business priority: the boundary line states both, and this smoke
    asserts the line is on screen rather than only in the JSON.
    """
    calls = []
    page = browser.new_page()

    def capture_request(request):
        call = runtime_call(request)
        if call is not None:
            calls.append(call)

    page.on("request", capture_request)
    # The section lives in the Workbench page, not in the bootstrap page.
    page.goto(
        urljoin(base_url, "workbench/"), wait_until="load", timeout=10_000
    )
    page.wait_for_function(
        "document.querySelector('#workspace option')?.value === 'workspace-1'",
        timeout=10_000,
    )

    # -1- The filtered read: one Application, named in the scope line.
    page.locator("#recipes-application").fill("order_entry")
    page.locator("#load-recipes").click()
    page.wait_for_function(
        "() => document.querySelector('#recipes-result').textContent"
        ".includes('範囲 Application order_entry')",
        timeout=10_000,
    )
    assert ("main.StudioBridge.ViewRecipes", ["workspace-1", "order_entry"]) in calls, calls
    body = page.locator("#recipes-result").inner_text()
    assert "範囲 Application order_entry" in body, body
    assert "規則 v10" in body, body
    # The two mapped Data are usable and the reference that reaches no Data is
    # reported with its reason, never silently dropped.
    assert "sales.order · usable" in body, body
    assert "sales.order_line · usable" in body, body
    assert "order_entry.customer_reference · no-persistence" in body, body
    assert "order_entry.submit_order · capability-without-effect" in body, body
    # The filtered report counts its own scope: one application.
    assert "構成 2 件（usable 2 件）" in body, body

    # -2- The whole-Workspace read: the field is empty, so every Application is
    # reported and the scope line says so.
    page.locator("#recipes-application").fill("")
    page.locator("#load-recipes").click()
    page.wait_for_function(
        "() => document.querySelector('#recipes-result').textContent"
        ".includes('範囲 Workspace 全体')",
        timeout=10_000,
    )
    assert ("main.StudioBridge.ViewRecipesWorkspace", ["workspace-1"]) in calls, calls
    wide = page.locator("#recipes-result").inner_text()
    assert "範囲 Workspace 全体（2 Application）" in wide, wide
    # One declaration clears the references of two different Applications, and
    # the whole-Workspace report is the only scope that can show this.
    assert "rank 1 · persistence customer.customer（master_data）" in wide, wide
    assert "解消 2 件（order_entry, repair_intake）" in wide, wide
    assert "order_entry.customer_reference · no-persistence" in wide, wide
    assert "repair_intake.customer_reference · no-persistence" in wide, wide
    # These are the two counts the filtered read cannot show.
    assert "構成 2 件（usable 2 件） · 未解決 3 件 · 書くべき宣言 2 件" in wide, wide

    # -3- The boundary is on screen, not only in the JSON: a reader must not
    # take `usable` as permission to run nor `rank` as a business priority.
    assert "state は導出の読みであって実行許可ではありません" in wide, wide
    assert "rank は被覆順であって業務優先ではありません" in wide, wide
    assert "順位の数はこの報告の範囲内の数です" in wide, wide

    print(
        "Recipes: filtered=Application order_entry (ViewRecipes, 2 usable, "
        "3 unreached in scope); whole=Workspace 全体 (ViewRecipesWorkspace, "
        "2 Applications, rank 1 persistence clears 2 Applications)"
    )
    page.close()



def main() -> None:
    if len(sys.argv) != 2:
        raise SystemExit("usage: browser_smoke.py http://127.0.0.1:PORT/")

    base_url = sys.argv[1]
    base = urlparse(base_url)
    assert base.scheme == "http" and base.hostname == "127.0.0.1", base_url
    assert base.path in ("", "/"), base_url

    with sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        try:
            smoke_bootstrap(browser, base_url)
            smoke_workbench(browser, base_url)
            smoke_operation_panels(browser, base_url)
            smoke_recipes(browser, base_url)
        finally:
            browser.close()


if __name__ == "__main__":
    main()
