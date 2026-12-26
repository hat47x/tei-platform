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
  const oldSource = await form.getAttribute("data-recovery");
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
  const reply = await receive();
  assert.equal(reply.attempt, attempt);
  // The regenerated app is served at a new loopback address: same cookies and
  // session headers (port-agnostic), and the old origin's localStorage is
  // carried over explicitly because localStorage is per origin.
  const nextUrl = new URL(reply.url);
  nextUrl.search = url.search;

  // The Go test has generated the app again from the changed sources and put
  // it at the same address. A new tab shares the origin's localStorage (the
  // old generation's hint) but has no sessionStorage. Its HTML must come from
  // the regenerated binary: the source hash is different.
  const savedLocal = await page.evaluate(() => Object.fromEntries(Object.keys(localStorage).map(k => [k, localStorage.getItem(k)])));
  const context2 = await browser.newContext({ extraHTTPHeaders: input.headers });
  await context2.addCookies(Object.entries(input.cookies).map(([name, value]) => ({ name, value, url: nextUrl.origin })));
  await context2.addInitScript(({ origin, entries }) => {
    if (location.origin === origin) {
      for (const [k, v] of Object.entries(entries)) localStorage.setItem(k, v);
    }
  }, { origin: nextUrl.origin, entries: savedLocal });
  const tab = await context2.newPage();
  const freshPosts = [];
  tab.on("pageerror", error => errors.push(error.message));
  tab.on("request", request => {
    if (request.method() === "POST" && new URL(request.url()).origin === nextUrl.origin) freshPosts.push(new URL(request.url()).pathname);
  });
  const cdp = await context2.newCDPSession(tab);
  await cdp.send("Network.setCacheDisabled", { cacheDisabled: true });
  await tab.goto(nextUrl.href + "&dsh07regenerated=" + Date.now(), { waitUntil: "domcontentloaded" });
  const fresh = tab.locator("form.operation");
  console.error("regeneration location", await tab.url());
  console.error("regeneration chrome", await fresh.getAttribute("data-recovery"), oldSource,
    await tab.evaluate(async () => (await fetch(location.href, { cache: "no-store" })).text().then(t => (t.match(/data-recovery="([0-9a-f]+)"/) || [])[1])));
  assert.notEqual(await fresh.getAttribute("data-recovery"), oldSource);
  assert.equal(await tab.evaluate(id => JSON.stringify(localStorage).includes(id), attempt), true);
  assert.equal(await tab.locator("button.operation-lookup").count(), 0);
  assert.equal(await tab.locator("button.operation-release").count(), 0);
  assert.equal(await fresh.locator('button[type="submit"]').isDisabled(), false);
  assert.equal(await fresh.locator('input[name="unit_price"]').inputValue(), "110");
  assert.equal(JSON.parse(await fresh.getAttribute("data-body")).expectedVersion, "13");
  await step("reloaded");

  const discovered = await tab.evaluate(async ({ route }) => {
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

  const looked = await tab.evaluate(async ({ route, attempt }) => {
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
  assert.deepEqual(freshPosts, [input.route + "/result", input.route + "/result"]);
  await step("looked");

  // The old generation's hint is still in localStorage but neither showed nor
  // blocked the fresh operation. Only this explicit click may save again.
  await fresh.locator('input[name="unit_price"]').fill("120");
  const [saved] = await Promise.all([
    tab.waitForResponse(r => r.url() === nextUrl.origin + input.route && r.request().method() === "POST"),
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
