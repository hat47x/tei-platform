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

await scene("1 session expired at the save", async s => {
  await s.as("expired"); const t = await s.open();
  s.say("save", await t.save("35")); s.say("screen", await t.look()); s.say("db", await s.state());
  await s.as("A"); s.say("signed in again, same tab", await t.again("36")); s.say("db", await s.state());
});
await scene("2 session expired at the lookup", async s => {
  await s.as("A"); const t = await s.open(); await ask("drop", "on");
  s.say("save", await t.save("35")); await ask("drop", "off");
  await s.as("expired"); await t.reload(); s.say("lookup expired", await t.lookup()); s.say("screen", await t.look());
  await s.as("A"); await t.reload(); s.say("lookup signed in again", await t.lookup()); s.say("screen", await t.look()); s.say("db", await s.state());
});
await scene("3 permission missing at the save, then given", async s => {
  await s.as("A"); const t = await s.open(); await ask("denied");
  s.say("save", await t.save("35")); s.say("screen", await t.look()); await ask("selected");
  s.say("permission given, same tab", await t.again("36")); s.say("db", await s.state());
});
await scene("4 A unknown, B takes the tab", async s => {
  await s.as("A"); const t = await s.open(); await ask("drop", "on");
  s.say("A save", await t.save("35")); await ask("drop", "off");
  await s.as("B"); await t.reload(); s.say("B screen", await t.look()); s.say("B lookup", await t.lookup()); s.say("B screen", await t.look());
  const other = await s.open(); s.say("B new tab", await other.look()); s.say("B save in the new tab", await other.save("40"));
  await s.as("A"); await t.reload(); s.say("A lookup in the first tab", await t.lookup()); s.say("db", await s.state());
});
await scene("5 A conflict, B takes the tab", async s => {
  await s.as("A"); const t = await s.open();
  await ask("sql", "update public.order_lines set unit_price=30, row_version=3 where order_line_id='3'");
  s.say("A save", await t.save("35")); s.say("A screen", await t.look());
  await s.as("B"); await t.reload(); s.say("B screen", await t.look()); s.say("B saves in this tab", await t.again("40")); s.say("db", await s.state());
});
await scene("6 the browser repeats the POST after the save", async s => {
  await s.as("A"); const t = await s.open();
  await t.page.route(u => u.pathname === input.route, async r => { const first = await r.fetch(); s.say("first answer, never shown", first.status()); await r.continue(); });
  s.say("save", await t.save("35")); s.say("screen", await t.look()); s.say("db", await s.state());
  await t.page.unroute(() => true).catch(() => {}); await t.reload(); const seen = await t.look(); s.say("reloaded", seen);
  if (seen.lookup) { s.say("lookup", await t.lookup()); s.say("screen", await t.look()); }
  s.say("db", await s.state());
});
await scene("7 the save failed in the database", async s => {
  await s.as("A"); const t = await s.open();
  await ask("sql", "alter table public.tei_update_receipts add constraint refuse_receipts check (false)");
  s.say("save", await t.save("35"));
  await ask("sql", "alter table public.tei_update_receipts drop constraint refuse_receipts");
  s.say("screen", await t.look()); s.say("lookup", await t.lookup()); s.say("same tab", await t.again("36"));
  const other = await s.open(); s.say("new tab", await other.save("36")); s.say("db", await s.state());
});
await scene("8 B gives up the record of A", async s => {
  await s.as("A"); const t = await s.open();
  await t.page.route(u => u.pathname === input.route, async r => { await r.fetch(); await r.continue(); }, { times: 1 });
  s.say("A save, repeated by the browser", await t.save("35"));
  await s.as("B"); s.say("B saves in this tab", await t.again("40"));
  await s.as("A"); await t.reload(); s.say("A screen", await t.look()); s.say("db", await s.state());
});
const delayed = async (s, then) => {
  await s.as("A"); const t = await s.open(); const mark = (await ask("mark")).id;
  const saves = async () => (await s.state()).saves;
  let first;
  await ask("lock");
  await t.page.route(u => u.pathname === input.route, async r => {
    first = r.fetch().then(async a => ({ http: a.status(), code: (await a.json()).code ?? "" }), e => String(e.message));
    await ask("waiting", "1"); await ask("denied"); await r.continue();
  }, { times: 1 });
  s.say("second copy refused", await t.save("35")); await ask("selected");
  s.say("screen", await t.look());
  s.say("lookup while the first copy waits", await t.lookup()); s.say("screen", await t.look());
  const release = async () => {
    const before = await saves(); await t.form.locator("button.operation-release").click(); await t.page.waitForTimeout(1200);
    s.say("closed", { savesSent: (await saves()) - before, body: JSON.parse(await t.form.getAttribute("data-body")), price: await t.form.locator('input[name="unit_price"]').inputValue(), text: (await t.form.innerText()).replace(/\s+/g, " "), ...(await t.look()) });
  };
  await then({ t, release, first: () => first });
  s.say("independent history", await ask("history", mark)); s.say("db", await s.state());
};
await scene("9 closed before the first copy commits", s => delayed(s, async ({ t, release, first }) => {
  await release();
  const second = t.save("36"); await ask("waiting", "2"); await ask("unlock");
  s.say("first copy", await first()); s.say("new save", await second); s.say("screen", await t.look());
  s.say("same tab afterwards", await t.again("37"));
}));
await scene("10 closed after the first copy commits", s => delayed(s, async ({ t, release, first }) => {
  await ask("unlock"); s.say("first copy", await first());
  await release(); s.say("new save", await t.save("36"));
}));
await scene("11 asked again after the first copy commits", s => delayed(s, async ({ t, first }) => {
  await ask("unlock"); s.say("first copy", await first());
  s.say("lookup again", await t.lookup()); s.say("screen", await t.look());
}));
say("all", "page errors", errors);
await browser.close();
process.exit(failed || errors.length ? 1 : 0);
