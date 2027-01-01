// CI-only browser adapter for the first-change guide's shipped HTML form.
// Use the already pinned playwright-core from a runner-temporary directory.
// This does not replace the real Web process, its PostgreSQL read, or the
// independent Expected checked by the calling Go test.
import { access } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

const [address, row, chromePath, playwrightRoot] = process.argv.slice(2);
if (!/^127\.0\.0\.1:[0-9]{1,5}$/.test(address ?? "") || !/^[01]$/.test(row ?? "") ||
    !path.isAbsolute(chromePath ?? "") || !path.isAbsolute(playwrightRoot ?? "")) {
  throw new Error("expected loopback address, selected row, absolute Chrome path and playwright root");
}

const playwrightEntrypoint = path.join(playwrightRoot, "node_modules", "playwright-core", "index.mjs");
await access(playwrightEntrypoint); // missing tooling must fail, not fall back to bootstrap HTML
const { chromium } = await import(pathToFileURL(playwrightEntrypoint).href);
const base = `http://${address}`;
const browser = await chromium.launch({
  executablePath: chromePath,
  headless: true,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});

try {
  const page = await browser.newPage();
  const crossOrigin = new Set();
  const postRequests = [];
  const pageErrors = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  page.on("request", (request) => {
    if (new URL(request.url()).origin !== base) crossOrigin.add(new URL(request.url()).origin);
    if (request.method() === "POST") postRequests.push(request);
  });
  // Record any unexpected origin, but also block it before sending. This
  // page carries a credential fixture; detection after the request is too late.
  await page.route("**/*", (route) => {
    const origin = new URL(route.request().url()).origin;
    if (origin !== base) {
      crossOrigin.add(origin);
      return route.abort("blockedbyclient");
    }
    return route.continue();
  });

  const response = await page.goto(`${base}/custom-submit`, { waitUntil: "domcontentloaded" });
  if (!response || response.status() !== 200) throw new Error("the shipped GET form was not served");
  const form = page.locator('form[method="post"][action="/custom-submit"]');
  if (await form.count() !== 1) throw new Error("the shipped form is missing or ambiguous");

  // The test must exercise the actual user-visible fields, not a helper page
  // containing hidden inputs or a JavaScript-generated POST.
  for (const name of ["loginId", "credential", "from", "row"]) {
    const field = form.locator(`input[name="${name}"]`);
    if (await field.count() !== 1 || await field.getAttribute("required") === null) {
      throw new Error("the shipped visible input is missing, repeated or not required");
    }
  }
  if (await form.locator('input[name="credential"]').getAttribute("type") !== "password" ||
      await page.locator("#read-result").count() !== 0) {
    throw new Error("the unsubmitted GET form already has a result or lacks a password field");
  }
  // The published first-change guide starts browsing on September 1. Check
  // the value a real browser displays before the test explicitly fills it.
  if (await form.locator('input[name="from"]').inputValue() !== "2026-09-01T00:00:00Z") {
    throw new Error("the shipped form's initial Browse from differs from the first-change guide");
  }
  await form.locator('input[name="loginId"]').fill("legacy-order-editor");
  await form.locator('input[name="credential"]').fill("editor-secret");
  await form.locator('input[name="from"]').fill("2026-09-01T00:00:00Z");
  await form.locator('input[name="row"]').fill(row);
  const submit = form.locator('button[type="submit"]');
  if (await submit.count() !== 1) throw new Error("the shipped Submit button is missing");
  const [posted] = await Promise.all([
    page.waitForNavigation({ waitUntil: "domcontentloaded" }),
    submit.click(),
  ]);
  if (!posted || posted.status() !== 200) throw new Error("the submitted shipped form was rejected");
  if (!/(?:^|,)\s*no-store\b/i.test(posted.headers()["cache-control"] ?? "")) {
    throw new Error("the GET result receipt did not carry Cache-Control: no-store");
  }
  const resultUrl = page.url();
  const resultPath = new URL(resultUrl).pathname;
  if (!/^\/custom-submit\/result\/[A-Za-z0-9_-]+$/.test(resultPath) ||
      new URL(resultUrl).search !== "") {
    throw new Error("the shipped form's POST did not land on a GET-only display receipt");
  }
  await page.locator("#read-result").waitFor({ state: "attached" });
  if (postRequests.length !== 1 || postRequests[0].url() !== `${base}/custom-submit` ||
      crossOrigin.size !== 0 || pageErrors.length !== 0) {
    throw new Error("the shipped form made an unexpected request or failed in the browser");
  }
  const fields = new URLSearchParams(postRequests[0].postData() ?? "");
  const names = [...fields.keys()].sort();
  if (JSON.stringify(names) !== JSON.stringify(["credential", "from", "loginId", "row"]) ||
      fields.get("loginId") !== "legacy-order-editor" ||
      fields.get("credential") !== "editor-secret" ||
      fields.get("from") !== "2026-09-01T00:00:00Z" ||
      fields.get("row") !== row) {
    throw new Error("the shipped form did not POST the four selected visible fields");
  }
  const dom = await page.content();
  if (!dom.includes('id="order-lines"') || !dom.includes('id="read-identity"')) {
    throw new Error("the shipped form did not render the real order-line read");
  }

  // Reload the shown result page. After the POST's 303 this is a GET of the
  // display receipt: it must redraw the same result and must not POST again.
  const reloaded = await page.reload({ waitUntil: "domcontentloaded" });
  if (!reloaded || reloaded.status() !== 200 || page.url() !== resultUrl) {
    throw new Error("reloading the GET result receipt did not return the same page");
  }
  if (!/(?:^|,)\s*no-store\b/i.test(reloaded.headers()["cache-control"] ?? "")) {
    throw new Error("the reloaded GET result receipt did not carry Cache-Control: no-store");
  }
  const afterReload = await page.content();
  if (!afterReload.includes('id="order-lines"') || !afterReload.includes('id="read-identity"') ||
      !afterReload.includes('id="reread-link"')) {
    throw new Error("the reloaded GET receipt lost the result or its read-only link");
  }
  if (postRequests.length !== 1) {
    throw new Error("browser reload of the result page REPOSTED the command");
  }

  // Back goes to the original GET form page; forward returns to the GET
  // receipt. Neither navigation may POST the command again.
  await page.goBack({ waitUntil: "domcontentloaded" });
  if (new URL(page.url()).pathname !== "/custom-submit" ||
      await page.locator('form[method="post"][action="/custom-submit"]').count() !== 1) {
    throw new Error("Back from the result did not return to the GET-only form page");
  }
  if (postRequests.length !== 1) {
    throw new Error("browser Back after the result REPOSTED the command");
  }
  const forwarded = await page.goForward({ waitUntil: "domcontentloaded" });
  if (page.url() !== resultUrl || await page.locator("#read-result").count() !== 1 ||
      !forwarded || forwarded.status() !== 200 ||
      !/(?:^|,)\s*no-store\b/i.test(forwarded.headers()["cache-control"] ?? "")) {
    throw new Error("Forward to the result page did not return to the GET display receipt");
  }
  if (postRequests.length !== 1) {
    throw new Error("browser Forward to the result REPOSTED the command");
  }

  // The only re-read link is the existing GET-only diagnostic read slice.
  const reread = page.locator("#reread-link a");
  if (await reread.count() !== 1) throw new Error("the result page has no existing GET read link");
  const rereadHref = await reread.getAttribute("href");
  if (!rereadHref || !rereadHref.startsWith("/scenario/read?")) {
    throw new Error("the result page re-read link is not the existing GET read route");
  }
  const [readPage] = await Promise.all([
    page.waitForNavigation({ waitUntil: "domcontentloaded" }),
    reread.click(),
  ]);
  if (!readPage || readPage.status() !== 200 ||
      new URL(page.url()).pathname !== "/scenario/read") {
    throw new Error("the existing GET read route did not answer the re-read link");
  }
  if (postRequests.length !== 1) {
    throw new Error("following the GET re-read link REPOSTED the command");
  }
  await page.goBack({ waitUntil: "domcontentloaded" });
  if (page.url() !== resultUrl || await page.locator("#read-result").count() !== 1) {
    throw new Error("Back from the re-read did not return to the GET result receipt");
  }
  const finalDom = await page.content();
  // A receipt that is unknown, expired or lost on restart is a 404 with the
  // same no-store rule. It shows neither a result nor a form that could make
  // the browser send the command again.
  const unknown = await page.goto(`${base}/custom-submit/result/not-a-receipt`, { waitUntil: "domcontentloaded" });
  if (!unknown || unknown.status() !== 404 ||
      !/(?:^|,)\s*no-store\b/i.test(unknown.headers()["cache-control"] ?? "")) {
    throw new Error("an unknown GET receipt was not a no-store 404");
  }
  const unknownDom = await page.content();
  if (unknownDom.includes('id="read-result"') || unknownDom.includes('id="result-notice"') ||
      unknownDom.includes('<form method="post" action="/custom-submit"')) {
    throw new Error("an unknown GET receipt showed a result or offered the form again");
  }
  if (postRequests.length !== 1 || crossOrigin.size !== 0 || pageErrors.length !== 0) {
    throw new Error("reload/back/re-read made an unexpected request or failed in the browser");
  }
  process.stdout.write(finalDom);
} finally {
  await browser.close();
}
