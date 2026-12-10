// Fill one generated application screen's form in a real browser, submit it,
// and report the answer the browser received.
//
// It is a CI-only adapter, the sibling of browse_read_dom.mjs: that one reads a
// page this repository wrote; this one drives the write path a deployment
// serves — fill the declared inputs, submit the form, and read the business
// answer the browser actually received. It prints one JSON object on stdout. A
// missing playwright-core or browser is an error, never a silent pass.
//
// usage: node screen_command_dom.mjs <chrome-path> <page-url> <playwright-root> <width> <height> <values-json-file> <form-id>
//
// values-json-file: a JSON object whose keys are the form's input names and
// whose values are the strings to fill. The form is found by its id (the
// generated document names every form with its operation ID).
import { access, readFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const [chromePath, pageURL, playwrightRoot, widthArg, heightArg, valuesFile, formId] = process.argv.slice(2);
const width = Number(widthArg);
const height = Number(heightArg);
if (!chromePath) throw new Error("missing the browser path");
if (!pageURL?.startsWith("http://") && !pageURL?.startsWith("https://")) {
  throw new Error(`the page argument must be an http(s) URL a server serves: ${pageURL}`);
}
if (!playwrightRoot) throw new Error("missing the playwright root");
if (!Number.isInteger(width) || !Number.isInteger(height)) {
  throw new Error(`bad viewport: width=${widthArg} height=${heightArg}`);
}
if (!valuesFile) throw new Error("missing the values JSON file");
if (!formId) throw new Error("missing the form id to submit");

const values = JSON.parse(await readFile(valuesFile, "utf-8"));

const entrypoint = path.join(playwrightRoot, "node_modules", "playwright-core", "index.mjs");
await access(entrypoint);
const { chromium } = await import(pathToFileURL(entrypoint).href);

let executable = chromePath;
if (!path.isAbsolute(executable)) {
  const suffixes = process.platform === "win32" ? ["", ".exe", ".cmd", ".bat"] : [""];
  const found = (process.env.PATH ?? "")
    .split(path.delimiter)
    .filter(Boolean)
    .flatMap((dir) => suffixes.map((suffix) => path.join(dir, executable + suffix)))
    .find((candidate) => existsSync(candidate));
  if (!found) throw new Error(`the browser ${executable} is not on PATH`);
  executable = found;
}

const browser = await chromium.launch({
  executablePath: executable,
  headless: true,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});

try {
  const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 1 });
  const pageErrors = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));

  await page.goto(pageURL, { waitUntil: "domcontentloaded" });

  // Fill the declared inputs by name, so a missing input is an error about that
  // input rather than a silent skip. A read-only input is not typeable by a
  // person — the page itself (the deployment) computes and sets such values
  // (e.g. the detail-set digest) — so the adapter sets it through the DOM the
  // same way the deployment's own script would, and lets the form submission
  // carry it.
  for (const [name, value] of Object.entries(values)) {
    const locator = page.locator(`form[id="${formId}"] [name="${name}"]`);
    const count = await locator.count();
    if (count !== 1) throw new Error(`form ${formId} has ${count} input(s) named ${name}, want exactly 1`);
    const readOnly = await locator.evaluate((el) => el.readOnly === true);
    if (readOnly) {
      await locator.evaluate((el, v) => { el.value = v; }, value);
    } else {
      await locator.fill(value);
    }
  }

  // Submit through the form's own submit button when the document offers one;
  // a form a person cannot submit is a defect, so the button is the real path.
  const submitButton = page.locator(`form[id="${formId}"] button[type="submit"]`);
  const buttonCount = await submitButton.count();
  if (buttonCount === 1) {
    await submitButton.click();
  } else {
    await page.evaluate((id) => document.getElementById(id).requestSubmit(), formId);
  }

  // The command route answers with JSON; the browser renders it as the page's
  // text. Read it from the DOM the browser holds, not from the network layer,
  // so the observation is what the page actually shows.
  await page.waitForLoadState("domcontentloaded");
  const bodyText = (await page.locator("body").innerText()).trim();
  let answer = null;
  try { answer = JSON.parse(bodyText); } catch { answer = null; }

  process.stdout.write(JSON.stringify({
    formId,
    bodyText: bodyText.slice(0, 2000),
    answer,
    pageErrors,
  }));
} finally {
  await browser.close();
}

