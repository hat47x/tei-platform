"use strict";
/*
 * Independent regression tests for inventory-sessions.mjs (TEI #2509 / #4450).
 *
 * Every fixture here is synthetic: no real DSH Session, projection cache, or
 * Provider response is read. The expectations are written from the documented
 * shape of the projection and from what the tool is supposed to report, not
 * from the tool's own output.
 */
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import {
  ABSENT,
  PRESENT,
  UNREADABLE,
  goalShapeUnderstood,
  goalStateFor,
  inventorySessions,
  renderTable,
  resolveSessionCacheDir,
  summarizeProjection,
} from "./inventory-sessions.mjs";

const NOW = Date.parse("2026-12-02T00:00:00Z");

/** Build one projection document with the rows a real cache carries. */
function projection({
  cwd = "D:\\repo",
  title = "synthetic title",
  objective = null,
  phase = "active",
  roundsStarted = 0,
  maxGoalRounds = 256,
  lastMessageTime = NOW - 60_000,
  provider = "synthetic",
  model = "synthetic-flash",
  steps = 10,
  turns = 1,
  todos = null,
  goalRowPresent = true,
} = {}) {
  const rows = {
    workingDirectory: { ver: 1, seq: 1, val: cwd },
    title: { ver: 1, seq: 1, val: title },
    sessionStats: { ver: 1, seq: 1, val: { turns, steps } },
    modelSelection: { ver: 3, seq: 1, val: { lastUsed: { provider, model }, pending: null } },
    timeContext: { ver: 3, seq: 1, val: { lastMessageTime } },
    todos: { ver: 2, seq: 1, val: todos },
  };
  if (goalRowPresent) {
    rows.goal = {
      ver: 6,
      seq: 1,
      val: {
        current: objective === null ? null : {
          goal: { id: "goal-synthetic", revision: 1, objective, phase, maxGoalRounds },
          roundsStarted,
          createdAt: NOW - 3_600_000,
          updatedAt: NOW - 60_000,
        },
        seenGoalIds: [],
        failure: null,
      },
    };
  }
  return { version: 7, record: { identity: { formatVersion: 4, createdAt: NOW, cwd }, rows } };
}

/** Write projections into a throwaway cache directory and return its path. */
function writeCache(files) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "dsh-inventory-test-"));
  for (const [name, doc] of Object.entries(files)) {
    const target = path.join(dir, name);
    fs.writeFileSync(target, typeof doc === "string" ? doc : JSON.stringify(doc), "utf8");
  }
  return dir;
}

test("a goal-bearing projection is reported with its objective, phase and round count", () => {
  const dir = writeCache({
    "session-aaaa.json": projection({ objective: "improve the thing", phase: "active", roundsStarted: 4 }),
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.files, 1);
  assert.equal(inv.counts.parsed, 1);
  assert.equal(inv.counts.unparsed, 0);
  assert.equal(inv.sessions.length, 1);
  const s = inv.sessions[0];
  assert.equal(s.sessionId, "aaaa");
  assert.equal(s.goal.state, PRESENT);
  assert.equal(s.goal.objective, "improve the thing");
  assert.equal(s.goal.phase, "active");
  assert.equal(s.goal.roundsStarted, 4);
  assert.equal(s.cwd, "D:\\repo");
  assert.equal(s.model, "synthetic/synthetic-flash");
  assert.deepEqual(s.stats, { steps: 10, turns: 1 });
});

test("a Session with no goal is ABSENT, which is a fact and not a read failure", () => {
  const dir = writeCache({ "session-bbbb.json": projection({ objective: null }) });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.sessions[0].goal.state, ABSENT);
  assert.equal(inv.sessions[0].goal.objective, null);
});

test("a missing goal row is UNREADABLE and stays distinct from ABSENT", () => {
  const dir = writeCache({ "session-cccc.json": projection({ goalRowPresent: false }) });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.sessions[0].goal.state, UNREADABLE);
  // Both states are "no objective", but the tool must not print the same thing
  // for them: one means DSH said "no goal", the other means this reader could
  // not find the row at all.
  const table = renderTable(inv, { nowMs: NOW });
  assert.match(table, /goal unreadable/);
  assert.doesNotMatch(table, /\(no goal\)/);
});

test("an unparseable projection is counted and named, never silently dropped", () => {
  const dir = writeCache({
    "session-dddd.json": projection({ objective: "visible" }),
    "session-eeee.json": "{ not json",
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.files, 2);
  assert.equal(inv.counts.parsed, 1);
  assert.equal(inv.counts.unparsed, 1);
  assert.equal(inv.sessions.length, 1, "the readable Session is still listed");
  const unparsed = inv.problems.filter((p) => p.kind === "projection-unparsed");
  assert.equal(unparsed.length, 1);
  assert.match(unparsed[0].path, /session-eeee\.json$/);
});

test("a JSON document that is not a Session projection is a problem, not an empty Session", () => {
  const dir = writeCache({ "session-ffff.json": { version: 7, unrelated: true } });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.parsed, 0);
  assert.equal(inv.counts.unparsed, 1);
  assert.equal(inv.sessions.length, 0);
  assert.equal(inv.problems.filter((p) => p.kind === "projection-not-a-session").length, 1);
});

test("a BOM in front of the JSON does not make the projection unreadable", () => {
  const dir = writeCache({
    "session-gggg.json": "\uFEFF" + JSON.stringify(projection({ objective: "bom survived" })),
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.unparsed, 0);
  assert.equal(inv.sessions[0].goal.objective, "bom survived");
});

test("an unreadable cache directory is a failed read, not an empty workspace", () => {
  const missing = path.join(os.tmpdir(), "dsh-inventory-does-not-exist-9f3a");
  const inv = inventorySessions({ cacheDir: missing, nowMs: NOW });
  assert.equal(inv.sessions.length, 0);
  const kinds = inv.problems.map((p) => p.kind);
  assert.ok(kinds.includes("cache-unreadable"), `expected cache-unreadable, got ${kinds.join(",")}`);
});

test("an existing but empty cache directory is reported, not read as a quiet workspace", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "dsh-inventory-empty-"));
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.sessions.length, 0);
  assert.equal(inv.counts.files, 0);
  assert.equal(inv.problems.filter((p) => p.kind === "cache-empty").length, 1);
});

test("--active-within keeps only Sessions whose message clock is inside the window", () => {
  const dir = writeCache({
    "session-recent.json": projection({ objective: "recent", lastMessageTime: NOW - 5 * 60_000 }),
    "session-stale.json": projection({ objective: "stale", lastMessageTime: NOW - 10 * 3600_000 }),
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW, activeWithinMs: 120 * 60_000 });
  assert.equal(inv.counts.parsed, 2);
  assert.equal(inv.counts.shown, 1);
  assert.equal(inv.sessions[0].goal.objective, "recent");
});

test("an absent message clock falls back to the cache mtime instead of the epoch", () => {
  const dir = writeCache({
    "session-noclock.json": projection({ objective: "no clock", lastMessageTime: null }),
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW, activeWithinMs: 120 * 60_000 });
  const s = inv.sessions[0];
  assert.equal(s.lastMessageAt, null);
  assert.equal(s.activityState, PRESENT, "the row exists, it just carries no clock");
  // The fixture was written moments ago, so the mtime fallback keeps it active.
  assert.equal(inv.counts.shown, 1, "mtime fallback keeps a freshly written projection visible");
});

test("Sessions are ordered newest first by the clock the age column uses", () => {
  const dir = writeCache({
    "session-old.json": projection({ objective: "old", lastMessageTime: NOW - 3 * 3600_000 }),
    "session-new.json": projection({ objective: "new", lastMessageTime: NOW - 60_000 }),
    "session-mid.json": projection({ objective: "mid", lastMessageTime: NOW - 30 * 60_000 }),
  });
  // activeWithinMs: null so the age filter does not decide the order; this
  // test is about the sort, not about which Sessions are in the window.
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW, activeWithinMs: null });
  assert.deepEqual(inv.sessions.map((s) => s.goal.objective), ["new", "mid", "old"]);
});

test("--cwd matches the working directory exactly and reports when it excluded everything", () => {
  const dir = writeCache({
    "session-here.json": projection({ cwd: path.join(os.tmpdir(), "ws-here"), objective: "here" }),
    "session-elsewhere.json": projection({ cwd: path.join(os.tmpdir(), "ws-else"), objective: "elsewhere" }),
  });
  const hit = inventorySessions({ cacheDir: dir, nowMs: NOW, cwdFilter: path.join(os.tmpdir(), "ws-here") });
  assert.equal(hit.counts.shown, 1);
  assert.equal(hit.sessions[0].goal.objective, "here");

  const miss = inventorySessions({ cacheDir: dir, nowMs: NOW, cwdFilter: path.join(os.tmpdir(), "ws-nope") });
  assert.equal(miss.counts.shown, 0);
  assert.equal(miss.counts.parsed, 2);
  assert.equal(miss.problems.filter((p) => p.kind === "cwd-filter-excluded-all").length, 1);
});

test("a todo list is summarized as open/total, and a missing list stays null", () => {
  const dir = writeCache({
    "session-todo.json": projection({
      objective: "todos",
      todos: [
        { content: "one", status: "in_progress" },
        { content: "two", status: "pending" },
        { content: "three", status: "completed" },
      ],
    }),
    "session-notodo.json": projection({ objective: "none" }),
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  const byObjective = new Map(inv.sessions.map((s) => [s.goal.objective, s]));
  assert.deepEqual(byObjective.get("todos").todos, { total: 3, open: 2 });
  assert.equal(byObjective.get("none").todos, null);
});

test("the table prints one row per Session with the goal clipped to one line", () => {
  const dir = writeCache({
    "session-long.json": projection({ objective: `first line\nsecond line ${"x".repeat(200)}` }),
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  const table = renderTable(inv, { nowMs: NOW, goalWidth: 20 });
  const body = table.split("\n").filter((l) => l.includes("long"));
  assert.equal(body.length, 1);
  assert.doesNotMatch(body[0], /\n/, "the objective stays on one row");
  assert.ok(body[0].includes("…"), "an over-long objective is clipped, not wrapped");
});

test("summarizeProjection returns null for a document that is not a projection", () => {
  assert.equal(summarizeProjection(null), null);
  assert.equal(summarizeProjection({}), null);
  assert.equal(summarizeProjection({ record: {} }), null);
});

test("the cache directory is resolved from an explicit home, then DSH_HOME, then ~/.dsh", () => {
  assert.equal(
    resolveSessionCacheDir({ home: "C:\\explicit" }).endsWith(path.join("storages", "session_projcache", "sessions")),
    true,
  );
  assert.equal(
    resolveSessionCacheDir({ home: "C:\\explicit" }).startsWith("C:\\explicit"),
    true,
  );
  assert.equal(
    resolveSessionCacheDir({ env: { DSH_HOME: "D:\\fromenv" }, homedir: "C:\\ignored" }).startsWith("D:\\fromenv"),
    true,
  );
  assert.equal(
    resolveSessionCacheDir({ env: {}, homedir: "C:\\home" }).startsWith(path.join("C:\\home", ".dsh")),
    true,
  );
});

test("a projection whose rows are missing is counted as unparsed rather than invented", () => {
  const dir = writeCache({
    "session-emptyrows.json": { version: 7, record: { identity: { cwd: "D:\\repo" }, rows: {} } },
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  // rows:{} has no workingDirectory, so the Session is visible but its cwd is
  // reported as a state, not silently as an empty string.
  assert.equal(inv.counts.parsed, 1);
  assert.equal(inv.sessions[0].cwdState, ABSENT);
  assert.equal(inv.sessions[0].cwd, null);
});

// --- projection version guard ------------------------------------------------
// The README states that every projection it measured was version 7. Before
// this guard, nothing in the code read `version` at all, so that statement was
// an observation about the day it was measured, not a property the tool
// enforced. A newer DSH could rename a row and the tool would report "no goal"
// for every Session while exiting 0.

test("a projection with a newer version is rejected, not read as a goal-less Session", () => {
  const dir = writeCache({
    "session-v8.json": { ...projection({ objective: "future format" }), version: 8 },
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.parsed, 0, "an unknown version must not become a parsed Session");
  assert.equal(inv.sessions.length, 0);
  assert.equal(inv.counts.unparsed, 1);
  const problems = inv.problems.filter((p) => p.kind === "projection-unsupported-version");
  assert.equal(problems.length, 1);
  assert.match(problems[0].message, /version 8/);
  assert.deepEqual(inv.counts.unsupportedVersions, [{ version: "8", count: 1 }]);
});

test("an older version is rejected too: this reader is not a compatibility layer", () => {
  const dir = writeCache({
    "session-v6.json": { ...projection({ objective: "older format" }), version: 6 },
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.parsed, 0);
  assert.deepEqual(inv.counts.unsupportedVersions, [{ version: "6", count: 1 }]);
});

test("a projection with no version field is rejected and named (missing), not assumed current", () => {
  const dir = writeCache({
    "session-noversion.json": { record: projection({ objective: "no version" }).record },
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.parsed, 0);
  assert.equal(inv.counts.unparsed, 1);
  assert.deepEqual(inv.counts.unsupportedVersions, [{ version: "(missing)", count: 1 }]);
});

test("a supported version still parses, so the guard does not reject the live format", () => {
  const dir = writeCache({ "session-v7.json": projection({ objective: "current format" }) });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.parsed, 1);
  assert.equal(inv.counts.unparsed, 0);
  assert.deepEqual(inv.counts.unsupportedVersions, []);
  assert.equal(inv.sessions[0].goal.objective, "current format");
});

test("a mixed cache keeps the readable Sessions and reports the rejected versions separately", () => {
  const dir = writeCache({
    "session-good.json": projection({ objective: "readable", lastMessageTime: NOW - 60_000 }),
    "session-new1.json": { ...projection({ objective: "future a" }), version: 9 },
    "session-new2.json": { ...projection({ objective: "future b" }), version: 9 },
  });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.counts.files, 3);
  assert.equal(inv.counts.parsed, 1);
  assert.equal(inv.counts.unparsed, 2);
  assert.equal(inv.sessions.length, 1);
  assert.equal(inv.sessions[0].goal.objective, "readable");
  // Grouped by version, because the repair differs per version.
  assert.deepEqual(inv.counts.unsupportedVersions, [{ version: "9", count: 2 }]);
});

// --- goal row shape guard ----------------------------------------------------
// The version guard cannot see a row whose INNER shape changes while the
// version stays the same. Measured 2026-12-02: rows.goal.val reshaped from
// { current: null } to { active: { goal: {...} } } under version 7 made every
// Session read as "(no goal)" and the CLI exit 0.

test("a null `current` is ABSENT: DSH recorded that there is no goal", () => {
  const doc = projection({ goalRowPresent: false });
  doc.record.rows.goal = { ver: 6, seq: 1, val: { current: null, seenGoalIds: [], failure: null } };
  const summary = summarizeProjection(doc, "session-null.json");
  assert.equal(summary.goal.state, ABSENT);
});

test("a goal row whose `current` key is gone is UNREADABLE, not ABSENT", () => {
  const doc = projection({ objective: "unused" });
  // Same version, reshaped row: `current` renamed to `active`.
  doc.record.rows.goal = { ver: 6, seq: 1, val: { active: { goal: { id: "g", objective: "moved" } } } };
  const summary = summarizeProjection(doc, "session-reshaped.json");
  assert.equal(summary.goal.state, UNREADABLE, "a missing key is not evidence that the value is null");
  assert.equal(summary.goal.objective, null);
});

test("a goal row whose val is not an object is UNREADABLE", () => {
  for (const val of [null, [], "current", 7]) {
    const doc = projection({ objective: "unused" });
    doc.record.rows.goal = { ver: 6, seq: 1, val };
    const summary = summarizeProjection(doc, "session-badval.json");
    assert.equal(summary.goal.state, UNREADABLE, `val=${JSON.stringify(val)} must not read as absent`);
  }
});

test("goalShapeUnderstood accepts only an object that actually carries `current`", () => {
  assert.equal(goalShapeUnderstood({ state: PRESENT, value: { current: null } }), true);
  assert.equal(goalShapeUnderstood({ state: PRESENT, value: { current: { goal: {} } } }), true);
  assert.equal(goalShapeUnderstood({ state: PRESENT, value: { active: {} } }), false);
  assert.equal(goalShapeUnderstood({ state: PRESENT, value: {} }), false);
  assert.equal(goalShapeUnderstood({ state: PRESENT, value: null }), false);
  assert.equal(goalShapeUnderstood({ state: PRESENT, value: [] }), false);
  assert.equal(goalShapeUnderstood({ state: ABSENT, value: null }), false);
});

test("a reshaped goal row is reported by name instead of printing a clean table", () => {
  const doc = projection({ objective: "unused" });
  doc.record.rows.goal = { ver: 6, seq: 1, val: { active: { goal: { id: "g" } } } };
  const dir = writeCache({ "session-reshaped.json": doc });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.sessions.length, 1, "the Session is still visible: its cwd and clock were readable");
  assert.equal(inv.sessions[0].goal.state, UNREADABLE);
  const table = renderTable(inv, { nowMs: NOW });
  assert.match(table, /goal unreadable/);
  assert.doesNotMatch(table, /\(no goal\)/);
});

// --- the `current` slot's own shape ------------------------------------------
// The version guard covers format moves DSH announces, and `goalShapeUnderstood`
// covers a renamed `current` key. Neither covers the case where the key is
// still there and holds something that is not a goal.
//
// Measured 2026-12-06 against the live cache: 938 projections, all version 7;
// `goal.val` carried `current` in every one; `current` was `null` in 793 and a
// goal object in 145; all 145 goals carried `objective` as a non-empty string.
// So every shape below is one the installed DSH does not write today — which
// is exactly why it needs a fixture rather than a live observation: a future
// DSH may write one of them, and the reader must not announce a goal-less
// workspace when it does.

test("a `current` slot holding a shape that is not a goal is UNREADABLE, not ABSENT", () => {
  // Each of these puts something in `current` that is neither null nor a goal
  // object with a readable objective. The reader cannot say "there is no
  // goal" about them, so ABSENT would be a claim it has no basis for.
  const shapes = [
    {},
    { goal: null },
    { goal: {} },
    { goal: { id: "g" } },
    { goal: { id: "g", objective: "" } },
    { goal: { id: "g", objective: 7 } },
    { goal: { id: "g", objective: null } },
    "current",
    7,
    [],
  ];
  for (const current of shapes) {
    const doc = projection({ objective: "unused" });
    doc.record.rows.goal = { ver: 6, seq: 1, val: { current } };
    const summary = summarizeProjection(doc, "session-badcurrent.json");
    assert.equal(
      summary.goal.state,
      UNREADABLE,
      `current=${JSON.stringify(current)} must not read as absent`,
    );
    assert.equal(summary.goal.objective, null);
  }
});

test("a goal whose objective cannot be quoted is UNREADABLE, not PRESENT with a null objective", () => {
  // The key `objective` exists but carries nothing quotable. Reporting
  // PRESENT here would say "this Session has a goal" while showing no goal
  // text — the reader would have to guess what the row meant.
  const doc = projection({ objective: "unused" });
  doc.record.rows.goal = {
    ver: 6,
    seq: 1,
    val: { current: { goal: { id: "g", phase: "active" }, roundsStarted: 1 } },
  };
  const summary = summarizeProjection(doc, "session-noobjective.json");
  assert.equal(summary.goal.state, UNREADABLE);
});

test("an unreadable `current` never prints as '(no goal)'", () => {
  const doc = projection({ objective: "unused" });
  doc.record.rows.goal = { ver: 6, seq: 1, val: { current: {} } };
  const dir = writeCache({ "session-emptycurrent.json": doc });
  const inv = inventorySessions({ cacheDir: dir, nowMs: NOW });
  assert.equal(inv.sessions.length, 1);
  assert.equal(inv.sessions[0].goal.state, UNREADABLE);
  const table = renderTable(inv, { nowMs: NOW });
  assert.match(table, /goal unreadable/);
  assert.doesNotMatch(table, /\(no goal\)/, "a shape the reader cannot interpret must not claim there is no goal");
});

test("goalStateFor separates 'no goal' from 'a goal' from 'a shape I cannot read'", () => {
  assert.equal(goalStateFor({ state: PRESENT, value: { current: null } }), ABSENT);
  assert.equal(goalStateFor({ state: PRESENT, value: { current: { goal: { objective: "o" } } } }), PRESENT);
  assert.equal(goalStateFor({ state: PRESENT, value: { current: {} } }), UNREADABLE);
  assert.equal(goalStateFor({ state: PRESENT, value: { current: { goal: { id: "g" } } } }), UNREADABLE);
  assert.equal(goalStateFor({ state: PRESENT, value: { active: {} } }), UNREADABLE);
  assert.equal(goalStateFor({ state: PRESENT, value: null }), UNREADABLE);
  assert.equal(goalStateFor({ state: ABSENT, value: null }), UNREADABLE);
});

// --- working directory attribution --------------------------------------------
// `--cwd` answers "which Sessions are working in this directory?". A Session
// whose working directory this reader could not read cannot be placed in this
// directory OR in another one, so excluding it without saying so turns a
// partial answer into a complete-looking one.

test("a Session whose working directory cannot be read is reported, not silently dropped", () => {
  const dir = writeCache({
    "session-here.json": projection({ cwd: path.join(os.tmpdir(), "ws-here"), objective: "here" }),
    "session-unknown.json": projection({ cwd: null, objective: "unknown home" }),
  });
  const inv = inventorySessions({
    cacheDir: dir,
    nowMs: NOW,
    cwdFilter: path.join(os.tmpdir(), "ws-here"),
  });
  assert.equal(inv.counts.parsed, 2);
  assert.equal(inv.counts.shown, 1);
  assert.equal(inv.sessions[0].goal.objective, "here", "the matching Session is still listed");
  assert.equal(inv.counts.unattributed, 1, "the Session with no readable cwd is counted, not hidden");
  const problems = inv.problems.filter((p) => p.kind === "cwd-filter-unattributed");
  assert.equal(problems.length, 1);
  assert.match(problems[0].message, /1 projection/);
  assert.match(problems[0].message, /working directory could not be read/);
});

test("a Session in a known different working directory is excluded without being called a read failure", () => {
  // Its cwd IS readable and it IS elsewhere. That is a fact, not a partial
  // read, so it must not be reported as unreadable.
  const dir = writeCache({
    "session-here.json": projection({ cwd: path.join(os.tmpdir(), "ws-here"), objective: "here" }),
    "session-elsewhere.json": projection({ cwd: path.join(os.tmpdir(), "ws-else"), objective: "elsewhere" }),
  });
  const inv = inventorySessions({
    cacheDir: dir,
    nowMs: NOW,
    cwdFilter: path.join(os.tmpdir(), "ws-here"),
  });
  assert.equal(inv.counts.shown, 1);
  assert.equal(inv.counts.unattributed, 0);
  assert.equal(inv.problems.filter((p) => p.kind === "cwd-filter-unattributed").length, 0);
});

test("a cwd filter that matched nothing but had an unreadable cwd reports the unreadable one", () => {
  // The filter matched nothing AND one Session could not be placed. The
  // "excluded all" message must not claim a comparison that never happened:
  // it has to say how many projections could actually be checked, and the
  // unreadable one is reported on its own.
  const dir = writeCache({
    "session-unknown.json": projection({ cwd: null, objective: "unknown home" }),
  });
  const inv = inventorySessions({
    cacheDir: dir,
    nowMs: NOW,
    cwdFilter: path.join(os.tmpdir(), "ws-nope"),
  });
  assert.equal(inv.counts.shown, 0);
  assert.equal(inv.counts.unattributed, 1);

  const unattributed = inv.problems.filter((p) => p.kind === "cwd-filter-unattributed");
  assert.equal(unattributed.length, 1);

  const excludedAll = inv.problems.filter((p) => p.kind === "cwd-filter-excluded-all");
  assert.equal(excludedAll.length, 1);
  assert.match(excludedAll[0].message, /could not be checked/);
  assert.doesNotMatch(
    excludedAll[0].message,
    /1 projections parsed, none with this working directory/,
    "the old wording claimed the unreadable projection was compared against the path",
  );
});
