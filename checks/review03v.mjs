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
  const start = (await ask("reset"), await ask("state")).saves;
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
  const state = async () => { const s = await ask("state"); return { ...s, saves: s.saves - start }; };
  try { await run({ as, open, state, say: (step, v) => say(name, step, v) }); say(name, "END", "ok"); }
  catch (e) { failed++; say(name, "SCENE STOPPED", String(e.message).split("\n").slice(0, 12).join(" / ")); }
  await context.close();
}
const same = (actual, wanted) => { for (const k in wanted) assert.deepEqual(actual[k], wanted[k], k + ": " + JSON.stringify(actual)); };
const timeout = async (s, t) => {
  await ask("silent");
  const saved = await t.save(); s.say("approve while the database is silent", saved);
  same(saved, { http: 400, code: "TIMEOUT" });
  assert.deepEqual(Object.keys(saved.sent).sort(), ["expectedVersion", "order_line_id"]);
  const seen = await t.look(); s.say("screen", seen); same(seen, { save: false, lookup: 1, release: 0 });
};

await scene("1 plain approval", async s => {
  await s.as("A"); const t = await s.open();
  s.say("visible inputs", await t.visible()); assert.equal(await t.visible(), 0);
  same(await t.save(), { http: 200 }); const db = await s.state(); s.say("db", db);
  same(db, { row: "approved v2", receipts: "1", updates: "draft v1 -> approved v2", saves: 1 });
});
await scene("2 TIMEOUT, asked, closed, approved again", async s => {
  await s.as("A"); const t = await s.open(); await timeout(s, t);
  same(await s.state(), { row: "draft v1", updates: "none", receipts: "0", saves: 1 });
  const quiet = await t.lookup(); s.say("lookup while still silent", quiet);
  const seen = await t.look(); s.say("screen", seen); same(seen, { save: false, release: 0 });
  await ask("speak");
  const asked = await t.lookup(); s.say("lookup", asked); same(asked, { code: "LOOKUP_NOT_RECORDED" });
  same(await t.look(), { save: false, release: 1 }); same(await s.state(), { saves: 1 });
  await t.release(); const after = await t.look(); s.say("closed", { ...after, body: await t.body() }); same(after, { save: true }); same(await s.state(), { saves: 1, updates: "none" });
  const again = await t.save(); s.say("approve again", again); same(again, { http: 200 });
  const db = await s.state(); s.say("db", db); same(db, { row: "approved v2", receipts: "1", updates: "draft v1 -> approved v2", saves: 2 });
});
await scene("3 TIMEOUT, page reloaded", async s => {
  await s.as("A"); const t = await s.open(); await timeout(s, t); await ask("speak");
  await t.reload(); const seen = await t.look(); s.say("after the reload", seen); same(seen, { save: false, lookup: 1, release: 0 });
  same(await t.lookup(), { code: "LOOKUP_NOT_RECORDED" }); const asked = await t.look(); s.say("after the lookup", asked);
  same(await s.state(), { saves: 1, updates: "none" });
});
await scene("4 COMMIT refused, result unknown", async s => {
  await s.as("A"); const t = await s.open(); await ask("refuse commit", "on");
  const saved = await t.save(); s.say("approve", saved); same(saved, { http: 502 });
  await ask("refuse commit", "off");
  const asked = await t.lookup(); s.say("lookup", asked); same(asked, { code: "LOOKUP_NOT_RECORDED" });
  const seen = await t.look(); s.say("screen", seen); same(seen, { save: false, release: 0 });
  same(await s.state(), { row: "draft v1", updates: "none", receipts: "0", saves: 1 });
});
await scene("5 approved, the answer lost", async s => {
  await s.as("A"); const t = await s.open(); await ask("drop", "on"); await t.saveUnanswered(); await ask("drop", "off");
  const seen = await t.look(); s.say("screen", seen); same(seen, { save: false, lookup: 1, release: 0 });
  const asked = await t.lookup(); s.say("lookup", asked); same(asked, { http: 200 });
  s.say("screen", await t.look()); const db = await s.state(); s.say("db", db);
  same(db, { row: "approved v2", receipts: "1", updates: "draft v1 -> approved v2", saves: 1 });
});
await scene("6 TIMEOUT, someone else approves before the close", async s => {
  await s.as("A"); const t = await s.open(); await timeout(s, t); await ask("speak"); await t.lookup();
  await ask("sql", "update public.order_lines set approval='approved', row_version=2 where order_line_id='3'");
  await t.release(); const seen = await t.look(); s.say("closed", { ...seen, body: await t.body() });
  if (seen.save) { const again = await t.save(); s.say("approve again", again); assert.notEqual(again.http, 200); s.say("screen", await t.look()); }
  const db = await s.state(); s.say("db", db); same(db, { row: "approved v2", receipts: "0", updates: "draft v1 -> approved v2" });
});
await scene("7 TIMEOUT of A, B takes the tab", async s => {
  await s.as("A"); const t = await s.open(); await timeout(s, t); await ask("speak");
  await s.as("B"); await t.reload(); s.say("B screen", await t.look());
  const asked = await t.lookup(); s.say("B lookup", asked); const seen = await t.look(); s.say("B screen", seen);
  if (seen.release) { await t.release(); s.say("B closed", await t.look()); s.say("B approves", await t.save()); }
  s.say("db", await s.state());
});
say("all", "page errors", errors);
await browser.close();
process.exit(failed || errors.length ? 1 : 0);
