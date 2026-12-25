// Read one TEI `view -environment -format html` page in a real browser and
// report what the user actually sees.
//
// It is a CI-only adapter: the Go test owns the disposable PostgreSQL, the
// product CLI invocation and the independent Expected. This script only opens
// the page the CLI wrote and answers three questions:
//
//  1. does the document fit the device (no horizontal growth of the page)?
//  2. is the wide answer table inside its own scroll wrapper?
//  3. which row keys and rule answers are in the DOM?
//
// It prints one JSON object on stdout. A missing playwright-core or browser is
// an error, never a silent pass: the caller decides what to do with it.
//
// usage: node browse_read_dom.mjs <chrome-path> <file-url> <playwright-root> <width> <height>
import { access } from "node:fs/promises";
import { existsSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const [chromePath, pageURL, playwrightRoot, widthArg, heightArg] = process.argv.slice(2);
const width = Number(widthArg);
const height = Number(heightArg);
// Each argument is named in its own failure. The check below used to require an
// absolute browser path, but CI passes a PATH name (google-chrome); the
// resolution further down handles both.
if (!chromePath) throw new Error("missing the browser path");
// The page this adapter observes is either the file the CLI wrote or a page a
// generated application serves. Both are observed the same way — the browser
// renders them, and the adapter reads the DOM — so both schemes are accepted
// and anything else is refused rather than handed to the browser.
if (!pageURL?.startsWith("file://") && !pageURL?.startsWith("http://") && !pageURL?.startsWith("https://")) {
  throw new Error(`the page argument is not a file or http(s) URL: ${pageURL}`);
}
if (!playwrightRoot) throw new Error("missing the playwright root");
if (!Number.isInteger(width) || !Number.isInteger(height)) {
  throw new Error(`bad viewport: width=${widthArg} height=${heightArg}`);
}

const entrypoint = path.join(playwrightRoot, "node_modules", "playwright-core", "index.mjs");
await access(entrypoint); // missing tooling must fail, not fall back to a stub page
const { chromium } = await import(pathToFileURL(entrypoint).href);

// playwright launches a file, not a PATH lookup. A bare name (CI sets
// google-chrome) is resolved here so the failure, when there is one, is about
// the browser rather than about a missing path.
let executable = chromePath;
if (!path.isAbsolute(executable)) {
  // Windows gives an executable an extension; POSIX (CI) does not.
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

  const response = await page.goto(pageURL, { waitUntil: "domcontentloaded" });
  if (!response && !pageURL.startsWith("file:")) throw new Error("the page was not opened");

  const observed = await page.evaluate(() => {
    const doc = document.documentElement;
    const wrap = document.querySelector("div.scroll");
    const table = document.querySelector("table");
    const headers = Array.from(document.querySelectorAll("thead th")).map((th) => th.textContent.trim());
    // A generated page names each row by its business key first and by its
    // display position second; a page without that key column carries only
    // the position. Both are read from the header row, so the adapter follows
    // the page rather than assuming one leading cell.
    // Three shapes are possible: a page that names only the display position
    // (`row number` first, no key), a page that names the key and then the
    // position, and a page that names the key with no position column at all.
    // The identity cells are the leading headers that are not the Query's
    // values, so they are read from the header row rather than assumed.
    const positionIndex = headers.indexOf("row number");
    const leadingCount = positionIndex >= 0 ? positionIndex + 1 : 1;
    const namesKey = positionIndex !== 0;
    const rows = Array.from(document.querySelectorAll("tbody tr")).map((tr) => {
      const cells = Array.from(tr.querySelectorAll("td"));
      // The answer columns carry a class; the columns the Query selected do
      // not. A row is the identity cells (key, position), then the Query's
      // values, then the answers. The number of value columns comes from the
      // header row, which is also the order a reader reads them in.
      const answerCells = Array.from(tr.querySelectorAll("td[class^='answer-']"));
      const valueCount = cells.length - answerCells.length;
      return {
        key: namesKey && cells.length > 0 ? cells[0].textContent.trim() : "",
        position: positionIndex >= 0 && cells.length > 0 ? cells[positionIndex].textContent.trim() : "",
        values: cells.slice(leadingCount, valueCount).map((td) => td.textContent.trim()),
        answers: answerCells.map((td) => {
          const reason = td.querySelector(".reason");
          const answer = reason ? td.textContent.replace(reason.textContent, "").trim() : td.textContent.trim();
          return answer;
        }),
      };
    });
    return {
      innerWidth: window.innerWidth,
      scrollWidth: doc.scrollWidth,
      hasWrapper: Boolean(wrap),
      wrapperClientWidth: wrap ? wrap.clientWidth : null,
      wrapperScrollWidth: wrap ? wrap.scrollWidth : null,
      overflowX: wrap ? getComputedStyle(wrap).overflowX : null,
      narrowRuleApplied: matchMedia("(max-width:640px)").matches,
      metaViewport: document.querySelector('meta[name="viewport"]')?.content ?? null,
      coverageText: document.querySelector(".coverage")?.textContent.trim() ?? "",
      // The page names the rules it refused to ask. Its absence would read as
      // "every rule was answered", which a browse read must never suggest.
      notAskedText: Array.from(document.querySelectorAll("main ul li")).map((li) => li.textContent.trim()),
      // The page must say when it printed only part of the list. null means the
      // notice is absent: the Go test decides whether that is correct for the
      // row count it seeded.
      omittedText: document.querySelector("#rows-omitted")?.textContent.replace(/\s+/g, " ").trim() ?? null,
      title: document.title,
      emptyText: document.querySelector("main p.empty")?.innerText.trim() ?? "",
      headers,
      rows,
      tableWidth: table ? Math.round(table.getBoundingClientRect().width) : null,
    };
  });

  observed.httpStatus = response?.status() ?? null;
  observed.pageErrors = pageErrors;
  process.stdout.write(JSON.stringify(observed));
} finally {
  await browser.close();
}
