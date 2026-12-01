import test from "node:test";
import assert from "node:assert/strict";
import {createQualifiedSelectionGuard} from "./qualified-selection.mjs";

const source = {workspaceId: "W", modelRevision: "R1"};
const snapshot = (id = "E-2") => ({...source, bindings: [
  {viewId: "row-b", scope: "W", kind: "edge-record", id, version: "v1"},
]});
const setup = () => {
  const guard = createQualifiedSelectionGuard();
  guard.observeSource(source);
  return guard;
};

test("token-aware row selection preserves scope, identity and version", () => {
  const guard = setup();
  const token = guard.stage(snapshot());
  assert.equal(guard.selectAt(token, "row-b").status, "stale");
  assert.equal(guard.publish(token, () => {}).status, "published");
  assert.deepEqual(guard.selectAt(token, "row-b"), {status: "resolved", ref: {
    scope: "W", subject: {kind: "edge-record", id: "E-2"}, version: "v1",
  }});
  assert.deepEqual(guard.selectAt(token, "row-b"), guard.select("row-b"));
  assert.equal(guard.selectAt(token, "E-2").status, "unbound");
  assert.equal(guard.selectAt({}, "row-b").status, "stale");
  assert.equal(guard.selectEdge(token, "row-b").status, "unbound");
});

test("same source row replacement rejects the old callback, even with reused handle", () => {
  const guard = setup();
  const old = guard.stage(snapshot());
  guard.publish(old, () => {});
  const next = guard.stage(snapshot("E-1"));
  const oldCallback = () => guard.selectAt(old, "row-b");
  guard.publish(next, () => {
    assert.equal(oldCallback().status, "stale");
    assert.equal(guard.selectAt(next, "row-b").status, "stale");
  });
  assert.equal(oldCallback().status, "stale");
  assert.equal(guard.selectAt(next, "row-b").ref.subject.id, "E-1");
});

test("failed row render and later source change invalidate token", () => {
  const guard = setup();
  const old = guard.stage(snapshot());
  guard.publish(old, () => {});
  const next = guard.stage(snapshot());
  assert.throws(() => guard.publish(next, () => {throw Error("render failed");}), /render failed/);
  assert.equal(guard.selectAt(old, "row-b").status, "stale");
  assert.equal(guard.selectAt(next, "row-b").status, "stale");
  const fresh = guard.stage(snapshot());
  guard.publish(fresh, () => {});
  guard.observeSource({...source, modelRevision: "R2"});
  assert.equal(guard.selectAt(fresh, "row-b").status, "stale");
});
