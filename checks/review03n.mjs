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
    page.setDefaultTimeout(8000);
    page.on("pageerror", e => errors.push(name + ": " + e.message));
    await page.goto(url.href);
    const form = page.locator("form.operation");
    const button = c => form.locator("button." + c);
    const save = form.locator('button[type="submit"]');
    const click = async (b, route) => {
      const [r] = await Promise.all([page.waitForResponse(x => x.url() === url.origin + route && x.request().method() === "POST"), b.click()]);
      const a = await r.json().catch(() => ({}));
      await page.waitForTimeout(300);
      return { http: r.status(), code: a.code ?? "", sent: r.request().postDataJSON() };
    };
    const tab = {
      page, form,
      look: async () => ({
        category: await form.locator(".operation-answer").getAttribute("data-category"),
        save: !(await save.isDisabled()), lookup: await button("operation-lookup").count(), release: await button("operation-release").count(),
        kept: await page.evaluate(() => sessionStorage.length),
      }),
      reload: async () => { await page.reload(); await page.waitForTimeout(200); },
      save: async price => { await form.locator('input[name="unit_price"]').fill(price); return click(save, input.route); },
      lookup: async () => click(button("operation-lookup"), input.route + "/result"),
      // What a person can do to save again in this tab.
      again: async price => {
        await tab.reload();
        const before = await tab.look();
        if (before.lookup && !before.release) before.asked = (await tab.lookup()).code;
        const seen = { ...before, ...(await tab.look()) };
        if (seen.release) { await button("operation-release").click(); await page.waitForTimeout(1200); }
        if (await save.isDisabled()) return { can: false, seen };
        const answer = await tab.save(price);
        if (answer.http === 200) return { can: true, released: seen.release === 1, asked: seen.asked };
        return { can: false, seen, answer };
      },
    };
    return tab;
  };
  try { await run({ as, open, say: (step, v) => say(name, step, v), state: () => ask("state") }); }
  catch (e) { failed++; say(name, "SCENE STOPPED", String(e.message).split("\n")[0]); }
  await ask("drop", "off");
  await context.close();
}

const seen = async t => ({ ...(await t.look()), kept: undefined, session: await t.page.evaluate(() => sessionStorage.length), local: await t.page.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith("tei.")).length),
  panel: await t.page.locator("[data-recovery-list] button.operation-lookup").count(), text: (await t.form.locator(".operation-answer").innerText()).slice(0, 60) });
const panel = async t => {
  const b = t.page.locator("[data-recovery-list] button.operation-lookup"); if (!(await b.count())) return "none";
  const [r] = await Promise.all([t.page.waitForResponse(x => x.url().endsWith("/result")), b.first().click()]); await t.page.waitForTimeout(400);
  return { http: r.status(), code: (await r.json().catch(() => ({}))).code ?? "", sent: r.request().postDataJSON(), text: (await t.page.locator("[data-recovery-list]").first().innerText()).replace(/\s+/g, " ").slice(-70) };
};
const attempt = async (s, t, step, price) => { const l = await t.look(); if (!l.save) return s.say(step, "cannot save"); const a = await t.save(price); s.say(step, { http: a.http, code: a.code }); };
await scene("1 the save fails for certain", async s => {
  await s.as("A"); let t = await s.open();
  await ask("sql", "alter table public.tei_update_receipts add constraint refuse_receipts check (false)");
  const a = await t.save("35"); s.say("save", { http: a.http, code: a.code });
  await ask("sql", "alter table public.tei_update_receipts drop constraint refuse_receipts"); s.say("db", await s.state());
  const l = await t.lookup(); s.say("lookup", { http: l.http, code: l.code }); s.say("same tab", await seen(t));
  await t.page.close(); t = await s.open(); s.say("new tab", await seen(t)); s.say("panel lookup", await panel(t)); s.say("new tab after it", await seen(t));
  if (await t.page.locator(".operation-discover").count()) { await t.page.locator(".operation-discover").first().click(); await t.page.waitForTimeout(1200); s.say("searched for own saves", { text: await t.page.locator(".discovery-status").first().innerText(), ...(await seen(t)) }); }
  await attempt(s, t, "new tab: save again", "36"); await t.page.close(); t = await s.open(); s.say("a third tab", await seen(t)); await attempt(s, t, "third tab: save again", "37"); s.say("db", await s.state());
});
await scene("2 refused for lack of permission", async s => {
  await s.as("A"); let t = await s.open(); await ask("denied"); const a = await t.save("35"); s.say("save", { http: a.http, code: a.code }); await ask("selected");
  s.say("same tab", await seen(t)); await t.page.close(); t = await s.open(); s.say("new tab", await seen(t)); await attempt(s, t, "new tab: save again", "36"); s.say("db", await s.state());
});
await scene("3 saved by A, the answer lost, the tab closed, B then A", async s => {
  await s.as("A"); let t = await s.open(); await ask("drop", "on"); await t.save("35"); await ask("drop", "off"); await t.page.close();
  await s.as("B"); t = await s.open(); s.say("B, new tab", await seen(t)); s.say("B, panel lookup", await panel(t)); await attempt(s, t, "B: save", "40"); s.say("db", await s.state()); await t.page.close();
  await s.as("A"); t = await s.open(); s.say("A, new tab", await seen(t)); s.say("A, panel lookup", await panel(t)); await t.reload(); s.say("A, reloaded", await seen(t)); await attempt(s, t, "A: save", "41"); s.say("db", await s.state());
});
await scene("4 the save fails for certain, given up in the same tab", async s => {
  await s.as("A"); let t = await s.open();
  await ask("sql", "alter table public.tei_update_receipts add constraint refuse_receipts check (false)");
  const a = await t.save("35"); s.say("save", { http: a.http, code: a.code }); await ask("sql", "alter table public.tei_update_receipts drop constraint refuse_receipts");
  s.say("save again in this tab", await t.again("36")); s.say("same tab", await seen(t)); await t.page.close(); t = await s.open(); s.say("new tab", await seen(t)); await attempt(s, t, "new tab: save", "37"); s.say("db", await s.state());
});
await scene("5 the kept request has expired", async s => {
  await s.as("A"); let t = await s.open(); await ask("drop", "on"); await t.save("35"); await ask("drop", "off");
  const other = await s.open(); await ask("sql", "update public.tei_update_receipts set resume_request=null");
  s.say("new tab, key and digest cleared", await seen(other)); s.say("panel lookup", await panel(other)); s.say("new tab after it", await seen(other)); await attempt(s, other, "new tab: save", "40");
  const l = await t.lookup(); s.say("original tab lookup", { http: l.http, code: l.code }); s.say("original tab", await seen(t)); await other.reload(); s.say("new tab, reloaded", await seen(other)); s.say("db", await s.state());
});
await scene("6 the whole receipt has expired", async s => {
  await s.as("A"); let t = await s.open(); await ask("drop", "on"); await t.save("35"); await ask("drop", "off"); await ask("sql", "delete from public.tei_update_receipts");
  const l = await t.lookup(); s.say("original tab lookup", { http: l.http, code: l.code }); s.say("original tab", await seen(t)); await t.page.close();
  t = await s.open(); s.say("panel lookup", await panel(t)); s.say("new tab after it", await seen(t)); await attempt(s, t, "new tab: save", "40"); s.say("db", await s.state());
});
for (const [name, answer] of [["text", { status: 401, contentType: "text/plain; charset=utf-8", body: "Unauthorized\n" }],
  ["json", { status: 401, contentType: "application/json", body: JSON.stringify({ status: "rejected", code: "HOST_REFUSED", message: "sign in again" }) }]])
  await scene("401 before the application, answered as " + name, async s => {
    await s.as("A"); let t = await s.open(); await t.page.route("**" + input.route, r => r.fulfill(answer));
    const a = await t.save("35"); s.say("save", { http: a.http, code: a.code }); s.say("db", await s.state()); s.say("same tab", await seen(t)); await t.page.unroute("**" + input.route);
    const other = await s.open(); s.say("new tab after sign-in", await seen(other)); s.say("panel lookup", await panel(other)); await attempt(s, other, "new tab: save", "36"); await other.page.close();
    s.say("save again in the original tab", await t.again("37")); s.say("db", await s.state());
  });
say("all", "page errors", errors);
await browser.close();
process.exit(failed || errors.length ? 1 : 0);
