import test from "node:test";
import assert from "node:assert/strict";
import {createQualifiedSelectionGuard} from "./qualified-selection.mjs";
import {normalizeGraph} from "./graph.ts";

const source = {workspaceId: "W", modelRevision: "R1"};
const graph = {width: 480, height: 300, nodes: [
  {id: "line-2", label: "A", x: 70, y: 150}, {id: "B", label: "B", x: 410, y: 150},
], edges: [
  {id: "line-1", source: "line-2", target: "B", via: {x: 240, y: 70}},
  {id: "line-2", source: "line-2", target: "B", via: {x: 240, y: 150}},
]};
const node = {viewId: "line-2", scope: "W", kind: "node", id: "A"};
const edge = (id = "E-2") => ({viewId: "line-2", scope: "W", kind: "edge-record", id});
const snapshot = (id = "E-2") => ({...source, bindings: [node], edgeBindings: [edge(id)]});
const setup = () => {
  const guard = createQualifiedSelectionGuard();
  guard.observeSource(source);
  return guard;
};
const publish = (guard, token, input = graph) => guard.publishGraph(token, {update: normalizeGraph}, input);

test("node and edge view IDs are independent; stage copies binding", () => {
  const guard = setup();
  const input = snapshot();
  const token = guard.stage(input);
  input.edgeBindings[0].id = "E-1";
  assert.equal(guard.selectEdge(token, "line-2").status, "stale");
  assert.equal(publish(guard, token).status, "published");
  assert.equal(guard.select("line-2").ref.subject.id, "A");
  assert.deepEqual(guard.selectEdge(token, "line-2"), {status: "resolved", ref: {scope: "W", subject: {kind: "edge-record", id: "E-2"}}});
  assert.equal(guard.selectEdge(token, "line-1").status, "unbound");
});

test("same source replacement retires old token before rendering", () => {
  const guard = setup();
  const old = guard.stage(snapshot());
  publish(guard, old);
  const next = guard.stage(snapshot("E-1"));
  assert.equal(guard.publishGraph(next, {update(input) {
    assert.equal(guard.selectEdge(old, "line-2").status, "stale");
    assert.equal(guard.selectEdge(next, "line-2").status, "stale");
    normalizeGraph(input);
  }}, graph).status, "published");
  assert.equal(guard.selectEdge(old, "line-2").status, "stale");
  assert.equal(guard.selectEdge(next, "line-2").ref.subject.id, "E-1");
});

test("pending older candidate cannot replace a published graph", () => {
  const guard = setup();
  const old = guard.stage(snapshot("E-1"));
  const next = guard.stage(snapshot());
  publish(guard, next);
  assert.equal(publish(guard, old).status, "stale");
  assert.equal(guard.selectEdge(next, "line-2").ref.subject.id, "E-2");
});

test("unrouted and missing edges cannot publish a selection binding", () => {
  for (const edges of [graph.edges.slice(0, 1), graph.edges.map(({via, ...e}) => e)]) {
    const guard = setup();
    const token = guard.stage(snapshot());
    let updates = 0;
    assert.throws(() => guard.publishGraph(token, {update() { updates++; }}, {...graph, edges}), /edge_binding_not_selectable/);
    assert.equal(updates, 0);
    assert.equal(guard.selectEdge(token, "line-2").status, "stale");
  }
});

test("failed render and source replacement retire edge selection", () => {
  const guard = setup();
  const old = guard.stage(snapshot());
  publish(guard, old);
  const next = guard.stage(snapshot("E-1"));
  assert.throws(() => guard.publishGraph(next, {update() { throw Error("render failed"); }}, graph), /render failed/);
  assert.equal(guard.selectEdge(old, "line-2").status, "stale");
  assert.equal(guard.selectEdge(next, "line-2").status, "stale");
  const fresh = guard.stage(snapshot());
  publish(guard, fresh);
  guard.observeSource({...source, modelRevision: "R2"});
  assert.equal(guard.selectEdge(fresh, "line-2").status, "stale");
});

test("generic publish and duplicate edge bindings are rejected", () => {
  const guard = setup();
  assert.throws(() => guard.stage({...snapshot(), edgeBindings: [edge(), edge("E-1")]}), /duplicate_view_id/);
  const token = guard.stage(snapshot());
  assert.throws(() => guard.publish(token, () => assert.fail("must not render")), /edge_binding_requires_graph/);
});

test("failed graph validation retires outstanding same-source candidates", () => {
  const guard = setup();
  const first = guard.stage(snapshot());
  publish(guard, first);
  const pending = guard.stage(snapshot("E-1"));
  const invalid = guard.stage(snapshot());
  assert.throws(() => publish(guard, invalid, {...graph, edges: []}), /edge_binding_not_selectable/);
  assert.equal(guard.selectEdge(first, "line-2").status, "stale");
  let updates = 0;
  assert.equal(guard.publishGraph(pending, {update() { updates++; }}, graph).status, "stale");
  assert.equal(updates, 0);
  const fresh = guard.stage(snapshot());
  assert.equal(publish(guard, fresh).status, "published");
  assert.equal(guard.selectEdge(fresh, "line-2").ref.subject.id, "E-2");
});
