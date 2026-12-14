// Real-browser observation of the Studio renderer's save_collection digest lane
// (#8364 D5 remainder, the Studio main.js half that #8759's generated-screen
// observation does not cover). Serves cmd/tei-studio/assets with a stub Wails
// bridge and drives the lane in a real browser: form -> refresh digest -> submit
// -> the result paragraph must show the declared business answer (conflict),
// not a generic failure. This is a DOM observation of the renderer, not a
// permission claim: a rendered conflict is the contract's answer, not authority.
//
// usage: node studio_digest_dom.mjs <assets-dir> <chrome-path> <playwright-root> [port]
// Prints one JSON observation on stdout. A missing browser/playwright is an
// error, never a silent pass.
import http from "node:http";
import { readFile, access } from "node:fs/promises";
import { existsSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const [assetsDir, chromePath, playwrightRoot, portArg] = process.argv.slice(2);
const port = Number(portArg || 8791);
if (!assetsDir || !chromePath || !playwrightRoot)
  throw new Error("usage: studio_digest_dom.mjs <assets-dir> <chrome-path> <playwright-root> [port]");
// A bare command name (e.g. google-chrome on the CI runner) is resolved on PATH;
// an absolute path is used as given. A missing browser is an error, not a pass.
let executable = chromePath;
if (!path.isAbsolute(executable)) {
  const suffixes = process.platform === "win32" ? ["", ".exe", ".cmd", ".bat"] : [""];
  const found = (process.env.PATH ?? "")
    .split(path.delimiter)
    .filter(Boolean)
    .flatMap((dir) => suffixes.map((suffix) => path.join(dir, executable + suffix)))
    .find((candidate) => existsSync(candidate));
  if (!found) throw new Error("the browser " + executable + " is not on PATH");
  executable = found;
}
if (!existsSync(executable)) throw new Error("browser not found: " + executable);
const entrypoint = path.join(playwrightRoot, "node_modules", "playwright-core", "index.mjs");
await access(entrypoint);
const { chromium } = await import(pathToFileURL(entrypoint).href);

const OPERATION = "roster.save_collection.school.course";
const PLAN = {
  effect: "read-only",
  operation: OPERATION,
  title: "enrol",
  kind: "save_collection",
  fields: [
    { name: "school.course.course_id", attribute: "school.course.course_id", label: "course", control: "text", required: true, key: true },
    { name: "school.course.enrollments", attribute: "school.course.enrollments", label: "lines", control: "detail-set", role: "detail-set" },
    { name: "detail_digest", label: "digest", control: "text", required: true, readOnly: true, role: "detail-digest" },
  ],
  businessKey: ["school.course.course_id"],
  binding: "roster.course_roster",
  authorityLimits: ["form-is-not-execution-authority"],
};
const ok = (value) => ({ ok: true, value });
const calls = [];
const bridge = (method) => {
  calls.push(method);
  if (method.endsWith(".ListWorkspaces")) return ok([{ id: "W1", label: "Alpha" }]);
  if (method === "main.StudioBridge.ViewOperationForm") return ok(PLAN);
  if (method === "main.StudioBridge.StoredDerivedDigest") return ok({ digest: "sha256:stub" });
  if (method === "main.StudioBridge.ExecuteDerivedOperation")
    return ok({ operation: OPERATION, binding: "roster.course_roster", outcome: "conflict" });
  return { ok: false, failure: { code: "STUB_UNHANDLED", message: method } };
};
const RUNTIME = "export const Call = { ByName: (m, ...a) => Promise.resolve(window.__bridge(m, a)) };\n";

const types = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css" };
const root = path.resolve(assetsDir);
const server = http.createServer(async (req, res) => {
  try {
    if (req.url === "/wails/runtime.js") {
      res.writeHead(200, { "Content-Type": "text/javascript" });
      res.end(RUNTIME);
      return;
    }
    const rel = req.url === "/" ? "/index.html" : req.url.split("?")[0];
    const file = path.join(root, rel);
    if (!file.startsWith(root) || !existsSync(file)) { res.writeHead(404); res.end("not found"); return; }
    const body = await readFile(file);
    res.writeHead(200, { "Content-Type": types[path.extname(file)] || "application/octet-stream" });
    res.end(body);
  } catch (e) { res.writeHead(500); res.end(String(e)); }
});
await new Promise((r) => server.listen(port, "127.0.0.1", r));

const browser = await chromium.launch({ executablePath: executable, headless: true, args: ["--no-sandbox", "--disable-dev-shm-usage"] });
const observation = { pageErrors: [], resultText: "", digestValue: "", conflictShown: false, staleKeyRefused: false, staleKeyResultText: "", executeCallsAfterStaleKey: 0 };
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  page.on("pageerror", (e) => observation.pageErrors.push(e.message));
  await page.exposeFunction("__bridge", (m) => bridge(m));
  await page.goto(`http://127.0.0.1:${port}/`, { waitUntil: "domcontentloaded" });
  await page.waitForFunction(() => document.querySelector("#workspace")?.options.length > 0);
  await page.fill("#operation-id", OPERATION);
  await page.click("#view-operation-form");
  await page.waitForSelector(`button[data-execute-operation="${OPERATION}"]`);
  await page.fill('input[data-attribute="school.course.course_id"]', "1");
  await page.click('button[data-digest-refresh="detail_digest"]');
  await page.waitForFunction(() => document.querySelector('input[data-digest-input="detail_digest"]')?.value === "sha256:stub");
  observation.digestValue = await page.inputValue('input[data-digest-input="detail_digest"]');
  await page.click(`button[data-execute-operation="${OPERATION}"]`);
  await page.waitForFunction((op) => {
    const el = document.querySelector(`[data-execute-result="${op}"]`);
    return el && el.textContent && el.textContent.includes("conflict");
  }, OPERATION);
  observation.resultText = await page.textContent(`[data-execute-result="${OPERATION}"]`);
  observation.conflictShown = observation.resultText.includes("conflict");

  // Scenario 2 (B5 snapshot pin): change the business key AFTER the digest read.
  // The renderer must refuse before calling the Host execute, telling the caller
  // to refetch — the pinned digest names the old parent, not the new one.
  const executeBefore = calls.filter((m) => m === "main.StudioBridge.ExecuteDerivedOperation").length;
  await page.fill('input[data-attribute="school.course.course_id"]', "2");
  await page.click(`button[data-execute-operation="${OPERATION}"]`);
  await page.waitForFunction((op) => {
    const el = document.querySelector(`[data-execute-result="${op}"]`);
    return el && el.textContent && el.textContent.includes("再取得");
  }, OPERATION);
  observation.staleKeyResultText = await page.textContent(`[data-execute-result="${OPERATION}"]`);
  const executeAfter = calls.filter((m) => m === "main.StudioBridge.ExecuteDerivedOperation").length;
  observation.executeCallsAfterStaleKey = executeAfter - executeBefore;
  observation.staleKeyRefused = observation.staleKeyResultText.includes("再取得") && observation.executeCallsAfterStaleKey === 0;
} finally {
  await browser.close();
  server.close();
}
console.log(JSON.stringify(observation, null, 2));
if (!observation.conflictShown || !observation.staleKeyRefused || observation.pageErrors.length) process.exit(1);
