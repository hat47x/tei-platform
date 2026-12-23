// Real-browser observation of the generated screen's operation result display.
// The Go test starts the generated app, a Host and PostgreSQL; this adapter
// only operates the visible page and reports what the browser observed.
import { access } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

const input = JSON.parse(process.env.TEI_SCREEN_OPERATION_BROWSER_INPUT ?? "{}");
if (!input.base || !path.isAbsolute(input.browser ?? "") || !path.isAbsolute(input.playwrightRoot ?? "") ||
    !input.url || !input.headers || !input.cookie?.name || !input.cookie?.value) {
  throw new Error("browser adapter input is incomplete");
}
const playwrightEntrypoint = path.join(input.playwrightRoot, "node_modules", "playwright-core", "index.mjs");
await access(playwrightEntrypoint);
const { chromium } = await import(pathToFileURL(playwrightEntrypoint).href);
const browser = await chromium.launch({
  executablePath: input.browser,
  headless: true,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});

const report = {
  checks: [],
  postCount: 0,
  postUrls: [],
  pageErrors: [],
  first: null,
  reload: null,
  rereadFailure: null,
  unknown: null,
  outOfOrder: null,
};
const check = (name, condition) => {
  report.checks.push({ name, ok: Boolean(condition) });
  if (!condition) throw new Error("browser check failed: " + name);
};

const context = await browser.newContext({ extraHTTPHeaders: input.headers });
await context.addCookies([{
  name: input.cookie.name,
  value: input.cookie.value,
  url: new URL(input.url).origin,
}]);
const page = await context.newPage();
page.on("pageerror", (error) => report.pageErrors.push(error.message));
page.on("request", (request) => {
  if (request.method() === "POST") {
    report.postCount += 1;
    report.postUrls.push(new URL(request.url()).pathname);
  }
});

const answerState = () => page.evaluate(() => {
  const slot = document.querySelector("form.operation .operation-answer");
  const button = document.querySelector("form.operation button[type=submit]");
  if (!slot) return null;
  return {
    category: slot.getAttribute("data-category"),
    write: slot.getAttribute("data-write"),
    action: slot.getAttribute("data-action"),
    resend: slot.getAttribute("data-resend"),
    resendAllowed: slot.getAttribute("data-resend-allowed"),
    lookupUnavailable: slot.getAttribute("data-lookup-unavailable"),
    rereadFailed: slot.getAttribute("data-reread-failed"),
    rereadApplied: slot.getAttribute("data-reread-applied"),
    stale: slot.getAttribute("data-stale"),
    text: slot.textContent,
    disabled: button ? button.disabled : null,
    refusedResend: slot.getAttribute("data-refused-resend"),
  };
});
const waitForCategory = (category) => page.waitForFunction((want) => {
  const slot = document.querySelector("form.operation .operation-answer");
  return slot && slot.getAttribute("data-category") === want;
}, category, { timeout: 20000 });
const fillUnitPrice = (value) => page.locator('form.operation input[name="unit_price"]').fill(value);

try {
  const origin = new URL(input.url).origin;
  // A previous GET page gives Back somewhere to go. It must not resend.
  await page.goto(origin + "/healthz", { waitUntil: "domcontentloaded" });
  await page.goto(input.url, { waitUntil: "domcontentloaded" });
  check("one visible operation form", await page.locator("form.operation").count() === 1);
  const form = page.locator("form.operation");
  const operationID = await form.getAttribute("data-operation-id");
  check("the form names its operation", Boolean(operationID));
  const bodyBefore = JSON.parse(await form.getAttribute("data-body"));
  check("the request material carries the displayed version", bodyBefore.expectedVersion === "3");
  check("the request material carries the displayed mutable value", bodyBefore.expected && bodyBefore.expected.unit_price === "5");

  await fillUnitPrice("25");
  const [postResponse] = await Promise.all([
    page.waitForResponse((response) => response.request().method() === "POST"),
    form.locator('button[type="submit"]').click(),
  ]);
  check("the operation POST reached the generated route", postResponse.request().method() === "POST");
  check("the first operation was answered 200 applied",
    postResponse.status() === 200 && (await postResponse.json()).status === "applied");
  await waitForCategory("confirmed");
  await page.waitForFunction(() => {
    const slot = document.querySelector("form.operation .operation-answer");
    return slot && slot.getAttribute("data-reread-applied") === "true";
  }, null, { timeout: 20000 });
  report.first = await answerState();
  report.firstRowText = await page.locator("[data-screen-rows] tr.selected").textContent();
  check("success is shown as confirmed, not refused", report.first.category === "confirmed");
  check("success keeps the applied-confirmed write state", report.first.write === "applied-confirmed");
  check("success has no resend action", report.first.action === "none" && report.first.resend === "never" &&
    report.first.resendAllowed === "false");
  check("success does not invent a lookup entry", report.first.lookupUnavailable === "false");
  check("success refuses resend in the form", report.first.disabled === true);
  check("the successful separate reread applied the row display without repositioning",
    report.first.rereadApplied === "true" &&
    report.firstRowText.includes("25"));
  const rereadBody = JSON.parse(await form.getAttribute("data-body"));
  check("the successful separate reread replaced the displayed version and mutable value",
    rereadBody.expectedVersion === "4" && rereadBody.expected && rereadBody.expected.unit_price === "25");
  check("one POST reached the generated route", report.postCount === 1 &&
    report.postUrls[0] === new URL(await form.getAttribute("action"), input.url).pathname);

  // Reload after the shown result is a GET of the screen. It must not POST.
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForSelector("form.operation");
  report.reload = { postCount: report.postCount, url: page.url() };
  check("browser reload did not REPOST the operation", report.postCount === 1);
  check("reload is a GET of the current screen", new URL(page.url()).pathname === "/");
  check("reload reads the row again and shows the new version",
    JSON.parse(await page.locator("form.operation").getAttribute("data-body")).expectedVersion === "4");

  // Back leaves the screen; forward returns to it. Neither navigation POSTs.
  await page.goBack({ waitUntil: "domcontentloaded" });
  check("Back reached the previous GET page", new URL(page.url()).pathname === "/healthz");
  check("browser Back did not REPOST the operation", report.postCount === 1);
  await page.goForward({ waitUntil: "domcontentloaded" });
  check("Forward returned to the generated screen", new URL(page.url()).pathname === "/");
  check("browser Forward did not REPOST the operation", report.postCount === 1);
  await page.waitForSelector("form.operation");

  // A confirmed write plus a failed SEPARATE read is its own class. Block only
  // the page GET that the screen performs after the applied answer; the POST
  // itself still reaches the generated route and the Host.
  await page.route(input.url, (route) => route.fulfill({
    status: 503,
    contentType: "text/plain; charset=utf-8",
    body: "the separate screen read failed",
  }));
  await fillUnitPrice("26");
  await Promise.all([
    page.waitForResponse((response) => response.request().method() === "POST"),
    page.locator('form.operation button[type="submit"]').click(),
  ]);
  await waitForCategory("confirmed-reread-failed");
  report.rereadFailure = await answerState();
  check("confirmed write with a failed re-read is its own class",
    report.rereadFailure.category === "confirmed-reread-failed" &&
    report.rereadFailure.write === "applied-confirmed" &&
    report.rereadFailure.rereadFailed === "true");
  check("confirmed write with a failed re-read only asks for a read",
    report.rereadFailure.action === "reread-list" && report.rereadFailure.resend === "never");
  check("the second explicit operation was the only new POST", report.postCount === 2);
  await page.unroute(input.url);
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForSelector("form.operation");
  check("reload after the failed re-read still did not POST", report.postCount === 2);

  // A lost POST connection is unknown, not a denial and not a confirmed write.
  // Once the response is unknown the same operation must not be sent again.
  const operationPath = await page.locator("form.operation").getAttribute("action");
  await page.route((url) => new URL(url).pathname === operationPath,
    (route) => route.abort("failed"));
  await fillUnitPrice("27");
  await page.locator('form.operation button[type="submit"]').click();
  await waitForCategory("outcome-unknown");
  report.unknown = await answerState();
  check("a lost POST answer is outcome-unknown", report.unknown.category === "outcome-unknown" &&
    report.unknown.write === "unknown");
  check("unknown offers no lookup entry and no resend", report.unknown.action === "lookup-unavailable" &&
    report.unknown.lookupUnavailable === "true" && report.unknown.resend === "never" &&
    report.unknown.resendAllowed === "false");
  check("unknown disables the form's resend control", report.unknown.disabled === true);
  check("the failed POST reached the generated route", report.postCount === 3);
  await page.evaluate(() => {
    const form = document.querySelector("form.operation");
    form.requestSubmit();
  });
  await page.waitForTimeout(300);
  check("a second submit of the unknown operation sent no request", report.postCount === 3);
  report.unknown.afterResubmitAttempt = { postCount: report.postCount };
  await page.unroute((url) => new URL(url).pathname === operationPath);
  // The failed answer stays unknown. A browser refresh is a GET of the screen,
  // not a resubmission of the fetch POST and not a native resend prompt. The
  // fresh form must still carry the stored version; the failed attempt wrote
  // nothing (its request was stopped before reaching the generated route).
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForSelector("form.operation");
  report.unknownReload = {
    postCount: report.postCount,
    url: page.url(),
    expectedVersion: JSON.parse(await page.locator("form.operation").getAttribute("data-body")).expectedVersion,
  };
  check("refresh after an unknown result is a GET and does not resend the POST",
    report.unknownReload.postCount === 3 && new URL(report.unknownReload.url).pathname === "/");
  check("refresh after an unknown result reads the unchanged stored version",
    report.unknownReload.expectedVersion === "5");

  // Same-key, out-of-order completions: the later-started operation is the
  // current display; an older-started answer arriving later is stale and does
  // not overwrite it. Exercise the exact generated state transition.
  report.outOfOrder = await page.evaluate(() => {
    screenOperationState.seq = 0;
    screenOperationState.pending = {};
    screenOperationState.appliedSeq = {};
    screenOperationState.completed = {};
    const makeForm = (id) => {
      const form = document.createElement("form");
      form.setAttribute("data-operation-id", id);
      const slot = document.createElement("div");
      slot.className = "operation-answer";
      form.appendChild(slot);
      const button = document.createElement("button");
      button.type = "submit";
      form.appendChild(button);
      document.body.appendChild(form);
      return form;
    };
    const first = makeForm("op-first");
    const second = makeForm("op-second");
    screenOperationState.pending["op-first"] = { seq: 1, target: "same-key" };
    screenOperationState.pending["op-second"] = { seq: 2, target: "same-key" };
    screenOperationAccept(second, "op-second", 2, "same-key", { status: "applied" }, false, false);
    screenOperationAccept(first, "op-first", 1, "same-key", { status: "applied" }, false, false);
    return {
      firstStale: first.querySelector(".operation-answer").getAttribute("data-stale"),
      secondStale: second.querySelector(".operation-answer").getAttribute("data-stale"),
      appliedSeq: screenOperationState.appliedSeq["same-key"],
      firstCategory: first.querySelector(".operation-answer").getAttribute("data-category"),
      secondCategory: second.querySelector(".operation-answer").getAttribute("data-category"),
    };
  });
  check("same-key older response is marked stale and does not become the current display",
    report.outOfOrder.firstStale === "true" && report.outOfOrder.secondStale === "false" &&
    report.outOfOrder.appliedSeq === 2);
  check("the stale response was still classified, not made successful",
    report.outOfOrder.firstCategory === "confirmed" && report.outOfOrder.secondCategory === "confirmed");

  await page.waitForTimeout(250);
  check("no cross-origin request or page error occurred", report.pageErrors.length === 0);
  check("no unexpected POST path was used",
    report.postUrls.every((p) => p === new URL(operationPath, input.url).pathname));

  process.stdout.write(JSON.stringify(report));
} catch (error) {
  report.failure = String(error && error.stack ? error.stack : error);
  process.stdout.write(JSON.stringify(report));
  process.exitCode = 1;
} finally {
  await browser.close();
}
