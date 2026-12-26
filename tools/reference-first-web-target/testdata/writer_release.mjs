// The Go test owns the relay, the Hosts and both DB observers. It delays the
// first copy of a save and lets the second one be refused, as a repeated POST
// can. Only explicit clicks on the generated form send requests.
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
  page.setDefaultTimeout(10000);
  const errors = [], posts = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("request", request => {
    if (request.method() === "POST") posts.push(new URL(request.url()).pathname);
  });
  const form = page.locator("form.operation");
  const price = form.locator('input[name="unit_price"]');
  const save = form.locator('button[type="submit"]');
  const lookup = form.locator("button.operation-lookup");
  const release = form.locator("button.operation-release");
  const next = form.locator(".operation-result-next");
  const click = async (button, route) => {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.url() === url.origin + route && r.request().method() === "POST"),
      button.click(),
    ]);
    return response;
  };
  const step = async phase => {
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({ phase }));
    assert.equal(await receive(), phase);
  };
  const shows = async (value, version) => {
    assert.equal(await price.inputValue(), value);
    assert.equal(JSON.parse(await form.getAttribute("data-body")).expectedVersion, version);
  };
  await page.goto(url.href);
  for (const c of input.cases) {
    await shows(c.from, c.version);
    await step(c.name + " ready");
    posts.length = 0;
    await price.fill(c.old);
    const refused = await click(save, input.route);
    const attempt = refused.request().headers()["x-tei-attempt"];
    assert.match(attempt, /^[0-9a-f]{32}$/);
    const answer = await refused.json();
    assert.equal(answer.status, c.answer ?? "rejected");
    if (c.answer) assert.equal(answer.code, "COMMAND_EFFECT_UNKNOWN");
    await form.locator(`.operation-answer[data-write="${c.answer ?? "not-established"}"]`).waitFor();
    assert.equal(await save.isDisabled(), true);
    assert.equal(await release.count(), 0);
    await step(c.name + " refused");
    const looked = await click(lookup, input.route + "/result");
    assert.equal(looked.request().headers()["x-tei-attempt"], attempt);
    assert.equal((await looked.json()).code, c.lookup);
    if (c.lookup === "LOOKUP_CONFIRMED") {
      await form.locator('.operation-answer[data-category="confirmed"][data-reread-applied="true"][data-acknowledged="true"]').waitFor();
      assert.equal(await release.count(), 0);
      await step(c.name + " looked");
      await page.reload();
      await shows(c.old, c.shownVersion);
      assert.equal(await lookup.count(), 0);
      // The lookup that confirmed the save, then the notice that it was seen.
      assert.deepEqual(posts, [input.route, input.route + "/result", input.route + "/result"]);
      continue;
    }
    if (c.answer) {
      await form.locator('[data-lookup-failed="true"]').waitFor();
      for (const reload of [true, false]) {
        assert.equal(await release.count(), 0);
        assert.equal(await save.isDisabled(), true);
        assert.equal(await lookup.count(), 1);
        if (reload) await page.reload();
      }
      assert.deepEqual(posts, [input.route, input.route + "/result"]);
      await step(c.name + " looked");
      // Stand in for a regenerated screen: the kept attempt names an earlier
      // source revision. This page can only say so; a new tab can go on.
      await page.evaluate(() => {
        const key = Object.keys(sessionStorage).find(k => k.includes("tei.pending.v1"));
        const kept = JSON.parse(sessionStorage.getItem(key));
        kept.source = "0".repeat(64);
        const hint = "tei.resume.v1." + kept.attempt;
        localStorage.setItem(hint, JSON.stringify({ ...JSON.parse(localStorage.getItem(hint)), source: kept.source }));
        sessionStorage.setItem(key, JSON.stringify(kept));
      });
      await page.reload();
      await form.locator('.operation-answer[data-source-changed="true"]').waitFor();
      assert.match(await next.textContent(), /新しいタブ/);
      assert.equal(await lookup.count() + await release.count(), 0);
      assert.equal(await save.isDisabled(), true);
      const tab = await context.newPage();
      tab.on("pageerror", error => errors.push(error.message));
      await tab.goto(url.href);
      const fresh = tab.locator("form.operation");
      assert.equal(await fresh.locator('input[name="unit_price"]').inputValue(), c.from);
      await fresh.locator('input[name="unit_price"]').fill(c.next);
      await fresh.locator('button[type="submit"]').click();
      await fresh.locator('.operation-answer[data-category="confirmed"][data-reread-applied="true"][data-acknowledged="true"]').waitFor();
      assert.deepEqual(posts, [input.route, input.route + "/result"]);
      await step(c.name + " new tab saved");
      continue;
    }
    await release.waitFor();
    assert.match(await next.textContent(), /この後に反映されることもあります/);
    // The offer survives a reload, and the refused input is not put back.
    await page.reload();
    await release.waitFor();
    assert.equal(await save.isDisabled(), true);
    await step(c.name + " looked");
    await Promise.all([page.waitForEvent("load"), release.click()]);
    await shows(c.shown, c.shownVersion);
    assert.equal(await save.isDisabled(), false);
    assert.equal(await lookup.count(), 0);
    assert.equal(await release.count(), 0);
    assert.equal(await page.evaluate(id => JSON.stringify(localStorage).includes(id), attempt), false);
    // Neither the lookup nor giving up claims that the old save was applied.
    assert.equal(await form.locator('.operation-answer[data-category="confirmed"]').count(), 0);
    assert.deepEqual(posts, [input.route, input.route + "/result"]);
    await step(c.name + " released");
    if (c.discover) {
      // A held first copy arrives after the release. The Host's pending list
      // must show it, and acknowledging through the list must clear only it.
      const discover = async () => {
        const response = await click(page.locator("button.operation-discover"), input.route + "/result");
        assert.equal(response.request().headers()["x-tei-lookup"], "1");
        assert.deepEqual(response.request().postDataJSON(), { pending: true });
        assert.equal(response.status(), 200);
        const payload = await response.json();
        assert.equal(payload.status, "pending");
        return payload.attempts;
      };
      const listed = await discover();
      assert.equal(listed.length, 2);
      assert.ok(listed.includes(attempt));
      const panel = page.locator("[data-recovery-list]");
      const slots = panel.locator(".recovery-entries .operation-answer");
      let own = -1;
      for (let i = 0; i < await slots.count(); i++) {
        if ((await slots.nth(i).textContent()).includes(attempt.slice(-8))) { own = i; }
      }
      assert.notEqual(own, -1);
      const ownButton = panel.locator(".recovery-entries button.operation-lookup").nth(own);
      await step(c.name + " listed");
      const [ack, confirmed] = await Promise.all([
        page.waitForResponse(r => r.url() === url.origin + input.route + "/result" && r.request().postDataJSON()?.acknowledge === true),
        click(ownButton, input.route + "/result"),
      ]);
      assert.equal(confirmed.request().headers()["x-tei-attempt"], attempt);
      assert.equal(confirmed.status(), 200);
      assert.equal((await confirmed.json()).code, "LOOKUP_CONFIRMED");
      assert.equal(ack.request().headers()["x-tei-attempt"], attempt);
      assert.equal(ack.status(), 200);
      assert.equal((await ack.json()).status, "acknowledged");
      await panel.locator('.operation-answer[data-category="confirmed"][data-acknowledged="true"]').waitFor();
      await step(c.name + " acknowledged");
      const remaining = await discover();
      assert.equal(remaining.length, 1);
      assert.ok(!remaining.includes(attempt));
      assert.deepEqual(posts, [input.route, ...Array(5).fill(input.route + "/result")]);
      await step(c.name + " cleared");
      await page.reload();
      continue;
    }
    await price.fill(c.next);
    const saved = await click(save, input.route);
    assert.equal(saved.status(), 200);
    assert.notEqual(saved.request().headers()["x-tei-attempt"], attempt);
    assert.deepEqual(saved.request().postDataJSON(), { order_line_id: "3", unit_price: c.next, expected: { unit_price: c.shown }, expectedVersion: c.shownVersion });
    await form.locator('.operation-answer[data-category="confirmed"][data-reread-applied="true"][data-acknowledged="true"]').waitFor();
    await step(c.name + " saved");
    await page.reload();
  }
} catch (error) {
  console.error("writer release browser failure", error);
  throw error;
} finally {
  await browser.close();
}
