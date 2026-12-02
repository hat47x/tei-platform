import test from "node:test";
import assert from "node:assert/strict";
import {createReadOnlyClient} from "../assets/client.mjs";
import {createRuleDependencyClient} from "../assets/rule-dependency-client.mjs";

test("each call carries explicit workspace ID without per-tab global selection", async () => {
  const seen = [];
  const client = createReadOnlyClient(async (...args) => {
    seen.push(args);
    return {ok: true, value: []};
  });
  await client.listWorkspaces();
  await client.catalogWorkspace("workspace-2", "ns");
  await client.validateWorkspace("workspace-1");
  await client.inspectSubject("workspace-2", "semantic", "x");
  await client.observeXead("workspace-1", "model.xead");
  await client.viewPattern("workspace-1", "order_entry", "order_entry.order_record");
  await client.viewApplication("workspace-1", "order_entry");
  await client.viewPackage("workspace-1", "order_entry", "order_entry.list_to_record");
  await client.planCommand("workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"});
  await client.executeCommand("workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"});
  await client.executeCommandWithPeriods("workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"}, {"sales.period": "closed"});
  await client.executeCommandWithPolicy("workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"}, {}, ["sales.order.submit"]);
  assert.deepEqual(seen, [
    ["main.StudioBridge.ListWorkspaces"],
    ["main.StudioBridge.CatalogWorkspace", "workspace-2", "ns"],
    ["main.StudioBridge.ValidateWorkspace", "workspace-1"],
    ["main.StudioBridge.InspectSubject", "workspace-2", "semantic", "x"],
    ["main.StudioBridge.ObserveXead", "workspace-1", "model.xead"],
    ["main.StudioBridge.ViewPattern", "workspace-1", "order_entry", "order_entry.order_record"],
    ["main.StudioBridge.ViewApplication", "workspace-1", "order_entry"],
    ["main.StudioBridge.ViewPackage", "workspace-1", "order_entry", "order_entry.list_to_record"],
    ["main.StudioBridge.PlanCommand", "workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"}],
    ["main.StudioBridge.ExecuteCommand", "workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"}],
    ["main.StudioBridge.ExecuteCommandWithPeriods", "workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"}, {"sales.period": "closed"}],
    ["main.StudioBridge.ExecuteCommandWithPolicy", "workspace-1", "order_entry", "order_entry.submit_order", "sales.order.submit", {"order": "ORD-1"}, {}, ["sales.order.submit"]],
  ]);
});
test("operation denial is not converted into transport success", async () => {
  const c = createReadOnlyClient(async () => ({ok: false, failure: {code:"WORKSPACE_NOT_ALLOWED", message:"denied"}}));
  const r = await c.validateWorkspace("unknown");
  assert.equal(r.ok, false);
  assert.equal(r.failure.code, "WORKSPACE_NOT_ALLOWED");
});
test("transport errors and malformed envelopes are distinct", async () => {
  const rejected = createReadOnlyClient(async () => {throw Error("private absolute path");});
  const invalid = createReadOnlyClient(async () => ({status:"success"}));
  assert.equal((await rejected.listWorkspaces()).failure.code, "HOST_TRANSPORT_FAILURE");
  assert.equal((await invalid.listWorkspaces()).failure.code, "INVALID_HOST_RESPONSE");
  assert.equal(JSON.stringify(await rejected.listWorkspaces()).includes("private absolute path"), false);
});

test("rule dependency reads retain workspace, rule and snapshot identity", async () => {
  const id = "sales.order.lines.line_number_unique";
  const value = {effect: "read-only", reads: {rule: id},
    dependencyScope: "declared-direct-only", transitiveStatus: "unknown", snapshotFingerprint: "sha256:current"};
  const seen = [];
  const client = createRuleDependencyClient(async (...args) => {
    seen.push(args);
    return {ok: true, workspaceId: args[1], value};
  });
  assert.equal((await client.inspectRuleDependencies("workspace-1", id)).ok, true);
  assert.equal((await client.inspectRuleDependenciesAtSnapshot("workspace-2", id, "sha256:current")).ok, true);
  assert.deepEqual(seen, [
    ["main.StudioBridge.InspectRuleDependencies", "workspace-1", id],
    ["main.StudioBridge.InspectRuleDependenciesAtSnapshot", "workspace-2", id, "sha256:current"],
  ]);
  for (const response of [
    {ok: true, workspaceId: "workspace-2", value},
    {ok: true, workspaceId: "workspace-1", value: {...value, reads: {rule: "other"}}},
    {ok: true, workspaceId: "workspace-1", value: {...value, transitiveStatus: "complete"}},
    {ok: true, workspaceId: "workspace-1", value: {...value, snapshotFingerprint: "sha256:stale"}},
  ]) {
    const invalid = createRuleDependencyClient(async () => response);
    assert.equal((await invalid.inspectRuleDependenciesAtSnapshot("workspace-1", id, "sha256:current")).failure.code,
      "INVALID_HOST_RESPONSE");
  }
  const denied = createRuleDependencyClient(async () => ({ok: false, failure: {code: "STALE_SNAPSHOT", message: "stale"}}));
  assert.equal((await denied.inspectRuleDependenciesAtSnapshot("workspace-1", id, "sha256:current")).failure.code,
    "STALE_SNAPSHOT");
});
