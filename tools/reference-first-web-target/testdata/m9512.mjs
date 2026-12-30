import path from "node:path";
import { pathToFileURL } from "node:url";

const input = JSON.parse(process.argv[2]);
const entry = path.join(process.env.TEI_PLAYWRIGHT_ROOT, "node_modules", "playwright-core", "index.mjs");
const { chromium } = await import(pathToFileURL(entry).href);
const browser = await chromium.launch({ executablePath: process.env.TEI_BROWSER_BINARY, headless: true, args: ["--no-sandbox", "--disable-dev-shm-usage"] });
try {
  const context = await browser.newContext({ extraHTTPHeaders: input.headers });
  const url = new URL(input.url);
  await context.addCookies(Object.entries(input.cookies).map(([name, value]) => ({ name, value, url: url.origin })));
  const page = await context.newPage();
  page.setDefaultTimeout(10000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.goto(url.href);
  const form = page.locator("form.operation");
  const save = form.locator('button[type="submit"]');
  const [response] = await Promise.all([
    page.waitForResponse(r => r.url() === url.origin + input.route && r.request().method() === "POST"),
    save.click(),
  ]);
  const body = await response.json();
  const answer = form.locator(".operation-answer");
  await answer.waitFor();
  console.log(JSON.stringify({
    raw: JSON.stringify(body), http: response.status(), status: body.status, code: body.code,
    category: await answer.getAttribute("data-category"), write: await answer.getAttribute("data-write"),
    shown: (await answer.innerText()).replace(/\s+/g, " "),
    saveDisabled: await save.isDisabled(), errors,
  }));
} finally {
  await browser.close();
}
