// DSH-07 #9433 input-less approval / TIMEOUT screen probe.
// Real Chromium drives the exact generated screen script; the HTTP server only
// supplies the form markup and the lookup answer. Saves must never be posted.
import { readFileSync } from "node:fs";
import http from "node:http";
import path from "node:path";
import { pathToFileURL } from "node:url";

const input = JSON.parse(readFileSync(0, "utf8"));
const entry = path.join(input.playwrightRoot, "node_modules", "playwright-core", "index.mjs");
const { chromium } = await import(pathToFileURL(entry).href);

const html = `<!doctype html><meta charset="utf-8"><body>
<form id="approve" class="operation" method="post" action="/orders/approve"
 data-operation-id="op-approve" data-target-key='{"order_id":"1001"}'
 data-recovery="writer@revision"
 data-body='{"order_id":"1001","expectedVersion":"3"}'
 onsubmit="return screenOperationSubmit(event, this)">
 <button type="submit">Send operation</button>
 <div class="operation-answer" role="status"><p class="operation-result-display">initial</p><p class="operation-result-next">initial-next</p></div>
</form></body>`;

let posts = [];
const server = http.createServer((req, res) => {
  if (req.method === "POST" && req.url === "/orders/approve") {
    posts.push("/orders/approve");
    res.writeHead(500);
    res.end("save must not be resent");
    return;
  }
  if (req.method === "POST" && req.url === "/orders/approve/result") {
    posts.push("/orders/approve/result");
    res.writeHead(502, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ status: "unknown", code: "LOOKUP_NOT_RECORDED" }));
    return;
  }
  res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
  res.end(html);
});
await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
const origin = "http://127.0.0.1:" + server.address().port;

const browser = await chromium.launch({
  executablePath: input.browser, headless: true,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});
try {
  const context = await browser.newContext();
  const page = await context.newPage();
  const pageErrors = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));

  const fresh = async () => {
    await page.goto(origin + "/", { waitUntil: "domcontentloaded" });
    await page.evaluate(() => sessionStorage.clear());
    await page.addScriptTag({ content: input.script });
  };
  const state = () => page.evaluate(() => {
    const form = document.querySelector("#approve");
    const slot = form.querySelector(".operation-answer");
    return {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      lookupButton: Boolean(form.querySelector("button.operation-lookup")),
      releaseButton: Boolean(form.querySelector("button.operation-release")),
      category: slot.getAttribute("data-category"),
      write: slot.getAttribute("data-write"),
      lookupFailed: slot.getAttribute("data-lookup-failed"),
      submitDisabled: form.querySelector('button[type="submit"]').disabled,
      next: slot.querySelector(".operation-result-next")?.textContent,
      stored: sessionStorage.getItem(screenAttemptKey(form)),
    };
  });
  const start = (answer) => page.evaluate((value) => {
    const form = document.querySelector("#approve");
    const key = screenAttemptKey(form);
    sessionStorage.setItem(key, JSON.stringify({
      attempt: "a".repeat(32), source: form.getAttribute("data-recovery"),
      route: form.getAttribute("action"), body: JSON.parse(form.getAttribute("data-body")),
    }));
    const target = form.getAttribute("data-target-key");
    screenOperationState.pending["op-approve"] = { seq: 1, target };
    screenOperationAccept(form, "op-approve", 1, target, value, false);
  }, answer);
  const report = {};

  // A) input-less approval answered by a pre-commit TIMEOUT. Lookup says no
  // receipt, so a versioned save may be released; release sends no save.
  await fresh();
  posts = [];
  await start({ status: "rejected", code: "TIMEOUT" });
  report.aBefore = await state();
  await page.locator("button.operation-lookup").click();
  await page.waitForFunction(() => document.querySelector("#approve .operation-answer")?.getAttribute("data-lookup-failed") === "true");
  report.aAfterLookup = await state();
  report.aPostsAfterLookup = [...posts];
  const nav = page.waitForNavigation({ waitUntil: "domcontentloaded" });
  await page.locator("button.operation-release").click();
  await nav;
  await page.addScriptTag({ content: input.script });
  report.aAfterRelease = await page.evaluate(() => {
    const form = document.querySelector("#approve");
    return {
      pendingKept: sessionStorage.getItem(screenAttemptKey(form)) !== null,
      lookupButton: Boolean(form.querySelector("button.operation-lookup")),
      releaseButton: Boolean(form.querySelector("button.operation-release")),
      submitDisabled: form.querySelector('button[type="submit"]').disabled,
      body: JSON.parse(form.getAttribute("data-body")),
    };
  });
  report.aPostsTotal = [...posts];

  // B) input-less approval answered by an unconfirmed 502. A lookup gives no
  // receipt, but an unknown attempt can never be released. Clearing the tab's
  // recorded attempt while the page stays open must stop the next lookup (and
  // therefore must not send the earlier input anywhere).
  await fresh();
  posts = [];
  await start({ status: "unknown", code: "COMMAND_EFFECT_UNKNOWN" });
  report.bBefore = await state();
  await page.locator("button.operation-lookup").click();
  await page.waitForFunction(() => document.querySelector("#approve .operation-answer")?.getAttribute("data-lookup-failed") === "true");
  report.bAfterLookup = await state();
  report.bPostsAfterLookup = [...posts];
  await page.evaluate(() => sessionStorage.clear());
  await page.locator("button.operation-lookup").click();
  await page.waitForTimeout(300);
  report.bAfterSwitch = await state();
  report.bPostsTotal = [...posts];
  report.pageErrors = pageErrors;
  report.initialHtmlHasNoInput = await page.evaluate(() => document.querySelectorAll("#approve input").length);

  process.stdout.write(JSON.stringify(report));
} finally {
  await browser.close();
  server.close();
}
