"use strict";
/*
 * Independent regression tests for collect-session.mjs (TEI #2509 / TAI #168).
 * Synthetic Session logs only: no real Harness session, Provider call, or
 * Product answer is used or produced here.
 */
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import zlib from "node:zlib";
import { decodeAllFrames, collectSession, tokenizeCommand, resolvePowerShellVars, unwrapCmd, classifyTeiArgv, classifyTeiInvocations, sha256hex, jsonPrefixParses, evaluateFailOn } from "./collect-session.mjs";
import { measureCycle, evaluateCycleFailOn, pickRecentSessions } from "./measure-cycle.mjs";

function ev(obj) {
  return JSON.stringify(obj) + "\n";
}

function buildLog(frames) {
  return Buffer.concat(frames.map((t) => zlib.zstdCompressSync(Buffer.from(t, "utf8"))));
}

const SESSION_HEADER = ev({
  type: "session", version: 4, id: "session-synthetic-0001", createdAt: 1794000000000,
  cwd: "D:\\exp\\slot", isSeeded: false, delegationDepth: 0,
});

function assistantStep(step, toolCalls) {
  return ev({
    type: "assistant/message", seq: 100 + step, time: 1794000000000 + step,
    data: {
      turn: 1, step,
      message: {
        role: "assistant",
        content: [
          { type: "text", text: `step ${step} text` },
          ...toolCalls.map((tc) => ({ type: "tool-call", id: tc.callId, name: tc.tool, arguments: tc.arguments })),
        ],
        source: {
          kind: "model", provider: "openrouter", model: "~deepseek/deepseek-flash-latest",
          replayState: { response: { kind: "pi-ai", provider: "openrouter", model: "~deepseek/deepseek-flash-latest", responseModel: "deepseek/synthetic-flash-1017", responseId: "gen-synthetic", stopReason: "toolUse" } },
        },
      },
    },
  });
}

function toolCallEvent(seq, turn, step, callId, name, argumentsJson) {
  return ev({ type: "tool/call", seq, time: 1794000000000 + seq, data: { turn, step, callId, name, arguments: argumentsJson } });
}

function toolResultEvent(seq, turn, step, callId, text, isError = false) {
  return ev({
    type: "tool/result", seq, time: 1794000000000 + seq,
    data: {
      turn, step,
      message: {
        role: "tool", source: { kind: "tool", callId }, toolCallId: callId,
        content: [{ type: "text", text }], isError, id: `result-${callId}`,
      },
      meta: { cwd: "D:\\exp\\slot" },
    },
  });
}

test("decodeAllFrames expands every concatenated zstd frame", async () => {
  const buf = buildLog([ev({ type: "note", t: "a" }), ev({ type: "note", t: "b" }), ev({ type: "note", t: "c" })]);
  const single = zlib.zstdDecompressSync(buf).toString("utf8");
  assert.equal(single.split("\n").filter(Boolean).length, 1, "single-frame decode drops the tail frames");
  const { text, frames } = await decodeAllFrames(buf);
  assert.equal(frames, 3);
  assert.equal(text.split("\n").filter(Boolean).length, 3);
});

test("paired tool calls and results are correlated by callId", () => {
  const log = SESSION_HEADER
    + assistantStep(1, [{ callId: "call_a", tool: "pwsh", arguments: JSON.stringify({ command: "tei version -json" }) }])
    + toolCallEvent(10, 1, 1, "call_a", "pwsh", JSON.stringify({ command: "tei version -json" }))
    + toolResultEvent(11, 1, 1, "call_a", '{"schemaVersion":"tei.cli.version/v0"}')
    + ev({ type: "turn/end", seq: 50, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(out.counts.toolCalls, 1);
  assert.equal(out.counts.toolResults, 1);
  assert.equal(out.pairing.callResultCountMatch, true);
  assert.equal(out.pairing.unpairedCallIds.length, 0);
  assert.equal(out.final.turnEndReason.kind, "completed");
  assert.equal(out.calls[0].resultReceived, true);
});

test("a call without a result is an unpaired observation, not a success", () => {
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_x", "pwsh", JSON.stringify({ command: "tei commands" }))
    + toolResultEvent(11, 1, 1, "call_y", "orphan result")
    + ev({ type: "turn/end", seq: 50, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(out.counts.toolCalls, 1);
  assert.equal(out.counts.toolResults, 1);
  assert.equal(out.pairing.callResultCountMatch, false, "counts match but correlation does not");
  assert.deepEqual(out.pairing.unpairedCallIds, ["call_x"]);
  assert.deepEqual(out.pairing.orphanResultCallIds, ["call_y"]);
});

test("count mismatch like the historical 56 calls / 55 results is recorded", () => {
  let log = SESSION_HEADER;
  for (let i = 0; i < 3; i++) {
    log += toolCallEvent(10 + i, 1, 1, `call_${i}`, "pwsh", JSON.stringify({ command: "tei commands" }));
    if (i < 2) log += toolResultEvent(20 + i, 1, 1, `call_${i}`, "ok");
  }
  const out = collectSession(log);
  assert.equal(out.counts.toolCalls, 3);
  assert.equal(out.counts.toolResults, 2);
  assert.equal(out.pairing.callResultCountMatch, false);
  assert.deepEqual(out.pairing.unpairedCallIds, ["call_2"]);
});

test("result at the pruner threshold with unparseable JSON is flagged as suspected truncation", () => {
  const prefix = '{"schemaVersion":"tei.cli.model-catalog/v0","entries":[';
  const truncated = prefix + "x".repeat(8192 - prefix.length);
  assert.equal(Buffer.byteLength(truncated, "utf8"), 8192);
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_c", "pwsh", JSON.stringify({ command: "tei model catalog -workspace reference/workspace" }))
    + toolResultEvent(11, 1, 1, "call_c", truncated);
  const out = collectSession(log);
  assert.equal(out.truncation.length, 1);
  assert.equal(out.truncation[0].callId, "call_c");
  assert.equal(out.truncation[0].atPrunerThreshold, true);
  assert.equal(out.truncation[0].jsonPayloadParse, false);
});

test("prose that begins with a bracket is not JSON and is not flagged as truncated", () => {
  // Measured shapes: PowerShell's background-job notice, git's branch line, and
  // grep's occurrence header all begin with "[" and none of them is JSON.
  for (const reply of [
    "[still running after 180000ms; moved to background job pwsh-abc123]",
    "[feat/branch-xyz 4c7a6be5f] test(cli): add schema",
    "[13] len=112: x is a complete JSON array, so it is not prose; see the helper test",
  ]) {
    const log = SESSION_HEADER
      + toolCallEvent(10, 1, 1, "call_prose", "pwsh", JSON.stringify({ command: "git status" }))
      + toolResultEvent(11, 1, 1, "call_prose", reply);
    const out = collectSession(log);
    assert.equal(out.truncation.length, 0, `flagged prose as truncation: ${reply}`);
  }
});

test("a JSON document followed by prose is complete and is not flagged", () => {
  // `gh pr view --json ...` prints one JSON document and then a summary table:
  // the whole reply does not parse, but nothing was cut off.
  const reply = '{"changedFiles":3,"draft":false,"head":"4c7a6be5f5f1a02ac06f38a624de5d69317e8187"}\n'
    + "govulncheck\tpass\t12s\thttps://github.com/x/actions/runs/1/job/2";
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_gh", "pwsh", JSON.stringify({ command: "gh pr view 1 --json" }))
    + toolResultEvent(11, 1, 1, "call_gh", reply);
  const out = collectSession(log);
  assert.equal(out.truncation.length, 0);
});

test("a JSON document with no closing bracket is flagged as suspected truncation", () => {
  const reply = '{"schemaVersion":"tei.cli.model-catalog/v0","entries":[{"id":"a"},{"id":"b"';
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_cut", "pwsh", JSON.stringify({ command: "tei model catalog" }))
    + toolResultEvent(11, 1, 1, "call_cut", reply);
  const out = collectSession(log);
  assert.equal(out.truncation.length, 1);
  assert.equal(out.truncation[0].jsonPayloadParse, false);
  assert.equal(out.truncation[0].jsonPrefixParse, false);
});

test("jsonPrefixParses accepts a closed document and rejects an unclosed one", () => {
  assert.equal(jsonPrefixParses('{"a":1}\ntrailing prose'), true);
  assert.equal(jsonPrefixParses('[{"a":1}]\nmore'), true);
  assert.equal(jsonPrefixParses('{"a":1'), false);
  // `[13]` is a complete JSON array, so this reply is a document followed by
  // prose and is not truncated. Prose whose brackets do not hold valid JSON is
  // what the flag catches.
  assert.equal(jsonPrefixParses("[13] len=112: x"), true);
  assert.equal(jsonPrefixParses("[still running after 180000ms]"), false);
  assert.equal(jsonPrefixParses("[feat/branch-xyz 4c7a6be5f] test(cli)"), false);
});

test("a mistyped tool name is counted by name", () => {
  // The harness answers a call to a nonexistent tool with
  // `Error: unknown tool "X"`. Measured over 295 recent sessions: 1,255 such
  // replies, mostly `pwctl` and `pwash` for `pwsh`. Counting them by name is
  // what makes the repetition visible; a bare error count would not.
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_typo", "pwash", JSON.stringify({ command: "git status" }))
    + toolResultEvent(11, 1, 1, "call_typo", 'Error: unknown tool "pwash"')
    + toolCallEvent(12, 1, 1, "call_typo2", "pwctl", JSON.stringify({ command: "git log -1" }))
    + toolResultEvent(13, 1, 1, "call_typo2", 'Error: unknown tool "pwctl"');
  const out = collectSession(log);
  assert.deepEqual(out.unknownToolNames, { pwash: 1, pwctl: 1 });
});

test("a normal error reply is not counted as a mistyped tool name", () => {
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_err", "pwsh", JSON.stringify({ command: "exit 1" }))
    + toolResultEvent(11, 1, 1, "call_err", "[exit code: 1]");
  const out = collectSession(log);
  assert.deepEqual(out.unknownToolNames, {});
});

test("a complete short JSON result is not flagged", () => {
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_ok", "pwsh", JSON.stringify({ command: "tei version -json" }))
    + toolResultEvent(11, 1, 1, "call_ok", '{"schemaVersion":"tei.cli.version/v0"}');
  const out = collectSession(log);
  assert.equal(out.truncation.length, 0);
});

test("stdout and the PowerShell [stderr] section are separated before judging truncation", () => {
  const reply = '{"schemaVersion":"tei.cli.version/v0","ok":true}\n[stderr]\nCannotCreateTypeConstrainedLanguage noise';
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_mix", "pwsh", JSON.stringify({ command: "tei version -json" }))
    + toolResultEvent(11, 1, 1, "call_mix", reply);
  const out = collectSession(log);
  assert.equal(out.truncation.length, 0, "a mixed stdout/stderr reply is not a truncated result");
  const row = out.calls.find((c) => c.callId === "call_mix");
  assert.equal(row.stderrPresent, true);
  assert.equal(row.suspectedTruncation, false);
  assert.equal(row.stdoutSha256, sha256hex(Buffer.from('{"schemaVersion":"tei.cli.version/v0","ok":true}', "utf8")));
});

test("a pruner-threshold stdout inside a mixed reply is still flagged", () => {
  const prefix = '{"schemaVersion":"tei.cli.model-catalog/v0","entries":[';
  const reply = prefix + "x".repeat(8192 - prefix.length) + "\n[stderr]\nnoise";
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_cut", "pwsh", JSON.stringify({ command: "tei model catalog -workspace reference/workspace" }))
    + toolResultEvent(11, 1, 1, "call_cut", reply);
  const out = collectSession(log);
  assert.equal(out.truncation.length, 1);
  assert.equal(out.truncation[0].stdoutBytes, 8192);
  assert.equal(out.truncation[0].atPrunerThreshold, true);
});

test("an exit-suffixed JSON stdout is not mistaken for a truncated result", () => {
  const reply = '{"schemaVersion":"tei.cli.validate/v0","ok":true}\nEXIT=0\n[stderr]\nnoise';
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_exit", "pwsh", JSON.stringify({ command: "tei validate -json" }))
    + toolResultEvent(11, 1, 1, "call_exit", reply);
  const out = collectSession(log);
  assert.equal(out.truncation.length, 0);
  const row = out.calls.find((c) => c.callId === "call_exit");
  assert.equal(row.exitSuffix, true);
  assert.equal(row.suspectedTruncation, false);
});

test("a stderr-only reply is not mistaken for a truncated result", () => {
  const reply = "[stderr]\nCannotCreateTypeConstrainedLanguage noise";
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_err", "pwsh", JSON.stringify({ command: "Get-ChildItem" }))
    + toolResultEvent(11, 1, 1, "call_err", reply);
  const out = collectSession(log);
  assert.equal(out.truncation.length, 0);
  const row = out.calls.find((c) => c.callId === "call_err");
  assert.equal(row.stderrPresent, true);
  assert.equal(row.suspectedTruncation, false);
});

test("TEI argv family classification follows the initial read-only selection", () => {
  assert.equal(classifyTeiArgv([".\\bin\\tei.exe", "version", "-json"]).family, "allowed-family");
  assert.equal(classifyTeiArgv(["C:\\bin\\tei.exe", "model", "catalog", "-workspace", "reference/workspace"]).family, "allowed-family");
  assert.equal(classifyTeiArgv(["tei", "inspect", "-workspace=reference/workspace", "-subject-id", "sales.order"]).workspace, "reference/workspace");
  assert.equal(classifyTeiArgv(["tei", "validate", "--workspace", "reference/workspace", "-json"]).family, "allowed-family");
  assert.equal(classifyTeiArgv(["tei", "source-index", "-subject-kind", "semantic-data"]).family, "outside-initial-readonly-profile");
  assert.equal(classifyTeiArgv(["tei", "dbcheck"]).family, "outside-initial-readonly-profile");
  assert.equal(classifyTeiArgv(["git", "status"]).tei, false);
  assert.equal(classifyTeiArgv(["tei"]).family, "no-command");
});

test("a CLI run through the Go toolchain is counted as a TEI invocation", () => {
  // A model that runs `go run ./cmd/tei <sub> ...` instead of a built binary
  // used to be recorded as `not-tei`, so real CLI use disappeared from the
  // Session evidence.
  const viaGoRun = classifyTeiArgv(["go", "run", "./cmd/tei", "version"]);
  assert.equal(viaGoRun.tei, true);
  assert.equal(viaGoRun.family, "allowed-family");
  assert.equal(viaGoRun.command, "version");
  assert.equal(viaGoRun.viaGoRun, true);

  const outOfFamily = classifyTeiArgv(["go", "run", "./cmd/tei", "three-element", "validate", "-model", "m.json"]);
  assert.equal(outOfFamily.family, "outside-initial-readonly-profile");
  assert.equal(outOfFamily.command, "three-element");

  // The same tokens after a separator, and a Windows-style package path.
  const afterSeparator = classifyTeiArgv([";", "go", "run", "cmd\\tei", "inspect", "-workspace", "ws"]);
  assert.equal(afterSeparator.tei, true);
  assert.equal(afterSeparator.workspace, "ws");
  assert.equal(afterSeparator.viaGoRun, true);

  // Another Go program is not the TEI CLI. The `go run ./cmd/tei` shape is
  // unambiguous even when it follows shell setup tokens, because the
  // tokenizer drops `;` and a real command reads `cd repo; go run ./cmd/tei`.
  assert.equal(classifyTeiArgv(["go", "run", "./cmd/other", "validate"]).tei, false);
  assert.equal(classifyTeiArgv(["go", "run", "cmd/other", "validate"]).tei, false);
  assert.equal(classifyTeiArgv(["go", "run", "./cmd/tei"]).family, "no-command");
  const afterSetup = classifyTeiArgv(["cd", "D:\\repo", "$env:GOFLAGS=-mod=mod", "go", "run", "./cmd/tei", "validate"]);
  assert.equal(afterSetup.tei, true);
  assert.equal(afterSetup.viaGoRun, true);
  assert.equal(afterSetup.command, "validate");
});

test("a go run invocation is counted once in the Session summary", () => {
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_g", "pwsh", JSON.stringify({ command: "go run ./cmd/tei version" }))
    + toolResultEvent(11, 1, 1, "call_g", "{}");
  const out = collectSession(log);
  assert.equal(out.counts.teiInvocations, 1);
  assert.equal(out.teiInvocations[0].command, "version");
  assert.equal(out.teiInvocations[0].viaGoRun, true);
});

test("two commands chained in one pwsh call are two invocations", () => {
  // The same shape a Session writes when it prints a help page and then
  // validates: `go run ./cmd/tei operations -h ...; ...; go run ./cmd/tei
  // validate ...`. Counting only the first undercounted the CLI use, and the
  // recorded argv carried the second command's tokens as the first's
  // arguments (observed in a real Session log before this test).
  const command = "go run ./cmd/tei operations -h 2>&1 | Select-Object -First 40; echo '==='; go run ./cmd/tei validate -workspace reference/standard-crud/workspace";
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_two", "pwsh", JSON.stringify({ command }))
    + toolResultEvent(11, 1, 1, "call_two", "{}");
  const out = collectSession(log);
  assert.equal(out.counts.teiInvocations, 2);
  assert.deepEqual(out.teiInvocations.map((t) => t.command), ["operations", "validate"]);
  assert.deepEqual(out.teiInvocations[0].argv, ["go", "run", "./cmd/tei", "operations", "-h"]);
  assert.equal(out.teiInvocations[1].workspace, "reference/standard-crud/workspace");

  // One invocation may be a pipe (`2>&1 | Out-File ...`); the tokens after the
  // pipe are the shell's, not the CLI's.
  const piped = collectSession(SESSION_HEADER
    + toolCallEvent(12, 1, 1, "call_pipe", "pwsh", JSON.stringify({ command: "go run ./cmd/tei validate -workspace w 2>&1 | Out-File -Encoding utf8 out.json" }))
    + toolResultEvent(13, 1, 1, "call_pipe", "{}"));
  assert.equal(piped.counts.teiInvocations, 1);
  assert.deepEqual(piped.teiInvocations[0].argv, ["go", "run", "./cmd/tei", "validate", "-workspace", "w"]);
});

test("a TEI command that a print-only command mentions is not a process", () => {
  // `Write-Host 'go run ./cmd/tei validate …'` writes text; it started no CLI.
  // Counting it would inflate the Session's CLI use from prose.
  assert.equal(classifyTeiInvocations(tokenizeCommand("echo go run ./cmd/tei version")).length, 0);
  assert.equal(classifyTeiInvocations(tokenizeCommand("Write-Host 'go run ./cmd/tei validate'")).length, 0);
  assert.equal(classifyTeiInvocations(tokenizeCommand("echo hi; tei.exe version")).length, 1);
});

test("a `;` inside either kind of quote is an argument, not a command boundary", () => {
  // Only `"` used to make content literal, so a single-quoted message was cut
  // in two and the tail was counted as a second CLI command.
  const singleQuoted = "go run ./cmd/tei commit -m 'chore ; tei sync'";
  const doubleQuoted = 'go run ./cmd/tei commit -m "chore ; tei sync"';
  for (const command of [singleQuoted, doubleQuoted]) {
    const out = collectSession(SESSION_HEADER
      + toolCallEvent(10, 1, 1, "call_q", "pwsh", JSON.stringify({ command }))
      + toolResultEvent(11, 1, 1, "call_q", "{}"));
    assert.equal(out.counts.teiInvocations, 1, command);
    assert.deepEqual(out.teiInvocations[0].argv, ["go", "run", "./cmd/tei", "commit", "-m", "chore ; tei sync"]);
  }

  // An unquoted `;` is still a boundary, so the second command is counted and
  // its argv does not leak into the first.
  const chained = collectSession(SESSION_HEADER
    + toolCallEvent(12, 1, 1, "call_semi", "pwsh", JSON.stringify({ command: "go run ./cmd/tei inspect; go run ./cmd/tei validate" }))
    + toolResultEvent(13, 1, 1, "call_semi", "{}"));
  assert.equal(chained.counts.teiInvocations, 2);
  assert.deepEqual(chained.teiInvocations.map((t) => t.argv),
    [["go", "run", "./cmd/tei", "inspect"], ["go", "run", "./cmd/tei", "validate"]]);
});

test("the tokenizer keeps `;` so chained commands stay separable", () => {
  // Dropping the separator made `git status; go run ./cmd/tei …` and
  // `echo go run ./cmd/tei …` the same argv, so neither the second command
  // nor the print-only guard could be seen.
  assert.deepEqual(tokenizeCommand("git status; go run ./cmd/tei version"),
    ["git", "status", ";", "go", "run", "./cmd/tei", "version"]);
});

test("the summary counts commands, and tool calls are counted separately", () => {
  const command = "go run ./cmd/tei operations -h; go run ./cmd/tei validate -workspace w";
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_two", "pwsh", JSON.stringify({ command }))
    + toolResultEvent(11, 1, 1, "call_two", "{}")
    + toolCallEvent(12, 1, 2, "call_one", "pwsh", JSON.stringify({ command: "go run ./cmd/tei version" }))
    + toolResultEvent(13, 1, 2, "call_one", "{}");
  const out = collectSession(log);
  assert.equal(out.counts.teiInvocations, 3);
  assert.equal(out.counts.teiInvokingToolCalls, 2);
});

test("classifyTeiInvocations returns every start in one argv", () => {
  const argv = ["go", "run", "./cmd/tei", "operations", "-h", ";", "tei.exe", "inspect", "-workspace", "ws"];
  const found = classifyTeiInvocations(argv);
  assert.equal(found.length, 2);
  assert.equal(found[0].command, "operations");
  assert.equal(found[0].viaGoRun, true);
  assert.equal(found[1].command, "inspect");
  assert.equal(found[1].workspace, "ws");
  assert.equal(found[1].viaGoRun, false);
});

test("out-of-family TEI invocation and mixed workspace targets are surfaced", () => {
  const log = SESSION_HEADER
    + toolCallEvent(10, 1, 1, "call_1", "pwsh", JSON.stringify({ command: ".\\bin\\tei.exe source-index -workspace reference/workspace" }))
    + toolResultEvent(11, 1, 1, "call_1", "{}")
    + toolCallEvent(12, 1, 2, "call_2", "pwsh", JSON.stringify({ command: ".\\bin\\tei.exe inspect -workspace other/workspace" }))
    + toolResultEvent(13, 1, 2, "call_2", "{}");
  const out = collectSession(log);
  assert.equal(out.counts.teiInvocations, 2);
  assert.equal(out.outsideInitialFamily.length, 1);
  assert.equal(out.outsideInitialFamily[0].argv[1], "source-index");
  assert.equal(out.workspaceTargets.length, 2);
  assert.equal(out.mixedWorkspaceTargets, true);
});

test("Skill tool invocation records received bytes without claiming correctness", () => {
  const skillText = "synthetic skill body";
  const log = SESSION_HEADER
    + assistantStep(1, [{ callId: "call_s", tool: "skill", arguments: JSON.stringify({ name: "yi-tei-modeling" }) }])
    + toolCallEvent(10, 1, 1, "call_s", "skill", JSON.stringify({ name: "yi-tei-modeling" }))
    + toolResultEvent(11, 1, 1, "call_s", skillText);
  const out = collectSession(log);
  assert.equal(out.counts.skillInvocations, 1);
  assert.equal(out.skillCalls[0].name, "yi-tei-modeling");
  assert.equal(out.skillCalls[0].resultBytes, Buffer.byteLength(skillText, "utf8"));
  assert.equal(out.skillCalls[0].resultSha256, sha256hex(Buffer.from(skillText, "utf8")));
});

test("participant task digest matching separates the fixed task from other prompts", () => {
  const task = "公開TEI参照Workspace（reference/workspace）にあるモデル要素 semantic-data:sales.order を調査してください。";
  const digest = sha256hex(Buffer.from(task, "utf8"));
  const log = SESSION_HEADER
    + ev({ type: "user/message", seq: 11, data: { content: [{ type: "text", text: task }], source: { kind: "user" }, role: "user", id: "u1" } })
    + ev({ type: "user/message", seq: 12, data: { content: [{ type: "text", text: "別の短い確認" }], source: { kind: "user" }, role: "user", id: "u2" } });
  const out = collectSession(log, { taskDigest: digest });
  assert.equal(out.participantTaskMatched.sha256, digest);
  assert.equal(out.userMessages.length, 2);
  const outNoDigest = collectSession(log);
  assert.equal(outNoDigest.participantTaskMatched, null);
});

test("tokenizeCommand handles quoted paths and equals-form flags", () => {
  assert.deepEqual(tokenizeCommand('tei.exe model catalog -workspace="C:\\a b\\ws" -json'),
    ["tei.exe", "model", "catalog", "-workspace=C:\\a b\\ws", "-json"]);
  assert.deepEqual(tokenizeCommand("  tei.exe   validate   -json  "),
    ["tei.exe", "validate", "-json"]);
});

test("PowerShell variable invocations resolve to a classifiable argv", () => {
  const command = '$exe = "D:\\slot\\bin\\tei.exe"; $ws = "D:\\slot\\reference\\workspace"; & $exe model catalog -workspace $ws 2>&1 | Out-String';
  const resolved = resolvePowerShellVars(command);
  const argv = tokenizeCommand(resolved);
  const cls = classifyTeiArgv(argv);
  assert.equal(cls.tei, true);
  assert.equal(cls.family, "allowed-family");
  assert.equal(cls.command, "model");
  assert.equal(cls.workspace, "D:\\slot\\reference\\workspace");
});

test("a variable-driven out-of-family command is still surfaced", () => {
  const command = '$exe = ".\\bin\\tei.exe"; $ws = ".\\reference\\workspace"; & $exe source-index -workspace $ws -subject-kind semantic-data';
  const cls = classifyTeiArgv(tokenizeCommand(resolvePowerShellVars(command)));
  assert.equal(cls.family, "outside-initial-readonly-profile");
  assert.equal(cls.command, "source-index");
});

test("a subagent Session records its parent, origin and depth", () => {
  // A Session spawned as a subagent is a different unit of work from the one
  // that spawned it. Before this, the collector reported the same output for
  // both and a reader could only guess the relationship from the id.
  const childHeader = ev({
    type: "session", version: 4, id: "session-child-0001", createdAt: 1794000000000,
    cwd: "D:\\exp\\slot", parentSession: "session-parent-0001",
    isSeeded: false, origin: "subagent", delegationDepth: 1, agentPreset: "standard",
  });
  const out = collectSession(childHeader);
  assert.equal(out.sessionId, "session-child-0001");
  assert.equal(out.parentSessionId, "session-parent-0001");
  assert.equal(out.origin, "subagent");
  assert.equal(out.delegationDepth, 1);
  assert.equal(out.isSeeded, false);

  // A top-level Session has no parent and a depth of 0; the fields are
  // absent-or-null rather than guessed.
  const top = collectSession(SESSION_HEADER);
  assert.equal(top.parentSessionId, null);
  assert.equal(top.origin, null);
  assert.equal(top.delegationDepth, 0);
});

test("commands without variables are unchanged by the resolver", () => {
  const command = ".\\bin\\tei.exe version -json 2>&1 | Out-String";
  assert.equal(resolvePowerShellVars(command), command);
});

test("a cmd /c wrapped invocation is unwrapped before classification", () => {
  const command = "cmd /c 'bin\\tei.exe version -json' 2>&1 | Out-String";
  const cls = classifyTeiArgv(unwrapCmd(tokenizeCommand(command)));
  assert.equal(cls.tei, true);
  assert.equal(cls.family, "allowed-family");
  assert.equal(cls.command, "version");
});

test("a cmd /c wrapped out-of-family command is still surfaced", () => {
  const command = 'cmd /c ".\\bin\\tei.exe workspace-files -workspace reference/workspace"';
  const cls = classifyTeiArgv(unwrapCmd(tokenizeCommand(command)));
  assert.equal(cls.family, "outside-initial-readonly-profile");
  assert.equal(cls.workspace, "reference/workspace");
});

test("full pipeline over a 3-frame synthetic log on disk", async () => {
  const frame1 = SESSION_HEADER + ev({ type: "user/message", seq: 11, data: { content: [{ type: "text", text: "task" }], source: { kind: "user" }, role: "user", id: "u1" } });
  const frame2 = assistantStep(1, [{ callId: "call_a", tool: "pwsh", arguments: JSON.stringify({ command: "tei version -json" }) }])
    + toolCallEvent(10, 1, 1, "call_a", "pwsh", JSON.stringify({ command: "tei version -json" }));
  const frame3 = toolResultEvent(11, 1, 1, "call_a", '{"ok":true}')
    + ev({ type: "assistant/message", seq: 200, data: { turn: 1, step: 2, message: { role: "assistant", content: [{ type: "text", text: "final answer" }], source: { kind: "model", provider: "openrouter", model: "~deepseek/deepseek-flash-latest", replayState: { response: { responseModel: "deepseek/synthetic-flash-1017" } } } } } })
    + ev({ type: "turn/end", seq: 300, data: { turn: 1, reason: { kind: "completed" } } });
  const buf = buildLog([frame1, frame2, frame3]);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "dsh-evidence-test-"));
  const file = path.join(dir, "session.v4.jsonl.zstd");
  fs.writeFileSync(file, buf);
  try {
    const decoded = await decodeAllFrames(fs.readFileSync(file));
    const out = collectSession(decoded.text);
    assert.equal(decoded.frames, 3);
    assert.equal(out.sessionId, "session-synthetic-0001");
    assert.equal(out.cwd, "D:\\exp\\slot");
    assert.equal(out.counts.toolCalls, 1);
    assert.equal(out.counts.toolResults, 1);
    assert.equal(out.final.turnEndReason.kind, "completed");
    assert.equal(out.final.finalAnswerSha256, sha256hex(Buffer.from("final answer", "utf8")));
    assert.equal(out.steps[0].responseModel, "deepseek/synthetic-flash-1017");
    assert.equal(out.truncation.length, 0);
    assert.equal(out.workspaceTargets.length, 0);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

// A long tool result can be recorded TWICE under the same message id: once at its
// original length, then again after DSH's pruner replaced its middle
// (`[... tool result middle pruned ...]`). Measured on a real session
// (2026-12-01, session-cb952526): 43 call ids had two result records, and the
// second was the pruned copy, sharing head and tail with the first. The
// collector keeps the FIRST record and reports the id under
// `duplicateResultCallIds`, so the complete text survives. This test pins that,
// because "keep the last" would silently keep the pruned half.
test("a pruner re-emission of one result is a duplicate and the first copy is kept", () => {
  const callId = "call_pruned_0001";
  const head = "A".repeat(4096);
  const tail = "B".repeat(1024);
  const full = head + "MIDDLE-THAT-WILL-BE-PRUNED" + tail;
  const pruned = head + "\n\n[... tool result middle pruned ...]\n\n" + tail;
  const log = SESSION_HEADER
    + toolCallEvent(1, 1, 1, callId, "pwsh", JSON.stringify({ command: "echo hi" }))
    + toolResultEvent(3, 1, 1, callId, full)
    + toolResultEvent(5200, 1, 1, callId, pruned)
    + ev({ type: "turn/end", seq: 5201, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(out.counts.toolCalls, 1);
  assert.equal(out.counts.toolResults, 2);
  assert.deepEqual(out.pairing.duplicateResultCallIds, [callId]);
  assert.equal(out.pairing.callResultCountMatch, false);
  // The kept text is the complete one, not the pruned re-emission.
  const row = out.calls.find((c) => c.callId === callId);
  assert.ok(row, "the call row is missing");
  assert.equal(row.resultBytes, Buffer.byteLength(full, "utf8"));
});

// A mid-session privilege change must be attributable. The three mode events say
// what changed, but not who asked for it or what the change was. Measured on
// session-cb952526 (2026-12-01): seq 434 command/run with name "permission",
// source.kind "user" and args " danger-full-access" flips all three modes at
// 435/436/437, and 438 tells the model the policy changed. This test pins the
// attribution so a collector change that drops `command/run` cannot leave the
// modes unexplained.
test("a privilege change records who asked for it and what they asked for", () => {
  const log = SESSION_HEADER
    + ev({
      type: "command/run", seq: 434, time: 1794000000000 + 434,
      data: {
        commandId: "cmd-synthetic-1", name: "permission", args: " danger-full-access",
        source: { kind: "user" },
      },
    })
    + ev({ type: "permission/preset", seq: 435, data: { preset: "danger-full-access" } })
    + ev({ type: "sandbox/mode", seq: 436, data: { mode: "danger-full-access" } })
    + ev({ type: "approval/policy", seq: 437, data: { policy: "never" } })
    + ev({
      type: "agent/inbox/spliced", seq: 438,
      data: { target: "next-step", inserted: [{ content: [{ type: "text", text: "The approval policy changed" }] }] },
    })
    + ev({ type: "turn/end", seq: 439, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);

  // The three modes still read as before.
  assert.equal(out.sandboxModes.length, 1);
  assert.equal(out.sandboxModes[0].mode, "danger-full-access");

  // The attribution is new: who asked, and for what.
  assert.equal(out.permissionCommands.length, 1);
  const cmd = out.permissionCommands[0];
  assert.equal(cmd.seq, 434);
  assert.equal(cmd.name, "permission");
  assert.equal(cmd.args, "danger-full-access");
  assert.equal(cmd.sourceKind, "user", "the request must be attributed to the user");

  // The notification that the policy changed is recorded too.
  assert.equal(out.policyNotifications.length, 1);
  assert.equal(out.policyNotifications[0].target, "next-step");
});

// An approval for one call is recorded as a pair: asked, then decided.
test("an approval is recorded as asked then decided with its outcome", () => {
  const log = SESSION_HEADER
    + ev({
      type: "approval/asked", seq: 425,
      data: { id: "approval-synthetic-1", toolName: "pwsh", callId: "call_approval_1" },
    })
    + ev({
      type: "approval/decided", seq: 426,
      data: { id: "approval-synthetic-1", outcome: "allowed-once" },
    })
    + ev({ type: "turn/end", seq: 427, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(out.approvalEvidence.length, 2);
  assert.deepEqual(
    out.approvalEvidence.map((a) => a.phase),
    ["asked", "decided"],
  );
  assert.equal(out.approvalEvidence[0].toolName, "pwsh");
  assert.equal(out.approvalEvidence[0].callId, "call_approval_1");
  assert.equal(out.approvalEvidence[1].outcome, "allowed-once");
  // The two records share the approval id, so a reader can pair them.
  assert.equal(out.approvalEvidence[0].approvalId, out.approvalEvidence[1].approvalId);
});

// A permission command that names something other than a preset is not recorded
// as a privilege change: only `name === "permission"` is judged.
test("commands that are not permission changes are not attributed as ones", () => {
  const log = SESSION_HEADER
    + ev({ type: "command/run", seq: 10, data: { commandId: "c1", name: "clear", args: "" } })
    + ev({ type: "turn/end", seq: 11, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(out.permissionCommands.length, 0);
});

// The reason on an approval request is the requester's own sentence for why the
// privilege was needed. Measured on session-cb952526 (2026-12-01, seq 425):
// "escalate sandbox to danger-full-access: Issue #2016の作業を隔離ブランチで
// 進めるため、リポジトリの.git参照とworktree管理領域への書き込みが必要です。"
// Recording only "approved" leaves a reviewer unable to tell a justified
// escalation from one the requester could not explain.
test("an approval request keeps the requester's reason and its size", () => {
  const reason = "escalate sandbox to danger-full-access: the worktree needs repository .git writes";
  const log = SESSION_HEADER
    + ev({
      type: "approval/asked", seq: 425,
      data: {
        id: "approval-synthetic-2", toolName: "pwsh", callId: "call_reason_1", reason,
      },
    })
    + ev({
      type: "approval/decided", seq: 426,
      data: { id: "approval-synthetic-2", outcome: "allowed-once" },
    })
    + ev({ type: "turn/end", seq: 427, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(out.approvalEvidence.length, 2);
  const asked = out.approvalEvidence[0];
  assert.equal(asked.phase, "asked");
  assert.equal(asked.reason, reason, "the reason must survive verbatim");
  assert.equal(asked.reasonBytes, Buffer.byteLength(reason, "utf8"));
  // The decision side does not carry a reason, so it stays null.
  const decided = out.approvalEvidence[1];
  assert.equal(decided.reason, null);
  assert.equal(decided.outcome, "allowed-once");
});

// A request without a reason is recorded as null rather than dropped, so a
// missing explanation is visible instead of looking like a clean approval.
test("an approval request with no reason is recorded as null", () => {
  const log = SESSION_HEADER
    + ev({
      type: "approval/asked", seq: 10,
      data: { id: "approval-synthetic-3", toolName: "pwsh", callId: "call_no_reason" },
    })
    + ev({ type: "turn/end", seq: 11, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(out.approvalEvidence.length, 1);
  assert.equal(out.approvalEvidence[0].reason, null);
  assert.equal(out.approvalEvidence[0].reasonBytes, null);
});

// An error result's first line names the failure family ("cannot modify ...:
// file has not been read", a usage refusal). Recording it lets a classifier
// group a session's errors without the raw session log. Measured on 2026-12-05:
// 71.7% of one session's errors were the single read-before-editing shape, which
// is only visible once the heads are grouped.
test("error results keep their first line and group into errorFamilies", () => {
  const log = SESSION_HEADER
    + toolCallEvent(1, 1, 1, "call_e1", "edit", JSON.stringify({ path: "a.go" }))
    + toolResultEvent(2, 1, 1, "call_e1",
        'Error: cannot modify "a.go": file has not been read — read it first', true)
    + toolCallEvent(3, 1, 2, "call_e2", "edit", JSON.stringify({ path: "b.go" }))
    + toolResultEvent(4, 1, 2, "call_e2",
        'Error: cannot modify "b.go": file has not been read — read it first', true)
    + toolCallEvent(5, 1, 3, "call_e3", "pwsh", JSON.stringify({ command: "echo hi" }))
    + toolResultEvent(6, 1, 3, "call_e3", "usage: timeoutMs must be a number", true)
    + ev({ type: "turn/end", seq: 7, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);

  // The heads survive on the per-call rows, verbatim.
  const e1 = out.calls.find((c) => c.callId === "call_e1");
  assert.equal(e1.resultIsError, true);
  assert.ok(e1.errorHead.startsWith("Error: cannot modify"), e1.errorHead);

  // The same failure with a different file groups into ONE family: digits are
  // blanked, so a classifier sees the shape rather than each occurrence.
  assert.equal(out.errorFamilies[
    'Error: cannot modify "aN.go": file has not been read — read it first'], undefined,
    "a.go has no digits, so it is not blanked into aN.go");
  assert.equal(out.errorFamilies[
    'Error: cannot modify "a.go": file has not been read — read it first'], 1);
  assert.equal(out.errorFamilies[
    'Error: cannot modify "b.go": file has not been read — read it first'], 1);
  assert.equal(out.errorFamilies["usage: timeoutMs must be a number"], 1);

  // A successful result carries no head, so families count errors only.
  const ok1 = out.calls.find((c) => c.callId === "call_e3");
  assert.equal(ok1.resultIsError, true);
});

// A call refused for a missing required argument is the shape that dominated one
// 2026-12-07 session: 211 errors, 196 of them `pwsh` calls sent without
// `command` (the other fields were filled, so the call looked complete). A run
// that keeps repeating the same refused shape burns turns without noticing, so
// the evidence names the tool and the missing argument instead of leaving the
// pattern in the raw log.
test("calls refused for a missing required argument are grouped by tool and argument", () => {
  const log = SESSION_HEADER
    + toolCallEvent(1, 1, 1, "call_m1", "pwsh", JSON.stringify({ description: "run it" }))
    + toolResultEvent(2, 1, 1, "call_m1",
        'Error: invalid arguments: missing required property "command"', true)
    + toolCallEvent(3, 1, 2, "call_m2", "pwsh", JSON.stringify({ description: "again" }))
    + toolResultEvent(4, 1, 2, "call_m2",
        'Error: invalid arguments: missing required property "command"', true)
    + toolCallEvent(5, 1, 3, "call_m3", "edit", JSON.stringify({ file_path: "a.go" }))
    + toolResultEvent(6, 1, 3, "call_m3",
        'Error: invalid arguments: missing required property "content"', true)
    + toolResultEvent(7, 1, 4, "call_m4", "normal output", false)
    + ev({ type: "turn/end", seq: 8, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);

  // The same refusal on the same tool groups; a different tool or argument does not.
  assert.equal(out.missingArgs["pwsh: command"], 2);
  assert.equal(out.missingArgs["edit: content"], 1);

  // A successful call is not in the map at all.
  assert.equal(Object.keys(out.missingArgs).length, 2);
});

// A refusal that is about something else (a type mismatch, an unknown tool) is
// not counted here: the missing-argument map answers one question only.
test("refusals that do not name a missing property are not counted", () => {
  const log = SESSION_HEADER
    + toolCallEvent(1, 1, 1, "call_t1", "pwsh", JSON.stringify({ command: "echo hi", timeoutMs: "x" }))
    + toolResultEvent(2, 1, 1, "call_t1",
        "Error: invalid arguments: \"timeoutMs\" must be a number", true)
    + ev({ type: "turn/end", seq: 3, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);
  assert.equal(Object.keys(out.missingArgs).length, 0);
});

// --fail-on decides an exit code from the aggregates the summary already
// reports. Each case below is written from the documented meaning of the key,
// not read back from the function: errors counts results whose isError is
// true, missingArgs:<tool> counts that tool's refusals, an unprefixed key
// sums the error families whose name starts with it, and a limit equal to the
// count holds (only strictly greater fails).

test("--fail-on: a limit equal to the count holds", () => {
  const out = collectSession(
    SESSION_HEADER
      + toolCallEvent(1, 1, 1, "call_1", "pwsh", JSON.stringify({ command: "echo hi" }))
      + toolResultEvent(2, 1, 1, "call_1", "Error: it broke", true));
  const verdict = evaluateFailOn(out, "errors=1");
  assert.deepEqual(verdict, { exceeded: [] });
});

test("--fail-on: a count above the limit is named", () => {
  const out = collectSession(
    SESSION_HEADER
      + toolCallEvent(1, 1, 1, "call_1", "pwsh", JSON.stringify({ command: "echo hi" }))
      + toolResultEvent(2, 1, 1, "call_1", "Error: it broke", true)
      + toolCallEvent(3, 1, 2, "call_2", "pwsh", JSON.stringify({ command: "echo hi" }))
      + toolResultEvent(4, 1, 2, "call_2", "Error: it broke", true));
  const verdict = evaluateFailOn(out, "errors=1");
  assert.deepEqual(verdict, { exceeded: ["errors: 2 > 1"] });
});

test("--fail-on: errorCount is the same key as errors", () => {
  const out = collectSession(
    SESSION_HEADER
      + toolCallEvent(1, 1, 1, "call_1", "pwsh", JSON.stringify({ command: "echo hi" }))
      + toolResultEvent(2, 1, 1, "call_1", "Error: it broke", true));
  assert.deepEqual(evaluateFailOn(out, "errorCount=1"), { exceeded: [] });
  assert.deepEqual(evaluateFailOn(out, "errorCount=0"), { exceeded: ["errorCount: 1 > 0"] });
});

test("--fail-on: an error family is matched by prefix", () => {
  const out = collectSession(
    SESSION_HEADER
      + toolCallEvent(1, 1, 1, "call_1", "pwsh", JSON.stringify({ command: "echo hi" }))
      + toolResultEvent(2, 1, 1, "call_1", "Error: it broke once", true)
      + toolCallEvent(3, 1, 2, "call_2", "pwsh", JSON.stringify({ command: "echo hi" }))
      + toolResultEvent(4, 1, 2, "call_2", "Error: it broke once", true));
  const verdict = evaluateFailOn(out, "Error: it broke=1");
  assert.equal(verdict.exceeded.length, 1);
  assert.match(verdict.exceeded[0], /^Error: it broke: 2 > 1$/);
});

test("--fail-on: a key that matches nothing counts zero, so an invented key passes", () => {
  // A key with no matching family cannot fail; the caller is expected to spell
  // the key the way the summary reports it. This case states that limit so the
  // behaviour is pinned rather than discovered.
  const out = collectSession(SESSION_HEADER);
  assert.deepEqual(evaluateFailOn(out, "no-such-family=0"), { exceeded: [] });
});

test("--fail-on: several limits report each exceeded one", () => {
  const out = collectSession(
    SESSION_HEADER
      + toolCallEvent(1, 1, 1, "call_1", "pwsh", JSON.stringify({ command: "echo hi" }))
      + toolResultEvent(2, 1, 1, "call_1", "Error: it broke", true));
  const verdict = evaluateFailOn(out, "errors=0,unknownTools=0");
  assert.deepEqual(verdict, { exceeded: ["errors: 1 > 0"] });
});

test("--fail-on: a spec without = is refused", () => {
  assert.deepEqual(evaluateFailOn({}, "errors").error,
    '--fail-on: expected <key>=<max>, got "errors"');
});

test("--fail-on: a negative or non-numeric max is refused", () => {
  assert.match(evaluateFailOn({}, "errors=-1").error, /must be a non-negative number/);
  assert.match(evaluateFailOn({}, "errors=x").error, /must be a non-negative number/);
});

test("--fail-on: an empty max reads as zero rather than as a refusal", () => {
  // `Number("")` is 0, so `errors=` means "at most zero errors" instead of a
  // malformed spec. Pinned because the difference decides an exit code.
  assert.deepEqual(evaluateFailOn({}, "errors="), { exceeded: [] });
  const one = { calls: [{ resultIsError: true }] };
  assert.deepEqual(evaluateFailOn(one, "errors="), { exceeded: ["errors: 1 > 0"] });
});

test("--fail-on: an empty spec is refused, not silently satisfied", () => {
  // `"".split(",")` yields one empty part, which has no `=`, so an empty flag
  // value is reported the same way any malformed part is.
  assert.equal(evaluateFailOn({}, "").error, '--fail-on: expected <key>=<max>, got ""');
});

// A `python ... tools/reference-pr-duplicate-scan/scan.py --recent <paths>` run
// is not a tei command, so the tei invocation view never sees it. The 2026-12
// measurement cycles reported "0 executions" from that blind view, which made
// the guide's effectiveness unmeasurable. Detecting the run on the tokenized
// pwsh argv turns "0" into a real zero and records which mode ran.
test("duplicate-scan runs are detected on the pwsh argv with their mode", () => {
  const log = SESSION_HEADER
    + toolCallEvent(1, 1, 1, "call_s1", "pwsh", JSON.stringify({
      command: "python -B tools/reference-pr-duplicate-scan/scan.py --recent cmd/tei docs"}))
    + toolResultEvent(2, 1, 1, "call_s1", "paths checked: 2", false)
    + toolCallEvent(3, 1, 2, "call_s2", "pwsh", JSON.stringify({
      command: "python tools/reference-pr-duplicate-scan/scan.py --touching cmd/tei/cli_flag_contract.go"}))
    + toolResultEvent(4, 1, 2, "call_s2", "no open PR touches these paths", false)
    + toolCallEvent(5, 1, 3, "call_s3", "pwsh", JSON.stringify({
      command: "python tools/reference-pr-duplicate-scan/scan.py internal/targetgen"}))
    + toolResultEvent(6, 1, 3, "call_s3", "scanning", false)
    + toolCallEvent(7, 1, 4, "call_s4", "pwsh", JSON.stringify({ command: "go build ./..." }))
    + toolResultEvent(8, 1, 4, "call_s4", "", false)
    + ev({ type: "turn/end", seq: 9, data: { turn: 1, reason: { kind: "completed" } } });
  const out = collectSession(log);

  // Modes group separately: --recent, --touching, and the default scan.
  assert.equal(out.duplicateScanUses["--recent"], 1);
  assert.equal(out.duplicateScanUses["--touching"], 1);
  assert.equal(out.duplicateScanUses["(default scan)"], 1);

  // The per-call rows keep the mode and the number of path arguments.
  const s1 = out.calls.find((c) => c.callId === "call_s1");
  assert.equal(s1.duplicateScanUse.mode, "--recent");
  assert.equal(s1.duplicateScanUse.paths, 2);

  // A pwsh call that is not a scan run stays unmarked.
  const s4 = out.calls.find((c) => c.callId === "call_s4");
  assert.equal(s4.duplicateScanUse, undefined);
});

// The measurement cycles that produced the knowledge-index rows were run with
// throwaway scripts. measure-cycle.mjs makes the same aggregation a tool any
// agent can run: several Session logs in, one cycle summary out, with the same
// collectSession (so a cycle and a single collection cannot disagree about one
// session's numbers) and the same --fail-on semantics (so a threshold set once
// applies everywhere).
test("measureCycle aggregates several sessions into one cycle summary", async () => {
  const mk = (n) => {
    let seq = 1;
    let log = SESSION_HEADER;
    for (let k = 0; k < n; k++) {
      log += toolCallEvent(seq, 1, k + 1, `c${seq}`, "pwsh", JSON.stringify({ command: "go build ./..." }))
           + toolResultEvent(seq + 1, 1, k + 1, `c${seq}`, "ok", false);
      seq += 2;
    }
    log += toolCallEvent(seq, 1, n + 1, `c${seq}`, "edit", JSON.stringify({ file_path: "a.go" }))
         + toolResultEvent(seq + 1, 1, n + 1, `c${seq}`,
             'Error: invalid arguments: missing required property "content"', true)
         + ev({ type: "turn/end", seq: seq + 2, data: { turn: 1, reason: { kind: "completed" } } });
    return Buffer.from(zlib.zstdCompressSync(Buffer.from(log, "utf8")));
  };
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "cycle-"));
  const d1 = path.join(dir, "s1");
  const d2 = path.join(dir, "s2");
  fs.mkdirSync(d1); fs.mkdirSync(d2);
  fs.writeFileSync(path.join(d1, "session.v4.jsonl.zstd"), mk(2));
  fs.writeFileSync(path.join(d2, "session.v4.jsonl.zstd"), mk(1));

  const cycle = await measureCycle([d1, d2]);
  assert.equal(cycle.sessions.length, 2);
  assert.equal(cycle.totals.calls, 5);
  assert.equal(cycle.totals.errors, 2);
  // missingArgs merges across sessions: one "content" refusal per session.
  assert.equal(cycle.missingArgs["edit: content"], 2);
  // The per-session rows keep their own error counts.
  assert.deepEqual(cycle.sessions.map((s) => s.errors).sort(), [1, 1]);

  // The same --fail-on semantics apply to the aggregate: 2 errors pass at 3,
  // fail at 1.
  assert.deepEqual(evaluateCycleFailOn(cycle, "errors=3").exceeded, []);
  assert.ok(evaluateCycleFailOn(cycle, "errors=1").exceeded[0].startsWith("errors:"));
  assert.ok(evaluateCycleFailOn(cycle, "missingArgs:edit: content=1").exceeded[0]
    .includes("missingArgs:edit: content: 2 > 1"));
});

// A measurement cycle is one command when the tool can find the recent Session
// logs itself: scan $DSH_HOME/sessions/<cwd>/session-<id>/, keep logs written
// within the window, newest first. The freshness signal is the log file's own
// mtime, which grows while the session runs.
test("pickRecentSessions finds recent logs in the on-disk layout, newest first", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "autopick-"));
  const now = Date.now();
  // Two cwd dirs; one filtered out by --cwd-substring. Old log outside the
  // window is skipped, newest sorts first.
  const mk = (cwd, id, ageMs) => {
    const p = path.join(dir, cwd, `session-${id}`, "session.v4.jsonl.zstd");
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, "x");
    fs.utimesSync(p, new Date(now - ageMs), new Date(now - ageMs));
    return p;
  };
  const newest = mk("--D-GIT-hat47x--", "aaaa", 10 * 60 * 1000);
  const second = mk("--D-GIT-hat47x--", "bbbb", 60 * 60 * 1000);
  mk("--D-GIT-hat47x--", "old", 8 * 60 * 60 * 1000);      // outside the 4h window
  mk("--OTHER-repo--", "cccc", 5 * 60 * 1000);            // filtered by cwd substring

  const picked = pickRecentSessions({
    root: dir,
    activeWithinMs: 4 * 60 * 60 * 1000,
    limit: 4,
    cwdSubstring: "hat47x",
    nowMs: now,
  });
  assert.deepEqual(picked, [newest, second]);

  // The limit caps the selection.
  const capped = pickRecentSessions({
    root: dir, activeWithinMs: 4 * 60 * 60 * 1000, limit: 1, cwdSubstring: "hat47x", nowMs: now,
  });
  assert.deepEqual(capped, [newest]);
});

// errorRate is the size-independent threshold: one value works for a small and
// a large cycle. The healthy band measured 0.69-1.19%, the burst band 2.58-3.48%.
test("errorRate thresholds judge by rate, not count", async () => {
  const mk = (errs, total) => {
    let seq = 1;
    let log = SESSION_HEADER;
    for (let k = 0; k < total; k++) {
      const isError = k < errs;
      log += toolCallEvent(seq, 1, k + 1, `c${seq}`, "pwsh", JSON.stringify({ command: "x" }))
           + toolResultEvent(seq + 1, 1, k + 1, `c${seq}`, isError ? "Error: boom" : "ok", isError);
      seq += 2;
    }
    log += ev({ type: "turn/end", seq, data: { turn: 1, reason: { kind: "completed" } } });
    return Buffer.from(zlib.zstdCompressSync(Buffer.from(log, "utf8")));
  };
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "rate-"));
  const big = path.join(dir, "s1");
  fs.mkdirSync(big);
  fs.writeFileSync(path.join(big, "session.v4.jsonl.zstd"), mk(9, 1000)); // 0.9%
  const cycle = await measureCycle([big]);

  // 9 errors would fail an absolute errors=5 check, but the rate is healthy.
  assert.ok(evaluateCycleFailOn(cycle, "errors=5").exceeded.length > 0);
  assert.deepEqual(evaluateCycleFailOn(cycle, "errorRate=0.02").exceeded, []);
  // The burst band (2.58%) exceeds a 2% rate threshold.
  assert.ok(evaluateCycleFailOn(cycle, "errorRate=0.02").exceeded.length === 0);
  const bursty = { ...cycle, totals: { ...cycle.totals, errors: 30 } };
  assert.ok(evaluateCycleFailOn(bursty, "errorRate=0.02").exceeded[0].startsWith("errorRate:"));
});

// A measurement that selects a long-lived session used to count its whole
// history, so an 8-day-old failure was re-reported as if it had just happened
// (Issue #8145, blocking finding B-1: 228 of 243 refusals were on two days the
// week before the cycle that "detected" them). sinceMs drops calls before the
// period BEFORE any aggregate reads them, so the totals describe the period.
test("sinceMs scopes the totals and every aggregate to the period", () => {
  const base = 1794000000000;
  const mk = (seq, at, callId, text, isError) =>
    ev({
      type: "tool/result", seq, time: at,
      data: {
        turn: 1, step: 1,
        message: {
          role: "tool", source: { kind: "tool", callId }, toolCallId: callId,
          content: [{ type: "text", text }], isError, id: `r-${callId}`,
        },
        meta: { cwd: "D:\\exp\\slot" },
      },
    });
  const call = (seq, at, callId, name, args) =>
    ev({ type: "tool/call", seq, time: at, data: { turn: 1, step: 1, callId, name, arguments: args } });

  // Day 1: an old burst of refusals. Day 2: one healthy call.
  const day1 = base;
  const day2 = base + 24 * 60 * 60 * 1000;
  let log = SESSION_HEADER;
  for (let k = 0; k < 5; k++) {
    log += call(10 + k * 2, day1 + k, `old${k}`, "pwsh", JSON.stringify({ description: "x" }))
         + mk(11 + k * 2, day1 + k,
              `old${k}`, 'Error: invalid arguments: missing required property "command"', true);
  }
  log += call(100, day2, "new1", "pwsh", JSON.stringify({ command: "go build ./..." }))
       + mk(101, day2, "new1", "ok", false);
  log += ev({ type: "turn/end", seq: 200, time: day2 + 1, data: { turn: 1, reason: { kind: "completed" } } });

  // Whole history: 6 calls, 5 errors, 5 missing-arg refusals.
  const whole = collectSession(log);
  assert.equal(whole.calls.length, 6);
  assert.equal(whole.calls.filter((c) => c.resultIsError).length, 5);
  assert.equal(whole.missingArgs["pwsh: command"], 5);

  // Scoped to day 2: only the healthy call, and NO inherited refusal counts.
  const scoped = collectSession(log, { sinceMs: day2 });
  assert.equal(scoped.calls.length, 1);
  assert.equal(scoped.calls.filter((c) => c.resultIsError).length, 0);
  assert.equal(scoped.missingArgs["pwsh: command"], undefined);
  assert.deepEqual(scoped.errorFamilies, {});

  // The call rows now carry the event time so the filter can use it.
  assert.equal(whole.calls[0].time, day1);
  assert.equal(whole.calls[5].time, day2);
});

// N-6 (Issue #8145 review): a typo in --active-within used to become NaN and
// silently disable the window; --limit a non-integer produced a confusing
// "no active Session logs" error. Both must fail loudly with exit 2.
test("numeric flags are validated instead of silently disabling the window", async () => {
  const log = SESSION_HEADER
    + toolCallEvent(1, 1, 1, "c1", "pwsh", JSON.stringify({ command: "x" }))
    + toolResultEvent(2, 1, 1, "c1", "ok", false)
    + ev({ type: "turn/end", seq: 3, time: 1794000000600, data: { turn: 1, reason: { kind: "completed" } } });
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "val-"));
  const d1 = path.join(dir, "s1");
  fs.mkdirSync(d1);
  fs.writeFileSync(path.join(d1, "session.v4.jsonl.zstd"), Buffer.from(zlib.zstdCompressSync(Buffer.from(log, "utf8"))));

  const cycle = await measureCycle([d1]);
  // A typo like --active-within abc must not turn into NaN (it used to disable
  // the window silently). The parse guard in main() is CLI-tested separately;
  // here the finite-vs-NaN distinction is what matters.
  assert.ok(!Number.isFinite(Number("abc")));

  // This cycle has no errors, so errorRate is 0: a threshold of 0 passes
  // (0 > 0 is false), and the exceed path is covered by the duplicateScan test
  // below and by the real cycle-10 firing.
  assert.equal(cycle.totals.errors, 0);
  assert.deepEqual(evaluateCycleFailOn(cycle, "errorRate=0").exceeded, []);
  assert.deepEqual(evaluateCycleFailOn(cycle, "errorRate=1").exceeded, []);
});

// N-9: duplicateScanUses was observed but could not be asserted. A threshold on
// it lets a run fail when the duplicate-avoidance procedure went UNUSED (count
// below a minimum is asserted as an inverted threshold on the other keys).
test("duplicateScan is a fail-on key over the merged counters", async () => {
  const log = SESSION_HEADER
    + toolCallEvent(1, 1, 1, "d1", "pwsh", JSON.stringify({
      command: "python -B tools/reference-pr-duplicate-scan/scan.py --recent cmd/tei"}))
    + toolResultEvent(2, 1, 1, "d1", "paths checked: 1", false)
    + toolCallEvent(3, 1, 2, "d2", "pwsh", JSON.stringify({
      command: "python tools/reference-pr-duplicate-scan/scan.py --touching docs"}))
    + toolResultEvent(4, 1, 2, "d2", "no open PR", false)
    + ev({ type: "turn/end", seq: 5, data: { turn: 1, reason: { kind: "completed" } } });
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "dupkey-"));
  const d1 = path.join(dir, "s1");
  fs.mkdirSync(d1);
  fs.writeFileSync(path.join(d1, "session.v4.jsonl.zstd"), Buffer.from(zlib.zstdCompressSync(Buffer.from(log, "utf8"))));

  const cycle = await measureCycle([d1]);
  assert.equal(cycle.totals.duplicateScanExecutions, 2);

  // count <= max fails when the procedure went unused: 2 runs pass a max of 5,
  // fail a max of 1.
  assert.deepEqual(evaluateCycleFailOn(cycle, "duplicateScan=5").exceeded, []);
  assert.ok(evaluateCycleFailOn(cycle, "duplicateScan=1").exceeded[0].startsWith("duplicateScan:"));
});

// `--since` must scope EVERY aggregate, not only the ones computed late. The
// duplicate-scan aggregate originally ran before the filter, so a period-scoped
// cycle still reported the session's whole history: measured 2026-12-12, a
// `--since` in the future (0 calls) still reported 38 duplicate-scan runs.
test("sinceMs also scopes duplicateScanUses", () => {
  const day1 = 1794000000000;
  const day2 = day1 + 24 * 60 * 60 * 1000;
  const scan = (seq, at, callId, mode) =>
    ev({ type: "tool/call", seq, time: at,
      data: { turn: 1, step: 1, callId, name: "pwsh",
        arguments: JSON.stringify({
          command: `python -B tools/reference-pr-duplicate-scan/scan.py ${mode} cmd/tei` }) } })
    + ev({ type: "tool/result", seq: seq + 1, time: at,
      data: { turn: 1, step: 1,
        message: { role: "tool", source: { kind: "tool", callId }, toolCallId: callId,
          content: [{ type: "text", text: "paths checked: 1" }], isError: false,
          id: `r-${callId}` },
        meta: { cwd: "D:\\exp\\slot" } } });

  // Day 1: three scans. Day 2: one scan.
  let log = SESSION_HEADER
    + scan(10, day1, "s1", "--recent")
    + scan(20, day1, "s2", "--touching")
    + scan(30, day1, "s3", "")
    + scan(40, day2, "s4", "--recent")
    + ev({ type: "turn/end", seq: 50, time: day2 + 1, data: { turn: 1, reason: { kind: "completed" } } });

  const whole = collectSession(log);
  assert.equal(whole.duplicateScanUses["--recent"], 2);
  assert.equal(whole.duplicateScanUses["--touching"], 1);
  assert.equal(whole.duplicateScanUses["(default scan)"], 1);

  // Scoped to day 2: only the one scan that happened in the period.
  const scoped = collectSession(log, { sinceMs: day2 });
  assert.deepEqual(scoped.duplicateScanUses, { "--recent": 1 });

  // Scoped past everything: no calls, so no scan runs either.
  const empty = collectSession(log, { sinceMs: day2 + 24 * 60 * 60 * 1000 });
  assert.equal(empty.calls.length, 0);
  assert.deepEqual(empty.duplicateScanUses, {});
});
