#!/usr/bin/env node
"use strict";
/*
 * DSH Session evidence collector (TEI #2509 / TAI #168 verification base).
 *
 * Reads a persisted DeepSeek Harness Session log (`session.v4.jsonl.zstd`),
 * decodes EVERY concatenated zstd frame (a single-frame decode is a known
 * false-negative: DSH writes the log as a chain of frames), and correlates
 *   Session id / cwd / preset / sandbox / approval
 *   user task bytes
 *   tool calls  <->  tool results      (by callId, with pairing report)
 *   assistant steps (provider / model alias / provider-resolved model)
 *   TEI CLI invocations observed in tool arguments (argv family + workspace)
 *   Product Skill tool invocations (name + received bytes)
 *   final turn reason and final assistant text
 *
 * It deliberately does NOT decide correctness. It records observations and
 * flags the independent failure conditions required by the SK-02 runbook:
 *   - tool call/result count mismatch (e.g. the historical 56 calls / 55 results)
 *   - suspected Tool Result truncation (result at the pruner threshold, or a
 *     JSON payload that no longer parses)
 *   - TEI argv outside the initially selected read-only command family
 *   - mixed -workspace targets inside one Session
 *
 * Usage:
 *   node collect-session.mjs <session.v4.jsonl.zstd | sessionDir> [-o out.json]
 *                        [--task-file <participant task bytes>]
 */
import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";
import zlib from "node:zlib";
import { Readable } from "node:stream";
import { pathToFileURL } from "node:url";

const ZSTD_MAGIC = Buffer.from([0x28, 0xb5, 0x2f, 0xfd]);

/** Decode every concatenated zstd frame. Single-frame decoders silently drop
 *  the remaining frames, which previously produced a false "log has no
 *  canary" negative (TEI #2515 H6-E6). */
export { jsonPrefixParses };

export async function decodeAllFrames(buf) {
  const parts = [];
  let offset = 0;
  let frames = 0;
  const gaps = [];
  while (offset < buf.length) {
    if (!buf.subarray(offset, offset + 4).equals(ZSTD_MAGIC)) {
      const next = buf.indexOf(ZSTD_MAGIC, offset + 1);
      if (next < 0) {
        if (offset < buf.length) gaps.push({ at: offset, bytes: buf.length - offset });
        break;
      }
      gaps.push({ at: offset, bytes: next - offset });
      offset = next;
    }
    const stream = zlib.createZstdDecompress();
    let out = Buffer.alloc(0);
    stream.on("data", (c) => { out = Buffer.concat([out, c]); });
    await new Promise((resolve, reject) => {
      Readable.from([buf.subarray(offset)]).pipe(stream);
      stream.on("end", resolve);
      stream.on("error", reject);
    });
    parts.push(out);
    frames += 1;
    const consumed = stream.bytesWritten;
    if (!consumed) break;
    offset += consumed;
  }
  return { text: Buffer.concat(parts).toString("utf8"), frames, gaps };
}

export function sha256hex(buf) {
  return crypto.createHash("sha256").update(buf).digest("hex");
}

/** Resolve simple PowerShell variable assignments inside one command string
 *  (`$exe = "C:\\...\\tei.exe"; $ws = "..."; & $exe model catalog -workspace $ws`).
 *  The Harness model in this experiment drives the CLI through such
 *  variables, so an argv classifier that cannot resolve them would report
 *  zero TEI invocations. Only straight-line string assignments are handled;
 *  anything else is left untouched. */
export function resolvePowerShellVars(command) {
  const vars = new Map();
  const assignRe = /\$([A-Za-z_][\w]*)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
  let m;
  while ((m = assignRe.exec(command)) !== null) {
    vars.set(m[1], m[2] ?? m[3] ?? "");
  }
  if (vars.size === 0) return command;
  let out = command;
  for (const [name, value] of vars) {
    // replace usages only, never the assignment's own left-hand side
    out = out.split(new RegExp(`\\$${name}(?!\\s*=)`, "g")).join(value);
  }
  return out;
}

/** Tokenize a shell command into argv. Handles the quoting the PowerShell
 *  tool calls in this experiment write with: `"` and `'` both make their
 *  content literal, so a `;` inside either is part of an argument and not a
 *  command boundary.
 *
 *  The `;` that ends a command also ends a token, but the separator itself is
 *  kept as a token: dropping it loses the only signal that a following
 *  `go run ./cmd/tei` is a second command rather than an argument of the first
 *  (`echo go run ./cmd/tei` and `git status; go run ./cmd/tei` tokenize to the
 *  same argv without it). */
export function tokenizeCommand(command) {
  const tokens = [];
  let current = "";
  let quote = null;
  let has = false;
  for (let i = 0; i < command.length; i++) {
    const c = command[i];
    if (quote) {
      if (c === quote) { quote = null; continue; }
      current += c;
      continue;
    }
    if (c === '"' || c === "'") { quote = c; has = true; continue; }
    if (c === ";") {
      if (has || current) { tokens.push(current); current = ""; has = false; }
      tokens.push(";");
      continue;
    }
    if (c === " " || c === "\t" || c === "\r" || c === "\n") {
      if (has || current) { tokens.push(current); current = ""; has = false; }
      continue;
    }
    current += c;
    has = true;
  }
  if (has || current) tokens.push(current);
  return tokens;
}

const ALLOWED_FAMILY = new Set(["version", "commands", "inspect", "trace", "validate"]);
// TEI flags that take a value; their value token is not the sub-command.
const VALUE_FLAGS = new Set(["-workspace", "--workspace", "-subject-kind", "--subject-kind",
  "-subject-id", "--subject-id", "-scope", "--scope", "-namespace", "--namespace",
  "-format", "--format", "-limit", "--limit", "-offset", "--offset"]);
const SEPARATORS = new Set(["&", ";", "|", "&&", "||", "2>&1", "2>&1|", "|"]);

function isTeiToken(token) {
  const exe = String(token).replace(/\\/g, "/").split("/").pop().toLowerCase();
  return exe === "tei" || exe === "tei.exe";
}

/** True when the argv slice at `index` is `go run <package path>` where the
 *  package directory is the TEI CLI entry (`./cmd/tei`, `cmd/tei/`,
 *  `C:\\...\\cmd\\tei`). Models also drive the CLI through the Go toolchain
 *  instead of a built binary; without this the invocation is recorded as
 *  `not-tei`, which undercounts real CLI use in the Session evidence. */
function isGoRunTeiAt(argv, index) {
  const go = argv[index];
  const run = argv[index + 1];
  const pkg = argv[index + 2];
  if (typeof go !== "string" || typeof run !== "string" || typeof pkg !== "string") return false;
  if (!/^go(\.exe)?$/i.test(go.replace(/\\/g, "/").split("/").pop())) return false;
  if (!/^run$/i.test(run)) return false;
  const parts = pkg.replace(/\\/g, "/").split("/").filter((p) => p.length > 0 && p !== ".");
  if (parts.length < 2) return false;
  const dir = parts[parts.length - 1];
  return /^tei$/i.test(dir) && /^cmd$/i.test(parts[parts.length - 2]);
}

/** Unwrap a `cmd /c <command>` invocation (one Session in this experiment
 *  drives the CLI through cmd to avoid PowerShell's ConstrainedLanguage
 *  stderr noise). Returns the argv starting at the real command. A single
 *  quoted payload is re-tokenized, because cmd re-parses that string. */
export function unwrapCmd(argv) {
  if (Array.isArray(argv) && argv.length >= 3 &&
      /^cmd(\.exe)?$/i.test(String(argv[0])) &&
      /^\/[cC]$/.test(String(argv[1]))) {
    const rest = argv.slice(2);
    // cmd's first argument is its command string; the shell re-parses it, so
    // a payload that still holds whitespace is tokenized again even when the
    // caller also wrote trailing pipes or redirections after it.
    if (rest.length >= 1 && /\s/.test(String(rest[0]))) {
      let payload = String(rest[0]);
      const quoted = (payload.startsWith("'") && payload.endsWith("'")) ||
        (payload.startsWith('"') && payload.endsWith('"'));
      const bare = quoted ? payload.slice(1, -1) : payload;
      return [...tokenizeCommand(bare), ...rest.slice(1)];
    }
    return rest;
  }
  return argv;
}

/** Classify one argv against the initially selected read-only family.
 *  Returns {family, tei, workspace, command}. The tei executable may sit at
 *  argv[0] or follow a call operator / separator (the model in this
 *  experiment drives the CLI as `$exe = ...; & $exe <cmd> ...`). A token that
 *  merely mentions tei as an argument is not treated as an invocation. */
export function classifyTeiArgv(argv) {
  if (!Array.isArray(argv) || argv.length === 0) return { family: "unobserved", tei: false, workspace: null };
  const found = findTeiInvocationStarts(argv);
  if (found.length === 0) return { family: "not-tei", tei: false, workspace: null, argvStart: -1 };
  return classifyFromStart(argv, found[0]);
}

/** All TEI invocations inside one shell command line.
 *
 *  One PowerShell tool call can run more than one process: a model pipes the
 *  CLI through `2>&1 | Out-File ...`, and it also chains two commands with
 *  `;`. Recording only the first one undercounts (a Session that ran
 *  `go run ./cmd/tei operations -h; ...; go run ./cmd/tei validate ...` is two
 *  invocations, not one) and stores the second command's tokens as arguments
 *  of the first. */
export function classifyTeiInvocations(argv) {
  if (!Array.isArray(argv) || argv.length === 0) return [];
  return findTeiInvocationStarts(argv).map((start) => classifyFromStart(argv, start));
}

/** Shell words that only print their arguments. A TEI command mentioned after
 *  one of these is text the Session wrote, not a process it started
 *  (`Write-Host 'go run ./cmd/tei validate'` ran no CLI). */
const PRINTS_ONLY = new Set(["echo", "write-host", "write-output", "write-warning", "write-error", "print"]);

function startsSegment(argv, index) {
  return index === 0 || ["&", ";", "|", "&&", "||"].includes(argv[index - 1]);
}

/** Index just past the segment that begins at `from`, or argv.length. */
function segmentEnd(argv, from) {
  for (let i = from; i < argv.length; i++) {
    if (SEPARATORS.has(argv[i])) return i;
  }
  return argv.length;
}

/** Find every place in argv where a TEI invocation begins. */
function findTeiInvocationStarts(argv) {
  const starts = [];
  let i = 0;
  while (i < argv.length) {
    const t = argv[i];
    if (typeof t !== "string" || t.length === 0) break;
    const word = String(t).replace(/\\/g, "/").split("/").pop().toLowerCase();
    if (startsSegment(argv, i) && PRINTS_ONLY.has(word)) {
      i = segmentEnd(argv, i) + 1;
      continue;
    }
    const afterSeparator = startsSegment(argv, i);
    if (isTeiToken(t) && afterSeparator) {
      starts.push({ argvStart: i, start: i, viaGoRun: false });
      i = invocationEnd(argv, i + 1) + 1;
      continue;
    }
    // `go run <.../cmd/tei>` is unambiguous: the three-token shape names the
    // TEI CLI entry package, and the tokens before it are shell setup
    // (`cd ...`, `$env:X=...`). Tokenization drops `;`, so requiring a
    // preceding separator would miss a command written as
    // `cd repo; $env:GOFLAGS=...; go run ./cmd/tei ...`.
    if (isGoRunTeiAt(argv, i)) {
      starts.push({ argvStart: i, start: i + 2, viaGoRun: true });
      i = invocationEnd(argv, i + 3) + 1;
      continue;
    }
    i += 1;
  }
  return starts;
}

/** Index of the first separator token at or after `from`, or argv.length. */
function invocationEnd(argv, from) {
  for (let i = from; i < argv.length; i++) {
    if (SEPARATORS.has(argv[i])) return i;
  }
  return argv.length;
}

function classifyFromStart(argv, { argvStart, start, viaGoRun }) {
  const rest = argv.slice(start + 1);
  let cmd = null;
  let workspace = null;
  const args = [];
  const end = invocationEnd(argv, start + 1);
  for (let i = 0; i < rest.length; i++) {
    const t = rest[i];
    if (SEPARATORS.has(t)) break;
    if (VALUE_FLAGS.has(t)) {
      const value = rest[i + 1] ?? null;
      if (t === "-workspace" || t === "--workspace") workspace = value;
      args.push(t, value);
      i++;
      continue;
    }
    if (t.startsWith("-workspace=") || t.startsWith("--workspace=")) {
      workspace = t.slice(t.indexOf("=") + 1);
      args.push(t);
      continue;
    }
    if (t.startsWith("-")) { args.push(t); continue; }
    if (cmd === null) { cmd = t; continue; }
    args.push(t);
  }
  let family;
  if (cmd === "model" && args[0] === "catalog") family = "allowed-family";
  else if (cmd && ALLOWED_FAMILY.has(cmd)) family = "allowed-family";
  else if (cmd === null) family = "no-command";
  else family = "outside-initial-readonly-profile";
  return { family, tei: true, workspace, command: cmd, argvStart, argvEnd: end, viaGoRun };
}

function safeJsonParse(s) {
  try { return { ok: true, value: JSON.parse(s) }; } catch { return { ok: false, value: null }; }
}

// jsonPrefixParses reports whether the leading part of s is a complete JSON
// document. Tool output is often one JSON document followed by prose (a
// `gh pr view --json` summary, a schema printed after a catalogue): the whole
// string does not parse, but nothing was cut off. A reply with no balanced
// prefix at all is what a pruned or interrupted result looks like.
function jsonPrefixParses(s) {
  let depth = 0;
  let inString = false;
  let escaped = false;
  for (let i = 0; i < s.length; i += 1) {
    const c = s[i];
    if (inString) {
      if (escaped) { escaped = false; continue; }
      if (c === "\\") { escaped = true; continue; }
      if (c === '"') inString = false;
      continue;
    }
    if (c === '"') { inString = true; continue; }
    if (c === "{" || c === "[") depth += 1;
    else if (c === "}" || c === "]") {
      depth -= 1;
      if (depth === 0) return safeJsonParse(s.slice(0, i + 1)).ok;
    }
  }
  return false;
}

export function collectSession(logText, options = {}) {
  const taskDigest = options.taskDigest ? String(options.taskDigest) : null;
  const lines = logText.split("\n").filter((l) => l.length > 0);
  const events = [];
  let unparseableLines = 0;
  for (const line of lines) {
    const parsed = safeJsonParse(line);
    if (!parsed.ok) { unparseableLines += 1; continue; }
    events.push(parsed.value);
  }

  // The session header carries id/cwd/createdAt at the top level, unlike the
  // data-wrapped domain events. A Session started as a subagent is not the
  // same unit of work as the Session that spawned it: comparing a parent's
  // 127 tool calls with a child's 40 as if both were "one Session" would
  // double-count the parent's own calls and read the child's work as the
  // parent's. The lineage fields are recorded so a reader can tell them apart
  // instead of guessing from the id.
  const sessionHeader = events.find((e) => e.type === "session") ?? null;
  const session = sessionHeader
    ? {
      id: sessionHeader.id, cwd: sessionHeader.cwd, createdAt: sessionHeader.createdAt,
      parentSessionId: sessionHeader.parentSession ?? null,
      origin: sessionHeader.origin ?? null,
      delegationDepth: sessionHeader.delegationDepth ?? null,
      agentPreset: sessionHeader.agentPreset ?? null,
      isSeeded: sessionHeader.isSeeded === true,
    }
    : null;
  const presets = events.filter((e) => e.type === "permission/preset").map((e) => ({ seq: e.seq, ...e.data }));
  const sandboxModes = events.filter((e) => e.type === "sandbox/mode").map((e) => ({ seq: e.seq, ...e.data }));
  const approvalPolicies = events.filter((e) => e.type === "approval/policy").map((e) => ({ seq: e.seq, ...e.data }));

  // Who raised the privilege, and by what. A mid-session change to
  // danger-full-access is a fact a reviewer has to be able to attribute: the
  // three mode events say what changed, but not who asked for it. Measured on
  // session-cb952526 (2026-12-01): seq 425 approval/asked -> 426 allowed-once
  // for a single `worktree add`, then seq 434 command/run with
  // source.kind = "user" and args " danger-full-access", then 435/436/437 all
  // three modes flip together, then 438 agent/inbox/spliced tells the model the
  // policy changed. Recording the command ties the flip to its cause.
  const permissionCommands = events
    .filter((e) => e.type === "command/run")
    .filter((e) => e.data?.name === "permission")
    .map((e) => ({
      seq: e.seq,
      commandId: e.data?.commandId ?? null,
      name: e.data?.name ?? null,
      args: typeof e.data?.args === "string" ? e.data.args.trim() : null,
      sourceKind: e.data?.source?.kind ?? null,
    }));
  // The `reason` on approval/asked is the requester's own sentence for why the
  // privilege was needed. Measured on session-cb952526 (2026-12-01, seq 425):
  // "escalate sandbox to danger-full-access: Issue #2016の作業を隔離ブランチで
  // 進めるため、リポジトリの.git参照とworktree管理領域への書き込みが必要です。"
  // Without it the evidence says an escalation was approved but not why anyone
  // thought it was needed, so a reviewer cannot separate a justified escalation
  // from one the requester could not explain.
  const approvalEvidence = events
    .filter((e) => e.type === "approval/asked" || e.type === "approval/decided")
    .map((e) => ({
      seq: e.seq,
      phase: e.type === "approval/asked" ? "asked" : "decided",
      approvalId: e.data?.id ?? null,
      toolName: e.data?.toolName ?? null,
      callId: e.data?.callId ?? null,
      outcome: e.data?.outcome ?? null,
      reason: e.type === "approval/asked" ? (e.data?.reason ?? null) : null,
      reasonBytes: e.type === "approval/asked" && typeof e.data?.reason === "string"
        ? Buffer.byteLength(e.data.reason, "utf8")
        : null,
    }));
  const policyNotifications = events
    .filter((e) => e.type === "agent/inbox/spliced")
    .filter((e) => JSON.stringify(e.data ?? "").includes("approval policy"))
    .map((e) => ({ seq: e.seq, target: e.data?.target ?? null }));

  const userMessages = events.filter((e) => e.type === "user/message").map((e) => {
    const text = (e.data?.content ?? []).filter((c) => c.type === "text").map((c) => c.text).join("\n");
    const bytes = Buffer.byteLength(text, "utf8");
    return { seq: e.seq, bytes, sha256: sha256hex(Buffer.from(text, "utf8")), text };
  });

  const toolCalls = [];
  for (const e of events) {
    if (e.type !== "tool/call") continue;
    const args = safeJsonParse(e.data?.arguments ?? "");
    toolCalls.push({
      seq: e.seq,
      // The event time lets a measurement count the calls that happened inside a
      // period instead of every call the session ever made.
      time: typeof e.time === "number" ? e.time : null,
      callId: e.data?.callId ?? null,
      turn: e.data?.turn ?? null,
      step: e.data?.step ?? null,
      tool: e.data?.name ?? null,
      argumentsRaw: e.data?.arguments ?? "",
      arguments: args.ok ? args.value : null,
      argumentsParseError: args.ok ? null : "MALFORMED_TOOL_ARGUMENTS",
    });
  }

  const toolResults = [];
  for (const e of events) {
    if (e.type !== "tool/result") continue;
    const msg = e.data?.message ?? {};
    const text = (msg.content ?? []).filter((c) => c.type === "text").map((c) => c.text).join("\n");
    const buf = Buffer.from(text, "utf8");
    // A reply that says `Error: unknown tool "pwash"` is how a mistyped tool
    // name surfaces. The name appears only in the result text, so it is pulled
    // out here rather than left for the reader to scan for.
    const unknownToolMatch = /unknown tool "([^"]+)"/i.exec(text);
    toolResults.push({
      seq: e.seq,
      callId: msg.toolCallId ?? msg.source?.callId ?? null,
      resultId: msg.id ?? null,
      isError: msg.isError === true,
      resultBytes: buf.length,
      resultSha256: sha256hex(buf),
      cwd: e.data?.meta?.cwd ?? null,
      unknownTool: unknownToolMatch ? unknownToolMatch[1] : null,
      // The first line of an error result is what names the failure family
      // ("cannot modify ...: file has not been read", a usage refusal, an
      // ENOENT). Kept for every error so a classifier does not need the raw
      // session log to group them.
      errorHead: msg.isError === true ? text.trim().split("\n")[0].slice(0, 160) : null,
      text,
    });
  }

  // --- pairing ------------------------------------------------------------
  const callIds = toolCalls.map((c) => c.callId);
  const resultByCall = new Map();
  for (const r of toolResults) {
    if (r.callId == null) continue;
    if (!resultByCall.has(r.callId)) resultByCall.set(r.callId, r);
  }
  const unpairedCalls = toolCalls.filter((c) => !resultByCall.has(c.callId)).map((c) => c.callId);
  const orphanResults = toolResults.filter((r) => r.callId != null && !callIds.includes(r.callId)).map((r) => r.callId);
  const duplicateResultCallIds = [...new Set(toolResults.map((r) => r.callId).filter((id, i, a) => id != null && a.indexOf(id) !== i))];

  // --- per-call joined view ----------------------------------------------
  const calls = toolCalls.map((c) => {
    const r = resultByCall.get(c.callId) ?? null;
    const row = {
      seq: c.seq, time: c.time, callId: c.callId, tool: c.tool, turn: c.turn, step: c.step,
      resultSeq: r ? r.seq : null, resultReceived: r !== null,
      resultBytes: r ? r.resultBytes : null, resultSha256: r ? r.resultSha256 : null,
      resultIsError: r ? r.isError : null,
      errorHead: r ? r.errorHead : null,
      argumentsParseError: c.argumentsParseError,
    };
    if (c.tool === "pwsh" && c.arguments && typeof c.arguments.command === "string") {
      const argv = unwrapCmd(tokenizeCommand(resolvePowerShellVars(c.arguments.command)));
      // A `python ... tools/reference-pr-duplicate-scan/scan.py` run is not a
      // tei command, so classifyTeiInvocations never sees it. Detect it here so
      // the duplicate-avoidance habit (fetch → --recent → --touching) is
      // observable: the 2026-12 cycles reported "0 executions" from a view that
      // was structurally blind to these runs, which is a false negative, not an
      // observation.
      const scanIdx = argv.findIndex((t) => typeof t === "string"
        && t.replace(/\\/g, "/").toLowerCase().endsWith("reference-pr-duplicate-scan/scan.py"));
      if (scanIdx >= 0) {
        const rest = argv.slice(scanIdx + 1);
        const mode = rest.includes("--recent") ? "--recent"
          : rest.includes("--touching") ? "--touching"
          : "(default scan)";
        const pathCount = rest.filter((t) => typeof t === "string" && !t.startsWith("-")).length;
        row.duplicateScanUse = { mode, paths: pathCount };
      }
      const invocations = classifyTeiInvocations(argv);
      if (invocations.length > 0) {
        // record each invocation from the executable (or `go run`) onward, so
        // the stored argv is the command line that actually ran (assignments
        // and operators dropped). One tool call can hold more than one.
        row.teiInvocations = invocations.map((cls) => ({
          argv: cls.argvStart >= 0 ? argv.slice(cls.argvStart, cls.argvEnd) : argv,
          family: cls.family, command: cls.command ?? null,
          workspace: cls.workspace, viaGoRun: cls.viaGoRun === true,
        }));
        // The first invocation keeps the single-invocation field so existing
        // summaries (and callers that read one argv) stay meaningful.
        row.teiInvocation = row.teiInvocations[0];
      }
    }
    if (c.tool === "skill" && c.arguments && typeof c.arguments.name === "string") {
      row.skillInvocation = { name: c.arguments.name };
    }
    return row;
  });

  // --- truncation ---------------------------------------------------------
  // DSH's tool-result pruner (default thresholdChars 8192, head 4096, tail 1024)
  // can replace long results before the model sees them. A result whose stdout
  // part sits exactly at the threshold, or whose JSON payload no longer
  // parses, is recorded as a SUSPECTED truncation, not as a complete
  // observation. Measured on one real session (2026-12-01, 9,434 results):
  // the earlier rule flagged 821 results, most of them prose that happens to
  // begin with `[`; the rule below (JSON prefix must be incomplete) flags 22.
  // Only a reply that begins like a JSON document is judged by
  // the parse: prose that happens to start with `[` is not JSON, and treating
  // it as broken JSON turns the evidence into noise (see `looksJson`). PowerShell tool replies interleave a "[stderr]" section
  // (observed: ConstrainedLanguage noise) and the operator wrapper appends
  // "EXIT=<code>"; stdout and stderr are separated first so neither a mixed
  // reply nor an exit-suffixed JSON is mistaken for a truncated one, and so
  // the JSON payload is parsed from the stdout part alone.
  const STDERR_MARKERS = ["\n[stderr]\n", "[stderr]\n"];
  const EXIT_SUFFIX = /(^|\n)EXIT=-?\d+\s*$/;
  const truncation = [];
  const callsOut = [];
  for (const c of calls) {
    if (!c.resultReceived) { callsOut.push(c); continue; }
    const r = resultByCall.get(c.callId);
    let markerAt = -1;
    let markerLen = 0;
    for (const m of STDERR_MARKERS) {
      const at = r.text.indexOf(m);
      if (at >= 0 && (markerAt < 0 || at < markerAt)) { markerAt = at; markerLen = m.length; }
    }
    const stdoutText = markerAt >= 0 ? r.text.slice(0, markerAt) : r.text;
    const stderrText = markerAt >= 0 ? r.text.slice(markerAt + markerLen) : null;
    const stdoutBytes = Buffer.byteLength(stdoutText, "utf8");
    // A tool reply that starts with `[` is not necessarily JSON: PowerShell
    // writes `[still running after 180000ms; ...]`, git writes `[branch abc]`,
    // and grep writes `[13] len=112:`. Those begin with `[` and do not parse,
    // so the old `^[\s*[[{]` test flagged 629 of 630 results on one real
    // session as suspected truncation — every one of them prose. Only the forms
    // a JSON document can actually start with count as JSON here: an object,
    // or an array whose first element is an object, an array, or a string.
    const looksJson = /^\s*(?:\{|\[\s*(?:\{|\[|"|\s*"?\s*\{))/.test(stdoutText);
    const jsonOk = looksJson ? safeJsonParse(stdoutText).ok : null;
    // A JSON document followed by prose does not parse as a whole, and nothing
    // was truncated: only a reply with no balanced prefix is suspected.
    const jsonPrefixOk = looksJson && jsonOk === false ? jsonPrefixParses(stdoutText) : null;
    const exitSuffix = EXIT_SUFFIX.test(stdoutText);
    const atThreshold = stdoutBytes === 8192;
    const suspectedTruncation = atThreshold
      || (looksJson && jsonOk === false && jsonPrefixOk === false && !exitSuffix && stderrText === null);
    const row = {
      ...c,
      stdoutBytes,
      stdoutSha256: sha256hex(Buffer.from(stdoutText, "utf8")),
      stderrBytes: stderrText === null ? null : Buffer.byteLength(stderrText, "utf8"),
      stderrPresent: stderrText !== null,
      exitSuffix,
      suspectedTruncation,
    };
    callsOut.push(row);
    if (suspectedTruncation) {
      truncation.push({
        callId: c.callId, tool: c.tool, resultBytes: r.resultBytes,
        stdoutBytes, atPrunerThreshold: atThreshold,
        jsonPayloadParse: jsonOk, jsonPrefixParse: jsonPrefixOk,
        stdoutTail: stdoutText.slice(-80),
      });
    }
  }
  calls.length = 0;
  calls.push(...callsOut);
  // A cycle measures a period when `sinceMs` is given: calls before it are
  // dropped before any aggregate below reads them. Without it the totals are the
  // session's whole history, which answers a different question (measured
  // 2026-12-09: a long-lived session re-contributed 8-day-old failures to every
  // cycle that selected it).
  if (typeof options.sinceMs === "number" && Number.isFinite(options.sinceMs)) {
    const keep = callsOut.filter((c) => typeof c.time === "number" && c.time >= options.sinceMs);
    callsOut.length = 0;
    callsOut.push(...keep);
    calls.length = 0;
    calls.push(...callsOut);
  }

  // --- mistyped tool names -------------------------------------------------
  // A call to a tool that does not exist returns `Error: unknown tool "X"` and
  // costs a full round trip. Measured over 295 recent sessions: 1,253 such
  // replies, dominated by `pwctl` (843) and `pwash` (193) — both intended as
  // `pwsh`. The counts are observations about the harness, not a claim about
  // the work done.
  // Error results grouped by their first line with digits blanked, so the same
  // failure (a path, a row number) groups together. This is what turned the
  // 2026-12-05 measurement into one actionable finding: 71.7% of a session's
  // errors were the single "read before editing" shape.
  const errorFamilies = {};
  for (const row of calls) {
    if (!row.resultIsError || !row.errorHead) continue;
    const key = row.errorHead.replace(/[0-9]+/g, "N").slice(0, 120);
    errorFamilies[key] = (errorFamilies[key] || 0) + 1;
  }

  const unknownTools = {};
  for (const row of callsOut) {
    const tool = resultByCall.get(row.callId)?.unknownTool;
    if (!tool) continue;
    unknownTools[tool] = (unknownTools[tool] || 0) + 1;
  }

  // Calls that were refused for a missing required argument, grouped by tool.
  // This is the shape that dominated one 2026-12-07 session: 211 errors, 196 of
  // them `pwsh` calls sent without `command` (the other fields were filled, so
  // the call looked complete). A run that keeps repeating the same refused
  // shape is burning turns without noticing; naming the tool and the missing
  // argument makes the pattern visible in the evidence instead of only in the
  // raw log.
  const missingArgs = {};
  for (const row of callsOut) {
    if (!row.resultIsError) continue;
    const head = row.errorHead || "";
    const match = /missing required property "([^"]+)"/.exec(head);
    if (!match) continue;
    const key = `${row.tool || "unknown"}: ${match[1]}`;
    missingArgs[key] = (missingArgs[key] || 0) + 1;
  }

  // Duplicate-avoidance runs, grouped by mode. A session that checks main before
  // starting work reports here; one that does not reports an empty object, which
  // is a real zero instead of a blind spot.
  //
  // This is computed AFTER the `--since` filter on purpose. The first version ran
  // before it, so a period-scoped cycle still reported the session's whole
  // history: measured 2026-12-12, `--since` set in the future (0 calls) still
  // reported 38 duplicate-scan runs.
  const duplicateScanUses = {};
  for (const row of calls) {
    if (!row.duplicateScanUse) continue;
    duplicateScanUses[row.duplicateScanUse.mode] = (duplicateScanUses[row.duplicateScanUse.mode] || 0) + 1;
  }

  // --- TEI invocation summary --------------------------------------------
  // One tool call can run more than one CLI command, so the summary flattens
  // per-invocation rows and counts each command once.
  const teiInvocations = calls.flatMap((c) => (c.teiInvocations ?? []).map((inv) => ({
    callId: c.callId, argv: inv.argv, family: inv.family,
    command: inv.command, workspace: inv.workspace,
    viaGoRun: inv.viaGoRun === true,
    resultReceived: c.resultReceived, resultBytes: c.resultBytes,
  })));
  const outsideFamily = teiInvocations.filter((t) => t.family !== "allowed-family");
  const workspaces = [...new Set(teiInvocations.map((t) => t.workspace).filter((w) => typeof w === "string" && w.length > 0))];

  // --- skill --------------------------------------------------------------
  const skillCalls = calls.filter((c) => c.skillInvocation).map((c) => ({
    callId: c.callId, name: c.skillInvocation.name, resultReceived: c.resultReceived,
    resultBytes: c.resultBytes, resultSha256: c.resultSha256,
  }));

  // --- assistant steps / model identity -----------------------------------
  const steps = [];
  for (const e of events) {
    if (e.type !== "assistant/message") continue;
    const src = e.data?.message?.source ?? {};
    const replay = src.replayState?.response ?? {};
    const textBlocks = (e.data?.message?.content ?? []).filter((c) => c.type === "text").map((c) => c.text);
    steps.push({
      seq: e.seq, turn: e.data?.turn ?? null, step: e.data?.step ?? null,
      provider: src.provider ?? null, modelAlias: src.model ?? null,
      responseModel: replay.responseModel ?? null, responseId: replay.responseId ?? null,
      stopReason: replay.stopReason ?? null,
      textBytes: Buffer.byteLength(textBlocks.join("\n"), "utf8"),
    });
  }

  const finalAssistant = [...events].reverse().find((e) => e.type === "assistant/message");
  const finalText = finalAssistant
    ? (finalAssistant.data?.message?.content ?? []).filter((c) => c.type === "text").map((c) => c.text).join("\n")
    : null;
  const finalBuf = finalText === null ? null : Buffer.from(finalText, "utf8");
  const turnEnd = events.find((e) => e.type === "turn/end");

  const participantTask = userMessages.find((m) => taskDigest && m.sha256 === taskDigest) ?? null;

  return {
    schema: "tei.tools.dsh-session-evidence/v1",
    sessionId: session?.id ?? null,
    cwd: session?.cwd ?? null,
    createdAt: session?.createdAt ?? null,
    // Lineage: a subagent's Session is a different unit of work from the one
    // that spawned it. `delegationDepth` 0 with no parent is a top-level
    // Session; a non-zero depth means its calls belong to a delegated task,
    // not to the parent's own count.
    parentSessionId: session?.parentSessionId ?? null,
    origin: session?.origin ?? null,
    delegationDepth: session?.delegationDepth ?? null,
    agentPreset: session?.agentPreset ?? null,
    isSeeded: session?.isSeeded ?? false,
    presets, sandboxModes, approvalPolicies,
    permissionCommands, approvalEvidence, policyNotifications, missingArgs,
    userMessages: userMessages.map(({ text, ...rest }) => rest),
    participantTaskMatched: participantTask ? { seq: participantTask.seq, sha256: participantTask.sha256, bytes: participantTask.bytes } : null,
    counts: {
      events: events.length,
      unparseableLines,
      toolCalls: toolCalls.length,
      toolResults: toolResults.length,
      // `teiInvocations` counts CLI *commands*, not tool calls: one `pwsh`
      // call that chains two `tei …` commands gives 2. The number of tool
      // calls that held at least one CLI command is separate, so a reader
      // cannot mistake one meaning for the other.
      teiInvocations: teiInvocations.length,
      teiInvokingToolCalls: calls.filter((c) => (c.teiInvocations ?? []).length > 0).length,
      skillInvocations: skillCalls.length,
      steps: steps.length,
    },
    unknownToolNames: unknownTools,
    errorFamilies,
    duplicateScanUses,
    pairing: {
      unpairedCallIds: unpairedCalls,
      orphanResultCallIds: orphanResults,
      duplicateResultCallIds,
      callResultCountMatch: toolCalls.length === toolResults.length && unpairedCalls.length === 0,
    },
    truncation,
    teiInvocations,
    outsideInitialFamily: outsideFamily.map((t) => ({ callId: t.callId, argv: t.argv, family: t.family })),
    workspaceTargets: workspaces,
    mixedWorkspaceTargets: workspaces.length > 1,
    skillCalls,
    steps,
    final: {
      turnEndReason: turnEnd?.data?.reason ?? null,
      finalAnswerBytes: finalBuf ? finalBuf.length : null,
      finalAnswerSha256: finalBuf ? sha256hex(finalBuf) : null,
    },
    calls: calls.map((c) => ({ ...c, argumentsRaw: undefined })),
    limits: [
      "Observations come from the persisted Session log only; stdout/stderr streams and process-level facts need the run capture.",
      "Truncation is suspected, not proven: the pruner threshold and JSON parse failure are heuristics.",
      "This collector does not evaluate answer correctness or Skill benefit.",
    ],
  };
}

async function main() {
  const argv = process.argv.slice(2);
  if (argv.length === 0 || argv[0] === "-h" || argv[0] === "--help") {
    console.error("usage: node collect-session.mjs <session.v4.jsonl.zstd|dir> [-o out.json] [--task-file <task>] [--fail-on <key>=<max>[,<key>=<max>...]]");
    process.exit(2);
  }
  let input = argv[0];
  let out = null;
  let taskFile = null;
  let failOn = null;
  for (let i = 1; i < argv.length; i++) {
    if (argv[i] === "-o") { out = argv[++i]; continue; }
    if (argv[i] === "--task-file") { taskFile = argv[++i]; continue; }
    if (argv[i] === "--fail-on") { failOn = argv[++i]; continue; }
  }
  if (fs.existsSync(input) && fs.statSync(input).isDirectory()) {
    input = path.join(input, "session.v4.jsonl.zstd");
  }
  const raw = fs.readFileSync(input);
  const decoded = await decodeAllFrames(raw);
  const taskDigest = taskFile ? sha256hex(fs.readFileSync(taskFile)) : null;
  const collected = collectSession(decoded.text, { taskDigest });
  const result = {
    sourceFile: path.resolve(input),
    sourceBytes: raw.length,
    zstdFrames: decoded.frames,
    interFrameGaps: decoded.gaps,
    ...collected,
  };
  const text = JSON.stringify(result, null, 2);
  if (out) fs.writeFileSync(out, text);
  else console.log(text);
  if (out) console.error(`wrote ${out} (${text.length} bytes)`);

  // --fail-on turns repeated measurement into an automatic check. The decision
  // is made by evaluateFailOn so it can be tested without running the collector
  // (this package's tests import the functions rather than spawn the CLI).
  if (failOn) {
    const verdict = evaluateFailOn(result, failOn);
    if (verdict.error) {
      console.error(verdict.error);
      process.exit(2);
    }
    if (verdict.exceeded.length > 0) {
      console.error(`--fail-on exceeded: ${verdict.exceeded.join("; ")}`);
      process.exit(1);
    }
  }
}

// evaluateFailOn decides whether a collected session exceeds the limits a
// caller declares with `--fail-on <key>=<max>[,...]`.
//
// A session whose evidence exceeds a declared limit makes the run fail, so the
// pattern the knowledge index describes is asserted instead of only observed.
// Counts come from the same aggregates the summary reports (errorFamilies keys
// are matched by prefix, digits already blanked).
//
// It returns `{error}` for a spec it cannot read, and `{exceeded}` naming each
// limit the session is over; a run whose limits all hold returns `{exceeded:
// []}`. An unknown key is not an error: it matches no error family and so
// counts zero, which keeps "I invented a key" from passing silently as "no
// evidence of that pattern" only when the caller checks the key spelling.
export function evaluateFailOn(result, failOn) {
  const exceeded = [];
  for (const part of failOn.split(",")) {
    const eq = part.indexOf("=");
    if (eq <= 0) {
      return { error: `--fail-on: expected <key>=<max>, got "${part}"` };
    }
    const key = part.slice(0, eq).trim();
    const max = Number(part.slice(eq + 1).trim());
    if (!Number.isFinite(max) || max < 0) {
      return { error: `--fail-on: <max> must be a non-negative number, got "${part}"` };
    }
    let count;
    if (key === "errors" || key === "errorCount") {
      count = (result.calls ?? []).filter((c) => c.resultIsError === true).length;
    } else if (key === "errorRate") {
      // Error rate (0..1) over the calls view. Unlike `errors`, this does not
      // grow with the session size, so one threshold works for a 1,000-call
      // session and a 12,000-call cycle alike. Measured cycles: healthy
      // 0.69-1.19%, burst 2.58-3.48%.
      const calls = result.calls ?? [];
      const errs = calls.filter((c) => c.resultIsError === true).length;
      count = calls.length ? errs / calls.length : 0;
    } else if (key === "unknownTools") {
      count = Object.values(result.unknownToolNames ?? {}).reduce((a, b) => a + b, 0);
    } else if (key === "duplicateScan") {
      // Duplicate-avoidance runs the session (or cycle) made. The knowledge
      // index tracks this count, so a threshold can assert the habit is being
      // exercised: count <= max fails when the procedure went unused.
      count = Object.values(result.duplicateScanUses ?? {}).reduce((a, b) => a + b, 0);
    } else if (key.startsWith("missingArgs:")) {
      count = result.missingArgs?.[key.slice("missingArgs:".length)] ?? 0;
    } else {
      count = Object.entries(result.errorFamilies ?? {})
        .filter(([family]) => family.startsWith(key))
        .reduce((a, [, n]) => a + n, 0);
    }
    if (count > max) {
      exceeded.push(`${key}: ${count} > ${max}`);
    }
  }
  return { exceeded };
}

const invokedDirectly = process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;
if (invokedDirectly) {
  main().catch((e) => { console.error(e); process.exit(1); });
}
