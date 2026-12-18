// Headless DOM/RPC characterization of the *actual* Studio bootstrap, not just a scope helper.
import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {runInNewContext} from "node:vm";
import {createReadOnlyClient} from "../assets/client.mjs";
import {createPreviewScope} from "../assets/preview-scope.mjs";
import {summarizeView} from "../assets/view-format.mjs";
import {describeField, initialValueText, OPERATION_CALLS, planApplicationScreen, planDerivedRun, planOperationForm, planOperationSurface, WRITE_KINDS} from "../assets/operation-form.mjs";

function deferred() {
  let resolve, reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return {promise, resolve, reject};
}
class Element {
  constructor(id = "") {
    this.id = id;
    this.textContent = "";
    this.value = "";
    this.disabled = true;
    this.children = [];
    this.handlers = new Map();
  }
  addEventListener(event, handler) {
    const list = this.handlers.get(event) || [];
    list.push(handler);
    this.handlers.set(event, list);
  }
  emit(event) {
    return (this.handlers.get(event) || []).map(handler => handler());
  }
  // A real DOM element has setAttribute; the operation panel labels its tables
  // with aria-label, so the shim provides the method rather than the panel
  // checking whether it exists.
  setAttribute(name, value) {
    this.attributes = {...(this.attributes || {}), [name]: String(value)};
  }
  appendChild(child) { this.children.push(child); }
  replaceChildren(...children) { this.children = children; this.textContent = ""; }
}

async function boot() {
  const elements = new Map();
  const get = id => {
    if (!elements.has(id)) elements.set(id, new Element(id.replace(/^#/, "")));
    return elements.get(id);
  };
  get("#workspace").value = "W1";
  get("#operation-id").value = "order_entry.create.sales.order";
  const document = {
    querySelector: get,
    getElementById: id => get("#" + id),
    createElement: tag => new Element(tag),
  };
  const calls = [];
  const Call = {ByName(method, ...args) {
    if (method.endsWith(".ListWorkspaces")) {
      return Promise.resolve({ok: true, value: [
        {id: "W1", label: "Alpha"}, {id: "W2", label: "Beta"},
      ]});
    }
    const task = deferred();
    calls.push({method, args, ...task});
    return task.promise;
  }};
  const src = readFileSync(new URL("../assets/main.js", import.meta.url), "utf8")
    .replace(/^\uFEFF/, "")
    .replace(/^import .*;\r?\n/gm, "");
  // The real ESM bootstrap contains a top-level await. Wrap it to run with
  // an injected Wails bridge and a minimal deterministic DOM.
  await runInNewContext("(async () => {\n" + src + "\n})()", {
    document, Call, createReadOnlyClient, createPreviewScope, summarizeView,
    describeField, initialValueText, OPERATION_CALLS, planApplicationScreen, planDerivedRun, planOperationForm, planOperationSurface, WRITE_KINDS,
  });
  return {
    calls,
    element: id => get("#" + id),
    fire: (id, event = "click") => get("#" + id).emit(event)[0],
  };
}
const success = value => ({ok: true, value});

test("Command: W1 late success and finally cannot overwrite W2 in-flight/result", async () => {
  const h = await boot();
  const first = h.fire("execute-command");
  assert.equal(h.calls.length, 1);
  assert.equal(h.calls[0].args[0], "W1");
  h.element("workspace").value = "W2";
  h.fire("workspace", "change");
  assert.equal(h.element("command-output").textContent, "");
  const second = h.fire("execute-command");
  assert.equal(h.calls[1].args[0], "W2");
  h.calls[0].resolve(success({mode: "reference", marker: "OLD"}));
  await first;
  assert.equal(h.element("execute-command").disabled, true, "old finally must not enable busy W2");
  assert.doesNotMatch(h.element("command-output").textContent, /OLD/);
  h.calls[1].resolve(success({mode: "reference", marker: "NEW"}));
  await second;
  assert.match(h.element("command-output").textContent, /NEW/);
  assert.equal(h.element("execute-command").disabled, false);
});

test("Command: AllowList changes A→B→A invalidate old response and denial", async () => {
  const h = await boot();
  h.element("command-allowed").value = "sales.a";
  const first = h.fire("plan-command");
  h.element("command-allowed").value = "sales.b";
  h.fire("command-allowed", "input");
  h.element("command-allowed").value = "sales.a";
  h.fire("command-allowed", "input");
  const second = h.fire("plan-command");
  assert.equal(h.calls.length, 2);
  h.calls[0].reject(new Error("private old error"));
  await first;
  assert.equal(h.element("plan-command").disabled, true);
  assert.doesNotMatch(h.element("command-state").textContent, /HOST_TRANSPORT_FAILURE/);
  h.calls[1].resolve(success({capability: "fresh-plan"}));
  await second;
  assert.match(h.element("command-output").textContent, /fresh-plan/);
  assert.equal(h.element("plan-command").disabled, false);
});

test("View: workspace/parameter changes reject late results within the lane", async () => {
  const h = await boot();
  const first = h.fire("view-application");
  h.element("workspace").value = "W2";
  h.fire("workspace", "change");
  const second = h.fire("view-pattern");
  h.calls[0].resolve(success({application: "OLD", patterns: []}));
  await first;
  assert.equal(h.element("view-pattern").disabled, true);
  assert.doesNotMatch(h.element("view-state").textContent, /application：ビュー応答/);
  h.calls[1].resolve(success({application: "NEW", patterns: []}));
  await second;
  assert.match(h.element("view-state").textContent, /pattern：ビュー応答/);
  assert.equal(h.element("view-pattern").disabled, false);
  h.element("pattern-id").value = "changed";
  h.fire("pattern-id", "input");
  assert.equal(h.element("view-state").textContent, "");
  assert.equal(h.element("view-output").children.length, 0);
});

test("Workbench: old catalog cannot overwrite a new inspect response", async () => {
  const h = await boot();
  const first = h.fire("catalog");
  h.element("subject-id").value = "new-subject";
  h.fire("subject-id", "input");
  const second = h.fire("inspect");
  assert.equal(h.calls[0].args[0], "W1");
  assert.equal(h.calls[1].args[2], "new-subject");
  h.calls[0].resolve(success({marker: "OLD"}));
  await first;
  assert.equal(h.element("inspect").disabled, true);
  assert.doesNotMatch(h.element("output").textContent, /OLD/);
  h.calls[1].resolve(success({marker: "NEW"}));
  await second;
  assert.match(h.element("output").textContent, /NEW/);
  assert.equal(h.element("inspect").disabled, false);
});

test("Same-lane rapid second click is suppressed; unrelated preview edits do not unlock it", async () => {
  const h = await boot();
  const first = h.fire("execute-command");
  h.fire("execute-command");
  assert.equal(h.calls.length, 1, "synchronous reentry must not dispatch twice");
  h.element("xead-path").value = "other.xead";
  h.fire("xead-path", "input");
  assert.equal(h.element("execute-command").disabled, true);
  h.calls[0].resolve(success({mode: "reference"}));
  await first;
  assert.equal(h.element("execute-command").disabled, false);
});

test("Operation lane: workspace change rejects a late surface and re-enables the fresh lane", async () => {
  const h = await boot();
  const first = h.fire("view-operation-surface");
  assert.equal(h.calls.length, 1);
  assert.equal(h.calls[0].method, "main.StudioBridge.ViewOperationSurface");
  assert.deepEqual(h.calls[0].args, ["W1", ""]);
  h.element("workspace").value = "W2";
  h.fire("workspace", "change");
  assert.equal(h.element("operations-output").children.length, 0);
  const second = h.fire("view-operation-surface");
  assert.equal(h.calls[1].args[0], "W2");
  h.calls[0].resolve(success({
    effect: "read-only",
    operations: [{id: "old.op", kind: "read", target: "t", origin: "derived", autonomy: "unattended"}],
    summary: {operations: 1, derived: 1, declared: 0, unattended: 1, gaps: 0},
    authorityLimits: ["operation-surface-is-not-execution-authority"],
  }));
  await first;
  assert.doesNotMatch(h.element("operations-state").textContent, /導出結果/);
  assert.equal(h.element("view-operation-surface").disabled, true, "the stale finally must not unlock the busy lane");
  h.calls[1].resolve(success({
    effect: "read-only",
    application: "order_entry",
    operations: [{id: "order_entry.read.sales.order", kind: "read", target: "sales.order", origin: "derived", autonomy: "unattended"}],
    gaps: [],
    summary: {operations: 1, derived: 1, declared: 0, unattended: 1, gaps: 0},
    authorityLimits: ["operation-surface-is-not-execution-authority"],
  }));
  await second;
  assert.match(h.element("operations-state").textContent, /導出結果/);
  assert.equal(h.element("view-operation-surface").disabled, false);
});

test("Operation lane: renders a standard component operation as read-only evidence", async () => {
  const h = await boot();
  h.element("application-id").value = "case_workbench";
  const request = h.fire("view-operation-surface");
  assert.equal(h.calls.length, 1);
  assert.equal(h.calls[0].method, "main.StudioBridge.ViewOperationSurface");
  assert.deepEqual(h.calls[0].args, ["W1", "case_workbench"]);
  h.calls[0].resolve(success({
    effect: "read-only",
    application: "case_workbench",
    operations: [{id: "auth.login", kind: "standard-function", target: "tei.std.login", origin: "standard-component", autonomy: "human-gated"}],
    gaps: [],
    summary: {operations: 1, derived: 0, declared: 0, injected: 1, unattended: 0, gaps: 0},
    authorityLimits: ["operation-surface-is-not-execution-authority"],
  }));
  await request;
  assert.match(h.element("operations-state").textContent, /導出結果/);
  const output = h.element("operations-output");
  const table = output.children.find(child => child.attributes?.["aria-label"] === "tei.std.login の操作");
  assert.ok(table, "the component must have a visible operation table");
  assert.deepEqual(table.children[1].children.slice(0, 4).map(cell => cell.textContent), [
    "auth.login", "standard-function", "standard-component", "human-gated",
  ]);
  assert.equal(h.calls.length, 1, "display must not request a form or execute the operation");
});

test("Operation lane: the form request names the typed operation and reports a plan problem", async () => {
  const h = await boot();
  const first = h.fire("view-operation-form");
  assert.equal(h.calls[0].method, "main.StudioBridge.ViewOperationForm");
  assert.deepEqual(h.calls[0].args, ["W1", "", "order_entry.create.sales.order"]);
  // A form that claims an effect must be reported, not rendered: the screen would
  // otherwise present a read projection as an execution authority.
  h.calls[0].resolve(success({
    effect: "update:sales.order",
    operation: "order_entry.create.sales.order",
    kind: "create",
    fields: [],
    authorityLimits: [],
  }));
  await first;
  assert.match(h.element("operations-state").textContent, /問題があります/);
  // The problem list is the only child, and it names every problem the plan
  // found rather than dropping the ones the screen has no widget for.
  const problems = h.element("operations-output").children[0].children.map(node => node.textContent);
  assert.deepEqual(problems, ["FORM_CLAIMS_EFFECT", "MISSING_AUTHORITY_LIMIT"]);

  // A refusal names the Host code and does not render a partial form.
  const second = h.fire("view-operation-form");
  h.calls[1].resolve({ok: false, failure: {code: "OPERATION_NOT_DERIVED", kind: "business_rejection", retryable: "not_retryable"}});
  await second;
  assert.match(h.element("operations-state").textContent, /OPERATION_NOT_DERIVED/);
  assert.equal(h.element("view-operation-form").disabled, false);
});

test("Operation lane: editing the operation ID invalidates the shown form", async () => {
  const h = await boot();
  const first = h.fire("view-operation-form");
  h.calls[0].resolve(success({
    effect: "read-only",
    operation: "order_entry.create.sales.order",
    title: "create sales.order",
    kind: "create",
    fields: [{name: "order_id", label: "orderId", control: "text", required: true, key: true}],
    businessKey: ["order_id"],
    authorityLimits: ["form-is-not-execution-authority"],
  }));
  await first;
  assert.equal(h.element("operations-output").children.length > 0, true);
  h.element("operation-id").value = "order_entry.update.sales.order";
  h.fire("operation-id", "input");
  assert.equal(h.element("operations-state").textContent, "");
  assert.equal(h.element("operations-output").children.length, 0);
});

test("Operation lane: changing the Application clears an already displayed form", async () => {
  const h = await boot();
  h.element("application-id").value = "order_entry";
  h.fire("application-id", "input");
  const first = h.fire("view-operation-form");
  assert.deepEqual(h.calls[0].args, ["W1", "order_entry", "order_entry.create.sales.order"]);
  h.calls[0].resolve(success({
    effect: "read-only",
    operation: "order_entry.create.sales.order",
    title: "create sales.order",
    kind: "create",
    fields: [{name: "order_id", label: "orderId", control: "text", required: true, key: true}],
    businessKey: ["order_id"],
    authorityLimits: ["form-is-not-execution-authority"],
  }));
  await first;
  assert.match(h.element("operations-state").textContent, /導出結果/);
  assert.ok(h.element("operations-output").children.length > 0);
  h.element("application-id").value = "other_app";
  h.fire("application-id", "input");
  assert.equal(h.element("operations-state").textContent, "");
  assert.equal(h.element("operations-output").children.length, 0);
  assert.equal(h.element("view-operation-form").disabled, false);
  // An Application switch never executes an operation by itself.
  assert.equal(h.calls.length, 1);
});

for (const outcome of ["late success", "late refusal"]) {
  test("Operation lane: Application A→B→A discards " + outcome + " without unlocking the fresh request", async () => {
    const h = await boot();
    const changeApplication = value => {
      h.element("application-id").value = value;
      h.fire("application-id", "input");
    };
    changeApplication("order_entry");
    const first = h.fire("view-operation-surface");
    assert.deepEqual(h.calls[0].args, ["W1", "order_entry"]);
    changeApplication("other_app");
    assert.equal(h.element("operations-state").textContent, "");
    assert.equal(h.element("operations-output").children.length, 0);
    changeApplication("order_entry");
    const second = h.fire("view-operation-form");
    assert.equal(h.calls.length, 2);
    assert.deepEqual(h.calls[1].args, ["W1", "order_entry", "order_entry.create.sales.order"]);
    if (outcome === "late success") {
      h.calls[0].resolve(success({
        effect: "read-only",
        application: "order_entry",
        operations: [{id: "order_entry.read.sales.order", kind: "read", target: "sales.order", origin: "derived", autonomy: "unattended"}],
        gaps: [],
        summary: {operations: 1, derived: 1, declared: 0, unattended: 1, gaps: 0},
        authorityLimits: ["operation-surface-is-not-execution-authority"],
      }));
    } else {
      h.calls[0].resolve({ok: false, failure: {code: "OLD_APPLICATION_REFUSAL"}});
    }
    await first;
    assert.equal(h.element("operations-output").children.length, 0);
    assert.equal(h.element("operations-state").textContent, "実行中…");
    assert.equal(h.element("view-operation-surface").disabled, true);
    assert.equal(h.element("view-operation-form").disabled, true);
    h.calls[1].resolve(success({
      effect: "read-only",
      operation: "order_entry.create.sales.order",
      title: "create sales.order",
      kind: "create",
      fields: [{name: "order_id", label: "orderId", control: "text", required: true, key: true}],
      businessKey: ["order_id"],
      authorityLimits: ["form-is-not-execution-authority"],
    }));
    await second;
    assert.match(h.element("operations-state").textContent, /入力項目：導出結果/);
    assert.ok(h.element("operations-output").children.length > 0);
    assert.equal(h.element("view-operation-form").disabled, false);
  });
}

test("Application screen: shared lane discards stale screen and renders fresh placement", async () => {
  const h = await boot();
  const change = value => { h.element("application-id").value = value; h.fire("application-id", "input"); };
  change("old");
  const first = h.fire("view-application-screen");
  assert.equal(h.calls[0].method, "main.StudioBridge.ViewApplicationScreen");
  assert.deepEqual(h.calls[0].args, ["W1", "old"]);
  change("new");
  const second = h.fire("view-application-screen");
  const screen = application => ({
    application, effect: "read-only",
    authorityLimits: ["screen-is-composed-from-operation-forms-only", "screen-is-not-execution-authority", "placement-does-not-create-an-operation"],
    screens: [{target: "sales.order", title: "Order", kind: "record", operations: [{
      id: "read.order", kind: "read", form: {operation: "read.order", kind: "read", target: "sales.order", effect: "read-only", fields: [], authorityLimits: ["form-is-not-execution-authority"]}
    }]}],
    unplaced: [{operation: "other", kind: "create", reason: "not derived"}]
  });
  h.calls[0].resolve(success(screen("old")));
  await first;
  assert.equal(h.element("operations-output").children.length, 0);
  assert.equal(h.element("view-application-screen").disabled, true);
  h.calls[1].resolve(success(screen("new")));
  await second;
  assert.match(h.element("operations-state").textContent, /画面構成：導出結果/);
  const children = h.element("operations-output").children;
  assert.ok(children.some(node => node.textContent === "new / read-only"));
  assert.ok(children.some(node => node.textContent === "other：not derived"));
  assert.ok(children.some(node => node.id === "section" && node.children.length > 0));
  assert.equal(h.element("view-application-screen").disabled, false);
  assert.equal(h.calls.length, 2);
});
