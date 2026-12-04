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
    compositions: [],
    unreached: [],
    authorityLimits: [
      "composition-status-is-a-derived-read-only-projection",
      "composition-status-is-not-execution-authority",
    ],
    ...overrides,
  };
  return {schemaVersion: "tei.cli.recipes/v0", ok: true, result};
};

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
      unreached: [{pattern: "p", kind: "browse", reason, detail: "d",
        next: {kind: "persistence", subject: "s", detail: "d", basis: "b"}}],
    })), /leaves undecided/, reason + " must not carry a next proposal");
  }
});

test("refuses a followable reason without a proposal", () => {
  for (const reason of ["no-persistence", "capability-without-effect", "relation-unresolved"]) {
    assert.throws(() => projectRecipes(envelope({
      unreached: [{pattern: "p", kind: "reference", reason, subject: "s", detail: "d"}],
    })), /no next proposal/, reason + " must carry a next proposal");
  }
});

test("refuses an unknown stop reason", () => {
  assert.throws(() => projectRecipes(envelope({
    unreached: [{pattern: "p", kind: "browse", reason: "not-a-reason", detail: "d"}],
  })), /not a known stop reason/);
});

test("refuses an unknown proposal kind", () => {
  assert.throws(() => projectRecipes(envelope({
    unreached: [{pattern: "p", kind: "reference", reason: "no-persistence", subject: "s", detail: "d",
      next: {kind: "sql", subject: "s", detail: "d", basis: "b"}}],
  })), /not a known declaration kind/);
});

test("exposes the proposals as the one followable declaration per unreached entry", () => {
  const projected = projectRecipes(envelope({
    unreached: [
      {pattern: "app.reference", kind: "reference", reason: "no-persistence", subject: "customer.customer",
        detail: "d", next: {kind: "persistence", subject: "customer.customer", elements: ["customer.customer", "master_data"],
          where: "master_data", detail: "dd", basis: "bb"}},
      {pattern: "app.no_data", kind: "browse", reason: "missing-semantics", detail: "d"},
    ],
  }));
  assert.equal(projected.summary.unreached, 2);
  assert.equal(projected.summary.followable, 1);
  assert.equal(projected.proposals.length, 1);
  const proposal = projected.proposals[0];
  assert.equal(proposal.pattern, "app.reference");
  assert.equal(proposal.kind, "persistence");
  assert.equal(proposal.where, "master_data");
  assert.deepEqual(proposal.elements, ["customer.customer", "master_data"]);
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