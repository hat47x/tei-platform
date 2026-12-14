import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { decodeAllFrames, collectSession, evaluateFailOn } from "./collect-session.mjs";

function mergeCounter(into, from) {
  for (const [k, v] of Object.entries(from ?? {})) into[k] = (into[k] || 0) + v;
}

/**
 * Recent active Session logs, newest first. Scans `$DSH_HOME/sessions/<cwd>/session-<id>/`
 * (the layout the collector reads) and keeps logs written within the window, so a
 * measurement cycle is one command instead of naming paths by hand. The log
 * file's own mtime is the freshness signal: it grows while the session runs.
 */
export function pickRecentSessions({
  root = process.env.DSH_HOME
    ? path.join(process.env.DSH_HOME, "sessions")
    : path.join(os.homedir(), ".dsh", "sessions"),
  activeWithinMs = 4 * 60 * 60 * 1000,
  limit = 4,
  cwdSubstring = null,
  nowMs = Date.now(),
  statFile = fs.statSync,
  readDir = fs.readdirSync,
} = {}) {
  const found = [];
  let cwdDirs;
  try {
    cwdDirs = readDir(root, { withFileTypes: true });
  } catch {
    return found;
  }
  for (const cwdEntry of cwdDirs) {
    if (!cwdEntry.isDirectory()) continue;
    if (cwdSubstring && !cwdEntry.name.toLowerCase().includes(cwdSubstring.toLowerCase())) continue;
    const cwdPath = path.join(root, cwdEntry.name);
    let sessionDirs;
    try {
      sessionDirs = readDir(cwdPath, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const sessEntry of sessionDirs) {
      if (!sessEntry.isDirectory() || !sessEntry.name.startsWith("session-")) continue;
      const log = path.join(cwdPath, sessEntry.name, "session.v4.jsonl.zstd");
      let mtimeMs;
      try {
        mtimeMs = statFile(log).mtimeMs;
      } catch {
        continue;
      }
      if (nowMs - mtimeMs > activeWithinMs) continue;
      found.push({ log, mtimeMs });
    }
  }
  found.sort((a, b) => b.mtimeMs - a.mtimeMs);
  return found.slice(0, limit).map((f) => f.log);
}

/**
 * Measure one measurement cycle: decode + collect several Session logs and
 * aggregate the summary fields the knowledge index tracks. Reuses the same
 * collectSession the single-session collector uses, so a cycle and a single
 * collection can never disagree about one session's numbers.
 */
export async function measureCycle(inputs, { sinceMs = null } = {}) {
  const sessions = [];
  const totals = { calls: 0, errors: 0 };
  const unknownToolNames = {};
  const errorFamilies = {};
  const missingArgs = {};
  const duplicateScanUses = {};
  for (const input of inputs) {
    let file = input;
    if (fs.existsSync(file) && fs.statSync(file).isDirectory()) {
      file = path.join(file, "session.v4.jsonl.zstd");
    }
    const decoded = await decodeAllFrames(fs.readFileSync(file));
    const collected = collectSession(decoded.text, sinceMs === null ? {} : { sinceMs });
    const calls = collected.calls ?? [];
    const errors = calls.filter((c) => c.resultIsError === true).length;
    const sessionUnknown = collected.unknownToolNames ?? {};
    sessions.push({
      sessionId: collected.sessionId ?? path.basename(path.dirname(path.resolve(file))),
      sourceFile: path.resolve(file),
      calls: calls.length,
      errors,
      errorRate: calls.length ? errors / calls.length : 0,
      unknownTools: Object.values(sessionUnknown).reduce((a, b) => a + b, 0),
      duplicateScanExecutions: Object.values(collected.duplicateScanUses ?? {})
        .reduce((a, b) => a + b, 0),
    });
    totals.calls += calls.length;
    totals.errors += errors;
    mergeCounter(unknownToolNames, sessionUnknown);
    mergeCounter(errorFamilies, collected.errorFamilies);
    mergeCounter(missingArgs, collected.missingArgs);
    mergeCounter(duplicateScanUses, collected.duplicateScanUses);
  }
  return {
    sessions,
    totals: {
      ...totals,
      errorRate: totals.calls ? totals.errors / totals.calls : 0,
      unknownTools: Object.values(unknownToolNames).reduce((a, b) => a + b, 0),
      duplicateScanExecutions: Object.values(duplicateScanUses)
        .reduce((a, b) => a + b, 0),
    },
    unknownToolNames,
    errorFamilies,
    missingArgs,
    duplicateScanUses,
  };
}

/**
 * Apply the single-session --fail-on semantics to a cycle aggregate. `errors=`
 * and `errorRate=` both read `result.calls`, so the aggregate passes one row per
 * real call (errors marked, the rest not) and both keys compute correctly; the
 * other keys read the merged counters directly.
 */
export function evaluateCycleFailOn(cycle, failOn) {
  const fakeCalls = [
    ...Array.from({ length: cycle.totals.errors }, () => ({ resultIsError: true })),
    ...Array.from({ length: cycle.totals.calls - cycle.totals.errors },
      () => ({ resultIsError: false })),
  ];
  return evaluateFailOn(
    {
      calls: fakeCalls,
      unknownToolNames: cycle.unknownToolNames,
      missingArgs: cycle.missingArgs,
      errorFamilies: cycle.errorFamilies,
      duplicateScanUses: cycle.duplicateScanUses,
    },
    failOn);
}

async function main() {
  const argv = process.argv.slice(2);
  if (argv.length === 0 || argv[0] === "-h" || argv[0] === "--help") {
    console.error("usage: node measure-cycle.mjs <session-dir|file>... | --auto [--active-within <min>] [--limit <n>] [--cwd-substring <s>] [--since <iso>] [-o out.json] [--fail-on <key>=<max>[,...]]");
    console.error("  aggregates several Session logs into one cycle summary: totals, unknown tool");
    console.error("  names, error families, missing arguments, and duplicate-scan executions.");
    process.exit(2);
  }
  let out = null;
  let failOn = null;
  let auto = false;
  let since = null;
  let activeWithinMin = 240;
  let limit = 4;
  let cwdSubstring = null;
  const inputs = [];
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "-o") { out = argv[++i]; continue; }
    if (argv[i] === "--fail-on") { failOn = argv[++i]; continue; }
    if (argv[i] === "--auto") { auto = true; continue; }
    if (argv[i] === "--since") { since = argv[++i]; continue; }
    if (argv[i] === "--active-within") {
      activeWithinMin = Number(argv[++i]);
      if (!Number.isFinite(activeWithinMin) || activeWithinMin < 0) {
        console.error(`--active-within: expected a non-negative number of minutes, got "${argv[i]}"`);
        process.exit(2);
      }
      continue;
    }
    if (argv[i] === "--limit") {
      limit = Number(argv[++i]);
      if (!Number.isInteger(limit) || limit < 1) {
        console.error(`--limit: expected a positive integer, got "${argv[i]}"`);
        process.exit(2);
      }
      continue;
    }
    if (argv[i] === "--cwd-substring") { cwdSubstring = argv[++i]; continue; }
    inputs.push(argv[i]);
  }
  if (auto && inputs.length > 0) {
    console.error("--auto cannot be combined with explicit session paths: drop --auto, or drop the paths");
    process.exit(2);
  }
  if (auto && inputs.length === 0) {
    inputs.push(...pickRecentSessions({ activeWithinMs: activeWithinMin * 60 * 1000, limit, cwdSubstring }));
    if (inputs.length === 0) {
      console.error("--auto: no active Session logs found under $DSH_HOME/sessions within the window");
      process.exit(2);
    }
    console.error(`--auto picked ${inputs.length} recent Session logs`);
  }
  let sinceMs = null;
  if (since !== null) {
    const parsed = Date.parse(since);
    if (!Number.isFinite(parsed)) {
      console.error(`--since: expected an ISO timestamp, got "${since}"`);
      process.exit(2);
    }
    sinceMs = parsed;
  }
  const cycle = await measureCycle(inputs, { sinceMs });
  if (sinceMs !== null) cycle.since = new Date(sinceMs).toISOString();
  const text = JSON.stringify(cycle, null, 2);
  if (out) fs.writeFileSync(out, text);
  else console.log(text);
  if (out) console.error(`wrote ${out} (${text.length} bytes)`);

  if (failOn) {
    const verdict = evaluateCycleFailOn(cycle, failOn);
    if (verdict.error) {
      console.error(verdict.error);
      process.exit(2);
    }
    if (verdict.exceeded?.length > 0) {
      console.error(`--fail-on exceeded: ${verdict.exceeded.join("; ")}`);
      process.exit(1);
    }
  }
}

const invokedDirectly = process.argv[1]
  && import.meta.url === (await import("node:url")).pathToFileURL(path.resolve(process.argv[1])).href;
if (invokedDirectly) {
  main().catch((e) => { console.error(e); process.exit(1); });
}
