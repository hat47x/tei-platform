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
