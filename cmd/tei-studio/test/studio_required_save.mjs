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
import { mkdirSync, readFileSync, readdirSync, statSync, writeFileSync, existsSync } from "node:fs";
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
// The independent expectation: exactly this row changes, nothing else.
const rowBefore = "| snapshotFingerprint | std.text | no | Snapshot |";
const rowAfter = "| snapshotFingerprint | std.text | yes | Snapshot |";

const sha = (bytes) => "sha256:" + createHash("sha256").update(bytes).digest("hex");
function files(dir) {
  const out = {};
  const walk = (d) => {
    for (const name of readdirSync(d)) {
      const p = join(d, name);
      const rel = relative(root, p).split(sep).join("/");
      if (rel === ".tei" || rel.startsWith(".tei/")) continue; // derived ledger
      if (statSync(p).isDirectory()) walk(p); else out[rel] = readFileSync(p);
    }
  };
  walk(dir);
  return out;
}

mkdirSync(work, { recursive: true });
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
result.reportedMatchesDisk = result.saved.resultBasis === "accept-response" &&
  result.saved.savedSourceFingerprint === result.sourceFingerprint &&
  result.saved.savedSourcePath === sourcePath &&
  /^sha256:[a-f0-9]{64}$/.test(result.saved.savedSnapshotFingerprint ?? "");
result.untouched = Object.keys(before).filter((p) => p !== sourcePath)
  .every((p) => after[p] && Buffer.compare(after[p], before[p]) === 0) &&
  Object.keys(after).every((p) => p in before);
result.decisionRecordExists = existsSync(join(root, ...result.saved.decisionRecord.split("/")));
result.ok = result.sourceIsExpected && result.reportedMatchesDisk && result.untouched &&
  result.decisionRecordExists && result.acceptDisabledAfterSave === true;
writeFileSync(join(work, "studio-save-receipt.json"), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify(result, null, 2));
process.exit(result.ok ? 0 : 1);
