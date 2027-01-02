import test from "node:test";
import assert from "node:assert/strict";
import {
  SOURCE_SAVE_CALLS,
  createSourceSaveClient,
  inspectedSnapshot,
  requiredChangeTarget,
} from "./source-save.ts";

const catalog = {
  modelRevision: "sha256:" + "a".repeat(64),
  worldFingerprint: "w",
  sourceIndexFingerprint: "s",
  entries: [
    { subject: { kind: "semantic-data", id: "studio.inspection_response" }, sourceStatus: "indexed", ambiguous: false },
    {
      subject: { kind: "semantic-attribute", id: "studio.inspection_response.snapshot_fingerprint" },
      parent: { kind: "semantic-data", id: "studio.inspection_response" },
      sourceStatus: "indexed", ambiguous: false,
    },
    // An attribute whose ID looks like another owner's: the typed parent wins.
    {
      subject: { kind: "semantic-attribute", id: "studio.other.snapshot_fingerprint" },
      parent: { kind: "semantic-data", id: "studio.inspection_response" },
      sourceStatus: "indexed", ambiguous: false,
    },
    { subject: { kind: "semantic-attribute", id: "studio.orphan" }, sourceStatus: "indexed", ambiguous: false },
    { subject: { kind: "semantic-attribute", id: "studio.twice" }, parent: { kind: "semantic-data", id: "a" }, sourceStatus: "indexed", ambiguous: false },
    { subject: { kind: "semantic-attribute", id: "studio.twice" }, parent: { kind: "semantic-data", id: "b" }, sourceStatus: "indexed", ambiguous: false },
  ],
};

test("owner Data comes from the Catalog's typed parent, never from the ID text", () => {
  assert.deepEqual(
    requiredChangeTarget(catalog, { kind: "semantic-attribute", id: "studio.inspection_response.snapshot_fingerprint" }),
    { dataID: "studio.inspection_response", attributeID: "studio.inspection_response.snapshot_fingerprint" });
  assert.equal(
    requiredChangeTarget(catalog, { kind: "semantic-attribute", id: "studio.other.snapshot_fingerprint" }).dataID,
    "studio.inspection_response");
  assert.throws(() => requiredChangeTarget(catalog, { kind: "semantic-attribute", id: "studio.orphan" }), /OWNER_UNRESOLVED/);
  assert.throws(() => requiredChangeTarget(catalog, { kind: "semantic-attribute", id: "studio.twice" }), /NOT_UNIQUE/);
  assert.throws(() => requiredChangeTarget(catalog, { kind: "semantic-attribute", id: "absent" }), /NOT_UNIQUE/);
  assert.throws(() => requiredChangeTarget(catalog, { kind: "semantic-data", id: "studio.inspection_response" }), /NEEDS_ATTRIBUTE/);
});

test("a plan is bound to the snapshot the Inspect reply carried", () => {
  const fp = "sha256:" + "b".repeat(64);
  assert.equal(inspectedSnapshot({ snapshotFingerprint: fp }), fp);
  assert.throws(() => inspectedSnapshot({}), /SNAPSHOT_MISSING/);
  assert.throws(() => inspectedSnapshot({ snapshotFingerprint: "sha256:short" }), /SNAPSHOT_MISSING/);
});

// Everything a Review is shown and accepted by.
const review = { providerId: "p", sourcePath: "x", before: "no", after: "yes", reviewText: "r", acceptable: true,
  afterFingerprint: "f", candidateFingerprint: "c", reviewFingerprint: "v", writerGrant: "granted" };

test("the save client sends only IDs and fingerprints, and checks the envelope", async () => {
  const calls = [];
  const replies = [
    { ok: true, value: { ...review, workspaceId: "workspace-1", dataId: "d", attributeId: "d.a",
      snapshotFingerprint: "sha256:" + "c".repeat(64), required: true } },
    { ok: true }, // ok without value is not a valid envelope
    { ok: false, failure: { code: "REQUIRED_CELL_ACCEPT_REFUSED", retryable: "not_retryable" } },
  ];
  const client = createSourceSaveClient(async (name, ...args) => {
    calls.push([name, ...args]);
    return replies.shift();
  });
  const plan = await client.plan("workspace-1", "d", "d.a", "sha256:" + "c".repeat(64), true);
  assert.equal(plan.ok, true);
  const accept = await client.accept("workspace-1", "c", "r", {});
  assert.equal(accept.ok, false);
  assert.equal(accept.failure.code, "INVALID_HOST_RESPONSE");
  assert.equal(accept.failure.effectUnknown, true);
  const lookup = await client.lookup("workspace-1", "c", {});
  assert.equal(lookup.failure.code, "REQUIRED_CELL_ACCEPT_REFUSED");
  assert.deepEqual(calls, [
    [SOURCE_SAVE_CALLS.plan, "workspace-1", "d", "d.a", "sha256:" + "c".repeat(64), true],
    [SOURCE_SAVE_CALLS.accept, "workspace-1", "c", "r"],
    [SOURCE_SAVE_CALLS.lookup, "workspace-1", "c"],
  ]);
});

test("a transport failure on Accept is an unknown outcome, never a refusal", async () => {
  const client = createSourceSaveClient(async () => { throw new Error("socket closed"); });
  const reply = await client.accept("workspace-1", "c", "r", {});
  assert.equal(reply.ok, false);
  assert.equal(reply.failure.effectUnknown, true);
  assert.doesNotMatch(reply.failure.message, /socket/);
});

test("only a complete answer about this candidate settles it", async () => {
  let answer;
  const client = createSourceSaveClient(async () => answer);
  const saved = { workspaceId: "w", dataId: "d", attributeId: "d.a", required: true,
    sourcePath: "p", sourceFingerprint: "f", modelRevision: "m", snapshotFingerprint: "s" };
  const cell = { ...saved, afterFingerprint: "f" };
  const value = (more) => ({ ok: true, value: { state: "accepted", candidateFingerprint: "c", saved, ...more } });
  const notRecorded = { ok: true, value: { state: "not-recorded", candidateFingerprint: "c" } };
  const unsettled = [null, "", { ok: true }, { ok: false }, { ok: true, value: null },
    value({ state: "odd" }), value({ saved: undefined }), value({ saved: {} }), value({ saved: true }),
    value({ saved: { ...saved, sourceFingerprint: "" } }), value({ saved: { ...saved, required: "true" } }),
    value({ saved: { ...saved, workspaceId: "other" } }),
    value({ saved: { ...saved, dataId: "other" } }), value({ saved: { ...saved, attributeId: "d.b" } }),
    value({ saved: { ...saved, required: false } }), value({ candidateFingerprint: "other" }),
    value({ candidateFingerprint: undefined }),
    { ok: true, value: { state: "not-recorded", candidateFingerprint: "other" } },
    { ok: false, failure: { code: "SOMETHING_NEW" } },
    { ok: false, failure: { code: "SOMETHING_NEW", retryable: "soon" } }];
  for (const bad of [...unsettled, notRecorded]) {
    answer = bad;
    assert.equal((await client.accept("w", "c", "r", cell)).failure.effectUnknown, true, JSON.stringify(bad));
  }
  for (const bad of unsettled) {
    answer = bad;
    assert.equal((await client.lookup("w", "c", saved)).failure.effectUnknown, true, JSON.stringify(bad));
  }
  for (const good of [value({}), { ok: false, failure: { code: "REQUIRED_CELL_ACCEPT_REFUSED", retryable: "not_retryable" } },
    { ok: false, failure: { code: "REQUIRED_CELL_OUTCOME_UNKNOWN", retryable: "lookup_first", effectUnknown: true } }]) {
    answer = good;
    assert.deepEqual(await client.accept("w", "c", "r", cell), good);
    assert.deepEqual(await client.lookup("w", "c", saved), good);
  }
  answer = notRecorded;
  assert.deepEqual(await client.lookup("w", "c", saved), notRecorded);
  // An Accept must have written the reviewed Source; a later lookup may see a newer one.
  for (const later of [{ sourcePath: "q" }, { sourceFingerprint: "g" }]) {
    answer = value({ saved: { ...saved, ...later } });
    assert.equal((await client.accept("w", "c", "r", cell)).failure.effectUnknown, true);
    assert.deepEqual(await client.lookup("w", "c", cell), answer);
  }
});

test("a Review of another change than the one asked for is refused (#4583)", async () => {
  const asked = { ...review, workspaceId: "w", dataId: "d", attributeId: "d.a", snapshotFingerprint: "s", required: true };
  let value;
  const client = createSourceSaveClient(async () => ({ ok: true, value }));
  const plan = () => client.plan("w", "d", "d.a", "s", true);
  for (const other of [{ workspaceId: "x" }, { dataId: "x" }, { attributeId: "d.b" },
    { snapshotFingerprint: "x" }, { required: false }]) {
    value = { ...asked, ...other };
    const reply = await plan();
    assert.equal(reply.ok, false, JSON.stringify(other));
    assert.equal(reply.failure.code, "INVALID_HOST_RESPONSE");
    assert.equal(reply.failure.effectUnknown, undefined); // a plan writes nothing
  }
  for (value of [null, "", {}]) assert.equal((await plan()).ok, false);
  value = asked;
  assert.equal((await plan()).value, asked);
});

test("a reply whose record fields have the wrong type leaves the save unknown", async () => {
  const cell = { dataId: "d", attributeId: "d.a", required: true, sourcePath: "p", afterFingerprint: "f" };
  const saved = { workspaceId: "w", dataId: "d", attributeId: "d.a", required: true, sourcePath: "p",
    sourceFingerprint: "f", modelRevision: "m", snapshotFingerprint: "s" };
  const answer = async (extra) => {
    const client = createSourceSaveClient(async () => ({ ok: true, value: { state: "accepted", candidateFingerprint: "c", saved, ...extra } }));
    return [await client.accept("w", "c", "r", cell), await client.lookup("w", "c", cell)];
  };
  for (const extra of [{}, { warnings: ["DECISION_RECORD_FAILED"] }, { warnings: [], decisionRecord: "x" }])
    for (const reply of await answer(extra)) assert.equal(reply.ok, true, JSON.stringify(extra));
  for (const extra of [{ warnings: { code: "DECISION_RECORD_FAILED" } }, { warnings: 42 }, { warnings: "DECISION_RECORD_FAILED" },
    { warnings: [1] }, { warnings: null }, { decisionRecord: 7 }])
    for (const reply of await answer(extra)) {
      assert.equal(reply.failure?.code, "INVALID_HOST_RESPONSE", JSON.stringify(extra));
      assert.equal(reply.failure.effectUnknown, true);
    }
});

test("not-recorded beside a receipt is contradictory and leaves the save unknown", async () => {
  const cell = { dataId: "d", attributeId: "d.a", required: true };
  const lookup = (extra) => createSourceSaveClient(async () =>
    ({ ok: true, value: { state: "not-recorded", candidateFingerprint: "c", ...extra } })).lookup("w", "c", cell);
  assert.equal((await lookup({})).ok, true);
  for (const extra of [{ saved: {} }, { saved: null }, { decisionRecord: "x" }, { warnings: ["DECISION_RECORD_FAILED"] }]) {
    const reply = await lookup(extra);
    assert.equal(reply.failure?.code, "INVALID_HOST_RESPONSE", JSON.stringify(extra));
    assert.equal(reply.failure.effectUnknown, true);
  }
});

test("a success with a failure, or a refusal with a receipt, leaves the save unknown", async () => {
  const cell = { dataId: "d", attributeId: "d.a", required: true, sourcePath: "p", afterFingerprint: "f" };
  const value = { state: "accepted", candidateFingerprint: "c", saved: { workspaceId: "w", dataId: "d", attributeId: "d.a",
    required: true, sourcePath: "p", sourceFingerprint: "f", modelRevision: "m", snapshotFingerprint: "s" } };
  const refusal = (code) => ({ code, retryable: "not_retryable" });
  const unknown = { code: "REQUIRED_CELL_ACCEPT_OUTCOME_UNKNOWN", retryable: "lookup_first", effectUnknown: true };
  const answer = async (reply) => {
    const client = createSourceSaveClient(async () => reply);
    return [await client.accept("w", "c", "r", cell), await client.lookup("w", "c", cell)];
  };
  const duplicate = { ok: false, value, failure: refusal("REQUIRED_CELL_ALREADY_ACCEPTED") };
  const [accepted, lookedUp] = await answer(duplicate);
  assert.equal(accepted.failure.code, "REQUIRED_CELL_ALREADY_ACCEPTED");
  assert.equal(lookedUp.failure.code, "INVALID_HOST_RESPONSE"); // only Accept answers that way
  for (const reply of [
    { ok: true, value, failure: unknown },
    { ok: false, value, failure: refusal("REQUIRED_CELL_REVIEW_MISMATCH") },
    { ...duplicate, value: { ...value, candidateFingerprint: "other" } },
    { ...duplicate, value: { ...value, saved: { ...value.saved, attributeId: "d.b" } } },
    { ...duplicate, value: null },
  ])
    for (const got of await answer(reply)) {
      assert.equal(got.failure?.code, "INVALID_HOST_RESPONSE", JSON.stringify(reply));
      assert.equal(got.failure.effectUnknown, true);
    }
});

test("a Review with a missing or mistyped field is not shown as a Review", async () => {
  const change = { workspaceId: "w", dataId: "d", attributeId: "d.a", snapshotFingerprint: "s", required: true,
    providerId: "p", sourcePath: "x", before: "no", after: "yes", reviewText: "r", acceptable: false,
    afterFingerprint: "f", candidateFingerprint: "c", reviewFingerprint: "v" };
  const plan = (reply) => createSourceSaveClient(async () => reply).plan("w", "d", "d.a", "s", true);
  assert.equal((await plan({ ok: true, value: change })).ok, true);
  assert.equal((await plan({ ok: true, value: change, failure: { code: "X" } })).ok, false);
  for (const [key, bad] of [["acceptable", 1], ["acceptable", "false"], ["reviewText", undefined], ["reviewText", 42],
    ["providerId", undefined], ["before", undefined], ["after", 1], ["sourcePath", ""], ["afterFingerprint", ""],
    ["candidateFingerprint", ""], ["reviewFingerprint", undefined]]) {
    const reply = await plan({ ok: true, value: { ...change, [key]: bad } });
    assert.equal(reply.failure?.code, "INVALID_HOST_RESPONSE", `${key}=${bad}`);
    assert.notEqual(reply.failure.effectUnknown, true);
  }
});

test("a failed plan never asks the user to look a result up (#4583)", async () => {
  for (const callByName of [
    async () => { throw new Error("offline"); },
    async () => ({ ok: false, failure: { code: "WORKSPACE_LOAD_FAILED", retryable: "lookup_first", effectUnknown: true } }),
  ]) {
    const reply = await createSourceSaveClient(callByName).plan("w", "d", "a", "s", true);
    assert.equal(reply.ok, false);
    assert.equal(reply.failure.effectUnknown, false);
    assert.equal(reply.failure.retryable, "not_retryable");
  }
});
