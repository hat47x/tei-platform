// Real-browser observation of what the generated screen does with the page it
// reads again after a committed operation. The operation always runs for real;
// a mode only decides which page that following GET is answered with.
import { access } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

const modes = ["row-left-list", "other-row", "other-missing-key", "not-the-screen", "second-operation", "typed-input"];
const input = JSON.parse(process.env.TEI_SCREEN_OPERATION_BROWSER_INPUT ?? "{}");
if (!path.isAbsolute(input.browser ?? "") || !path.isAbsolute(input.playwrightRoot ?? "") ||
    !input.url || !input.headers || !input.cookie?.name || !input.cookie?.value ||
    !input.firstId || !modes.includes(input.mode)) {
  throw new Error("browser adapter input is incomplete");
}
const playwrightEntrypoint = path.join(input.playwrightRoot, "node_modules", "playwright-core", "index.mjs");
await access(playwrightEntrypoint);
const { chromium } = await import(pathToFileURL(playwrightEntrypoint).href);
const browser = await chromium.launch({
  executablePath: input.browser, headless: true, args: ["--no-sandbox", "--disable-dev-shm-usage"],
});
const report = { mode: input.mode, checks: [], posts: [], pageErrors: [], states: {} };
const check = (name, condition) => {
  report.checks.push({ name, ok: Boolean(condition) });
  if (!condition) throw new Error("browser check failed: " + name);
};

try {
  const context = await browser.newContext({ extraHTTPHeaders: input.headers });
  await context.addCookies([{ name: input.cookie.name, value: input.cookie.value, url: new URL(input.url).origin }]);
  const page = await context.newPage();
  page.on("pageerror", (error) => report.pageErrors.push(error.message));
  page.on("request", (request) => {
    if (request.method() === "POST") report.posts.push(JSON.parse(request.postData()));
  });
  const form = (id) => page.locator(`form.operation[data-operation-id="${id}"]`);
  const stateOf = (id) => page.evaluate((wanted) => {
    const item = [...document.querySelectorAll("form.operation")]
      .find((candidate) => candidate.getAttribute("data-operation-id") === wanted);
    const slot = item.querySelector(".operation-answer");
    return {
      category: slot.getAttribute("data-category"),
      write: slot.getAttribute("data-write"),
      rereadApplied: slot.getAttribute("data-reread-applied"),
      disabled: item.querySelector('button[type="submit"]').disabled,
      body: JSON.parse(item.getAttribute("data-body")),
      rows: document.querySelector("[data-screen-rows]").innerHTML,
      rowCount: document.querySelectorAll("[data-screen-rows] td.key").length,
      selected: document.querySelector("[data-screen-selected]")?.outerHTML ?? null,
      missing: document.querySelector(".selected-missing")?.textContent ?? null,
    };
  }, id);
  const settled = (id) => page.waitForFunction((wanted) => {
    const item = [...document.querySelectorAll("form.operation")]
      .find((candidate) => candidate.getAttribute("data-operation-id") === wanted);
    const slot = item.querySelector(".operation-answer");
    const category = slot.getAttribute("data-category");
    return slot.getAttribute("data-reread-applied") === "true" ||
      (category && category !== "confirmed" && category !== "sending");
  }, id, { timeout: 20000 });
  const submit = async (id) => {
    const answered = page.waitForResponse((response) => response.request().method() === "POST", { timeout: 20000 });
    await form(id).locator('button[type="submit"]').click();
    const response = await answered;
    const answer = { status: response.status(), body: JSON.parse(await response.text()) };
    await settled(id);
    return answer;
  };

  await page.goto(input.url, { waitUntil: "domcontentloaded" });
  const before = await stateOf(input.firstId);
  report.states.before = before;
  check("the screen starts from the displayed version 3", before.body.expectedVersion === "3" && before.rowCount === 3);

  if (["other-row", "other-missing-key", "not-the-screen"].includes(input.mode)) {
    await page.route((url) => url.href === input.url, async (route) => {
      if (input.mode === "not-the-screen") {
        await route.fulfill({
          status: 200, contentType: "text/html; charset=utf-8",
          body: '<!doctype html><title>sign in</title><form method="post"><input name="user"></form>',
        });
        return;
      }
      const other = await route.fetch({ url: input.otherUrl });
      await route.fulfill({ status: other.status(), headers: other.headers(), body: await other.text() });
    });
  }
  if (input.mode === "typed-input") {
    await form(input.secondId).locator('input[name="unit_price"]').fill("25");
  }
  if (input.value !== undefined) {
    await form(input.firstId).locator('input[name="unit_price"]').fill(input.value);
  }

  const first = await submit(input.firstId);
  const after = await stateOf(input.firstId);
  report.states.after = after;
  report.first = first;
  check("the first operation was committed by the Host", first.status === 200 && first.body.status === "applied");
  check("the write itself stays shown as confirmed", after.write === "applied-confirmed");

  if (input.mode === "row-left-list") {
    check("a row that left the list is a successful reread",
      after.category === "confirmed" && after.rereadApplied === "true");
    check("the screen says the row is gone and shows the new list",
      after.selected === null && after.missing !== null && after.rowCount === 2);
    check("an operation the new page does not offer cannot be sent", after.disabled === true);
  } else if (["other-row", "other-missing-key", "not-the-screen"].includes(input.mode)) {
    check("a page for something else is not taken as the reread",
      after.category === "confirmed-reread-failed" && after.rereadApplied !== "true");
    check("the display and the operation material are unchanged",
      after.rows === before.rows && after.selected === before.selected && after.missing === null &&
      JSON.stringify(after.body) === JSON.stringify(before.body));
  } else {
    check("the first operation's reread was applied",
      after.category === "confirmed" && after.rereadApplied === "true" && after.body.expectedVersion === "4");
    const wantVersion = input.mode === "second-operation" ? "4" : "3";
    const waiting = await stateOf(input.secondId);
    report.states.secondBefore = waiting;
    check("the other operation carries the version its person has seen", waiting.body.expectedVersion === wantVersion);
    const second = await submit(input.secondId);
    report.second = second;
    report.states.secondAfter = await stateOf(input.secondId);
    check("the other operation sent that version", report.posts[1].expectedVersion === wantVersion);
    if (input.mode === "second-operation") {
      check("the other operation was committed", second.status === 200 && second.body.status === "applied" &&
        report.states.secondAfter.body.expectedVersion === "5");
    } else {
      check("an input typed before the change is refused, not written over it",
        second.status === 409 && second.body.conflict === "row-version" &&
        report.states.secondAfter.category === "known-conflict");
    }
  }
  if (input.mode === "typed-input") {
    check("the typed value was the one refused", report.posts[1].unit_price === "25");
  }
  const wantPosts = input.secondId ? 2 : 1;
  check("only the submitted operations were posted", report.posts.length === wantPosts);
  check("no page error occurred", report.pageErrors.length === 0);
} catch (error) {
  report.failure = String(error && error.stack ? error.stack : error);
  process.exitCode = 1;
} finally {
  process.stdout.write(JSON.stringify(report));
  await browser.close();
}
