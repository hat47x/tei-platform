// Drives the product Studio (the Wails Desktop built from this checkout) to
// change one required cell of Studio's own definition and save it through
// Shared Acceptance (#4583). It talks to the real WebView2 over its DevTools
// port and clicks with real mouse input; it never calls a Bridge method
// itself and never writes the Source.
//
//   node studio_required_save.mjs --studio EXE --workspace DIR --work DIR [--port N]
//
// Writes <work>/studio-save-receipt.json. Exit 0 only when the Source on disk
// is exactly the hand-written expected bytes and the Studio's reported saved
// version matches an independent hash of those bytes.
import { createHash } from "node:crypto";
import { spawn } from "node:child_process";
import { cpSync, mkdirSync, readFileSync, readdirSync, statSync, writeFileSync, existsSync } from "node:fs";
import { join, relative, resolve, sep } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const args = Object.fromEntries(process.argv.slice(2).reduce((acc, value, i, all) =>
  (value.startsWith("--") ? [...acc, [value.slice(2), all[i + 1]]] : acc), []));
for (const name of ["studio", "workspace", "work"])
  if (!args[name]) throw Error(`--${name} is required`);
const studio = resolve(args.studio), root = resolve(args.workspace), work = resolve(args.work);
const port = Number(args.port ?? 9339);
const attribute = "studio.inspection_response.snapshot_fingerprint";
const sourcePath = "semantic/studio/inspection-response.tei.md";
const d2Warning = "validate warning: REQUIRED_NOT_CARRIED_BY_STORAGE";
const d2Error = "validate: PERSISTENCE_PRIMARY_KEY_UNMAPPED_ATTRIBUTE";
// The independent expectation: exactly this row changes, nothing else.
const rowBefore = "| snapshotFingerprint | std.text | no | Snapshot |";
const rowAfter = "| snapshotFingerprint | std.text | yes | Snapshot |";

const sha = (bytes) => "sha256:" + createHash("sha256").update(bytes).digest("hex");
function files(dir, base = root) {
  const out = {};
  const walk = (d) => {
    for (const name of readdirSync(d)) {
      const p = join(d, name);
      const rel = relative(base, p).split(sep).join("/");
      if (rel === ".tei" || rel.startsWith(".tei/")) continue; // derived ledger
      if (statSync(p).isDirectory()) walk(p); else out[rel] = readFileSync(p);
    }
  };
  walk(dir);
  return out;
}

mkdirSync(work, { recursive: true });
// D-2 copies the definition before the official save changes its one source row.
const pristine = join(work, "warning-dom-pristine");
cpSync(root, pristine, { recursive: true });
const before = files(root);
const original = before[sourcePath]?.toString("utf8");
if (!original || original.split(rowBefore).length !== 2 || original.includes(rowAfter))
  throw Error("the definition must hold the old row exactly once");
const expected = Buffer.from(original.replace(rowBefore, rowAfter), "utf8");

// The operator's grant lives outside the Workspace (Studio refuses otherwise).
const grantPath = join(work, "source-write-grant.json");
writeFileSync(grantPath, JSON.stringify({
  schema: "tei.studio.source-write-grant/v0", issuedBy: "operator:studio-required-save",
  writer: "tei-studio", workspace: root, sources: [sourcePath],
}));

const child = spawn(studio, ["-workspace", root, "-source-write-grant", grantPath,
  "-webview-debug-port", String(port)], { stdio: ["ignore", "pipe", "pipe"] });
let childLog = "";
child.stdout.on("data", (d) => { childLog += d; });
child.stderr.on("data", (d) => { childLog += d; });
let exited = null;
child.on("exit", (code) => { exited = code; });

async function until(what, fn, ms = 60000) {
  const deadline = Date.now() + ms;
  let last;
  while (Date.now() < deadline) {
    if (exited !== null) throw Error(`Studio exited (${exited}) while waiting for ${what}\n${childLog}`);
    try { last = await fn(); if (last) return last; } catch (e) { last = e; }
    await sleep(250);
  }
  throw Error(`timed out waiting for ${what}: ${last}`);
}

const target = await until("a WebView2 page", async () => {
  const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  return list.find((t) => t.type === "page" && t.url.includes("/workbench/"));
});
const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((ok, fail) => { ws.onopen = ok; ws.onerror = fail; });
let nextID = 0;
const waiting = new Map();
ws.onmessage = (event) => {
  const message = JSON.parse(event.data);
  if (message.id && waiting.has(message.id)) {
    waiting.get(message.id)(message);
    waiting.delete(message.id);
  }
};
const cdp = (method, params = {}) => new Promise((ok, fail) => {
  const id = ++nextID;
  waiting.set(id, (m) => (m.error ? fail(Error(`${method}: ${m.error.message}`)) : ok(m.result)));
  ws.send(JSON.stringify({ id, method, params }));
});
const page = async (expression) => {
  const r = await cdp("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw Error(r.exceptionDetails.text);
  return r.result.value;
};
// A real mouse click at the element's centre, not element.click().
async function click(selector) {
  const box = await until(`${selector} to be clickable`, () => page(`(() => {
    const e = document.querySelector(${JSON.stringify(selector)});
    if (!e || e.disabled || e.hidden) return null;
    e.scrollIntoView({block: "center"});
    const r = e.getBoundingClientRect();
    return {x: r.left + r.width / 2, y: r.top + r.height / 2};
  })()`));
  for (const type of ["mousePressed", "mouseReleased"])
    await cdp("Input.dispatchMouseEvent", { type, x: box.x, y: box.y, button: "left", clickCount: 1 });
}

const result = { schema: "tei.reference.studio-required-save/v0", studio: { path: studio, digest: sha(readFileSync(studio)) },
  workspace: root, sourcePath, attribute, transport: "webview2-devtools-mouse-input" };
try {
  await until("the Workspace catalog", () => page(
    `document.querySelectorAll('#subjects button.subject').length > 0`));
  const subjectSelector = await until("the attribute in the list", () => page(`(() => {
    const all = Array.from(document.querySelectorAll('#subjects button.subject'));
    const i = all.findIndex(b => b.querySelector('small')?.textContent?.trim() ===
      'semantic-attribute · ${attribute}');
    return i < 0 ? null : '#subjects button.subject:nth-of-type(' + (i + 1) + ')';
  })()`));
  // nth-of-type is relative to siblings; mark the button instead for a stable click.
  await page(`(() => { const all = Array.from(document.querySelectorAll('#subjects button.subject'));
    all.find(b => b.querySelector('small')?.textContent?.trim() === 'semantic-attribute · ${attribute}')
      .setAttribute('data-save-loop-target', ''); })()`);
  void subjectSelector;
  await click("[data-save-loop-target]");
  await click("#review-required");
  const review = await until("the Shared Acceptance Review", () => page(`(() => {
    const s = document.querySelector('#required-save-status');
    return s?.dataset.state === 'reviewed' || s?.dataset.state === 'refused'
      ? {state: s.dataset.state, status: s.textContent, review: document.querySelector('#required-review').textContent}
      : null; })()`));
  result.review = review;
  if (review.state !== "reviewed") throw Error("Review was refused: " + review.status);
  if (Buffer.compare(readFileSync(join(root, sourcePath)), before[sourcePath]) !== 0)
    throw Error("Review changed the Source");
  await click("#accept-required");
  const saved = await until("the saved version", () => page(`(() => {
    const s = document.querySelector('#required-save-status');
    if (s?.dataset.state === 'saved') return {...s.dataset, status: s.textContent};
    if (s?.dataset.state === 'refused' || s?.dataset.state === 'unknown') return {failed: s.textContent};
    return null; })()`));
  if (saved.failed) throw Error("Accept failed: " + saved.failed);
  result.saved = saved;

  // A second Accept of the same Review is impossible from the UI: the button
  // is disabled once the candidate is spent.
  result.acceptDisabledAfterSave = await page(`document.querySelector('#accept-required').disabled`);
} finally {
  ws.close();
  child.kill();
}

// Independent checks, made from the disk and the hand-written expectation.
const after = files(root);
const actual = after[sourcePath];
result.sourceIsExpected = Buffer.compare(actual, expected) === 0;
result.sourceFingerprint = sha(actual);
result.manifestFingerprint = sha(before["tei.workspace.yaml"]);
result.reportedMatchesDisk = result.saved.savedSourceFingerprint === result.sourceFingerprint &&
  result.saved.savedSourcePath === sourcePath &&
  /^sha256:[a-f0-9]{64}$/.test(result.saved.savedSnapshotFingerprint ?? "");
result.untouched = Object.keys(before).filter((p) => p !== sourcePath)
  .every((p) => after[p] && Buffer.compare(after[p], before[p]) === 0) &&
  Object.keys(after).every((p) => p in before);
result.decisionRecordExists = existsSync(join(root, ...result.saved.decisionRecord.split("/")));
result.ok = result.sourceIsExpected && result.reportedMatchesDisk && result.untouched &&
  result.decisionRecordExists && result.acceptDisabledAfterSave === true;
result.warningDom = await runD2WarningDom();
result.ok = result.ok && result.warningDom.ok === true;
writeFileSync(join(work, "studio-save-receipt.json"), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify(result, null, 2));
process.exit(result.ok ? 0 : 1);

// D-2: real Studio DOM controls for validation warnings. The committed definition
// has only semantic sources, so REQUIRED_NOT_CARRIED_BY_STORAGE (a warning on a
// required semantic attribute mapped to a nullable column) cannot be shown there.
// Working copies get a persistence mapping; the Studio's own Review text and
// Accept button, reached over WebView2 DevTools with real mouse input, are the
// measurement surface. Disk bytes are checked independently after each case.
function buildWarningWorkspace(dest, withError) {
  cpSync(pristine, dest, { recursive: true });
  const manifestPath = join(dest, "tei.workspace.yaml");
  const manifest = readFileSync(manifestPath, "utf8");
  if (!manifest.includes("  - semantic\n")) throw Error("D-2 fixture needs the semantic source entry");
  writeFileSync(manifestPath, manifest.replace("  - semantic\n", "  - semantic\n  - databases\n"));
  const db = join(dest, "databases", "studio-core");
  mkdirSync(join(db, "persistence"), { recursive: true });
  writeFileSync(join(db, "database.tei"),
    "database studio_core {\n    kind relational\n    ownership managed-here\n    uses semantic studio\n}\n");
  writeFileSync(join(db, "persistence", "response.tei"), [
    "persist studio_core.response {",
    "    database studio_core",
    "    semantic studio.inspection_response",
    "    table public.responses",
    "    column studio.inspection_response.schema_version -> schema_version storage varchar required",
    "    column studio.inspection_response.snapshot_fingerprint -> fingerprint storage varchar optional",
    withError
      ? "    primary-key studio.inspection_response.missing"
      : "    primary-key studio.inspection_response.schema_version",
    "}",
    "",
  ].join("\n"));
}

async function runD2WarningCase(mode, casePort) {
  const caseRoot = join(work, "warning-dom", mode);
  const workspace = join(caseRoot, "workspace");
  const caseWork = join(caseRoot, "out");
  mkdirSync(caseWork, { recursive: true });
  buildWarningWorkspace(workspace, mode === "warning-and-error");

  const before = files(workspace, workspace);
  const original = before[sourcePath]?.toString("utf8");
  if (!original || original.split(rowBefore).length !== 2 || original.includes(rowAfter))
    throw Error(`D-2 ${mode}: the fixture must hold the old row exactly once`);
  const expected = Buffer.from(original.replace(rowBefore, rowAfter), "utf8");
  const grantPath = join(caseWork, "source-write-grant.json");
  writeFileSync(grantPath, JSON.stringify({
    schema: "tei.studio.source-write-grant/v0", issuedBy: "operator:studio-required-save",
    writer: "tei-studio", workspace, sources: [sourcePath],
  }));

  const child = spawn(studio, ["-workspace", workspace, "-source-write-grant", grantPath,
    "-webview-debug-port", String(casePort)], { stdio: ["ignore", "pipe", "pipe"] });
  let childLog = "";
  child.stdout.on("data", (d) => { childLog += d; });
  child.stderr.on("data", (d) => { childLog += d; });
  let exited = null, ws = null;
  child.on("exit", (code) => { exited = code; });

  const pollUntil = async (what, fn, ms = 60000) => {
    const deadline = Date.now() + ms;
    let last;
    while (Date.now() < deadline) {
      if (exited !== null) throw Error(`Studio exited (${exited}) while waiting for ${what}\n${childLog}`);
      try { last = await fn(); if (last) return last; } catch (e) { last = e; }
      await sleep(250);
    }
    throw Error(`timed out waiting for ${what}: ${last}`);
  };

  let review, staleReview, saved, acceptDisabledAfterSave;
  try {
    const target = await pollUntil("a WebView2 page", async () => {
      const list = await (await fetch(`http://127.0.0.1:${casePort}/json/list`)).json();
      return list.find((t) => t.type === "page" && t.url.includes("/workbench/"));
    });
    ws = new WebSocket(target.webSocketDebuggerUrl);
    await new Promise((ok, fail) => { ws.onopen = ok; ws.onerror = fail; });
    let nextID = 0;
    const waiting = new Map();
    ws.onmessage = (event) => {
      const message = JSON.parse(event.data);
      if (message.id && waiting.has(message.id)) {
        waiting.get(message.id)(message);
        waiting.delete(message.id);
      }
    };
    const cdp = (method, params = {}) => new Promise((ok, fail) => {
      const id = ++nextID;
      waiting.set(id, (m) => (m.error ? fail(Error(`${method}: ${m.error.message}`)) : ok(m.result)));
      ws.send(JSON.stringify({ id, method, params }));
    });
    const page = async (expression) => {
      const r = await cdp("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
      if (r.exceptionDetails) throw Error(r.exceptionDetails.text);
      return r.result.value;
    };
    async function click(selector) {
      const box = await pollUntil(`${selector} to be clickable`, () => page(`(() => {
        const e = document.querySelector(${JSON.stringify(selector)});
        if (!e || e.disabled || e.hidden) return null;
        e.scrollIntoView({block: "center"});
        const r = e.getBoundingClientRect();
        return {x: r.left + r.width / 2, y: r.top + r.height / 2};
      })()`));
      for (const type of ["mousePressed", "mouseReleased"])
        await cdp("Input.dispatchMouseEvent", { type, x: box.x, y: box.y, button: "left", clickCount: 1 });
    }
    const readReview = () => page(`(() => {
      const s = document.querySelector('#required-save-status');
      return s?.dataset.state === 'reviewed' || s?.dataset.state === 'refused'
        ? {state: s.dataset.state, status: s.textContent,
           review: document.querySelector('#required-review').textContent,
           acceptDisabled: document.querySelector('#accept-required').disabled}
        : null; })()`);

    await pollUntil("the Workspace catalog", () => page(
      `document.querySelectorAll('#subjects button.subject').length > 0`));
    await page(`(() => {
      const all = Array.from(document.querySelectorAll('#subjects button.subject'));
      const b = all.find(x => x.querySelector('small')?.textContent?.trim() ===
        'semantic-attribute · ${attribute}');
      if (!b) throw Error('the warning attribute was not listed');
      b.setAttribute('data-save-loop-target', '');
    })()`);
    await click("[data-save-loop-target]");
    await click("#review-required");
    review = await pollUntil("the Shared Acceptance Review", readReview);

    if (mode === "warning-and-error") {
      const after = files(workspace, workspace);
      const unchanged = Buffer.compare(after[sourcePath], before[sourcePath]) === 0;
      const ok = review.state === "refused" && review.acceptDisabled === true &&
        review.status.includes("受理不可") && review.review.includes(d2Warning) &&
        review.review.includes(d2Error) && unchanged;
      return { mode, ok, review, sourceUnchanged: unchanged };
    }

    if (mode === "stale") {
      // The inspection snapshot is bound to the inspected Source. Changing a
      // semantic source file after Review changes the World/SourceIndex
      // fingerprint, so asking for a new Review with the old snapshot must be
      // refused and must not show a "validate warning:" line.
      if (review.state !== "reviewed") throw Error("D-2 stale: the initial Review must be reviewed");
      const sourceFile = join(workspace, sourcePath);
      writeFileSync(sourceFile, readFileSync(sourceFile, "utf8") + "\n<!-- D-2 stale snapshot after Review -->\n");
      const afterChange = files(workspace, workspace);
      await click("#review-required");
      staleReview = await pollUntil("the stale-snapshot refusal", async () => {
        const r = await readReview();
        return r?.state === "refused" ? r : null;
      });
      const after = files(workspace, workspace);
      const unchanged = Object.keys(afterChange).every((p) => after[p] && Buffer.compare(after[p], afterChange[p]) === 0) &&
        Object.keys(after).every((p) => p in afterChange);
      const ok = staleReview.acceptDisabled === true &&
        !staleReview.review.includes("validate warning:") &&
        staleReview.status.includes("Reviewを取得できません") && unchanged;
      return { mode, ok, review, staleReview, sourceUnchanged: unchanged };
    }

    // warnings-only: accept enabled, click saves exactly the required=yes row.
    if (review.state !== "reviewed" || review.acceptDisabled !== false)
      throw Error("D-2 warnings-only: Review must be acceptable");
    if (review.review.split(d2Warning).length - 1 !== 1)
      throw Error(`D-2 warnings-only: expected exactly one ${d2Warning}`);
    await click("#accept-required");
    saved = await pollUntil("the saved version", () => page(`(() => {
      const s = document.querySelector('#required-save-status');
      if (s?.dataset.state === 'saved') return {...s.dataset, status: s.textContent};
      if (s?.dataset.state === 'refused' || s?.dataset.state === 'unknown') return {failed: s.textContent};
      return null; })()`));
    if (saved.failed) throw Error("D-2 warnings-only: Accept failed: " + saved.failed);
    acceptDisabledAfterSave = await page(`document.querySelector('#accept-required').disabled`);
  } finally {
    if (ws) ws.close();
    child.kill();
  }

  const after = files(workspace, workspace);
  const sourceIsExpected = Buffer.compare(after[sourcePath], expected) === 0;
  const untouched = Object.keys(before).filter((p) => p !== sourcePath)
    .every((p) => after[p] && Buffer.compare(after[p], before[p]) === 0) &&
    Object.keys(after).every((p) => p in before);
  const reportedMatchesDisk = saved.savedSourceFingerprint === sha(after[sourcePath]) &&
    saved.savedSourcePath === sourcePath && /^sha256:[a-f0-9]{64}$/.test(saved.savedSnapshotFingerprint ?? "");
  const decisionRecordExists = existsSync(join(workspace, ...saved.decisionRecord.split("/")));
  const ok = sourceIsExpected && untouched && reportedMatchesDisk &&
    decisionRecordExists && acceptDisabledAfterSave === true && review.review.split(d2Warning).length - 1 === 1;
  return { mode, ok, review, saved, acceptDisabledAfterSave,
    sourceIsExpected, untouched, reportedMatchesDisk, decisionRecordExists };
}

async function runD2WarningDom() {
  const cases = [];
  for (const [i, mode] of ["warnings-only", "warning-and-error", "stale"].entries()) {
    const outcome = await runD2WarningCase(mode, port + i + 1);
    console.log("D2-CASE " + JSON.stringify(outcome));
    cases.push(outcome);
  }
  return { schema: "tei.reference.studio-required-warning-dom/v0", cases,
    ok: cases.every((c) => c.ok === true) };
}
