// Contract tests for the recipes consumer. These use synthetic envelopes ONLY:
// they pin what the consumer accepts and refuses, independently of what the Go
// projection currently emits. The real-CLI test is separate (real-cli.test.mjs).
import test from "node:test";
import assert from "node:assert/strict";
import {projectRecipes} from "./recipes.mjs";

const envelope = overrides => {
  const result = {
    schemaVersion: "tei.operations.standard-recipes/v0",
    effect: "read-only",
    worldFingerprint: "sha256:aa",
    modelRevision: "sha256:bb",
    rule: {id: "tei.operations.standard-recipes", version: "v3", fingerprint: "sha256:cc"},
    // A whole-Workspace read names no application and counts every application.
    // A fixture that wants the filtered scope overrides both.
    application: "",
    summary: {applications: 2},
    compositions: [],
    unreached: [],
    proposals: [],
    authorityLimits: [
      "composition-status-is-a-derived-read-only-projection",
      "composition-status-is-not-execution-authority",
    ],
    ...overrides,
  };
  return {schemaVersion: "tei.cli.recipes/v0", ok: true, result};
};

// The scope text the rule writes into every rank basis. A fixture that omits
// it would fail the consumer's own scope check, so the tests reuse it.
const rankedBasis = (clears, apps) =>
  "ranked by coverage: this declaration reaches " + clears + " unreached declaration(s) in " +
  apps + " application(s). The counts cover every application in this Workspace. " +
  "The order is how much each declaration reaches in this report, " +
  "not which work matters first; that is the Owner's judgement";
const composition = overrides => ({
  application: "app",
  data: "sales.order",
  operations: ["list", "read"],
  operationIds: ["app.list.sales.order", "app.read.sales.order"],
  declarations: [{pattern: "app.browse", kind: "browse", via: "data", subject: "sales.order"}],
  gaps: [],
  state: "usable",
  basis: "derived from alias sales and mapping sales.order",
  ...overrides,
});

test("accepts a well-formed response and indexes compositions by data", () => {
  const projected = projectRecipes(envelope({compositions: [composition()]}));
  assert.equal(projected.schemaVersion, "tei.operations.standard-recipes/v0");
  assert.equal(projected.summary.compositions, 1);
  assert.equal(projected.summary.usable, 1);
  assert.equal(projected.byData.get("sales.order").state, "usable");
  assert.deepEqual(projected.byData.get("sales.order").operationIds,
    ["app.list.sales.order", "app.read.sales.order"]);
});

test("refuses a response that does not say it is not execution authority", () => {
  assert.throws(() => projectRecipes(envelope({authorityLimits: []})),
    /not execution authority/);
  assert.throws(() => projectRecipes(envelope({
    authorityLimits: ["composition-status-is-a-derived-read-only-projection"],
  })), /not execution authority/);
});

test("refuses a usable composition that does not report list and read", () => {
  // `usable` is defined as "list and read are both derived". A response that
  // claims usable with only list contradicts its own contract.
  assert.throws(() => projectRecipes(envelope({
    compositions: [composition({operations: ["list"], operationIds: ["app.list.sales.order"]})],
  })), /usable but does not report both list and read/);
});

test("refuses a blocked composition that reports derived operations", () => {
  assert.throws(() => projectRecipes(envelope({
    compositions: [composition({state: "blocked"})],
  })), /blocked but reports derived operations/);
});

test("refuses operations and operationIds that describe different counts", () => {
  assert.throws(() => projectRecipes(envelope({
    compositions: [composition({operationIds: ["app.list.sales.order"]})],
  })), /2 operations but 1 operationIds/);
});

test("refuses an unknown composition state", () => {
  assert.throws(() => projectRecipes(envelope({
    compositions: [composition({state: "available"})],
  })), /not a known state/);
});

test("refuses an unknown declaration via", () => {
  assert.throws(() => projectRecipes(envelope({
    compositions: [composition({declarations: [{pattern: "p", via: "magic", subject: "s"}]})],
  })), /via is not known/);
});

test("refuses a proposal on a reason the rule leaves undecided", () => {
  // missing-semantics and unsupported-kind have no followable proposal: the
  // author has to decide what the declaration is about first. Reporting `next`
  // there would be a claim the projection is not entitled to make.
  for (const reason of ["missing-semantics", "unsupported-kind"]) {
    assert.throws(() => projectRecipes(envelope({
      unreached: [{application: "app", pattern: "p", kind: "browse", reason, detail: "d",
        next: {kind: "persistence", subject: "s", detail: "d", basis: "b"}}],
    })), /leaves undecided/, reason + " must not carry a next proposal");
  }
});

test("refuses a followable reason without a proposal", () => {
  for (const reason of ["no-persistence", "capability-without-effect", "relation-unresolved"]) {
    assert.throws(() => projectRecipes(envelope({
      unreached: [{application: "app", pattern: "p", kind: "reference", reason, subject: "s", detail: "d"}],
    })), /no next proposal/, reason + " must carry a next proposal");
  }
});

test("refuses an unknown stop reason", () => {
  assert.throws(() => projectRecipes(envelope({
    unreached: [{application: "app", pattern: "p", kind: "browse", reason: "not-a-reason", detail: "d"}],
  })), /not a known stop reason/);
});

test("refuses an unknown proposal kind", () => {
  assert.throws(() => projectRecipes(envelope({
    unreached: [{application: "app", pattern: "p", kind: "reference", reason: "no-persistence", subject: "s", detail: "d",
      next: {kind: "sql", subject: "s", detail: "d", basis: "b"}}],
  })), /not a known declaration kind/);
});

test("exposes the grouped proposals as the declarations to write", () => {
  const projected = projectRecipes(envelope({
    unreached: [
      {application: "app", pattern: "app.reference", kind: "reference", reason: "no-persistence", subject: "customer.customer",
        detail: "d", next: {kind: "persistence", subject: "customer.customer", elements: ["customer.customer", "master_data"],
          where: "master_data", detail: "dd", basis: "bb"}},
      {application: "app", pattern: "app.no_data", kind: "browse", reason: "missing-semantics", detail: "d"},
    ],
    proposals: [
      {kind: "persistence", subject: "customer.customer", where: "master_data",
        elements: ["customer.customer", "master_data"], rank: 1,
        clears: ["app/app.reference"], applications: ["app"], detail: "dd", basis: rankedBasis(1, 1)},
    ],
  }));
  assert.equal(projected.summary.unreached, 2);
  assert.equal(projected.summary.proposals, 1, "one declaration, not two entries");
  assert.equal(projected.proposals.length, 1);
  const proposal = projected.proposals[0];
  assert.equal(proposal.kind, "persistence");
  assert.equal(proposal.where, "master_data");
  assert.deepEqual(proposal.clears, ["app/app.reference"]);
});

test("one proposal clears entries in several applications", () => {
  // The point of grouping: writing ONE declaration unblocks two Applications.
  const projected = projectRecipes(envelope({
    unreached: [
      {application: "a", pattern: "a.ref", kind: "reference", reason: "no-persistence", subject: "shared.thing", detail: "d",
        next: {kind: "persistence", subject: "shared.thing", where: "db", detail: "d", basis: "b"}},
      {application: "b", pattern: "b.ref", kind: "reference", reason: "no-persistence", subject: "shared.thing", detail: "d",
        next: {kind: "persistence", subject: "shared.thing", where: "db", detail: "d", basis: "b"}},
    ],
    proposals: [
      {kind: "persistence", subject: "shared.thing", where: "db", rank: 1,
        clears: ["a/a.ref", "b/b.ref"], applications: ["a", "b"], detail: "d", basis: rankedBasis(2, 2)},
    ],
  }));
  assert.equal(projected.summary.unreached, 2);
  assert.equal(projected.summary.proposals, 1);
  assert.deepEqual(projected.proposals[0].applications, ["a", "b"]);
  assert.deepEqual(projected.proposals[0].clears, ["a/a.ref", "b/b.ref"]);
});

test("refuses a proposal that clears nothing", () => {
  assert.throws(() => projectRecipes(envelope({
    proposals: [{kind: "persistence", subject: "s", clears: [], applications: ["a"], detail: "d"}],
  })), /clears no unreached declaration/);
});

test("refuses a proposal with an unknown kind", () => {
  assert.throws(() => projectRecipes(envelope({
    proposals: [{kind: "sql", subject: "s", clears: ["a/a.ref"], applications: ["a"], detail: "d"}],
  })), /not a known declaration kind/);
});

test("refuses a followable entry that no proposal clears", () => {
  // A diagnosis without a followable declaration would leave the reader stuck.
  assert.throws(() => projectRecipes(envelope({
    unreached: [
      {application: "app", pattern: "app.ref", kind: "reference", reason: "no-persistence", subject: "s", detail: "d",
        next: {kind: "persistence", subject: "s", where: "db", detail: "d", basis: "b"}},
    ],
    proposals: [],
  })), /cleared by 0 proposals/);
});

test("refuses a followable entry cleared by two proposals", () => {
  // Two proposals claiming the same entry means the grouping duplicated work.
  assert.throws(() => projectRecipes(envelope({
    unreached: [
      {application: "app", pattern: "app.ref", kind: "reference", reason: "no-persistence", subject: "s", detail: "d",
        next: {kind: "persistence", subject: "s", where: "db", detail: "d", basis: "b"}},
    ],
    proposals: [
      {kind: "persistence", subject: "s", where: "db", rank: 1, clears: ["app/app.ref"], applications: ["app"], detail: "d", basis: rankedBasis(1, 1)},
      {kind: "persistence", subject: "s", where: "db2", rank: 2, clears: ["app/app.ref"], applications: ["app"], detail: "d", basis: rankedBasis(1, 1)},
    ],
  })), /cleared by 2 proposals/);
});
test("refuses ranks that are not 1..n", () => {
  assert.throws(() => projectRecipes(envelope({
    proposals: [
      {kind: "persistence", subject: "s", rank: 2, clears: ["a/a.ref"], applications: ["a"], detail: "d", basis: rankedBasis(1, 1)},
    ],
    unreached: [{application: "a", pattern: "a.ref", kind: "reference", reason: "no-persistence", subject: "s",
      detail: "d", next: {kind: "persistence", subject: "s", where: "", detail: "d", basis: "b"}}],
  })), /1\.\.n/);
});

test("refuses a rank order that contradicts the coverage it claims", () => {
  // rank 1 clears one entry, rank 2 clears two: the wider declaration cannot
  // come second, so the response's own order lies about its rule.
  assert.throws(() => projectRecipes(envelope({
    unreached: [
      {application: "a", pattern: "a.ref", kind: "reference", reason: "no-persistence", subject: "s",
        detail: "d", next: {kind: "persistence", subject: "s", where: "db", detail: "d", basis: "b"}},
      {application: "b", pattern: "b.ref", kind: "reference", reason: "no-persistence", subject: "t",
        detail: "d", next: {kind: "persistence", subject: "t", where: "db", detail: "d", basis: "b"}},
    ],
    proposals: [
      {kind: "persistence", subject: "s", where: "db", rank: 1, clears: ["a/a.ref"], applications: ["a"], detail: "d", basis: rankedBasis(1, 1)},
      {kind: "persistence", subject: "t", where: "db", rank: 2, clears: ["b/b.ref", "a/a.ref"], applications: ["a"], detail: "d", basis: rankedBasis(2, 1)},
    ],
  })), /contradicts the coverage/);
});

test("keeps a coverage-ordered response", () => {
  // rank 1 clears two entries, rank 2 clears one: the order holds.
  const projected = projectRecipes(envelope({
    unreached: [
      {application: "a", pattern: "a.ref", kind: "reference", reason: "no-persistence", subject: "s",
        detail: "d", next: {kind: "persistence", subject: "s", where: "db", detail: "d", basis: "b"}},
      {application: "b", pattern: "b.ref", kind: "reference", reason: "no-persistence", subject: "s",
        detail: "d", next: {kind: "persistence", subject: "s", where: "db", detail: "d", basis: "b"}},
    ],
    proposals: [
      {kind: "persistence", subject: "s", where: "db", rank: 1,
        clears: ["a/a.ref", "b/b.ref"], applications: ["a", "b"], detail: "d", basis: rankedBasis(2, 2)},
    ],
  }));
  assert.equal(projected.proposals[0].rank, 1);
  assert.equal(projected.proposals[0].clears.length, 2);
});

test("refuses a proposal without a basis", () => {
  // The basis is what tells the reader the rank is a coverage order and not a
  // business judgement; a response that omits it hides its own rule.
  assert.throws(() => projectRecipes(envelope({
    proposals: [{kind: "persistence", subject: "s", rank: 1, clears: ["a/a.ref"], applications: ["a"], detail: "d"}],
  })), /\.basis/);
});
test("refuses a response that is not ok, or carries the wrong envelope schema", () => {
  assert.throws(() => projectRecipes({schemaVersion: "tei.cli.recipes/v0", ok: false}), /not ok/);
  assert.throws(() => projectRecipes({schemaVersion: "tei.cli.other/v0", ok: true, result: {}}),
    /envelope.schemaVersion/);
});

test("refuses a result that is not the standard-recipes document", () => {
  const bad = envelope();
  bad.result.schemaVersion = "tei.operations.operation-surface/v0";
  assert.throws(() => projectRecipes(bad), /result.schemaVersion/);
});

test("a compound Application+Data index keeps both Applications of one Data", () => {
  const projected = projectRecipes(envelope({compositions: [
    composition(),
    composition({application: "repair_intake"}),
  ]}));
  assert.deepEqual([...projected.byApplicationData.keys()].sort(),
    ["app|sales.order", "repair_intake|sales.order"]);
  assert.equal(projected.byApplicationData.get("repair_intake|sales.order").application, "repair_intake");
  // The legacy Data-only index still exists for existing consumers; it keeps one
  // of the two and is not the identity the new index uses.
  assert.equal(projected.byData.size, 1);
});

test("a duplicate (Application, Data) is a problem; a second Application is not", () => {
  const duplicate = projectRecipes(envelope({compositions: [composition(), composition()]}));
  assert.deepEqual(duplicate.problems, ["DUPLICATE_COMPOSITION:app|sales.order"]);
  const twoApps = projectRecipes(envelope({compositions: [
    composition(),
    composition({application: "repair_intake"}),
  ]}));
  assert.deepEqual(twoApps.problems, []);
});

test("distinguishes explicit empty report lists from missing or invalid lists", () => {
  const projected = projectRecipes(envelope());
  for (const field of ["compositions", "unreached", "proposals"]) {
    assert.deepEqual(projected[field], []);
    const missing = envelope();
    delete missing.result[field];
    assert.throws(() => projectRecipes(missing), new RegExp("result\\." + field + " must be an array"));
    for (const value of [null, {}, ""]) {
      assert.throws(() => projectRecipes(envelope({[field]: value})),
        new RegExp("result\\." + field + " must be an array"));
    }
  }
});
