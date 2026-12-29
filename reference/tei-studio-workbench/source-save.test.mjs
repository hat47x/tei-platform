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

test("the save client sends only IDs and fingerprints, and checks the envelope", async () => {
  const calls = [];
  const replies = [
    { ok: true, value: { candidateFingerprint: "c" } },
    { ok: true }, // ok without value is not a valid envelope
    { ok: false, failure: { code: "REQUIRED_CELL_ACCEPT_REFUSED" } },
  ];
  const client = createSourceSaveClient(async (name, ...args) => {
    calls.push([name, ...args]);
    return replies.shift();
  });
  const plan = await client.plan("workspace-1", "d", "d.a", "sha256:" + "c".repeat(64), true);
  assert.equal(plan.ok, true);
  const accept = await client.accept("workspace-1", "c", "r");
  assert.equal(accept.ok, false);
  assert.equal(accept.failure.code, "INVALID_HOST_RESPONSE");
  assert.equal(accept.failure.effectUnknown, true);
  const lookup = await client.lookup("workspace-1", "c");
  assert.equal(lookup.failure.code, "REQUIRED_CELL_ACCEPT_REFUSED");
  assert.deepEqual(calls, [
    [SOURCE_SAVE_CALLS.plan, "workspace-1", "d", "d.a", "sha256:" + "c".repeat(64), true],
    [SOURCE_SAVE_CALLS.accept, "workspace-1", "c", "r"],
    [SOURCE_SAVE_CALLS.lookup, "workspace-1", "c"],
  ]);
});

test("a transport failure on Accept is an unknown outcome, never a refusal", async () => {
  const client = createSourceSaveClient(async () => { throw new Error("socket closed"); });
  const reply = await client.accept("workspace-1", "c", "r");
  assert.equal(reply.ok, false);
  assert.equal(reply.failure.effectUnknown, true);
  assert.doesNotMatch(reply.failure.message, /socket/);
});

test("an answer that says neither saved nor refused is unknown, never a refusal", async () => {
  let answer;
  const client = createSourceSaveClient(async () => answer);
  const saved = { ok: true, value: { state: "accepted", saved: {} } };
  const notRecorded = { ok: true, value: { state: "not-recorded" } };
  for (const bad of [null, "", { ok: true }, { ok: false }, { ok: true, value: null },
    { ok: true, value: { state: "accepted" } }, { ok: true, value: { state: "odd" } }, notRecorded]) {
    answer = bad;
    assert.equal((await client.accept("w", "c", "r")).failure.effectUnknown, true, JSON.stringify(bad));
    if (bad !== notRecorded)
      assert.equal((await client.lookup("w", "c")).failure.effectUnknown, true, JSON.stringify(bad));
  }
  for (const good of [saved, { ok: false, failure: { code: "REQUIRED_CELL_ACCEPT_REFUSED" } }]) {
    answer = good;
    assert.deepEqual(await client.accept("w", "c", "r"), good);
    assert.deepEqual(await client.lookup("w", "c"), good);
  }
  answer = notRecorded;
  assert.deepEqual(await client.lookup("w", "c"), notRecorded);
});
