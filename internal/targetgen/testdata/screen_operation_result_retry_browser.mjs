// Real-browser observation of one operation submit when the browser transport,
// not the page script, retries the POST after the first attempt committed.
// The Go test owns the upstream Host, database, and the dropping HTTP hop.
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
const report = { checks: [], pageErrors: [], jsPostCalls: 0, browserPostRequests: 0, result: null };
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
  if (request.method() === "POST") report.browserPostRequests += 1;
});

try {
  const origin = new URL(input.url).origin;
  await page.goto(origin + "/healthz", { waitUntil: "domcontentloaded" });
  await page.goto(input.url, { waitUntil: "domcontentloaded" });
  const form = page.locator("form.operation");
  check("one visible operation form", await form.count() === 1);
  const bodyBefore = JSON.parse(await form.getAttribute("data-body"));
  check("the displayed row is the expected version", bodyBefore.expectedVersion === "3");
  check("the displayed mutable value is the expected one", bodyBefore.expected?.unit_price === "5");

  // Count calls the page script makes, separately from requests Chromium's
  // transport sends. One submit click must produce one POST fetch, not two.
  await page.evaluate(() => {
    window.__screenOperationPostFetches = 0;
    const original = window.fetch;
    window.fetch = function (resource, init) {
      if (String((init && init.method) || "GET").toUpperCase() === "POST") {
        window.__screenOperationPostFetches += 1;
      }
      return original.apply(this, arguments);
    };
  });

  await page.locator('form.operation input[name="unit_price"]').fill("42");
  await form.locator('button[type="submit"]').click();
  await page.waitForFunction(() => {
    const slot = document.querySelector("form.operation .operation-answer");
    return slot && slot.getAttribute("data-category");
  }, null, { timeout: 20000 });
  report.jsPostCalls = await page.evaluate(() => window.__screenOperationPostFetches);
  report.result = await page.evaluate(() => {
    const slot = document.querySelector("form.operation .operation-answer");
    const button = document.querySelector("form.operation button[type=submit]");
    return {
      category: slot.getAttribute("data-category"),
      write: slot.getAttribute("data-write"),
      action: slot.getAttribute("data-action"),
      resend: slot.getAttribute("data-resend"),
      resendAllowed: slot.getAttribute("data-resend-allowed"),
      lookupUnavailable: slot.getAttribute("data-lookup-unavailable"),
      text: slot.textContent,
      disabled: button ? button.disabled : null,
    };
  });

  check("the page script submitted the operation once", report.jsPostCalls === 1);
  check("the retry's answer keeps its conservative result class",
    report.result.category === input.expectedCategory && report.result.write === input.expectedWrite);
  check("a refusal after the first attempt committed is not shown as no-write confirmed",
    report.result.write !== "not-applied-confirmed" &&
    report.result.category !== "confirmed" &&
    report.result.category !== "confirmed-reread-failed" &&
    !report.result.text.includes("書込み無しが確認済み"));
  check("the retried refusal is not offered as a resend",
    report.result.resendAllowed === "false" && report.result.resend === "never" &&
    report.result.disabled === true);
  const postsBeforeReload = report.browserPostRequests;
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForSelector("form.operation");
  report.afterReload = {
    browserPostRequests: report.browserPostRequests,
    path: new URL(page.url()).pathname,
    expectedVersion: JSON.parse(await page.locator("form.operation").getAttribute("data-body")).expectedVersion,
  };
  check("refresh after an unknown or rejected auto-retry answer is a GET and never resends the POST",
    report.afterReload.browserPostRequests === postsBeforeReload &&
    report.afterReload.path === "/" && report.afterReload.expectedVersion === "4");
  check("no page error occurred", report.pageErrors.length === 0);

  process.stdout.write(JSON.stringify(report));
} catch (error) {
  report.failure = String(error && error.stack ? error.stack : error);
  process.stdout.write(JSON.stringify(report));
  process.exitCode = 1;
} finally {
  await browser.close();
}
