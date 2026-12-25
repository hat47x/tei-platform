import assert from "node:assert/strict";
import path from "node:path";
import { createInterface } from "node:readline";
import { pathToFileURL } from "node:url";
const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]();
const receive = async () => JSON.parse((await lines.next()).value);
const input = await receive();
const ask = async (Do, Text = "") => { console.log(JSON.stringify({ Do, Text })); return receive(); };
const say = (scene, step, value) => console.log(JSON.stringify({ Do: "say", Text: scene + " | " + step + " | " + JSON.stringify(value) }));
const { chromium } = await import(pathToFileURL(path.join(process.env.TEI_PLAYWRIGHT_ROOT, "node_modules/playwright-core/index.mjs")).href);
const browser = await chromium.launch({ executablePath: process.env.TEI_BROWSER_BINARY, headless: true, args: ["--no-sandbox", "--disable-dev-shm-usage"] });
const url = new URL(input.url);
url.searchParams.set("order_id", "1001");
url.searchParams.set("selected", JSON.stringify({ "sales.order_line.order_line_id": "3" }));
const errors = [];
let failed = 0;
async function scene(name, run) {
  await ask("reset");
  const context = await browser.newContext();
  const as = async who => {
    await context.clearCookies();
    await context.setExtraHTTPHeaders(input[who].headers);
    await context.addCookies(Object.entries(input[who].cookies).map(([n, value]) => ({ name: n, value, url: url.origin })));
  };
  const open = async () => {
    const page = await context.newPage();
    page.setDefaultTimeout(12000);
    page.on("pageerror", e => errors.push(name + ": " + e.message));
    await page.goto(url.href);
    const form = page.locator("form.operation");
    const button = c => form.locator("button." + c);
    const save = form.locator('button[type="submit"]');
    const click = async (b, route) => {
      const [r] = await Promise.all([page.waitForResponse(x => x.url() === url.origin + route && x.request().method() === "POST"), b.click()]);
      const a = await r.json().catch(() => ({}));
      await page.waitForTimeout(400);
      return { http: r.status(), code: a.code ?? "", sent: r.request().postDataJSON() };
    };
    return {
      page, form,
      look: async () => ({
        category: await form.locator(".operation-answer").getAttribute("data-category"),
        save: !(await save.isDisabled()), lookup: await button("operation-lookup").count(), release: await button("operation-release").count(),
      }),
      visible: () => form.locator('input:not([type="hidden"]),select,textarea').count(),
      body: async () => form.getAttribute("data-body"),
      reload: async () => { await page.reload(); await page.waitForTimeout(300); },
      save: () => click(save, input.route),
      saveUnanswered: async () => { await save.click(); await page.waitForTimeout(2000); },
      lookup: () => click(button("operation-lookup"), input.route + "/result"),
      release: async () => { await button("operation-release").click(); await page.waitForTimeout(1500); },
    };
  };
  const state = () => ask("state");
  try { await run({ as, open, state, say: (step, v) => say(name, step, v) }); say(name, "END", "ok"); }
  catch (e) { failed++; say(name, "SCENE STOPPED", String(e.message).split("\n").slice(0, 12).join(" / ")); }
  await context.close();
}
const same = (actual, wanted) => { for (const k in wanted) assert.deepEqual(actual[k], wanted[k], k + ": " + JSON.stringify(actual)); };
const approvedOnce = { row: "approved v2", updates: "draft v1 -> approved v2" }, untouched = { row: "draft v1", updates: "none" };
const text = async t => (await t.form.innerText()).replace(/\s+/g, " ");
const noLookup = async (s, t, step) => { const seen = await t.look(); s.say(step, { ...seen, kept: await t.page.evaluate(() => sessionStorage.length), text: await text(t) }); same(seen, { lookup: 0, release: 0 }); return seen; };
await scene("1 plain approval", async s => {
  await s.as("A"); const t = await s.open(); s.say("visible inputs", await t.visible()); assert.equal(await t.visible(), 0);
  const saved = await t.save(); s.say("approve", saved); same(saved, { http: 200 }); assert.deepEqual(Object.keys(saved.sent).sort(), ["expectedVersion", "order_line_id"]); same(await s.state(), approvedOnce);
});
await scene("2 failed for certain", async s => {
  await s.as("A"); const t = await s.open(); await ask("silent"); const saved = await t.save(); s.say("approve while the connection is cut", saved);
  same(saved, { http: 400 }); assert.ok(["TIMEOUT", "COMMAND_EXECUTION_FAILED"].includes(saved.code)); same(await s.state(), untouched);
  same(await noLookup(s, t, "screen"), { save: false }); await ask("speak"); await t.reload(); await noLookup(s, t, "after the reload");
  const again = await t.save(); s.say("approve again", again); same(again, { http: 200 }); same(await s.state(), approvedOnce);
});
await scene("3 COMMIT refused, result unknown", async s => {
  await s.as("A"); const t = await s.open(); await ask("refuse commit"); const saved = await t.save(); s.say("approve", saved); same(saved, { http: 502 });
  await ask("allow commit"); same(await s.state(), untouched); same(await noLookup(s, t, "screen"), { save: false });
  await t.reload(); await noLookup(s, t, "after the reload"); if ((await t.look()).save) s.say("approve again", await t.save()); s.say("db", await s.state());
});
await scene("4 approved, the answer lost", async s => {
  await s.as("A"); const t = await s.open(); await t.page.route(u => u.pathname === input.route, async r => { await r.fetch(); await r.abort(); }, { times: 1 });
  await t.saveUnanswered(); same(await s.state(), approvedOnce); same(await noLookup(s, t, "screen"), { save: false });
  await t.reload(); await noLookup(s, t, "after the reload"); if ((await t.look()).save) { const again = await t.save(); s.say("approve again", again); assert.notEqual(again.http, 200); }
  const db = await s.state(); s.say("db", db); same(db, approvedOnce);
});
say("all", "page errors", errors);
await browser.close();
process.exit(failed || errors.length ? 1 : 0);
