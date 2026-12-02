"""Exercise the real Studio Server bootstrap's stale Catalog RPC in Chromium.

This verifies the / bootstrap, not the Desktop default /workbench/ route.
"""

from __future__ import annotations

import argparse
import asyncio
import json
import shutil
import subprocess
import tempfile
from pathlib import Path

from playwright.async_api import Browser, Page, Route, async_playwright

from browser_isolation_smoke import (
    ALPHA_SUBJECT,
    BETA_SUBJECT,
    CATALOG,
    RPCRecorder,
    assert_success,
    perform_and_wait,
    fixture_snapshot,
    prepare_workspaces,
    runtime_call,
    wait_for_host,
)


async def exercise(browser: Browser, base_url: str) -> None:
    context = await browser.new_context(service_workers="block")
    release = {"workspace-1": asyncio.Event(), "workspace-2": asyncio.Event()}
    captured: dict[str, asyncio.Future[dict]] = {}
    delivered = {"workspace-1": asyncio.Event(), "workspace-2": asyncio.Event()}
    loop = asyncio.get_running_loop()
    for workspace_id in release:
        captured[workspace_id] = loop.create_future()
    page: Page = await context.new_page()

    async def intercept(route: Route) -> None:
        call = runtime_call(route.request)
        if call is None or call["method"] != CATALOG:
            await route.fallback()
            return
        args = call["args"]
        if not args or args[0] not in release:
            await route.fallback()
            return
        workspace_id = args[0]
        try:
            if captured[workspace_id].done():
                raise AssertionError(f"duplicate delayed Catalog RPC: {workspace_id}")
            response = await route.fetch()
            payload = await response.json()
            if response.status != 200 or not isinstance(payload, dict) or not payload.get("ok"):
                raise AssertionError(f"real Host Catalog failed: {workspace_id}: {payload}")
            captured[workspace_id].set_result({"call": call, "payload": payload})
            await release[workspace_id].wait()
            await route.fulfill(response=response)
        except BaseException as exc:
            if not captured[workspace_id].done():
                captured[workspace_id].set_exception(exc)
            raise
        finally:
            delivered[workspace_id].set()

    try:
        await context.route("**/wails/runtime", intercept)
        await page.goto(base_url, wait_until="load", timeout=15_000)
        await page.locator('#workspace option[value="workspace-2"]').wait_for(
            state="attached", timeout=15_000
        )
        assert await page.locator("#workspace").input_value() == "workspace-1"
        assert await page.locator("#state").get_attribute("role") == "status"
        assert await page.locator("#state").get_attribute("aria-live") == "polite"

        await page.locator("#catalog").click()
        old = await asyncio.wait_for(captured["workspace-1"], timeout=15)
        assert old["call"]["args"] == ["workspace-1", ""], old
        assert ALPHA_SUBJECT in str(old["payload"]), old

        # Switching while the old Host result is held invalidates its UI epoch.
        await page.locator("#workspace").select_option("workspace-2")
        assert not await page.locator("#catalog").is_disabled()
        await page.locator("#catalog").click()
        fresh = await asyncio.wait_for(captured["workspace-2"], timeout=15)
        assert fresh["call"]["args"] == ["workspace-2", ""], fresh
        assert BETA_SUBJECT in str(fresh["payload"]), fresh

        # First release the old result. It must neither publish nor re-enable
        # the button while the newer request is still in flight.
        release["workspace-1"].set()
        await asyncio.wait_for(delivered["workspace-1"].wait(), timeout=15)
        await page.evaluate(
            "() => new Promise(resolve => "
            "requestAnimationFrame(() => requestAnimationFrame(resolve)))"
        )
        assert await page.locator("#catalog").is_disabled(), "stale finally unlocked W2"
        old_dom = await page.locator("#output").inner_text()
        assert ALPHA_SUBJECT not in old_dom, old_dom

        release["workspace-2"].set()
        await asyncio.wait_for(delivered["workspace-2"].wait(), timeout=15)
        await page.wait_for_function(
            "(subject) => document.querySelector('#output')?.textContent?.includes(subject)",
            arg=BETA_SUBJECT,
            timeout=15_000,
        )
        new_dom = await page.locator("#output").inner_text()
        assert ALPHA_SUBJECT not in new_dom, new_dom
        assert await page.locator("#workspace").input_value() == "workspace-2"
        assert not await page.locator("#catalog").is_disabled()
        print(
            "PASS_BOOTSTRAP_LATE_CATALOG real Server Host, Chromium DOM/ARIA, "
            "held W1 Host response, W2 request busy, old response discarded, "
            "W2 final result retained"
        )
        print(
            "SCOPE_LIMITATION / bootstrap, not Desktop /workbench/; "
            "no Host grant, Provider effect, or Receipt"
        )
    finally:
        release["workspace-1"].set()
        release["workspace-2"].set()
        await context.close()


RULE_READ = "main.StudioBridge.InspectRuleDependencies"
RULE_RECHECK = "main.StudioBridge.InspectRuleDependenciesAtSnapshot"
RULE_ID = "sales.order.lines.line_number_unique"


async def exercise_rule_dependencies(browser: Browser, base_url: str, root: Path) -> None:
    """Compare real RPC, declared facts in DOM and the actual Source revision."""
    context = await browser.new_context(service_workers="block")
    page = await context.new_page()
    recorder = RPCRecorder(page)
    try:
        await page.goto(base_url, wait_until="load", timeout=15_000)
        await page.locator('#workspace option[value="workspace-3"]').wait_for(
            state="attached", timeout=15_000
        )
        await page.locator("#workspace").select_option("workspace-3")
        await page.locator("#kind").fill("semantic-validation")
        await page.locator("#subject-id").fill(RULE_ID)
        args = ["workspace-3", RULE_ID]
        record = await perform_and_wait(
            recorder, RULE_READ, args, page.locator("#rule-dependencies").click
        )
        envelope = assert_success(record, RULE_READ, args)
        value = envelope["value"]
        assert envelope["workspaceId"] == "workspace-3", envelope
        assert value["reads"]["attribute"] == "sales.order_line.line_number", value
        assert value["reads"]["relation"] == "sales.order.lines", value
        assert value["dependencyScope"] == "declared-direct-only", value
        assert value["transitiveStatus"] == "unknown", value
        assert value["sourcePath"] == "semantic/sales/validation.tei", value
        snapshot = value["snapshotFingerprint"]
        assert snapshot, value
        await page.locator("#rule-dependency-result table").wait_for(timeout=15_000)
        table = await page.locator("#rule-dependency-result").inner_text()
        for expected in (RULE_ID, "sales.order_line.line_number", "sales.order.lines",
                         "未確認", snapshot):
            assert expected in table, table
        assert json.loads(await page.locator("#output").inner_text()) == envelope
        same_args = args + [snapshot]
        same = await perform_and_wait(
            recorder, RULE_RECHECK, same_args, page.locator("#rule-dependencies-recheck").click
        )
        assert assert_success(same, RULE_RECHECK, same_args) == envelope
        await page.wait_for_function(
            "() => !document.querySelector('#rule-dependencies-recheck').disabled",
            timeout=15_000,
        )

        # Change only the copied Source, then ask for the prior snapshot.
        source = root / "semantic/sales/validation.tei"
        old_bytes = source.read_bytes()
        source.write_bytes(b"\n" + old_bytes)
        try:
            stale = await perform_and_wait(
                recorder, RULE_RECHECK, same_args,
                page.locator("#rule-dependencies-recheck").click,
            )
            refused = stale["envelope"]
            assert stale["status"] == 200 and refused.get("ok") is False, stale
            assert refused["failure"]["code"] == "STALE_SNAPSHOT", refused
            assert "value" not in refused, refused
            await page.wait_for_function(
                "() => document.querySelector('#state').textContent.includes('STALE_SNAPSHOT')",
                timeout=15_000,
            )
            assert await page.locator("#rule-dependency-result table").count() == 0
            assert await page.locator("#rule-dependencies-recheck").is_disabled()
            new_record = await perform_and_wait(
                recorder, RULE_READ, args, page.locator("#rule-dependencies").click
            )
            new_value = assert_success(new_record, RULE_READ, args)["value"]
            assert new_value["reads"] == value["reads"], new_value
            assert new_value["sourceLine"] == value["sourceLine"] + 1, new_value
            assert new_value["snapshotFingerprint"] != snapshot, new_value
            await page.wait_for_function(
                "(snapshot) => document.querySelector('#rule-dependency-result').textContent.includes(snapshot)",
                arg=new_value["snapshotFingerprint"], timeout=15_000,
            )
        finally:
            source.write_bytes(old_bytes)
        # Establish a current observation of the restored bytes, then replace
        # the directory with a byte-identical copy. The current fingerprint
        # cannot authorize a different physical root.
        restored = await perform_and_wait(
            recorder, RULE_READ, args, page.locator("#rule-dependencies").click
        )
        restored_value = assert_success(restored, RULE_READ, args)["value"]
        assert restored_value == value, restored_value
        await page.wait_for_function(
            "() => !document.querySelector('#rule-dependencies-recheck').disabled",
            timeout=15_000,
        )
        original = root.with_name(root.name + "-original")
        root.rename(original)
        try:
            shutil.copytree(original, root)
            for method, expected_args, button in (
                (RULE_RECHECK, same_args, "#rule-dependencies-recheck"),
                (RULE_READ, args, "#rule-dependencies"),
            ):
                denied = await perform_and_wait(
                    recorder, method, expected_args, page.locator(button).click
                )
                response = denied["envelope"]
                expected_failure = {
                    "code": "WORKSPACE_ROOT_CHANGED",
                    "message": "workspace root identity changed after host startup",
                    "kind": "business_rejection",
                    "retryable": "not_retryable",
                }
                assert denied["status"] == 200 and response.get("ok") is False, denied
                assert "value" not in response, response
                assert response["failure"] == expected_failure, response
                await page.wait_for_function(
                    "() => document.querySelector('#state').textContent.includes('WORKSPACE_ROOT_CHANGED')"
                    " && !document.querySelector('#rule-dependencies').disabled",
                    timeout=15_000,
                )
                assert json.loads(await page.locator("#output").inner_text()) == {
                    "ok": False, "failure": expected_failure,
                }
                assert await page.locator("#rule-dependency-result table").count() == 0
                assert await page.locator("#rule-dependencies-recheck").is_disabled()
        finally:
            if root.exists():
                shutil.rmtree(root)
            original.rename(root)
        # Restore the actual startup directory, not merely its contents.
        # The unchanged fingerprint may now be observed again.
        recovered = await perform_and_wait(
            recorder, RULE_READ, args, page.locator("#rule-dependencies").click
        )
        assert assert_success(recovered, RULE_READ, args) == envelope
        await page.wait_for_function(
            "() => !document.querySelector('#rule-dependencies-recheck').disabled",
            timeout=15_000,
        )
        await recorder.drain()
        print("PASS_BOOTSTRAP_RULE_DEPENDENCIES real Host RPC, declared DOM table, same snapshot, Source-only change and stale refusal, physical root replacement and recovery")
        print("SCOPE_LIMITATION bootstrap only; no actual rule execution, transitive closure, or grant")
    finally:
        await context.close()


async def run(args: argparse.Namespace, scratch: Path) -> None:
    server = Path(args.server).resolve(strict=True)
    original_roots = prepare_workspaces(scratch)
    reference = Path(__file__).resolve().parents[3] / "reference" / "workspace"
    rule_root = scratch / "workspace-rule"
    shutil.copytree(reference, rule_root)
    roots = (*original_roots, rule_root)
    before = fixture_snapshot(roots)
    log_path = scratch / "bootstrap-host.log"
    base_url = f"http://127.0.0.1:{args.port}/"
    with log_path.open("wb") as log:
        process = subprocess.Popen(
            [str(server), "-workspace", str(roots[0]), "-workspace", str(roots[1]),
             "-workspace", str(rule_root), "-port", str(args.port)],
            cwd=server.parent, stdout=log, stderr=subprocess.STDOUT,
        )
        try:
            async with async_playwright() as playwright:
                await wait_for_host(playwright, process, base_url, log_path)
                browser = await playwright.chromium.launch()
                try:
                    await exercise(browser, base_url)
                    await exercise_rule_dependencies(browser, base_url, rule_root)
                finally:
                    await browser.close()
            assert before == fixture_snapshot(roots), "Browser smoke mutated fixture bytes"
        finally:
            if process.poll() is None:
                process.terminate()
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=5)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--server", required=True)
    parser.add_argument("--port", type=int, default=43130)
    args = parser.parse_args()
    if not 1 <= args.port <= 65535:
        parser.error("invalid port")
    with tempfile.TemporaryDirectory(prefix="tei-studio-bootstrap-async-") as temp:
        asyncio.run(run(args, Path(temp)))


if __name__ == "__main__":
    main()
