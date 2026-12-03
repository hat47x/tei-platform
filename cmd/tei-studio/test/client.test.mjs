import test from "node:test";
import assert from "node:assert/strict";
import {createReadOnlyClient} from "../assets/client.mjs";
import {createRuleDependencyClient, ruleDependencyRows} from "../assets/rule-dependency-client.mjs";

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
  const value = {effect: "read-only", reads: {rule: id, kind: "unique", attribute: "sales.order_line.line_number"},
    sourcePath: "semantic/sales/validation.tei", sourceLine: 1, modelRevision: "sha256:model",
    dependencyScope: "declared-direct-only", transitiveStatus: "unknown", snapshotFingerprint: "sha256:current",
    authorityLimits: ["inspection-is-a-derived-read-only-projection","source-location-is-not-semantic-acceptance","source-location-is-not-write-authority","local-read-is-not-disclosure-permission"]};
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
    {ok: true, workspaceId: "workspace-1", value: {...value, reads: {...value.reads, inputs: {}}}},
    {ok: true, workspaceId: "workspace-1", value: {...value, sourceLine: 0}},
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

test("rule dependency table distinguishes declared relation, literal, attribute and unknown closure", () => {
  const value = {reads: {
    rule: "sales.rule", kind: "operator", attribute: "sales.line.amount",
    relation: "sales.order.lines", operator: "sales.compare", refutesOnSomeRows: true,
    inputs: [
      {name: "value", type: "number", attribute: "sales.line.amount", ofEachRow: true},
      {name: "low", type: "number", literal: "0", isLiteral: true},
      {name: "label", type: "text", isLiteral: true},
      {name: "high", type: "number", attribute: "sales.line.limit", absentAs: "zero"},
    ],
  }, sourcePath: "semantic/sales/rules.tei.md", sourceLine: 9,
  modelRevision: "sha256:model", snapshotFingerprint: "sha256:current"};
  assert.deepEqual(ruleDependencyRows(value), [
    ["規則", "sales.rule"], ["規則の種類", "operator"], ["対象属性", "sales.line.amount"],
    ["関係", "sales.order.lines"], ["Operator", "sales.compare"],
    ["一部の行による反証を許容（宣言）", "あり"],
    ["入力 value", "属性 sales.line.amount / 型 number / 各行"],
    ["入力 low", '定数 "0" / 型 number'],
    ["入力 label", '定数 "" / 型 text'],
    ["入力 high", "属性 sales.line.limit / 型 number / 欠損時 zero"],
    ["規則の定義位置", "semantic/sales/rules.tei.md:9"],
    ["ModelRevision", "sha256:model"], ["Snapshot", "sha256:current"],
    ["推移依存", "未確認（依存なしを意味しない）"],
  ]);
});

test("missing explicit snapshot is refused before entering the bridge", async () => {
  let calls = 0;
  const client = createRuleDependencyClient(async () => { calls++; });
  for (const expected of [undefined, null, "", " sha256:current "]) {
    assert.equal((await client.inspectRuleDependenciesAtSnapshot("workspace-1", "sales.rule", expected)).failure.code,
      "SNAPSHOT_REQUIRED");
  }
  assert.equal(calls, 0);
});

test("rule dependency client bounds failure codes and never displays private host diagnostics", async () => {
  const secret = "PRIVATE_SENTINEL";
  for (const [code, message, kind, retryable, effectUnknown] of [
    ["STALE_SNAPSHOT", "rule dependency inspection reported STALE_SNAPSHOT", "business_rejection", "not_retryable", undefined],
    ["WORKSPACE_NOT_ALLOWED", "workspace ID is not in this host's allowlist", "business_rejection", "not_retryable", undefined],
    ["WORKSPACE_ROOT_CHANGED", "workspace root identity changed after host startup", "business_rejection", "not_retryable", undefined],
    ["INSPECTION_FAILED", "rule dependency inspection failed", "technical_failure", "lookup_first", true],
  ]) {
    const client = createRuleDependencyClient(async () => ({
      ok: false, privateRoot: secret,
      failure: {code, message: secret, detail: secret, kind: secret, retryable: secret},
    }));
    const response = await client.inspectRuleDependencies("workspace-1", "sales.rule");
    const failure = {code, message, kind, retryable};
    if (effectUnknown !== undefined) failure.effectUnknown = effectUnknown;
    assert.deepEqual(response, {ok: false, failure});
    assert.doesNotMatch(JSON.stringify(response), /PRIVATE_SENTINEL/);
    const recheck = await client.inspectRuleDependenciesAtSnapshot("workspace-1", "sales.rule", "sha256:previous");
    assert.deepEqual(recheck, response);
    assert.doesNotMatch(JSON.stringify(recheck), /PRIVATE_SENTINEL/);
  }
  for (const code of [secret, "constructor", "toString", "__proto__"]) {
    const client = createRuleDependencyClient(async () => ({ok: false, failure: {code, message: secret}}));
    const response = await client.inspectRuleDependencies("workspace-1", "sales.rule");
    assert.equal(response.failure.code, "INVALID_HOST_RESPONSE");
    assert.doesNotMatch(JSON.stringify(response), /PRIVATE_SENTINEL/);
  }
});

test("rule dependency success rejects extra fields, wrong types and missing authority limits", async () => {
  const id = "sales.rule", workspaceId = "workspace-1";
  const value = {
    effect: "read-only", reads: {rule: id, kind: "operator", attribute: "sales.line.amount",
      relation: "sales.order.lines", operator: "sales.compare", refutesOnSomeRows: true,
      inputs: [{name: "value", type: "number", attribute: "sales.line.amount", ofEachRow: true},
        {name: "label", type: "text", isLiteral: true},
        {name: "limit", type: "number", literal: "0", isLiteral: true}]},
    sourcePath: "semantic/sales/rules.tei.md", sourceLine: 9, modelRevision: "sha256:model",
    snapshotFingerprint: "sha256:current", dependencyScope: "declared-direct-only", transitiveStatus: "unknown",
    authorityLimits: ["inspection-is-a-derived-read-only-projection","source-location-is-not-semantic-acceptance","source-location-is-not-write-authority","local-read-is-not-disclosure-permission"],
  };
  const response = {ok: true, workspaceId, value};
  const invoke = raw => createRuleDependencyClient(async () => raw).inspectRuleDependencies(workspaceId, id);
  assert.deepEqual(await invoke(response), response);
  for (const sourcePath of ["rules.tei", "semantic/日本語 定義.tei.md", "semantic/nested/rules.tei"]) {
    const accepted = {...response, value: {...value, sourcePath}};
    assert.deepEqual(await invoke(accepted), accepted);
  }
  const {authorityLimits, ...withoutLimits} = value;
  const privateValue = "PRIVATE_SENTINEL";
  for (const raw of [
    {...response, privateRoot: privateValue},
    {...response, value: {...value, operatorDeclaration: {secret: privateValue}}},
    {...response, value: {...value, reads: {...value.reads, privateRule: privateValue}}},
    {...response, value: {...value, reads: {...value.reads, relation: {secret: privateValue}}}},
    {...response, value: {...value, reads: {...value.reads, ifPresent: "true"}}},
    {...response, value: {...value, reads: {...value.reads, inputs: [{name: "value", type: "number", attribute: "sales.line.amount", isLiteral: "false"}]}}},
    {...response, value: {...value, reads: {...value.reads, inputs: [{name: "value", type: "number", attribute: "sales.line.amount", private: privateValue}]}}},
    {...response, value: {...value, reads: {...value.reads, inputs: [{name: "value", type: "number", literal: "0", attribute: "sales.line.amount", isLiteral: true}]}}},
    ...["/PRIVATE_SENTINEL/rules.tei", "C:/PRIVATE_SENTINEL/rules.tei",
      "C:\\PRIVATE_SENTINEL\\rules.tei", "../PRIVATE_SENTINEL/rules.tei",
      "semantic/../PRIVATE_SENTINEL.tei", "semantic/./rules.tei",
      "semantic//rules.tei", "semantic/rules.tei/", " semantic/rules.tei",
      "semantic/rules.tei\u0085", "./rules.tei", ".", "..", ""].map(sourcePath =>
        ({...response, value: {...value, sourcePath}})),
    {...response, value: withoutLimits},
    {...response, value: {...value, authorityLimits: [...authorityLimits.slice(0, 3), privateValue]}},
    {...response, value: {...value, authorityLimits: [authorityLimits[0], ...authorityLimits.slice(0, 3)]}},
  ]) {
    const got = await invoke(raw);
    assert.equal(got.ok, false);
    assert.equal(got.failure.code, "INVALID_HOST_RESPONSE");
    assert.doesNotMatch(JSON.stringify(got), /PRIVATE_SENTINEL/);
  }
});
