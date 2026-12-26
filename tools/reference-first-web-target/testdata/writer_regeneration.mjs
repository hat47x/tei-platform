// DSH-07 1530: the screen is really generated again after a saved answer was
// lost. The same browser stays at the same origin. Its old-generation hint,
// the new Host's list and a resume lookup must not send the save again, and
// the later explicit save must be a new attempt over the freshly read version.
import assert from "node:assert/strict";
import path from "node:path";
import { createInterface } from "node:readline";
import { pathToFileURL } from "node:url";

const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]();
const receive = async () => JSON.parse((await lines.next()).value);
const input = await receive();
const root = process.env.TEI_PLAYWRIGHT_ROOT;
const executablePath = process.env.TEI_BROWSER_BINARY;
if (!root || !executablePath) throw Error("Set TEI_PLAYWRIGHT_ROOT and TEI_BROWSER_BINARY");
const entry = path.join(root, "node_modules", "playwright-core", "index.mjs");
const { chromium } = await import(pathToFileURL(entry).href);
const browser = await chromium.launch({ executablePath, headless: true, args: ["--no-sandbox", "--disable-dev-shm-usage"] });
try {
  const context = await browser.newContext({ extraHTTPHeaders: input.headers });
  const url = new URL(input.url);
  url.searchParams.set("order_id", "1001");
  url.searchParams.set("selected", JSON.stringify({ "sales.order_line.order_line_id": "3" }));
  await context.addCookies(Object.entries(input.cookies).map(([name, value]) => ({ name, value, url: url.origin })));
  const page = await context.newPage();
  page.setDefaultTimeout(20000);
  const errors = [], posts = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("request", request => {
    if (request.method() === "POST" && new URL(request.url()).origin === url.origin) posts.push(new URL(request.url()).pathname);
  });
  const step = async phase => {
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({ phase }));
    assert.equal(await receive(), phase);
  };
  await page.goto(url.href);
  const form = page.locator("form.operation");
  assert.equal(await form.locator('input[name="unit_price"]').inputValue(), "100");
  assert.equal(JSON.parse(await form.getAttribute("data-body")).expectedVersion, "12");
  posts.length = 0;
  await form.locator('input[name="unit_price"]').fill("110");
  const [saveRequest] = await Promise.all([
    page.waitForRequest(r => r.url() === url.origin + input.route && r.method() === "POST"),
    form.locator('button[type="submit"]').click(),
  ]);
  const attempt = saveRequest.headers()["x-tei-attempt"];
  assert.match(attempt, /^[0-9a-f]{32}$/);
  // The Host commits this save, but the Go relay drops the answer.
  await form.locator('.operation-answer[data-write="unknown"]').waitFor();
  assert.equal(await page.evaluate(id => JSON.stringify(localStorage).includes(id), attempt), true);
  console.log(JSON.stringify({ phase: "lost", attempt }));
  assert.equal((await receive()).attempt, attempt);

  // The Go test has generated the app again from the changed sources and put
  // it at the same address. The tab, its sessionStorage and localStorage stay.
  await page.reload();
  await page.locator('.operation-answer[data-source-changed="true"]').waitFor();
  assert.equal(await page.evaluate(id => JSON.stringify(localStorage).includes(id), attempt), true);
  assert.equal(await page.locator("button.operation-lookup").count(), 0);
  assert.equal(await page.locator("button.operation-release").count(), 0);
  assert.equal(await page.locator('form.operation button[type="submit"]').isDisabled(), true);
  posts.length = 0;
  await step("reloaded");

  const discovered = await page.evaluate(async ({ route }) => {
    const r = await fetch(route + "/result", {
      method: "POST", credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Tei-Lookup": "1" },
      body: JSON.stringify({ pending: true }),
    });
    return { status: r.status, body: await r.json() };
  }, { route: input.route });
  assert.equal(discovered.status, 200);
  assert.equal(discovered.body.status, "pending");
  assert.deepEqual(discovered.body.attempts, []);
  await step("listed");

  const looked = await page.evaluate(async ({ route, attempt }) => {
    const r = await fetch(route + "/result", {
      method: "POST", credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Tei-Lookup": "1", "X-Tei-Attempt": attempt },
      body: JSON.stringify({ resume: true }),
    });
    return { status: r.status, body: await r.json() };
  }, { route: input.route, attempt });
  assert.equal(looked.body.code, "LOOKUP_NOT_RECORDED");
  assert.equal(looked.body.status, "unknown");
  assert.ok(looked.status >= 400);
  assert.deepEqual(posts, [input.route + "/result", input.route + "/result"]);
  await step("looked");

  // A new tab has no sessionStorage. The old generation's hint is still in
  // localStorage but must neither show nor block the fresh operation.
  const tab = await context.newPage();
  tab.on("pageerror", error => errors.push(error.message));
  await tab.goto(url.href);
  const fresh = tab.locator("form.operation");
  assert.equal(await fresh.locator('input[name="unit_price"]').inputValue(), "110");
  assert.equal(JSON.parse(await fresh.getAttribute("data-body")).expectedVersion, "13");
  assert.equal(await fresh.locator('button[type="submit"]').isDisabled(), false);
  await fresh.locator('input[name="unit_price"]').fill("120");
  const [saved] = await Promise.all([
    tab.waitForResponse(r => r.url() === url.origin + input.route && r.request().method() === "POST"),
    fresh.locator('button[type="submit"]').click(),
  ]);
  assert.equal(saved.status(), 200);
  assert.notEqual(saved.request().headers()["x-tei-attempt"], attempt);
  await fresh.locator('.operation-answer[data-category="confirmed"][data-reread-applied="true"][data-acknowledged="true"]').waitFor();
  await step("saved");
} catch (error) {
  console.error("writer regeneration browser failure", error);
  throw error;
} finally {
  await browser.close();
}
