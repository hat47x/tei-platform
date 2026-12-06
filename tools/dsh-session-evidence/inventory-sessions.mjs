#!/usr/bin/env node
"use strict";
/*
 * Read-only inventory of [DSH] Sessions under one workspace (TEI #2509, #4450).
 *
 * WHY THIS EXISTS
 * ---------------
 * A DSH deployment can run dozens of Sessions against the same repository at
 * once. The repository rules already require each session to check what other
 * sessions are doing before it picks work (`docs/agent-development-guide.md`
 * §6), and #4450 recorded the cost of skipping that check: the same failing
 * main was repaired in parallel by several sessions, and more than a third of
 * the open pull requests touched files another open pull request also touched.
 *
 * Until now that check was done by hand: decompress each Session log, look at
 * the goal, guess the age. Measured on one machine (2026-12-02), decompressing
 * the largest log alone took 98 seconds for 67 MB / 69,778 frames. A reader
 * who is deciding what to work on needs the answer in milliseconds, so this
 * tool reads DSH's own Session projection cache instead.
 *
 * WHAT IT READS
 * -------------
 * `$DSH_HOME/storages/session_projcache/sessions/<id>.json` — the projection
 * DSH keeps for its Session list. Measured on 2026-12-02: 857 files, format
 * version 7 for all of them, 0 parse failures, every file carrying
 * `record.rows.workingDirectory`.
 *
 * That cache is an INTERNAL structure of the installed DSH, not a published
 * contract. This tool therefore treats it as an observation, reports what it
 * could not read instead of dropping it, and never writes to it.
 *
 * WHAT IT DOES NOT DO
 * -------------------
 * It does not claim a Session is idle, finished, or healthy. It does not read
 * the Session log, so it cannot say what a Session has done — only what DSH
 * last recorded about it. It does not coordinate, claim, or lock anything.
 */
import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

/** Where DSH keeps the Session projection cache, relative to $DSH_HOME. */
export const SESSION_CACHE_RELATIVE = path.join("storages", "session_projcache", "sessions");

/**
 * The projection format this reader understands. Measured on 2026-12-02: all
 * 884 projections under one $DSH_HOME were version 7.
 *
 * The README says this cache is an internal structure rather than a published
 * contract, but stating that is not the same as detecting when it changes. A
 * newer DSH could rename `rows.goal` and every projection would still parse:
 * `summarizeProjection` would find no goal row and report `unreadable`, or in
 * the worse case keep reading a field that no longer means what it did. Reading
 * an unknown version silently is how "I could not read this" turns into "there
 * is nothing here".
 *
 * Therefore a projection whose `version` is not exactly this number is counted
 * as unread and reported by version, and `main` exits non-zero rather than
 * printing a table that looks complete.
 */
export const SUPPORTED_PROJECTION_VERSION = 7;

/**
 * Resolve the cache directory: an explicit `--home`, then $DSH_HOME, then the
 * platform default `~/.dsh`. The resolved path is returned even when it does
 * not exist, so the caller can report the exact path it failed to read instead
 * of a generic "no sessions".
 */
export function resolveSessionCacheDir({ home, env = process.env, homedir } = {}) {
  const base = home
    ?? env.DSH_HOME
    ?? path.join(homedir ?? (process.env.USERPROFILE || process.env.HOME || ""), ".dsh");
  return path.join(base, SESSION_CACHE_RELATIVE);
}

/** States for a value the cache may or may not hold. A missing row and a
 *  present-but-empty row mean different things, and collapsing them is the
 *  failure `docs/agent-knowledge.md` §4 records ("対象が無い" versus
 *  "自分が読めていない"). */
export const ABSENT = "absent";
export const UNREADABLE = "unreadable";
export const PRESENT = "present";

function readRow(rows, name) {
  if (!rows || typeof rows !== "object" || !(name in rows)) return { state: ABSENT, value: null };
  const entry = rows[name];
  if (!entry || typeof entry !== "object" || !("val" in entry)) return { state: UNREADABLE, value: null };
  return { state: PRESENT, value: entry.val };
}

function asString(value) {
  return typeof value === "string" && value.length > 0 ? value : null;
}

/**
 * Can this reader tell, from the `goal` row it actually found, that DSH meant
 * "there is no goal"?
 *
 * The version number covers format moves DSH announces; it does not cover a
 * row whose inner shape changes under the same version. Without this check,
 * "the field I look at is gone" and "the value is null" produce the same word.
 *
 * The rule is deliberately narrow: this returns true only for a row whose
 * `val` is a non-null object that HAS a `current` key. Every other shape —
 * the key renamed, `val` missing, `val` an array — is `unreadable`, because
 * silence about `current` is not evidence that `current` is null.
 */
export function goalShapeUnderstood(goalRow) {
  if (!goalRow || goalRow.state !== PRESENT) return false;
  const val = goalRow.value;
  if (!val || typeof val !== "object" || Array.isArray(val)) return false;
  return Object.prototype.hasOwnProperty.call(val, "current");
}

/**
 * Decide what the `goal` row actually says, without collapsing three different
 * situations into one word.
 *
 * The `current` slot is where DSH keeps the active goal. It has been observed
 * in three shapes, and they must not be read as one:
 *
 *   - `current` is `null` → DSH recorded "there is no goal". ABSENT.
 *   - `current` holds an object whose `goal` carries a readable `objective`
 *     → a goal exists and this reader can describe it. PRESENT.
 *   - `current` holds anything else → the slot exists but its content is not a
 *     goal this reader understands. UNREADABLE.
 *
 * The third case is the one that used to be silent. Before this distinction
 * existed, a `current` holding `{}`, `{goal: null}` or a string took the same
 * path as `current: null` and was reported as "(no goal)" — the tool stated
 * as a fact that DSH had recorded no goal, when in fact it had recorded a
 * shape the reader could not interpret. A whole workspace could then look
 * goal-less while the CLI exited 0.
 *
 * The same reasoning applies one level deeper. `current.goal` carrying an
 * `id` but no readable `objective` means the reader cannot describe the goal,
 * so it is UNREADABLE rather than PRESENT with a null objective. The presence
 * of a key does not guarantee the meaning of the value under it.
 *
 * Measured 2026-12-06 against the live projection cache: 938 projections, all
 * version 7; `goal.val` carried `current` in every one; `current` was `null`
 * in 793 and a goal object in 145; all 145 goals carried `objective` as a
 * non-empty string. So the strict reading does not reject anything the
 * installed DSH actually writes.
 */
export function goalStateFor(goalRow) {
  if (!goalShapeUnderstood(goalRow)) return UNREADABLE;
  const current = goalRow.value.current;
  if (current === null) return ABSENT;
  if (!current || typeof current !== "object" || Array.isArray(current)) return UNREADABLE;
  const goal = current.goal;
  if (!goal || typeof goal !== "object" || Array.isArray(goal)) return UNREADABLE;
  // An objective the reader cannot quote is not a goal it can describe.
  if (typeof goal.objective !== "string" || goal.objective.length === 0) return UNREADABLE;
  return PRESENT;
}

/**
 * Summarize one projection document. Returns null when the document is not a
 * Session projection at all, so the caller can count it as unreadable rather
 * than inventing a Session.
 *
 * "Is a projection" means: an object with an object `record` and an object
 * `record.rows`. A projection whose `rows` is `{}` IS a projection with no
 * rows recorded — that Session is reported with every field in the ABSENT
 * state, which is different from a document this tool could not classify.
 */
export function summarizeProjection(doc, fileName = "") {
  if (!doc || typeof doc !== "object") return null;
  const record = doc.record;
  if (!record || typeof record !== "object") return null;
  const rows = record.rows;
  if (!rows || typeof rows !== "object" || Array.isArray(rows)) return null;

  const workingDirectory = readRow(rows, "workingDirectory");
  const goalRow = readRow(rows, "goal");
  const titleRow = readRow(rows, "title");
  const statsRow = readRow(rows, "sessionStats");
  const timeRow = readRow(rows, "timeContext");
  const modelRow = readRow(rows, "modelSelection");
  const todosRow = readRow(rows, "todos");

  const goalState = goalStateFor(goalRow);
  const currentGoal = goalState === PRESENT ? goalRow.value.current : null;
  const goal = goalState === PRESENT
    ? {
      state: PRESENT,
      id: asString(currentGoal.goal.id),
      objective: asString(currentGoal.goal.objective),
      phase: asString(currentGoal.goal.phase),
      roundsStarted: Number.isInteger(currentGoal.roundsStarted) ? currentGoal.roundsStarted : null,
      maxGoalRounds: Number.isInteger(currentGoal.goal.maxGoalRounds) ? currentGoal.goal.maxGoalRounds : null,
      updatedAt: Number.isFinite(currentGoal.updatedAt) ? currentGoal.updatedAt : null,
    }
    // The `goal` row exists, but what it holds is not a goal this reader can
    // describe. Two very different situations land here, and flattening them
    // is the failure this whole module is built to avoid:
    //
    //   - `current` is present and `null`  → DSH recorded "there is no goal".
    //     That is a fact, and `absent` is the right word.
    //   - `current` is present but holds something that is not a goal this
    //     reader understands (`{}`, `{goal: null}`, a string, a goal without a
    //     readable `objective`) → this reader does not understand the row.
    //     That is `unreadable`.
    //
    // Measured 2026-12-02: with the version unchanged at 7 and `rows.goal.val`
    // reshaped to `{ active: { goal: {…} } }`, the earlier code reported
    // `(no goal)` and exited 0 — a whole workspace would look goal-less. The
    // version check cannot catch that, because the version did not change.
    //
    // Measured 2026-12-06: the same silent path was still open one level in.
    // A `current` holding `{}` or `{goal: null}` was read as "no goal" for the
    // same reason — the reader asked only whether the slot was null, not
    // whether it held something it could interpret.
    : {
      state: goalState,
      id: null, objective: null, phase: null, roundsStarted: null, maxGoalRounds: null, updatedAt: null,
    };

  const lastUsed = modelRow.state === PRESENT ? modelRow.value?.lastUsed ?? null : null;
  const todos = todosRow.state === PRESENT && Array.isArray(todosRow.value) ? todosRow.value : null;
  const lastMessageTime = timeRow.state === PRESENT && Number.isFinite(timeRow.value?.lastMessageTime)
    ? timeRow.value.lastMessageTime
    : null;

  return {
    sessionId: fileName.replace(/^session-/, "").replace(/\.json$/, ""),
    cwd: workingDirectory.state === PRESENT ? asString(workingDirectory.value) : null,
    cwdState: workingDirectory.state,
    title: titleRow.state === PRESENT ? asString(titleRow.value) : null,
    goal,
    // `lastMessageTime` is absent for Sessions DSH has not written a message
    // clock for; that is not "inactive since the epoch".
    lastMessageAt: lastMessageTime,
    activityState: timeRow.state,
    model: lastUsed && asString(lastUsed.provider) && asString(lastUsed.model)
      ? `${lastUsed.provider}/${lastUsed.model}`
      : null,
    stats: statsRow.state === PRESENT
      ? {
        steps: Number.isInteger(statsRow.value?.steps) ? statsRow.value.steps : null,
        turns: Number.isInteger(statsRow.value?.turns) ? statsRow.value.turns : null,
      }
      : null,
    todos: todos === null
      ? null
      : { total: todos.length, open: todos.filter((t) => t && t.status !== "completed").length },
  };
}

/**
 * Build the inventory. `problems` holds everything the tool could not read;
 * an empty `sessions` list together with a non-empty `problems` is a failed
 * read, not "no sessions".
 */
export function inventorySessions({
  cacheDir,
  nowMs,
  activeWithinMs = 120 * 60 * 1000,
  cwdFilter = null,
  readDir = fs.readdirSync,
  readFile = fs.readFileSync,
  statFile = fs.statSync,
} = {}) {
  const problems = [];
  const sessions = [];

  let entries;
  try {
    entries = readDir(cacheDir, { withFileTypes: true });
  } catch (error) {
    return {
      cacheDir,
      sessions: [],
      problems: [{ kind: "cache-unreadable", path: cacheDir, message: String(error?.message ?? error) }],
      counts: { files: 0, parsed: 0, unparsed: 0, shown: 0 },
    };
  }

  const files = entries
    .filter((e) => e.isFile() && e.name.endsWith(".json"))
    .map((e) => e.name);

  if (files.length === 0) {
    // A cache directory that exists but holds no projection is not evidence
    // that no Session ran. Report it as a problem so a caller cannot read
    // "0 sessions" as a quiet workspace.
    problems.push({ kind: "cache-empty", path: cacheDir, message: "no *.json projection files" });
  }

  let unparsed = 0;
  const unsupportedVersions = new Map();
  for (const name of files) {
    const full = path.join(cacheDir, name);
    let doc;
    try {
      // DSH writes these as UTF-8 without a BOM; read as text and strip one if
      // it ever appears, because a BOM makes JSON.parse fail on an otherwise
      // valid document (the same shape #6575 fixed for workflow files).
      let text = readFile(full, "utf8");
      if (text.charCodeAt(0) === 0xfeff) text = text.slice(1);
      doc = JSON.parse(text);
    } catch (error) {
      unparsed += 1;
      problems.push({ kind: "projection-unparsed", path: full, message: String(error?.message ?? error) });
      continue;
    }
    // A version this reader does not know is not a Session it can describe.
    // Counting it as unread keeps the "version 7" claim in the README testable,
    // and stops a future format from being read as a Session with no goal.
    if (doc?.version !== SUPPORTED_PROJECTION_VERSION) {
      unparsed += 1;
      const seen = doc?.version === undefined ? "(missing)" : JSON.stringify(doc.version);
      unsupportedVersions.set(seen, (unsupportedVersions.get(seen) ?? 0) + 1);
      problems.push({
        kind: "projection-unsupported-version",
        path: full,
        message: `version ${seen}; this reader understands ${SUPPORTED_PROJECTION_VERSION}`,
      });
      continue;
    }
    const summary = summarizeProjection(doc, name);
    if (summary === null) {
      unparsed += 1;
      problems.push({ kind: "projection-not-a-session", path: full, message: "record/rows missing" });
      continue;
    }
    let mtimeMs = null;
    try {
      mtimeMs = statFile(full).mtimeMs;
    } catch {
      // A stat failure costs only the file-age column; the projection itself
      // parsed, so the Session stays visible.
      problems.push({ kind: "projection-unstatable", path: full, message: "mtime unavailable" });
    }
    sessions.push({ ...summary, cacheMtimeMs: mtimeMs });
  }

  // Activity is measured from the message clock when DSH wrote one, and from
  // the projection's own mtime otherwise. The two are reported apart so a
  // reader never compares them as one quantity.
  const lastActivityMs = (s) => s.lastMessageAt ?? s.cacheMtimeMs ?? null;

  let shown = sessions;
  let unattributed = 0;
  if (cwdFilter) {
    const wanted = path.resolve(cwdFilter);
    const before = shown.length;
    // A Session whose working directory this reader could not read cannot be
    // placed in this workspace OR in any other one. Dropping it silently
    // would let a partial list pass for a complete one, which is the same
    // failure as the goal states above: "I could not read it" must not be
    // reported as "it is not there". Sessions whose working directory IS
    // readable but different are excluded on purpose and are not a problem.
    const kept = [];
    for (const s of shown) {
      if (s.cwd === null) {
        unattributed += 1;
        continue;
      }
      if (path.resolve(s.cwd) === wanted) kept.push(s);
    }
    shown = kept;
    if (unattributed > 0) {
      problems.push({
        kind: "cwd-filter-unattributed",
        path: cwdFilter,
        message: `${unattributed} projection(s) parsed but their working directory could not be read; they are not in the list and may belong to this workspace`,
      });
    }
    if (shown.length === 0 && before > 0) {
      // Two facts, reported separately: the filter matched nothing, and how
      // many projections could actually be compared against the path. Saying
      // "none had this working directory" about projections whose working
      // directory was unreadable would claim a comparison that never happened.
      const comparable = before - unattributed;
      problems.push({
        kind: "cwd-filter-excluded-all",
        path: cwdFilter,
        message: unattributed > 0
          ? `none of the ${comparable} projection(s) with a readable working directory had this one; ${unattributed} could not be checked`
          : `${before} projections parsed, none with this working directory`,
      });
    }
  }
  if (Number.isFinite(activeWithinMs)) {
    const cutoff = nowMs - activeWithinMs;
    shown = shown.filter((s) => {
      const at = lastActivityMs(s);
      return at !== null && at >= cutoff;
    });
  }

  shown = shown.slice().sort((a, b) => (lastActivityMs(b) ?? 0) - (lastActivityMs(a) ?? 0));

  return {
    cacheDir,
    sessions: shown,
    problems,
    counts: {
      files: files.length,
      parsed: sessions.length,
      unparsed,
      shown: shown.length,
      // Sessions that were parsed but could not be attributed to a working
      // directory while `--cwd` was in effect. They are absent from `shown`
      // because this reader cannot place them, not because they were shown to
      // be elsewhere. A caller that needs "how complete is this list" reads
      // this number rather than comparing `shown` with `parsed`.
      unattributed,
      // Kept apart from `unparsed` so a caller can tell "this reader is too old
      // for the cache" from "these files are broken". The two need different
      // repairs: one is an upgrade, the other is a bug report.
      unsupportedVersions: [...unsupportedVersions.entries()]
        .map(([version, count]) => ({ version, count }))
        .sort((a, b) => b.count - a.count),
    },
  };
}

function formatAge(ms) {
  if (ms === null || !Number.isFinite(ms)) return "?";
  const minutes = Math.floor(ms / 60000);
  if (minutes < 1) return "<1m";
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 48) return `${hours}h`;
  return `${Math.floor(hours / 24)}d`;
}

function clip(text, width) {
  if (!text) return "";
  const oneLine = String(text).replace(/\s+/g, " ").trim();
  return oneLine.length <= width ? oneLine : `${oneLine.slice(0, width - 1)}…`;
}

/** Render the inventory as an aligned table. Every row keeps the state word
 *  for the goal so `absent` and `unreadable` stay distinguishable. */
export function renderTable(inventory, { nowMs, goalWidth = 52 } = {}) {
  const lines = [];
  const header = ["AGE", "SESSION", "GOAL", "PHASE", "RD", "MODEL", "TODO", "CWD"];
  const rows = inventory.sessions.map((s) => {
    const at = s.lastMessageAt ?? s.cacheMtimeMs;
    const goalText = s.goal.state === PRESENT
      ? clip(s.goal.objective, goalWidth)
      : s.goal.state === ABSENT ? "(no goal)" : "(goal unreadable)";
    return [
      formatAge(at === null ? null : nowMs - at),
      s.sessionId,
      goalText,
      s.goal.state === PRESENT ? (s.goal.phase ?? "-") : "-",
      s.goal.state === PRESENT && s.goal.roundsStarted !== null ? String(s.goal.roundsStarted) : "-",
      s.model ?? "-",
      s.todos ? `${s.todos.open}/${s.todos.total}` : "-",
      clip(s.cwd, 28),
    ];
  });
  const widths = header.map((h, i) => Math.max(h.length, ...rows.map((r) => r[i].length)));
  const fmt = (cells) => cells.map((c, i) => c.padEnd(widths[i])).join("  ").trimEnd();
  lines.push(fmt(header));
  lines.push(widths.map((w) => "-".repeat(w)).join("  "));
  for (const row of rows) lines.push(fmt(row));
  return lines.join("\n");
}

function parseArgs(argv) {
  const args = { json: false };
  for (let i = 0; i < argv.length; i++) {
    const key = argv[i];
    if (key === "--json") { args.json = true; continue; }
    if (key === "-h" || key === "--help") { args.help = true; continue; }
    if (!key.startsWith("--")) throw new Error(`unexpected argument: ${key}`);
    const name = key.slice(2);
    if (args[name] !== undefined) throw new Error(`duplicate argument: ${key}`);
    const value = argv[++i];
    if (value === undefined) throw new Error(`missing value for ${key}`);
    args[name] = value;
  }
  return args;
}

const USAGE = `usage: node inventory-sessions.mjs [options]

Read-only list of [DSH] Sessions under one workspace, from DSH's Session
projection cache. Never writes, claims, or locks anything.

  --home <dir>            DSH home (default: $DSH_HOME, else ~/.dsh)
  --cwd <dir>             only Sessions whose working directory is this path
  --active-within <min>   only Sessions active in the last N minutes (default 120; 0 = all)
  --now <iso>             clock for the age column (default: system clock)
  --json                  machine-readable output
  -h, --help              this text

Exit codes:
  0  every projection was read
  2  usage error
  3  the cache could not be read, or nothing in it could be read
  4  only some projections were read, or some could not be attributed to a
     working directory; the table is incomplete`;

async function main() {
  let args;
  try {
    args = parseArgs(process.argv.slice(2));
  } catch (error) {
    console.error(String(error.message));
    console.error(USAGE);
    process.exit(2);
  }
  if (args.help) { console.log(USAGE); return; }

  const nowMs = args.now ? Date.parse(args.now) : Date.now();
  if (args.now && !Number.isFinite(nowMs)) {
    console.error(`--now is not a date: ${args.now}`);
    process.exit(2);
  }
  const activeWithinMs = args["active-within"] !== undefined
    ? Number(args["active-within"]) * 60 * 1000
    : undefined;
  if (args["active-within"] !== undefined && !Number.isFinite(activeWithinMs)) {
    console.error(`--active-within is not a number of minutes: ${args["active-within"]}`);
    process.exit(2);
  }

  const cacheDir = resolveSessionCacheDir({ home: args.home });
  const inventory = inventorySessions({
    cacheDir,
    nowMs,
    // 0 means "do not filter by age", which is different from "nothing active".
    activeWithinMs: activeWithinMs === 0 ? null : activeWithinMs,
    cwdFilter: args.cwd ?? null,
  });

  const cacheUnreadable = inventory.problems.some((p) => p.kind === "cache-unreadable");
  if (cacheUnreadable) {
    console.error(`session projection cache could not be read: ${cacheDir}`);
    for (const p of inventory.problems) console.error(`  ${p.kind}: ${p.message}`);
    console.error("This is a failed read, not an empty workspace. Pass --home <dir> if DSH_HOME differs.");
    process.exit(3);
  }
  // Files were there but none could be described: the reader is wrong or the
  // format moved. Printing "0 sessions" here is the failure this tool exists to
  // prevent, so it must not exit 0.
  if (inventory.counts.files > 0 && inventory.counts.parsed === 0) {
    console.error(`no projection under ${cacheDir} could be read (${inventory.counts.files} file(s)).`);
    for (const { version, count } of inventory.counts.unsupportedVersions) {
      console.error(`  version ${version}: ${count} projection(s); this reader understands ${SUPPORTED_PROJECTION_VERSION}`);
    }
    console.error("This is a failed read, not an empty workspace.");
    process.exit(3);
  }

  if (args.json) {
    console.log(JSON.stringify({ ...inventory, generatedAt: new Date(nowMs).toISOString() }, null, 2));
  } else {
    console.log(`# Session inventory (${inventory.counts.shown} of ${inventory.counts.parsed} parsed, ${inventory.counts.files} files)`);
    console.log(`# cache: ${cacheDir}`);
    console.log(renderTable(inventory, { nowMs }));
  }

  if (inventory.problems.length > 0) {
    // Problems go to stderr so a table piped to another command stays clean,
    // and so the count cannot be mistaken for a quiet read.
    console.error(`\n${inventory.problems.length} problem(s) reading the cache:`);
    for (const p of inventory.problems) console.error(`  ${p.kind}: ${p.path} — ${p.message}`);
  }
  if (inventory.counts.unparsed > 0) {
    console.error(`\n${inventory.counts.unparsed} projection(s) unparsed; those Sessions are NOT in the list above.`);
  }
  if (inventory.counts.unattributed > 0) {
    console.error(`\n${inventory.counts.unattributed} projection(s) had an unreadable working directory; those Sessions are NOT in the list above and may belong to this workspace.`);
  }
  if (inventory.counts.unparsed > 0 || inventory.counts.unattributed > 0) {
    // A partial list is not a complete answer to "what are the other Sessions
    // doing". Exit non-zero so a script cannot read the missing rows as absence.
    process.exit(4);
  }
}

const invokedDirectly = process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;
if (invokedDirectly) {
  main().catch((error) => { console.error(error); process.exit(1); });
}
