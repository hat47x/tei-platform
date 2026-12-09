import fs from "node:fs";
import path from "node:path";
import { decodeAllFrames, collectSession, evaluateFailOn } from "./collect-session.mjs";

function mergeCounter(into, from) {
  for (const [k, v] of Object.entries(from ?? {})) into[k] = (into[k] || 0) + v;
}

/**
 * Measure one measurement cycle: decode + collect several Session logs and
 * aggregate the summary fields the knowledge index tracks. Reuses the same
 * collectSession the single-session collector uses, so a cycle and a single
 * collection can never disagree about one session's numbers.
 */
export async function measureCycle(inputs) {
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
    const collected = collectSession(decoded.text, {});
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
 * counts from `result.calls`, so the aggregate passes one error-marked row per
 * real error; the other keys read the merged counters directly.
 */
export function evaluateCycleFailOn(cycle, failOn) {
  const fakeCalls = Array.from({ length: cycle.totals.errors }, () => ({ resultIsError: true }));
  return evaluateFailOn(
    {
      calls: fakeCalls,
      unknownToolNames: cycle.unknownToolNames,
      missingArgs: cycle.missingArgs,
      errorFamilies: cycle.errorFamilies,
    },
    failOn);
}

async function main() {
  const argv = process.argv.slice(2);
  if (argv.length === 0 || argv[0] === "-h" || argv[0] === "--help") {
    console.error("usage: node measure-cycle.mjs <session-dir|file>... [-o out.json] [--fail-on <key>=<max>[,...]]");
    console.error("  aggregates several Session logs into one cycle summary: totals, unknown tool");
    console.error("  names, error families, missing arguments, and duplicate-scan executions.");
    process.exit(2);
  }
  let out = null;
  let failOn = null;
  const inputs = [];
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "-o") { out = argv[++i]; continue; }
    if (argv[i] === "--fail-on") { failOn = argv[++i]; continue; }
    inputs.push(argv[i]);
  }
  const cycle = await measureCycle(inputs);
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
