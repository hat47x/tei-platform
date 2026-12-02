import test from "node:test";
import assert from "node:assert/strict";
import { createReadOnlyClient } from "../../cmd/tei-studio/assets/client.mjs";

test("Studio snapshot read delegates the exact four arguments to the registered Go Bridge", async () => {
  const calls = [];
  const expected = { ok: true, value: { snapshotFingerprint: "sha256:" + "b".repeat(64), effect: "read-only" } };
  const client = createReadOnlyClient(async (name, ...args) => {
    calls.push({ name, args });
    return expected;
  });
  const reply = await client.inspectSubjectAtSnapshot(
    "workspace-1", "semantic-attribute", "studio.inspection_response.snapshot_fingerprint",
    "sha256:" + "b".repeat(64),
  );
  assert.equal(reply, expected);
  assert.deepEqual(calls, [{
    name: "main.StudioBridge.InspectSubjectAtSnapshot",
    args: ["workspace-1", "semantic-attribute",
      "studio.inspection_response.snapshot_fingerprint", "sha256:" + "b".repeat(64)],
  }]);
  assert.equal(typeof client.saveSource, "undefined");
  assert.equal(typeof client.acceptRequiredEdit, "undefined");
});

test("conditional read failure does not fall back to ordinary Inspect or return a candidate", async () => {
  const calls = [];
  const client = createReadOnlyClient(async (name, ...args) => {
    calls.push({ name, args });
    return { ok: false, failure: { code: "STALE_SNAPSHOT" } };
  });
  const reply = await client.inspectSubjectAtSnapshot("workspace-1", "semantic-attribute", "sales.order.date", "old");
  assert.deepEqual(reply, { ok: false, failure: { code: "STALE_SNAPSHOT" } });
  assert.deepEqual(calls.map(x => x.name), ["main.StudioBridge.InspectSubjectAtSnapshot"]);
});

test("missing snapshot method and malformed Host reply fail closed without an ordinary Inspect", async () => {
  const called = [];
  const missing = createReadOnlyClient(async (name) => {
    called.push(name);
    throw Error("private host path /tmp/secret");
  });
  const unavailable = await missing.inspectSubjectAtSnapshot("workspace-1", "semantic-attribute", "sales.order.date", "old");
  assert.equal(unavailable.ok, false);
  assert.equal(unavailable.failure.code, "HOST_TRANSPORT_FAILURE");
  assert.equal(JSON.stringify(unavailable).includes("secret"), false);
  assert.deepEqual(called, ["main.StudioBridge.InspectSubjectAtSnapshot"]);

  const malformed = createReadOnlyClient(async () => ({ ok: true }));
  const invalid = await malformed.inspectSubjectAtSnapshot("workspace-1", "semantic-attribute", "sales.order.date", "old");
  assert.equal(invalid.ok, false);
  assert.equal(invalid.failure.code, "INVALID_HOST_RESPONSE");
});
