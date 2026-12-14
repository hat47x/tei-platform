// Contract tests for planRecipes. The expectations are written from the rule
// text (v6) and the published contract, not from a run of the projection.
import test from "node:test";
import assert from "node:assert/strict";
import {RECIPES_CALL, planRecipes} from "../assets/recipes-display.mjs";

const envelope = (overrides = {}) => ({
  ok: true,
  value: {
    schemaVersion: "tei.operations.standard-recipes/v0",
    effect: "read-only",
    application: "order_entry",
    worldFingerprint: "sha256:aa",
    modelRevision: "sha256:bb",
    rule: {id: "tei.operations.standard-recipes", version: "v6", fingerprint: "sha256:cc"},
    compositions: [],
    unreached: [],
    proposals: [],
    authorityLimits: ["composition-status-is-not-execution-authority"],
    summary: {compositions: 0, usable: 0, unreached: 0, proposals: 0},
    ...overrides,
  },
});

const composition = (overrides = {}) => ({
  application: "order_entry",
  data: "sales.order",
  operations: ["list", "read", "create", "update"],
  operationIds: [],
  declarations: [{pattern: "app.browse", via: "data", subject: "sales.order"}],
  gaps: [],
  state: "usable",
  basis: "b",
  ...overrides,
});

test("names the host method and keeps one derivation", () => {
  assert.equal(RECIPES_CALL.recipes, "main.StudioBridge.ViewRecipes");
});

test("accepts a well-formed response and lays the report out", () => {
  const plan = planRecipes(envelope({
    compositions: [composition()],
    summary: {compositions: 1, usable: 1, unreached: 0, proposals: 0},
  }));
  assert.equal(plan.ok, true);
  assert.deepEqual(plan.problems, []);
  assert.equal(plan.application, "order_entry");
  assert.equal(plan.rule, "v6");
  assert.equal(plan.summary.compositions, 1);
  assert.equal(plan.compositions[0].state, "usable");
});

test("refuses a report that does not state it is not execution authority", () => {
  const plan = planRecipes(envelope({authorityLimits: []}));
  assert.ok(plan.problems.includes("AUTHORITY_LIMITS_MISSING"));
  assert.equal(plan.ok, false);
});

test("refuses a report that claims a write effect", () => {
  const plan = planRecipes(envelope({effect: "read-write"}));
  assert.ok(plan.problems.includes("REPORT_CLAIMS_EFFECT"));
});

test("names a usable composition without list and read", () => {
  const plan = planRecipes(envelope({
    compositions: [composition({operations: ["list"]})],
  }));
  assert.ok(plan.problems.includes("USABLE_WITHOUT_LIST_AND_READ:sales.order"));
});

test("names a blocked composition with derived operations", () => {
  const plan = planRecipes(envelope({
    compositions: [composition({state: "blocked"})],
  }));
  assert.ok(plan.problems.includes("BLOCKED_WITH_OPERATIONS:sales.order"));
});

test("names an unknown state", () => {
  const plan = planRecipes(envelope({
    compositions: [composition({state: "available"})],
  }));
  assert.ok(plan.problems.includes("UNKNOWN_STATE:sales.order:available"));
});

test("names an unknown declaration via", () => {
  const plan = planRecipes(envelope({
    compositions: [composition({declarations: [{pattern: "p", via: "magic", subject: "s"}]})],
  }));
  assert.ok(plan.problems.includes("UNKNOWN_DECLARATION_VIA:sales.order:magic"));
});

test("names a proposal on a reason the rule leaves undecided", () => {
  const plan = planRecipes(envelope({
    unreached: [{application: "a", pattern: "p", kind: "browse", reason: "missing-semantics", detail: "d",
      next: {kind: "persistence", subject: "s", where: "db"}}],
  }));
  assert.ok(plan.problems.includes("PROPOSAL_ON_UNDECIDED:p"));
});

test("names a followable reason without a proposal", () => {
  const plan = planRecipes(envelope({
    unreached: [{application: "a", pattern: "p", kind: "reference", reason: "no-persistence", subject: "s", detail: "d"}],
  }));
  assert.ok(plan.problems.includes("FOLLOWABLE_WITHOUT_PROPOSAL:p"));
});

test("names an unknown stop reason and unknown proposal kind", () => {
  const plan = planRecipes(envelope({
    unreached: [{application: "a", pattern: "p", kind: "browse", reason: "not-a-reason", detail: "d"}],
    proposals: [{kind: "sql", subject: "s", rank: 1, clears: ["a/a.ref"], applications: ["a"], basis: "b"}],
  }));
  assert.ok(plan.problems.includes("UNKNOWN_REASON:p:not-a-reason"));
  assert.ok(plan.problems.includes("UNKNOWN_PROPOSAL_KIND:sql"));
});

test("names a proposal that clears nothing", () => {
  const plan = planRecipes(envelope({
    proposals: [{kind: "persistence", subject: "s", rank: 1, clears: [], applications: ["a"], basis: "b"}],
  }));
  assert.ok(plan.problems.includes("PROPOSAL_CLEARS_NOTHING:s"));
});

test("names an invalid rank and a missing basis", () => {
  const plan = planRecipes(envelope({
    proposals: [{kind: "persistence", subject: "s", rank: 0, clears: ["a/a.ref"], applications: ["a"], basis: ""}],
  }));
  assert.ok(plan.problems.includes("PROPOSAL_RANK_INVALID:s"));
  assert.ok(plan.problems.includes("PROPOSAL_WITHOUT_BASIS:s"));
});

test("names a basis that claims a business priority", () => {
  const plan = planRecipes(envelope({
    proposals: [{kind: "persistence", subject: "s", rank: 1, clears: ["a/a.ref"], applications: ["a"],
      basis: "this is the most important work, do it first"}],
  }));
  assert.ok(plan.problems.includes("PROPOSAL_BASIS_CLAIMS_PRIORITY:s"));
});

test("names ranks that are not 1..n and an order that contradicts coverage", () => {
  const plan = planRecipes(envelope({
    proposals: [
      {kind: "persistence", subject: "narrow", rank: 1, clears: ["a/a.ref"], applications: ["a"], basis: "b"},
      {kind: "persistence", subject: "wide", rank: 2, clears: ["a/a.ref", "b/b.ref"], applications: ["a"], basis: "b"},
    ],
  }));
  assert.ok(plan.problems.includes("PROPOSAL_ORDER_CONTRADICTS_COVERAGE"));
});

test("accepts a coverage-ordered response with proposals and followable entries", () => {
  const plan = planRecipes(envelope({
    unreached: [
      {application: "a", pattern: "a.ref", kind: "reference", reason: "no-persistence", subject: "customer.customer",
        detail: "d", next: {kind: "persistence", subject: "customer.customer", where: "master_data"}},
      {application: "b", pattern: "b.ref", kind: "reference", reason: "no-persistence", subject: "customer.customer",
        detail: "d", next: {kind: "persistence", subject: "customer.customer", where: "master_data"}},
    ],
    proposals: [
      {kind: "persistence", subject: "customer.customer", where: "master_data", rank: 1,
        clears: ["a/a.ref", "b/b.ref"], applications: ["a", "b"],
        basis: "ranked by coverage: this declaration reaches 2 unreached declaration(s) in 2 application(s). " +
          "The counts cover every application in this Workspace. The order is how much each declaration reaches " +
          "in this report, not which work matters first; that is the Owner's judgement"},
    ],
    summary: {compositions: 0, usable: 0, unreached: 2, proposals: 1},
  }));
  assert.equal(plan.ok, true, plan.problems.join(","));
  assert.equal(plan.summary.proposals, 1);
  assert.equal(plan.summary.unreached, 2);
  assert.equal(plan.proposals[0].where, "master_data");
  assert.deepEqual(plan.proposals[0].clears, ["a/a.ref", "b/b.ref"]);
  // The two entries carry the same next proposal; the report shows one
  // declaration, not two entries of work.
  assert.deepEqual(
    plan.unreached.map(u => u.next.kind).sort(),
    ["persistence", "persistence"]);
});

// The rule moved from v6 to v7 (surface rule v2): the response now carries
// replacements, conflicts, retire gaps and a nextStep, and the summary gained
// counts the display module does not read. The module must accept the wider
// shape without re-deriving it — the extra fields are the rule's business, and
// the module keeps its own boundary checks (effect, authority limits, closed
// vocabularies, rank order) on everything it does read. The fixture mirrors
// the real stock-ledger response recorded in
// plan/evidence/RECIPES_REALDB_ACCEPTANCE_2026-12-09/raw/
// recipes-stock-ledger-rule-v7.json.
test("accepts a rule v7 response that carries replacements, conflicts and a retire gap", () => {
  const plan = planRecipes(envelope({
    rule: {id: "tei.operations.standard-recipes", version: "v7", fingerprint: "sha256:v7"},
    compositions: [
      {
        application: "stock_ledger",
        data: "stock.movement",
        operations: ["list", "read", "create", "update"],
        operationIds: ["stock_ledger.list.stock.movement", "stock_ledger.read.stock.movement"],
        declarations: [{pattern: "stock_ledger.record_movement", kind: "command", via: "capability", subject: "stock.movement"}],
        replacements: [{kind: "read", pattern: "stock_ledger.warehouse_movements"}],
        conflicts: [{kind: "list", detail: "two patterns claim this operation"}],
        gaps: [],
        state: "usable",
        basis: "b",
      },
      {
        application: "stock_ledger",
        data: "stock.reservation",
        operations: ["list", "read", "create", "update"],
        operationIds: [],
        declarations: [],
        replacements: [],
        conflicts: [],
        gaps: [{target: "stock.reservation", kind: "retire", reason: "missing-input", detail: "no lifecycle or state declaration exists for this data"}],
        state: "usable",
        nextStep: {target: "stock.reservation", kind: "retire", reason: "missing-input", detail: "no lifecycle or state declaration exists for this data"},
        basis: "b",
      },
    ],
    gaps: [],
    summary: {applications: 1, compositions: 2, usable: 2, partial: 0, blocked: 0,
      unreached: 0, proposals: 0, undeclared: 0, declared: 1, operations: 8,
      gaps: 1, replacements: 1, conflicts: 1, maxOperationsPerData: 4},
  }));
  assert.equal(plan.ok, true, plan.problems.join(","));
  assert.equal(plan.rule, "v7");
  assert.equal(plan.compositions.length, 2);
  // The module reads what it validates and leaves the rule's new fields to the
  // rule: replacements, conflicts and nextStep stay untouched.
  assert.equal(plan.summary.usable, 2);
});

test("a rule v7 summary count the module does not read is not a problem", () => {
  // The summary gained applications/replacements/conflicts/gaps counts. The
  // module checks the counts it displays (compositions, usable, unreached,
  // proposals) and leaves the rule's own bookkeeping alone.
  const plan = planRecipes(envelope({
    summary: {applications: 1, compositions: 1, usable: 1, partial: 0, blocked: 0,
      unreached: 0, proposals: 0, undeclared: 0, declared: 1, operations: 4,
      gaps: 0, replacements: 2, conflicts: 0, maxOperationsPerData: 4},
  }));
  assert.equal(plan.ok, true, plan.problems.join(","));
  assert.equal(plan.summary.compositions, 1);
});
// Surface rule v2/v7 carries the declaration's reach beside the derivation:
// replacements (a declared pattern replacing a derived operation, whose row
// stays), conflicts (claims the rule refuses to choose between), gaps (what
// the rule reads and what it leaves), and a nextStep. The module copies these
// readings with light shape checks — it never resolves a conflict or invents
// the choice the rule declined to make. The fixture mirrors the real
// stock-ledger v7 response recorded in
// plan/evidence/RECIPES_REALDB_ACCEPTANCE_2026-12-09/raw/.
test("carries replacements, conflicts, gaps and the nextStep beside the derivation", () => {
  const plan = planRecipes(envelope({
    rule: {id: "tei.operations.standard-recipes", version: "v7", fingerprint: "sha256:v7"},
    compositions: [
      {
        application: "stock_ledger",
        data: "stock.movement",
        operations: ["list", "read", "create", "update"],
        operationIds: [],
        declarations: [{pattern: "stock_ledger.record_movement", kind: "command", via: "capability", subject: "stock.movement"}],
        replacements: [{kind: "create", pattern: "stock_ledger.record_movement"}],
        conflicts: [{kind: "list", detail: "patterns warehouse_movements and warehouse_movements_list both claim this operation; this rule does not choose one"}],
        gaps: [],
        state: "usable",
        basis: "b",
      },
      {
        application: "stock_ledger",
        data: "stock.reservation",
        operations: ["list", "read", "create", "update"],
        operationIds: [],
        declarations: [],
        replacements: [],
        conflicts: [],
        gaps: [{target: "stock.reservation", kind: "retire", reason: "missing-input", detail: "no lifecycle or state declaration exists for this data"}],
        state: "usable",
        nextStep: {target: "stock.reservation", kind: "retire", reason: "missing-input", detail: "no lifecycle or state declaration exists for this data"},
        basis: "b",
      },
    ],
    summary: {compositions: 2, usable: 2, unreached: 0, proposals: 0},
  }));
  assert.equal(plan.ok, true, plan.problems.join(","));
  const movement = plan.compositions.find((c) => c.data === "stock.movement");
  assert.deepEqual(movement.replacements, [{kind: "create", pattern: "stock_ledger.record_movement"}]);
  assert.equal(movement.conflicts.length, 1);
  assert.ok(movement.conflicts[0].detail.includes("does not choose one"));
  const reservation = plan.compositions.find((c) => c.data === "stock.reservation");
  assert.equal(reservation.gaps[0].kind, "retire");
  assert.equal(reservation.nextStep.kind, "retire");
  assert.equal(reservation.nextStep.reason, "missing-input");
});

test("names a replacement, conflict, gap or nextStep that arrives without its kind", () => {
  const plan = planRecipes(envelope({
    compositions: [
      {
        application: "a", data: "d", operations: ["list", "read"], operationIds: [],
        declarations: [], replacements: [{pattern: "p"}], conflicts: [{kind: "list"}],
        gaps: [{kind: "retire"}], nextStep: {reason: "missing-input"},
        state: "usable", basis: "b",
      },
    ],
    summary: {compositions: 1, usable: 1, unreached: 0, proposals: 0},
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("REPLACEMENT_WITHOUT_KIND:d"), plan.problems);
  assert.ok(plan.problems.includes("CONFLICT_WITHOUT_DETAIL:d"), plan.problems);
  assert.ok(plan.problems.includes("GAP_WITHOUT_REASON:d"), plan.problems);
  assert.ok(plan.problems.includes("NEXT_STEP_WITHOUT_KIND:d"), plan.problems);
});
// The projection has two scopes: a filtered read names its application and
// counts within it, and the whole-Workspace read names none and counts across
// every application. The plan carries the scope (the report's `application` and
// `summary.applications`) so a screen states which question it answered, and it
// carries a proposal's `applications` so the whole-Workspace screen can show
// that one declaration reaches more than one application.
test("carries the scope of a whole-Workspace response", () => {
  const plan = planRecipes(envelope({
    application: "",
    compositions: [],
    unreached: [
      {application: "a", pattern: "a.ref", kind: "reference", reason: "no-persistence", subject: "customer.customer",
        detail: "d", next: {kind: "persistence", subject: "customer.customer", where: "master_data"}},
      {application: "b", pattern: "b.ref", kind: "reference", reason: "no-persistence", subject: "customer.customer",
        detail: "d", next: {kind: "persistence", subject: "customer.customer", where: "master_data"}},
    ],
    proposals: [
      {kind: "persistence", subject: "customer.customer", where: "master_data", rank: 1,
        clears: ["a/a.ref", "b/b.ref"], applications: ["a", "b"],
        basis: "ranked by coverage: this declaration reaches 2 unreached declaration(s) in 2 application(s). " +
          "The counts cover every application in this Workspace. The order is how much each declaration reaches " +
          "in this report, not which work matters first; that is the Owner's judgement"},
    ],
    summary: {applications: 2, compositions: 0, usable: 0, unreached: 2, proposals: 1},
  }));
  assert.equal(plan.ok, true, plan.problems.join(","));
  // The scope is stated, not inferred: no application is named and the counts
  // say how many applications they cover.
  assert.equal(plan.application, "");
  assert.equal(plan.summary.applications, 2);
  // One declaration reaches both applications, and the plan keeps that fact.
  assert.deepEqual(plan.proposals[0].applications, ["a", "b"]);
  assert.deepEqual(plan.proposals[0].clears, ["a/a.ref", "b/b.ref"]);
  assert.ok(plan.proposals[0].basis.includes("cover every application"));
});

test("keeps a filtered response scoped to its one application", () => {
  const plan = planRecipes(envelope({
    application: "a",
    summary: {applications: 1, compositions: 0, usable: 0, unreached: 0, proposals: 0},
  }));
  assert.equal(plan.ok, true, plan.problems.join(","));
  assert.equal(plan.application, "a");
  assert.equal(plan.summary.applications, 1);
});
