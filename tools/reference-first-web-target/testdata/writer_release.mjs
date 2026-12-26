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
  const attempts = {};
  await page.goto(url.href);
  for (const c of input.cases) {
    await shows(c.from, c.version);
    await step(c.name + " ready");
    posts.length = 0;
    await price.fill(c.old);
    const refused = await click(save, input.route);
    const attempt = refused.request().headers()["x-tei-attempt"];
    assert.match(attempt, /^[0-9a-f]{32}$/);
    attempts[c.name] = attempt;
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
      // The application at this address has been generated again from changed
      // sources. The page still open can ask, and gives nothing up on the answer.
      assert.equal((await (await click(lookup, input.route + "/result")).json()).code, "LOOKUP_NOT_RECORDED");
      await form.locator("button.operation-lookup:enabled").waitFor();
      assert.equal(await release.count(), 0);
      assert.equal(await save.isDisabled(), true);
      const source = await form.getAttribute("data-recovery");
      // Read again, it can only say so; a new tab can go on.
      await page.reload();
      assert.notEqual(await form.getAttribute("data-recovery"), source);
      await form.locator('.operation-answer[data-source-changed="true"]').waitFor();
      assert.match(await next.textContent(), /新しいタブ/);
      assert.equal(await lookup.count() + await release.count(), 0);
      assert.equal(await save.isDisabled(), true);
      const tab = await context.newPage();
      tab.on("pageerror", error => errors.push(error.message));
      await tab.goto(url.href);
      const fresh = tab.locator("form.operation");
      assert.equal(await fresh.locator('input[name="unit_price"]').inputValue(), c.from);
      const panel = tab.locator("[data-recovery-list]");
      const [listed] = await Promise.all([
        tab.waitForResponse(r => r.url() === url.origin + input.route + "/result"),
        panel.locator("button.operation-discover").click(),
      ]);
      assert.deepEqual((await listed.json()).attempts, []);
      await panel.locator("button.operation-discover:enabled").waitFor();
      assert.equal(await panel.locator("button.operation-lookup").count(), 0);
      assert.match(await panel.locator(".discovery-status").textContent(), /保存が行われなかったことを示すものではありません/);
      await fresh.locator('input[name="unit_price"]').fill(c.next);
      await fresh.locator('button[type="submit"]').click();
      await fresh.locator('.operation-answer[data-category="confirmed"][data-reread-applied="true"][data-acknowledged="true"]').waitFor();
      assert.deepEqual(posts, [input.route, input.route + "/result", input.route + "/result"]);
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
    if (c.unlisted) {
      // The first copy has been written by now. This tab gave the attempt up and
      // keeps nothing of it, so only the Host's list can still name the save.
      const panel = page.locator("[data-recovery-list]");
      const find = async () => {
        const response = await click(panel.locator("button.operation-discover"), input.route + "/result");
        assert.equal(response.status(), 200);
        await panel.locator("button.operation-discover:enabled").waitFor();
        return (await response.json()).attempts;
      };
      assert.deepEqual(await find(), [attempt, attempts[c.unlisted]]);
      assert.equal(await panel.locator('.operation-answer[data-category="outcome-unknown"]').count(), 2);
      assert.equal(await page.locator('.operation-answer[data-category="confirmed"]').count(), 0);
      await step(c.name + " listed");
      const [ack, confirmed] = await Promise.all([
        page.waitForResponse(r => r.request().method() === "POST" && r.request().postDataJSON()?.acknowledge === true),
        click(panel.locator("button.operation-lookup").first(), input.route + "/result"),
      ]);
      assert.equal(confirmed.request().headers()["x-tei-attempt"], attempt);
      assert.deepEqual(confirmed.request().postDataJSON(), { resume: true });
      assert.equal(confirmed.status(), 200);
      assert.equal((await confirmed.json()).code, "LOOKUP_CONFIRMED");
      assert.equal(ack.request().headers()["x-tei-attempt"], attempt);
      assert.equal((await ack.json()).status, "acknowledged");
      const shown = panel.locator('.operation-answer[data-category="confirmed"][data-acknowledged="true"]');
      await shown.waitFor();
      assert.ok((await shown.textContent()).includes(attempt.slice(-8)));
      await step(c.name + " confirmed");
      assert.deepEqual(await find(), [attempts[c.unlisted]]);
      assert.deepEqual(posts, [input.route, ...Array(5).fill(input.route + "/result")]);
      await page.reload();
      await shows(c.old, c.nextVersion);
      assert.equal(await save.isDisabled(), false);
      await step(c.name + " left the list");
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
