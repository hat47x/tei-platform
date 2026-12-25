// The Go test owns the relay and both DB observers. No response is supplied
// by Playwright. Only explicit clicks in the generated screen send POSTs.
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
  context.setDefaultTimeout(10000);
  const errors = [], posts = [];
  context.on("page", tab => tab.on("pageerror", error => errors.push(error.message)));
  context.on("request", request => {
    if (request.method() === "POST") posts.push(new URL(request.url()).pathname);
  });
  let page = await context.newPage();
  const form = page.locator("form.operation");
  const price = form.locator('input[name="unit_price"]');
  const save = form.locator('button[type="submit"]');
  const lookup = form.locator("button.operation-lookup");
  const unknown = form.locator('.operation-answer[data-category="outcome-unknown"]');
  const click = async (button, route) => {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.url() === url.origin + route && r.request().method() === "POST"),
      button.click(),
    ]);
    return response;
  };
  await page.goto(url.href);
  assert.equal(await price.inputValue(), "25");
  await price.fill("35");
  const lost = await click(save, input.route);
  const attempt = lost.request().headers()["x-tei-attempt"];
  assert.equal(lost.request().headers()["x-tei-resume-required"], "1");
  const original = lost.request().postDataJSON();
  assert.match(attempt, /^[0-9a-f]{32}$/);
  assert.deepEqual(original, { order_line_id: "3", unit_price: "35", expected: { unit_price: "25" }, expectedVersion: "2" });
  assert.equal(lost.status(), 502);
  assert.equal((await lost.json()).code, "HOST_OUTCOME_UNKNOWN");
  await unknown.waitFor();
  const checkpoint = phase => {
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({ phase, attempt }));
  };
  await page.reload();
  await unknown.waitFor();
  const current = JSON.parse(await form.getAttribute("data-body"));
  assert.equal(current.expected.unit_price, "35");
  assert.equal(current.expectedVersion, "3");
  assert.equal(await save.isDisabled(), true);
  await lookup.waitFor();
  const resumeKey = "tei.resume.v1." + attempt;
  const checkDurableHint = async () => {
    const storage = await page.evaluate(() => Object.entries(localStorage));
    assert.equal(storage.length, 1);
    assert.equal(storage[0][0], resumeKey);
    const hint = JSON.parse(storage[0][1]);
    assert.deepEqual(Object.keys(hint).sort(), ["row", "source"]);
    assert.match(hint.row, /^[a-f0-9]{64}$/);
    assert.match(hint.source, /^[a-f0-9]{64}$/);
  };
  await checkDurableHint();
  assert.deepEqual(posts, [input.route]);
  checkpoint("lost");
  const phases = ["same-tab", "same-tab-scope", "other", "copy", ...(input.rebound ? ["rebound"] : []), "missing", "altered", "signed-out", "revoked", "scope", "original"];
  for (const phase of phases) {
    assert.equal(await receive(), phase);
    const resume = !phase.startsWith("same-tab");
    if (phase === "other") {
      const differentOrder = new URL(input.url);
      differentOrder.searchParams.set("order_id", "1002");
      // The original tab no longer shows the selected row.
      await page.goto(differentOrder.href);
      assert.equal(await page.locator("form.operation").count(), 0);
      await page.locator("[data-recovery-list] button.operation-lookup").waitFor();
      await page.close();
      page = await context.newPage();
      // Even with a new tab, the selected row must not offer a second save.
      await page.goto(url.href);
      assert.equal(await page.evaluate(() => sessionStorage.length), 0);
      assert.equal(await page.locator('form.operation button[type="submit"]').isDisabled(), true);
      await page.locator("[data-recovery-list] button.operation-lookup").waitFor();
      await page.goto(differentOrder.href);
    } else if (phase !== "same-tab") {
      await page.reload();
    }
    const panel = resume ? page.locator("[data-recovery-list]") : form;
    if (resume) {
      assert.deepEqual((await page.locator("[data-screen-rows] td.key").allTextContents()).sort(), ["4", "5"]);
      assert.equal(await page.locator("form.operation").count(), 0);
      await panel.locator('.operation-answer[data-category="outcome-unknown"]').waitFor();
      await checkDurableHint();
    }
    await context.setExtraHTTPHeaders(phase === "signed-out" ? {} : input.headers);
    const result = await click(panel.locator("button.operation-lookup"), input.route + "/result");
    assert.equal(result.request().headers()["x-tei-attempt"], attempt);
    if (resume) assert.equal(result.request().headers()["x-tei-lookup"], "1");
    assert.deepEqual(result.request().postDataJSON(), resume ? { resume: true } : original);
    let timer;
    const answer = await Promise.race([
      result.json(),
      new Promise((_, reject) => {
        timer = setTimeout(() => reject(Error(phase + ": lookup response body timed out (HTTP " + result.status() + ")")), 10000);
      }),
    ]).finally(() => clearTimeout(timer));
    if (phase === "original") {
      assert.equal(result.status(), 200);
      assert.equal(answer.code, "LOOKUP_CONFIRMED");
      await panel.locator('.operation-answer[data-category="confirmed"]').waitFor();
      await page.goto(url.href);
      assert.equal(await page.locator('form.operation input[name="unit_price"]').inputValue(), "35");
      assert.equal(await page.locator("button.operation-lookup").count(), 0);
      assert.equal(await page.locator('.operation-answer[data-category="outcome-unknown"]').count(), 0);
      assert.equal(await page.evaluate(id => JSON.stringify(localStorage).includes(id), attempt), false);
    } else {
      assert.equal(result.status(), 502);
      assert.equal(answer.code, ["rebound", "missing", "altered", "scope"].includes(phase) ? "LOOKUP_NOT_RECORDED" : "LOOKUP_UNAVAILABLE");
      await panel.locator('.operation-answer[data-category="outcome-unknown"][data-lookup-failed="true"]').waitFor();
      await checkDurableHint();
      if (!resume) assert.equal(await save.isDisabled(), true);
      // The answer to the save was lost, so no lookup lets it be given up.
      assert.equal(await page.locator(".operation-release").count(), 0);
    }
    checkpoint(phase);
  }
  assert.deepEqual(posts, [input.route, ...Array(phases.length).fill(input.route + "/result")]);
} catch (error) {
  console.error("writer recovery browser failure", error);
  throw error;
} finally {
  await browser.close();
}
