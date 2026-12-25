// DSH-07 #9433 negative-control browser probe. The Go test passes the exact
// generated screen script; this harness only supplies a tiny DOM and drives
// screenRecoveryResult with views produced by that same script's classifier.
import { readFileSync } from "node:fs";
import http from "node:http";
import path from "node:path";
import { pathToFileURL } from "node:url";

const input = JSON.parse(readFileSync(0, "utf8"));
const entry = path.join(input.playwrightRoot, "node_modules", "playwright-core", "index.mjs");
const { chromium } = await import(pathToFileURL(entry).href);

const html = `<!doctype html><meta charset="utf-8"><body>
<form id="recovered" class="operation" method="post" action="/orders/approve"
 data-operation-id="op-a" data-target-key='{"order_line_id":"3"}'
 data-recovery="writer@revision"
 data-body='{"order_line_id":"3","unit_price":"35","expected":{"unit_price":"25"},"expectedVersion":"2"}'
 onsubmit="return screenOperationSubmit(event, this)">
 <input name="unit_price" value="35">
 <button type="submit">Send operation</button>
 <div class="operation-answer" role="status"><p class="operation-result-display">initial</p><p class="operation-result-next">initial-next</p></div>
</form></body>`;
const htmlFresh = html.replace('"expectedVersion":"2"', '"expectedVersion":"3"');
let freshBody = false;

const server = http.createServer((req, res) => {
  if (req.method === "POST" && req.url === "/orders/approve") { res.writeHead(500); res.end("save must not be resent"); return; }
  if (req.method === "POST" && req.url === "/orders/approve/result") { res.writeHead(404, { "Content-Type": "text/plain" }); res.end("no lookup endpoint"); return; }
  res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
  res.end(freshBody ? htmlFresh : html);
});
await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
const origin = "http://127.0.0.1:" + server.address().port;
const browser = await chromium.launch({ executablePath: input.browser, headless: true, args: ["--no-sandbox", "--disable-dev-shm-usage"] });
try {
  const context = await browser.newContext();
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const posts = [];
  page.on("request", (request) => { if (request.method() === "POST") posts.push(new URL(request.url()).pathname); });
  await page.goto(origin + "/");
  await page.addScriptTag({ content: input.script });

  const out = await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    const slot = form.querySelector(".operation-answer");
    const cases = {
      confirmed: { answer: { status: "applied" } },
      confirmedRereadFailed: { answer: { status: "applied" }, rereadFailed: true },
      knownConflict: { answer: { status: "rejected", code: "SAVE_EXPECTED_STATE_CONFLICT", conflict: "row-version" } },
      knownRejectionNotApplied: { answer: { status: "rejected", code: "INVALID_REQUEST" } },
      knownRejectionNotEstablished: { answer: { status: "rejected", code: "COMMAND_UNAUTHORIZED" } },
      failed: { answer: { status: "rejected", code: "COMMAND_EXECUTION_FAILED" } },
      outcomeUnknown: { answer: { status: "unknown", code: "HOST_OUTCOME_UNKNOWN" } }
    };
    const results = [];
    for (const [name, spec] of Object.entries(cases)) {
      sessionStorage.clear();
      form.querySelectorAll(".operation-lookup").forEach((button) => button.remove());
      slot.innerHTML = '<p class="operation-result-display">initial</p><p class="operation-result-next">initial-next</p>';
      slot.removeAttribute("data-lookup-failed");
      const body = JSON.parse(form.getAttribute("data-body"));
      const pending = { attempt: "a".repeat(32), source: form.getAttribute("data-recovery"), route: form.getAttribute("action"), body };
      sessionStorage.setItem(screenAttemptKey(form), JSON.stringify(pending));
      const view = screenOperationClassify(spec.answer, spec.rereadFailed === true);
      screenRecoveryResult(form, view);
      results.push({
        name, category: view.category, write: view.write,
        pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
        lookupButton: Boolean(form.querySelector("button.operation-lookup")),
        action: slot.getAttribute("data-action"),
        lookupUnavailable: slot.getAttribute("data-lookup-unavailable"),
        lookupFailed: slot.getAttribute("data-lookup-failed"),
        display: slot.querySelector(".operation-result-display")?.textContent,
        next: slot.querySelector(".operation-result-next")?.textContent
      });
    }
    return results;
  });
  const fresh = async () => {
    await page.reload();
    await page.evaluate(() => sessionStorage.clear());
    await page.addScriptTag({ content: input.script });
  };
  const pendingOf = (attempt, form) => ({
    attempt: attempt.repeat(32), source: form.getAttribute("data-recovery"),
    route: form.getAttribute("action"), body: JSON.parse(form.getAttribute("data-body"))
  });

  // source and route in the saved attempt must match the current form before
  // any lookup button or changed display is attached. The pending attempt must
  // survive a mismatch, and the existing unknown view remains non-resendable.
  await fresh();
  const mismatches = await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    const slot = form.querySelector(".operation-answer");
    const input = form.querySelector('button[type="submit"]');
    const results = {};
    for (const change of ["source", "route"]) {
      sessionStorage.clear();
      form.querySelectorAll(".operation-lookup").forEach((button) => button.remove());
      input.disabled = false;
      const body = JSON.parse(form.getAttribute("data-body"));
      const pending = { attempt: "b".repeat(32), source: form.getAttribute("data-recovery"), route: form.getAttribute("action"), body };
      pending[change] = "stale-" + change;
      sessionStorage.setItem(screenAttemptKey(form), JSON.stringify(pending));
      const view = screenOperationClassify({ status: "unknown" }, false);
      screenOperationRender(form, "op-a", view, false);
      screenRecoveryResult(form, view);
      results[change] = {
        pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
        button: Boolean(form.querySelector("button.operation-lookup")),
        action: slot.getAttribute("data-action"),
        lookupUnavailable: slot.getAttribute("data-lookup-unavailable"),
        submitDisabled: input.disabled,
        category: slot.getAttribute("data-category"),
        display: slot.querySelector(".operation-result-display")?.textContent
      };
    }
    return results;
  });

  // A delayed unknown result for this attempt after a newer completion for
  // the same target stays stale and keeps the attempt. A delayed known
  // conflict is also not a confirmation that the earlier write was absent.
  await fresh();
  const delayed = await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    const slot = form.querySelector(".operation-answer");
    const target = form.getAttribute("data-target-key");
    const makePending = (attempt) => {
      const body = JSON.parse(form.getAttribute("data-body"));
      sessionStorage.setItem(screenAttemptKey(form), JSON.stringify({
        attempt: attempt.repeat(32), source: form.getAttribute("data-recovery"),
        route: form.getAttribute("action"), body
      }));
    };
    const results = {};
    makePending("c");
    screenOperationState.seq = 2;
    screenOperationState.appliedSeq[target] = 2;
    screenOperationState.pending["op-a"] = { seq: 1, target };
    screenOperationAccept(form, "op-a", 1, target, { status: "unknown" }, false);
    results.unknown = {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      button: Boolean(form.querySelector("button.operation-lookup")),
      stale: slot.getAttribute("data-stale"), category: slot.getAttribute("data-category"),
      submitDisabled: form.querySelector('button[type="submit"]').disabled
    };
    form.querySelectorAll(".operation-lookup").forEach((button) => button.remove());
    makePending("d");
    screenOperationState.pending["op-a"] = { seq: 1, target };
    screenOperationAccept(form, "op-a", 1, target,
      { status: "rejected", code: "SAVE_EXPECTED_STATE_CONFLICT", conflict: "row-version" }, false);
    results.conflict = {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      button: Boolean(form.querySelector("button.operation-lookup")),
      stale: slot.getAttribute("data-stale"), category: slot.getAttribute("data-category"),
      write: slot.getAttribute("data-write"),
      submitDisabled: form.querySelector('button[type="submit"]').disabled
    };
    return results;
  });

  // Two distinct operations on one complete key each keep their own pending
  // record and lookup button. Neither one clears the other's attempt.
  await fresh();
  const sameKey = await page.evaluate(() => {
    const first = document.querySelector("#recovered");
    const second = first.cloneNode(true);
    second.id = "recovered-b";
    second.setAttribute("data-operation-id", "op-b");
    first.parentNode.appendChild(second);
    const target = first.getAttribute("data-target-key");
    const put = (form, attempt) => sessionStorage.setItem(screenAttemptKey(form), JSON.stringify({
      attempt: attempt.repeat(32), source: form.getAttribute("data-recovery"),
      route: form.getAttribute("action"), body: JSON.parse(form.getAttribute("data-body"))
    }));
    put(first, "e");
    put(second, "f");
    screenOperationState.pending["op-a"] = { seq: 1, target };
    screenOperationAccept(first, "op-a", 1, target, { status: "unknown" }, false);
    screenOperationState.pending["op-b"] = { seq: 2, target };
    screenOperationAccept(second, "op-b", 2, target, { status: "unknown" }, false);
    const state = (form) => ({
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      button: Boolean(form.querySelector("button.operation-lookup")),
      category: form.querySelector(".operation-answer").getAttribute("data-category"),
      submitDisabled: form.querySelector('button[type="submit"]').disabled
    });
    return { first: state(first), second: state(second), appliedSeq: screenOperationState.appliedSeq[target] };
  });

  // A configured recovery form with no working lookup endpoint keeps its
  // pending attempt, says lookup failed, remains unknown, and never submits
  // the save again. Restore the single form on a fresh page first.
  await fresh();
  await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    const target = form.getAttribute("data-target-key");
    sessionStorage.setItem(screenAttemptKey(form), JSON.stringify({
      attempt: "1".repeat(32), source: form.getAttribute("data-recovery"),
      route: form.getAttribute("action"), body: JSON.parse(form.getAttribute("data-body"))
    }));
    screenOperationState.pending["op-a"] = { seq: 1, target };
    screenOperationAccept(form, "op-a", 1, target, { status: "unknown" }, false);
  });
  await page.locator("button.operation-lookup").click();
  await page.waitForFunction(() => document.querySelector("#recovered .operation-answer")?.getAttribute("data-lookup-failed") === "true");
  const noEndpoint = await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    const slot = form.querySelector(".operation-answer");
    const lookup = form.querySelector("button.operation-lookup");
    return {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      button: Boolean(lookup), lookupDisabled: lookup ? lookup.disabled : null,
      lookupFailed: slot.getAttribute("data-lookup-failed"),
      category: slot.getAttribute("data-category"), write: slot.getAttribute("data-write"),
      action: slot.getAttribute("data-action"),
      submitDisabled: form.querySelector('button[type="submit"]').disabled,
      next: slot.querySelector(".operation-result-next")?.textContent
    };
  });

  // After an ordinary conflict (write not-established) the attempt stays, so
  // lookup remains possible. After a reread shows a changed body, an explicit
  // release control lets the person start a new attempt. Unknown (no proof
  // about the write) must not get that release.
  freshBody = false;
  await fresh();
  const conflictKept = await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    const slot = form.querySelector(".operation-answer");
    const target = form.getAttribute("data-target-key");
    sessionStorage.setItem(screenAttemptKey(form), JSON.stringify({
      attempt: "2".repeat(32), source: form.getAttribute("data-recovery"),
      route: form.getAttribute("action"), body: JSON.parse(form.getAttribute("data-body"))
    }));
    screenOperationState.pending["op-a"] = { seq: 1, target };
    screenOperationAccept(form, "op-a", 1, target,
      { status: "rejected", code: "SAVE_EXPECTED_STATE_CONFLICT", conflict: "row-version" }, false);
    return {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      lookup: Boolean(form.querySelector("button.operation-lookup")),
      releaseBeforeReread: Boolean(form.querySelector("button.operation-release")),
      write: slot.getAttribute("data-write"), category: slot.getAttribute("data-category"),
      submitDisabled: form.querySelector('button[type="submit"]').disabled
    };
  });
  freshBody = true;
  await page.reload();
  await page.addScriptTag({ content: input.script });
  const afterReread = await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    const slot = form.querySelector(".operation-answer");
    return {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      lookup: Boolean(form.querySelector("button.operation-lookup")),
      release: Boolean(form.querySelector("button.operation-release")),
      write: slot.getAttribute("data-write"), category: slot.getAttribute("data-category"),
      bodyVersion: JSON.parse(form.getAttribute("data-body")).expectedVersion,
      submitDisabled: form.querySelector('button[type="submit"]').disabled
    };
  });
  const releaseNav = page.waitForNavigation({ waitUntil: "domcontentloaded" });
  await page.locator("button.operation-release").click();
  await releaseNav;
  await page.addScriptTag({ content: input.script });
  const afterRelease = await page.evaluate(() => {
    const form = document.querySelector("#recovered");
    return {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      lookup: Boolean(form.querySelector("button.operation-lookup")),
      release: Boolean(form.querySelector("button.operation-release")),
      submitDisabled: form.querySelector('button[type="submit"]').disabled,
      bodyVersion: JSON.parse(form.getAttribute("data-body")).expectedVersion
    };
  });

  process.stdout.write(JSON.stringify({ cases: out, mismatches, delayed, sameKey, noEndpoint, conflictKept, afterReread, afterRelease, errors, posts }));
} finally {
  await browser.close();
  server.close();
}
