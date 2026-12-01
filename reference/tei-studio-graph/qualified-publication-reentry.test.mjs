import test from "node:test";
import assert from "node:assert/strict";
import {createQualifiedSelectionGuard} from "./qualified-selection.mjs";

const source = {workspaceId: "W", modelRevision: "R1"};
const snapshot = {...source, bindings: [{viewId: "row-b", scope: "W", kind: "edge-record", id: "E-2"}]};

for (const failure of ["throw", "async", "success"]) {
  test(`candidate staged during ${failure} render cannot be published later`, () => {
    const guard = createQualifiedSelectionGuard();
    guard.observeSource(source);
    const token = guard.stage(snapshot);
    let stagedDuring;
    const render = () => {
      stagedDuring = guard.stage(snapshot);
      if (failure === "throw") throw Error("render failed");
      if (failure === "async") return Promise.resolve();
    };
    if (failure === "success") assert.equal(guard.publish(token, render).status, "published");
    else assert.throws(() => guard.publish(token, render), /render failed|async_render_unsupported/);
    assert.equal(guard.publish(stagedDuring, () => assert.fail("must not render stale candidate")).status, "stale");
    const fresh = guard.stage(snapshot);
    assert.equal(guard.publish(fresh, () => {}).status, "published");
    assert.equal(guard.selectAt(fresh, "row-b").ref.subject.id, "E-2");
  });
}

test("nested publication cannot expose a binding during outer render", () => {
  const guard = createQualifiedSelectionGuard();
  guard.observeSource(source);
  const token = guard.stage(snapshot);
  assert.equal(guard.publish(token, () => {
    const nested = guard.stage(snapshot);
    assert.equal(guard.publish(nested, () => assert.fail("nested render")).status, "stale");
    assert.equal(guard.selectAt(nested, "row-b").status, "stale");
    assert.equal(guard.selectAt(token, "row-b").status, "stale");
  }).status, "published");
  assert.equal(guard.selectAt(token, "row-b").ref.subject.id, "E-2");
});
