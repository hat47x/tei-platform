// Real-browser operation of the generated screen for the guarded cancel. The Go
// test owns the database, the processes and every expectation; this adapter
// only presses what a person can see and reports what the browser observed.
// It reads one JSON command per stdin line and writes one JSON answer per line.
// Credentials arrive in the commands and are never written out.
import { access } from "node:fs/promises";
import path from "node:path";
import readline from "node:readline";
import { pathToFileURL } from "node:url";

const reader = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
const lines = reader[Symbol.asyncIterator]();

let browser = null;
let context = null;
let page = null;
let base = "";
let totalPosts = 0;
let posts = [];
const pageErrors = [];

const answer = (fields) => {
  process.stdout.write(JSON.stringify({ ok: true, pageErrors, posts, totalPosts, ...fields }) + "\n");
};

const need = (name, condition) => {
  if (!condition) throw new Error("browser adapter: " + name);
};

async function start(command) {
  need("start is sent once", browser === null);
  need("base is an http URL", typeof command.base === "string" && command.base.startsWith("http://"));
  need("browser is an absolute path", path.isAbsolute(command.browser ?? ""));
  need("playwrightRoot is an absolute path", path.isAbsolute(command.playwrightRoot ?? ""));
  base = command.base;
  const entrypoint = path.join(command.playwrightRoot, "node_modules", "playwright-core", "index.mjs");
  await access(entrypoint);
  const { chromium } = await import(pathToFileURL(entrypoint).href);
  browser = await chromium.launch({
    executablePath: command.browser,
    headless: true,
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
  });
}

async function observe() {
  const seen = await page.evaluate(() => {
    const forms = document.querySelectorAll("form.operation");
    const form = forms.length === 1 ? forms[0] : null;
    const button = form ? form.querySelector('button[type="submit"]') : null;
    const slot = form ? form.querySelector(".operation-answer") : null;
    const cell = document.querySelector('[data-screen-rows] tbody tr.selected td[class^="answer-"]');
    const selected = {};
    document.querySelectorAll("[data-screen-selected] dt").forEach((term) => {
      selected[term.textContent] = term.nextElementSibling.textContent;
    });
    const attribute = (name) => (slot ? slot.getAttribute(name) ?? "" : "");
    return {
      operationForms: forms.length,
      operationId: form ? form.getAttribute("data-operation-id") : "",
      body: form ? JSON.parse(form.getAttribute("data-body")) : null,
      buttonEnabled: button ? !button.disabled : false,
      selected,
      ruleAnswer: cell ? cell.textContent : "",
      category: attribute("data-category"),
      write: attribute("data-write"),
      action: attribute("data-action"),
      resend: attribute("data-resend"),
      resendAllowed: attribute("data-resend-allowed"),
      rereadFailed: attribute("data-reread-failed"),
      rereadApplied: attribute("data-reread-applied"),
      text: slot ? slot.textContent : "",
    };
  });
  const buttons = page.locator('form.operation button[type="submit"]');
  seen.buttonVisible = (await buttons.count()) === 1 && (await buttons.isVisible());
  return seen;
}

// open searches and selects the row the way a person does, in a context that
// carries only this subject's credentials.
async function open(command) {
  need("start came first", browser !== null);
  need("open names the row", command.first && command.label);
  need("open carries the credentials", command.headers && command.cookie?.name && command.cookie?.value);
  if (context) await context.close();
  posts = [];
  context = await browser.newContext({ extraHTTPHeaders: command.headers });
  context.setDefaultTimeout(20000);
  await context.addCookies([{ name: command.cookie.name, value: command.cookie.value, url: new URL(base).origin }]);
  context.on("request", (request) => {
    if (request.method() === "POST") {
      totalPosts += 1;
      const url = new URL(request.url());
      posts.push(url.origin === new URL(base).origin ? url.pathname : url.href);
    }
  });
  page = await context.newPage();
  page.on("pageerror", (error) => pageErrors.push(error.message));
  const first = await page.goto(base + "/", { waitUntil: "load" });
  need("the screen answered 200", first && first.status() === 200);
  await page.locator('form.search input[name="first_label_code"]').fill(command.first);
  await Promise.all([
    page.waitForURL((url) => url.searchParams.get("first_label_code") === command.first),
    page.locator('form.search button[type="submit"]').click(),
  ]);
  const row = page.locator("[data-screen-rows] tbody tr")
    .filter({ has: page.locator(`td.key:text-is("${command.label}")`) });
  need("the row is listed exactly once", (await row.count()) === 1);
  await Promise.all([
    page.waitForURL((url) => url.searchParams.has("selected")),
    row.locator("a").click(),
  ]);
  return observe();
}

async function submit() {
  need("a page is open", page !== null);
  const button = page.locator('form.operation button[type="submit"]');
  need("the submit button is visible", await button.isVisible());
  const [response] = await Promise.all([
    page.waitForResponse((candidate) => candidate.request().method() === "POST"),
    button.click(),
  ]);
  const answered = await response.json();
  // A confirmed result is followed by a separate GET of the screen; wait until
  // it was applied or reported as failed.
  await page.waitForFunction(() => {
    const slot = document.querySelector("form.operation .operation-answer");
    const category = slot ? slot.getAttribute("data-category") : null;
    if (!category) return false;
    return category !== "confirmed" || slot.getAttribute("data-reread-applied") === "true";
  }, null, { timeout: 20000 });
  // Give an unwanted second request time to appear.
  await page.waitForTimeout(500);
  return {
    ...(await observe()),
    postStatus: response.status(),
    answer: { status: answered.status ?? "", code: answered.code ?? "", conflict: answered.conflict ?? "" },
  };
}

async function reload() {
  need("a page is open", page !== null);
  await page.reload({ waitUntil: "load" });
  await page.waitForTimeout(500);
  return observe();
}

let quit = false;
try {
  for (;;) {
    const next = await lines.next();
    need("input ended before quit", !next.done);
    const command = JSON.parse(next.value);
    if (command.op === "start") {
      await start(command);
      answer({});
    } else if (command.op === "open") {
      answer(await open(command));
    } else if (command.op === "submit") {
      answer(await submit());
    } else if (command.op === "reload") {
      answer(await reload());
    } else if (command.op === "quit") {
      need("start came first", browser !== null);
      await browser.close();
      browser = null;
      answer({});
      quit = true;
      break;
    } else {
      need("unknown command", false);
    }
  }
} catch (error) {
  const failure = String(error && error.stack ? error.stack : error);
  process.stdout.write(JSON.stringify({ ok: false, failure, pageErrors, posts, totalPosts }) + "\n");
  process.exitCode = 1;
} finally {
  if (browser) await browser.close();
  reader.close();
  process.stdin.destroy();
  if (!quit) process.exitCode = 1;
}
