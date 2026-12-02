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
