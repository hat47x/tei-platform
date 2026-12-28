// Independent expectations for the Studio operation-surface/form screen plan.
//
// The fixtures below are written from the contract vocabulary, not copied from
// the Go derivation's output: the point of these tests is to say what the screen
// may show, so a projection that starts emitting a value outside the closed
// vocabularies fails here instead of rendering an invented control.
import test from "node:test";
import assert from "node:assert/strict";
import {
  AUTONOMY_CLASSES,
  CONTROL_KINDS,
  FIELD_ROLES,
  INITIAL_VALUE_DISPLAYS,
  OPERATION_KINDS,
  WRITE_KINDS,
  describeField,
  initialValueText,
  planDerivedRun,
  isPlausibleOutcomeWord,
  planApplicationScreen,
  planOperationForm,
  planOperationSurface,
} from "../assets/operation-form.mjs";

function surface(overrides = {}) {
  return {
    schemaVersion: "tei.operations.operation-surface/v0",
    effect: "read-only",
    application: "order_entry",
    operations: [
      {
        id: "order_entry.list.sales.order",
        kind: "list",
        target: "sales.order",
        origin: "derived",
        autonomy: "unattended",
        basis: "sha256:list",
      },
      {
        id: "order_entry.read.sales.order",
        kind: "read",
        target: "sales.order",
        origin: "derived",
        inputs: ["sales.order.order_id"],
        autonomy: "unattended",
        basis: "sha256:read",
      },
      {
        id: "order_entry.create.sales.order",
        kind: "create",
        target: "sales.order",
        origin: "derived",
        inputs: ["sales.order.order_id"],
        effects: ["create:sales.order"],
        autonomy: "attended",
        basis: "sha256:create",
      },
    ],
    gaps: [],
    summary: {operations: 3, derived: 3, declared: 0, unattended: 2, gaps: 0},
    authorityLimits: [
      "operation-surface-is-a-derived-read-only-projection",
      "operation-surface-is-not-execution-authority",
      "derived-operations-do-not-create-canonical-elements",
      "autonomy-class-does-not-grant-runtime-authority",
    ],
    ...overrides,
  };
}

function createForm(overrides = {}) {
  return {
    schemaVersion: "tei.operations.operation-form/v0",
    effect: "read-only",
    operation: "order_entry.create.sales.order",
    title: "create sales.order",
    kind: "create",
    target: "sales.order",
    fields: [
      {name: "order_id", label: "orderId", type: "sales.order_id", control: "text", required: true, key: true},
      {name: "ordered_on", label: "orderedOn", type: "std.date", control: "date", required: true},
      {name: "ordered_at", label: "orderedAt", type: "std.datetime", control: "text", required: true},
      {name: "total", label: "total", type: "std.money", control: "number", required: true},
      {name: "status", label: "status", type: "sales.order_status", control: "text", values: ["open", "closed"]},
    ],
    businessKey: ["order_id"],
    actions: [{outcome: "created", payload: "sales.order", message: "created (sales.order)"}],
    messages: [{rule: "sales.order.total_positive", kind: "positive", message: "sales.order.total_positive [positive]"}],
    authorityLimits: [
      "form-is-derived-from-the-operation-contract",
      "form-is-not-execution-authority",
      "form-does-not-offer-an-editable-scope-the-contract-does-not-derive",
    ],
    ...overrides,
  };
}

// The closed vocabularies are the contract this module maps, so pin them. A Go
// control kind that appears without being mapped here would render as nothing or
// as the wrong widget; the checks below report it, and this test says which set
// the mapping was written for.
test("control and role vocabularies are the ones the Go derivation emits", () => {
  assert.deepEqual([...CONTROL_KINDS], ["text", "number", "date", "time", "checkbox", "detail-set"]);
  assert.deepEqual([...FIELD_ROLES], ["detail-set", "detail-digest"]);
  assert.deepEqual([...AUTONOMY_CLASSES], ["unattended", "attended", "human-gated"]);
  assert.ok(OPERATION_KINDS.includes("save_collection"));
  // The declared rule (surface rule v2, W3) carries a declared command as
  // kind=command, human-gated: its effect is unresolved, so it is vocabulary
  // but never a write the panel offers to run.
  assert.ok(OPERATION_KINDS.includes("command"), OPERATION_KINDS);
  // "delete" is not a derived kind: a lifecycle-declaring Data gets a `retire`
  // GAP, not a delete operation. Asserting its absence keeps this list honest
  // against the Go derivation, which the Go side checks from both files.
  assert.ok(!OPERATION_KINDS.includes("delete"), OPERATION_KINDS);
  for (const kind of ["create", "update", "save_collection"]) {
    assert.ok(WRITE_KINDS.includes(kind), kind);
  }
  for (const kind of ["list", "read"]) {
    assert.ok(!WRITE_KINDS.includes(kind), kind);
  }
});

test("surface plan groups operations by target and keeps the derivation's counts", () => {
  const plan = planOperationSurface(surface());
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.problems, []);
  assert.equal(plan.effect, "read-only");
  assert.equal(plan.application, "order_entry");
  assert.deepEqual(plan.targets.map((entry) => entry.target), ["sales.order"]);
  assert.deepEqual(
    plan.targets[0].operations.map((operation) => operation.kind),
    ["create", "list", "read"],
  );
  assert.deepEqual(plan.summary, {operations: 3, derived: 3, declared: 0, unattended: 2, gaps: 0});
  assert.ok(plan.limits.includes("operation-surface-is-not-execution-authority"));
});

test("surface plan reports a summary that disagrees with the listed operations", () => {
  // The screen shows the list; a summary that says 9 is not the list's count and
  // a reader must not see two different totals.
  const plan = planOperationSurface(surface({
    summary: {operations: 9, derived: 3, declared: 0, unattended: 2, gaps: 0},
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("SUMMARY_OPERATION_COUNT"), plan.problems);
});

test("surface plan refuses a write reported as unattended", () => {
  // A derived create declares an effect. Reporting it unattended would let a
  // reader believe the operation runs without a person, so the plan fails.
  const plan = planOperationSurface(surface({
    operations: [{
      id: "order_entry.create.sales.order",
      kind: "create",
      target: "sales.order",
      origin: "derived",
      effects: ["create:sales.order"],
      autonomy: "unattended",
      basis: "sha256:create",
    }],
    summary: {operations: 1, derived: 1, declared: 0, unattended: 1, gaps: 0},
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("UNATTENDED_WRITE:order_entry.create.sales.order"), plan.problems);
});

test("surface plan refuses a write with no declared effect", () => {
  const plan = planOperationSurface(surface({
    operations: [{
      id: "order_entry.create.sales.order",
      kind: "create",
      target: "sales.order",
      origin: "derived",
      autonomy: "attended",
      basis: "sha256:create",
    }],
    summary: {operations: 1, derived: 1, declared: 0, unattended: 0, gaps: 0},
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("WRITE_WITHOUT_EFFECT:order_entry.create.sales.order"), plan.problems);
});

// The declared rule (surface rule v2, W3) carries a declared command whose
// effect the rule does not read as a kind=command, origin=declared operation,
// autonomy human-gated, with the missing derivation named as an out-of-scope
// gap. The panel groups it under its target like any other operation and must
// not flag it as a write: its effect is unresolved, so WRITE_KINDS does not
// classify it as one.
test("surface plan carries a declared command as human-gated without inventing a write", () => {
  const plan = planOperationSurface(surface({
    operations: [
      {
        id: "order_entry.list.sales.order",
        kind: "list",
        target: "sales.order",
        origin: "overridden",
        overriddenBy: "order_entry.recent_orders",
        autonomy: "unattended",
        basis: "sha256:list",
      },
      {
        id: "order_entry.submit_order",
        kind: "command",
        target: "sales.order.submit",
        origin: "declared",
        autonomy: "human-gated",
        basis: "declared:order_entry.submit_order",
      },
    ],
    gaps: [{
      target: "sales.order.submit",
      kind: "command",
      reason: "out-of-scope",
      detail: "pattern order_entry.submit_order: capability sales.order.submit declares no effect, so no derived write operation exists to replace",
    }],
    summary: {operations: 2, derived: 0, declared: 1, overridden: 1, unattended: 1, gaps: 1, conflicts: 0},
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.equal(plan.problems.length, 0, plan.problems);
  // The command is grouped under its target and keeps the class a reader needs
  // to see: a person decides, nothing runs by itself.
  const target = plan.targets.find((entry) => entry.target === "sales.order.submit");
  assert.ok(target, plan.targets);
  assert.equal(target.operations[0].kind, "command");
  assert.equal(target.operations[0].autonomy, "human-gated");
  assert.deepEqual(plan.gaps.map((gap) => gap.reason), ["out-of-scope"]);
});

test("surface plan refuses a command that is not human-gated", () => {
  const plan = planOperationSurface(surface({
    operations: [{
      id: "order_entry.submit_order",
      kind: "command",
      target: "sales.order.submit",
      origin: "declared",
      autonomy: "attended",
      basis: "declared:order_entry.submit_order",
    }],
    summary: {operations: 1, derived: 0, declared: 1, unattended: 0, gaps: 0},
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("COMMAND_NOT_HUMAN_GATED:order_entry.submit_order"), plan.problems);
});

test("the vocabulary carries the declared command and the human-gated class", () => {
  assert.ok(OPERATION_KINDS.includes("command"), OPERATION_KINDS);
  assert.ok(AUTONOMY_CLASSES.includes("human-gated"), AUTONOMY_CLASSES);
  // A command's effect is unresolved: classifying it as a write would let the
  // panel offer a run control the surface cannot justify.
  assert.ok(!WRITE_KINDS.includes("command"), WRITE_KINDS);
  // An interaction-hook declaration falls to human-gated regardless of kind,
  // so the class must be readable for a hook-carrying write too.
  const plan = planOperationSurface(surface({
    operations: [{
      id: "order_entry.create.sales.order",
      kind: "create",
      target: "sales.order",
      origin: "declared",
      effects: ["create:sales.order"],
      autonomy: "human-gated",
      basis: "declared:order_entry.order_record",
    }],
    summary: {operations: 1, derived: 0, declared: 1, unattended: 0, gaps: 0},
  }));
  assert.equal(plan.ok, true, plan.problems);
});

// The reference Workspace's surface as the rule v2 actually returns it (the
// readings are recorded in plan/evidence/RECIPES_REALDB_ACCEPTANCE_2026-12-09/
// raw/ for the real-DB workspaces): overridden list/read, a declared read via a
// relation, a declared command with an out-of-scope gap, and two conflicted
// header-details the rule refuses to choose between.
test("surface plan accepts the rule v2 surface of the reference application", () => {
  const plan = planOperationSurface(surface({
    operations: [
      {id: "order_entry.read.customer.customer", kind: "read", target: "customer.customer", origin: "declared", autonomy: "unattended", basis: "declared:order_entry.customer_reference via relation sales.order.customer"},
      {id: "order_entry.list.sales.order", kind: "list", target: "sales.order", origin: "overridden", overriddenBy: "order_entry.recent_orders", autonomy: "unattended", basis: "sha256:list"},
      {id: "order_entry.read.sales.order", kind: "read", target: "sales.order", origin: "overridden", overriddenBy: "order_entry.order_record", autonomy: "unattended", basis: "sha256:read"},
      {id: "order_entry.create.sales.order", kind: "create", target: "sales.order", origin: "derived", inputs: ["sales.order.order_id"], effects: ["create:sales.order"], autonomy: "attended", basis: "sha256:create"},
      {id: "order_entry.update.sales.order", kind: "update", target: "sales.order", origin: "derived", inputs: ["sales.order.order_id"], effects: ["update:sales.order"], autonomy: "attended", basis: "sha256:update"},
      {id: "order_entry.submit_order", kind: "command", target: "sales.order.submit", origin: "declared", autonomy: "human-gated", basis: "declared:order_entry.submit_order"},
      {id: "order_entry.list.sales.order_line", kind: "list", target: "sales.order_line", origin: "derived", autonomy: "unattended", basis: "sha256:list-line"},
      {id: "order_entry.read.sales.order_line", kind: "read", target: "sales.order_line", origin: "derived", autonomy: "unattended", basis: "sha256:read-line"},
      {id: "order_entry.create.sales.order_line", kind: "create", target: "sales.order_line", origin: "derived", effects: ["create:sales.order_line"], autonomy: "attended", basis: "sha256:create-line"},
      {id: "order_entry.update.sales.order_line", kind: "update", target: "sales.order_line", origin: "derived", effects: ["update:sales.order_line"], autonomy: "attended", basis: "sha256:update-line"},
    ],
    gaps: [
      {target: "customer.customer", kind: "read", reason: "missing-input", detail: "declared pattern order_entry.customer_reference has no derived read operation on customer.customer to replace"},
      {target: "sales.order.submit", kind: "command", reason: "out-of-scope", detail: "pattern order_entry.submit_order: capability sales.order.submit declares no effect, so no derived write operation exists to replace"},
    ],
    conflicts: [
      {
        application: "order_entry",
        target: "sales.order_line",
        kind: "list",
        detail: "patterns order_entry.order_lines and order_entry.order_lines_from_day both claim this operation; this rule does not choose one",
      },
      {
        application: "order_entry",
        target: "sales.order_line",
        kind: "read",
        detail: "patterns order_entry.order_lines and order_entry.order_lines_from_day both claim this operation; this rule does not choose one",
      },
    ],
    summary: {operations: 10, derived: 6, declared: 2, overridden: 2, unattended: 5, gaps: 2, conflicts: 2},
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.equal(plan.problems.length, 0, plan.problems);
  // Ten operations on four targets; the command target is its own group.
  assert.equal(plan.targets.length, 4, plan.targets.map((t) => t.target));
  const commandTarget = plan.targets.find((entry) => entry.target === "sales.order.submit");
  assert.equal(commandTarget.operations[0].autonomy, "human-gated");
});

test("surface plan reports an unknown kind, an unknown autonomy and a duplicate ID", () => {
  const plan = planOperationSurface(surface({
    operations: [
      {id: "a.b", kind: "purge", target: "t", origin: "derived", autonomy: "attended", basis: "sha256:a"},
      {id: "a.c", kind: "read", target: "t", origin: "derived", autonomy: "sometimes", basis: "sha256:c"},
      {id: "a.c", kind: "read", target: "t", origin: "derived", autonomy: "unattended", basis: "sha256:c"},
      {kind: "read", target: "t", origin: "derived", autonomy: "unattended", basis: "sha256:d"},
    ],
    summary: {operations: 4, derived: 4, declared: 0, unattended: 2, gaps: 0},
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("UNKNOWN_OPERATION_KIND:a.b:purge"), plan.problems);
  assert.ok(plan.problems.includes("UNKNOWN_AUTONOMY:a.c:sometimes"), plan.problems);
  assert.ok(plan.problems.includes("DUPLICATE_OPERATION:a.c"), plan.problems);
  assert.ok(plan.problems.includes("OPERATION_WITHOUT_ID"), plan.problems);
});

test("surface plan keeps a gap's stated reason and refuses an empty one", () => {
  const plan = planOperationSurface(surface({
    gaps: [{target: "sales.customer", kind: "create", reason: "no write binding", detail: "capability is missing"}],
    // The summary counts the list the screen shows, so a fixture that adds a gap
    // without counting it is inconsistent and the plan says so.
    summary: {operations: 3, derived: 3, declared: 0, unattended: 2, gaps: 1},
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.gaps, [{
    target: "sales.customer",
    kind: "create",
    reason: "no write binding",
    detail: "capability is missing",
  }]);
  const empty = planOperationSurface(surface({
    gaps: [{target: "t", kind: "create", reason: ""}],
    summary: {operations: 3, derived: 3, declared: 0, unattended: 2, gaps: 1},
  }));
  assert.ok(empty.problems.includes("GAP_WITHOUT_REASON:t:create"), empty.problems);
});

test("surface plan refuses a projection that does not state it is not authority", () => {
  const plan = planOperationSurface(surface({authorityLimits: ["something-else"]}));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("MISSING_AUTHORITY_LIMIT"), plan.problems);
});

test("surface plan requires an explicitly read-only projection", () => {
  assert.equal(planOperationSurface(surface()).ok, true);
  for (const effect of ["write", "", undefined, null]) {
    const plan = planOperationSurface(surface({effect}));
    assert.equal(plan.ok, false);
    assert.ok(plan.problems.includes("SURFACE_CLAIMS_EFFECT"), plan.problems);
  }
});

test("surface plan answers an absent surface with a named problem", () => {
  const plan = planOperationSurface(null);
  assert.equal(plan.ok, false);
  assert.deepEqual(plan.problems, ["MISSING_SURFACE"]);
  assert.deepEqual(plan.targets, []);
});

test("form plan renders the contract's controls and flags", () => {
  const plan = planOperationForm(createForm());
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.problems, []);
  assert.equal(plan.title, "create sales.order");
  assert.equal(plan.kind, "create");
  assert.equal(plan.effect, "read-only");
  assert.deepEqual(plan.businessKey, ["order_id"]);
  assert.deepEqual(plan.keyFields.map((field) => field.name), ["order_id"]);

  const controls = Object.fromEntries(plan.fields.map((field) => [field.name, field.control]));
  assert.deepEqual(controls, {
    order_id: "text",
    ordered_on: "date",
    ordered_at: "text",
    total: "number",
    status: "text",
  });
  // Declared choice values reach the plan, so the screen can render a select
  // without inventing the vocabulary.
  const status = plan.fields.find((field) => field.name === "status");
  assert.deepEqual(status.values, ["open", "closed"]);
  // The plan separates the read-only fields from the editable ones instead of
  // letting a renderer decide per widget.
  assert.deepEqual(plan.readOnlyFields, []);
  assert.deepEqual(plan.editFields.map((field) => field.name), ["order_id", "ordered_on", "ordered_at", "total", "status"]);
  assert.deepEqual(plan.actions, [{outcome: "created", payload: "sales.order", message: "created (sales.order)"}]);
  assert.deepEqual(plan.rules.map((rule) => rule.rule), ["sales.order.total_positive"]);
});

test("form plan keeps an update's underived scope read-only and refuses an edit", () => {
  // The contract derives no writable scope, so the form marks every field
  // read-only. The plan answers what the form says; a field left editable would
  // offer an edit the contract never scoped.
  const declared = planOperationForm(createForm({
    kind: "update",
    operation: "order_entry.update.sales.order",
    updateScope: {derived: false, reason: "the surface derives no writable scope"},
    fields: [
      {name: "order_id", label: "orderId", control: "text", required: true, readOnly: true, key: true},
    ],
  }));
  assert.equal(declared.ok, true, declared.problems);
  assert.equal(declared.scopeDerived, false);
  assert.deepEqual(declared.readOnlyFields.map((field) => field.name), ["order_id"]);
  assert.deepEqual(declared.editFields, []);

  // The negative case: an update that says its scope is not derived while
  // offering an editable field must be reported, not rendered.
  const inconsistent = planOperationForm(createForm({
    kind: "update",
    updateScope: {derived: false, reason: "none"},
    fields: [
      {name: "order_id", label: "orderId", control: "text", required: true, key: true},
      {name: "status", label: "status", control: "text"},
    ],
  }));
  assert.equal(inconsistent.ok, false);
  assert.ok(inconsistent.problems.includes("EDIT_SCOPE_NOT_DERIVED:status"), inconsistent.problems);
});

test("form plan carries a derived update scope as the editable attributes", () => {
  const plan = planOperationForm(createForm({
    kind: "update",
    updateScope: {derived: true, attributes: ["sales.order.status"]},
    fields: [
      {name: "order_id", label: "orderId", control: "text", required: true, readOnly: true, key: true},
      {name: "status", attribute: "sales.order.status", label: "status", control: "text"},
    ],
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.equal(plan.scopeDerived, true);
  assert.deepEqual(plan.scopeAttributes, ["sales.order.status"]);
  assert.deepEqual(plan.editFields.map((field) => field.name), ["status"]);
});

test("form plan refuses an unknown control, an unknown role and a duplicated field", () => {
  const plan = planOperationForm(createForm({
    kind: "read",
    fields: [
      {name: "a", label: "a", control: "richtext"},
      {name: "b", label: "b", control: "text", role: "slider"},
      {name: "a", label: "a again", control: "text"},
      {label: "nameless", control: "text"},
    ],
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("UNKNOWN_CONTROL:a:richtext"), plan.problems);
  assert.ok(plan.problems.includes("UNKNOWN_ROLE:b:slider"), plan.problems);
  assert.ok(plan.problems.includes("DUPLICATE_FIELD:a"), plan.problems);
  assert.ok(plan.problems.includes("FIELD_WITHOUT_NAME"), plan.problems);
});

test("form plan refuses a detail set rendered as a scalar", () => {
  const plan = planOperationForm(createForm({
    kind: "save_collection",
    fields: [{name: "lines", label: "明細", control: "text", role: "detail-set"}],
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("DETAIL_SET_AS_SCALAR:lines"), plan.problems);
});

test("form plan carries a detail set into its own group", () => {
  const plan = planOperationForm(createForm({
    kind: "save_collection",
    target: "sales.order",
    fields: [
      // The derived save_collection states the header key as read-only: the
      // header's inputs are the key and the detail set, so the key identifies
      // the row rather than being a header edit (ADR-0051 §2.5, #8534).
      {name: "order_id", label: "orderId", control: "text", required: true, readOnly: true, key: true},
      {name: "lines", label: "明細", control: "detail-set", role: "detail-set", required: true},
      {name: "detail_digest", label: "明細ダイジェスト", control: "text", required: true, readOnly: true, role: "detail-digest"},
    ],
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.detailFields.map((field) => field.name), ["lines"]);
  assert.equal(plan.detailFields[0].required, true);
  assert.deepEqual(plan.readOnlyFields.map((field) => field.name), ["order_id", "detail_digest"]);
  assert.deepEqual(plan.editFields.map((field) => field.name), []);
  // The key is still an input the caller supplies: the run control takes it from
  // the business key list, so denying the header edit does not lose the identity.
  assert.deepEqual(plan.keyFields.map((field) => field.name), ["order_id"]);
});

test("form plan refuses a form that claims an effect", () => {
  // A form is a read projection. A form claiming an effect would read as an
  // execution authority, which is the confusion the authority limit prevents.
  const plan = planOperationForm(createForm({effect: "update:sales.order"}));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("FORM_CLAIMS_EFFECT"), plan.problems);
});

test("form plan refuses a projection that does not state it is not authority", () => {
  const plan = planOperationForm(createForm({authorityLimits: []}));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("MISSING_AUTHORITY_LIMIT"), plan.problems);
});

test("form plan answers an absent form with a named problem", () => {
  const plan = planOperationForm(undefined);
  assert.equal(plan.ok, false);
  assert.deepEqual(plan.problems, ["MISSING_FORM"]);
  assert.deepEqual(plan.fields, []);
});

test("describeField names the declared type and flags next to the control", () => {
  assert.equal(
    describeField({type: "sales.order_id", control: "text", key: true, required: true, readOnly: true}),
    "sales.order_id / text / 業務キー / 必須 / 参照のみ",
  );
  // A required detail set retains the requirement on the group.
  assert.equal(
    describeField({type: "sales.order_line", control: "detail-set", role: "detail-set", required: true}),
    "sales.order_line / detail-set / 必須 / 明細集合",
  );
  // A field with no declared type still describes its control rather than
  // rendering an empty label.
  assert.equal(describeField({control: "date"}), "date");
});


test("surface accepts the Go collection kind and rejects unattended collection writes", () => {
  const operation = {id: "roster.save_collection.school.course", kind: "save_collection", target: "school.course", origin: "derived", autonomy: "attended", effects: ["update:school.course"]};
  const fixture = surface({operations: [operation], summary: {operations: 1, derived: 1, declared: 0, unattended: 0, gaps: 0}});
  assert.equal(planOperationSurface(fixture).ok, true);
  const rejected = planOperationSurface({...fixture, operations: [{...operation, autonomy: "unattended"}], summary: {...fixture.summary, unattended: 1}});
  assert.ok(rejected.problems.includes("UNATTENDED_WRITE:roster.save_collection.school.course"));
});

test("application screen preserves declared placement and rejects inconsistent contracts", () => {
  const form = createForm();
  const screen = {
    effect: "read-only", application: "order_entry",
    authorityLimits: ["screen-is-composed-from-operation-forms-only", "screen-is-not-execution-authority", "placement-does-not-create-an-operation"],
    screens: [{target: form.target, kind: "maintenance", title: "Order", operations: [{id: form.operation, kind: form.kind, form}]}],
    unplaced: [{operation: "other", kind: "read", reason: "not derived"}],
  };
  const plan = planApplicationScreen(screen);
  assert.equal(plan.ok, true, plan.problems);
  assert.equal(plan.screens[0].operations[0].form.fields.length, 5);
  assert.equal(plan.unplaced[0].reason, "not derived");
  assert.equal(planApplicationScreen({...screen, screens: []}).ok, true);
  assert.ok(planApplicationScreen({...screen, effect: "write"}).problems.includes("SCREEN_CLAIMS_EFFECT"));
  assert.ok(planApplicationScreen({...screen, navigation: [{from: form.operation, to: "missing"}]}).problems.includes("UNPLACED_TRANSITION"));
  const invalid = structuredClone(screen);
  invalid.screens[0].operations[0].kind = "update";
  assert.ok(planApplicationScreen(invalid).problems.includes("PLACEMENT_MISMATCH:" + form.operation));
});

test("application screen refuses a kind that disagrees with the operations it places", () => {
  // The composition computes each screen's kind from the operations it places.
  // A projection that labels a screen differently would tell a reader either
  // "no write exists here" when one does, or the reverse. The plan restates the
  // composition's rule and reports the disagreement instead of rendering it.
  const create = createForm();
  const list = createForm({kind: "list", operation: "app.list.sales.order", fields: []});
  const base = {
    effect: "read-only", application: "app",
    authorityLimits: ["screen-is-composed-from-operation-forms-only", "screen-is-not-execution-authority", "placement-does-not-create-an-operation"],
    screens: [{target: "sales.order", kind: "maintenance", title: "Order", operations: [
      {id: list.operation, kind: "list", form: list},
      {id: create.operation, kind: "create", form: create},
    ]}],
    navigation: [], unplaced: [],
  };
  // The correct label for a screen holding a create is maintenance.
  assert.equal(planApplicationScreen(base).ok, true, planApplicationScreen(base).problems);
  for (const [kind, expected] of [["read-only", "maintenance"], ["collection", "maintenance"], ["record", "maintenance"]]) {
    const plan = planApplicationScreen({...base, screens: [{...base.screens[0], kind}]});
    assert.ok(plan.problems.includes("SCREEN_KIND_MISMATCH:sales.order:" + kind + "!=" + expected), plan.problems);
  }
  // The rule in both directions: a read-only screen holding only a list must not
  // be labelled maintenance, and a collection screen must carry the save.
  const readOnly = {...base, screens: [{target: "sales.order", kind: "read-only", title: "Order", operations: [{id: list.operation, kind: "list", form: list}]}]};
  assert.equal(planApplicationScreen(readOnly).ok, true);
  assert.ok(planApplicationScreen({...readOnly, screens: [{...readOnly.screens[0], kind: "maintenance"}]}).problems
    .includes("SCREEN_KIND_MISMATCH:sales.order:maintenance!=read-only"));
  // A collection screen is decided by save_collection, not by update.
  const save = createForm({kind: "save_collection", operation: "app.save_collection.sales.order", target: "sales.order"});
  assert.ok(planApplicationScreen({...base, screens: [{target: "sales.order", kind: "maintenance", title: "Order", operations: [{id: save.operation, kind: "save_collection", form: save}]}]}).problems
    .includes("SCREEN_KIND_MISMATCH:sales.order:maintenance!=collection"));
});

// Independent expectations for the derived-write run plan.
//
// The fixtures below are written from the contract vocabulary the reference
// workspace declares (`created`/`duplicate` for create, `cancelled`/`conflict`
// for update), not from the Host's answer, so a run plan that starts accepting
// a word outside that vocabulary fails here instead of rendering it.
//
// The distinction this fixes: a completed write that answered "no" (duplicate,
// conflict) is NOT a failure - the operation ran and the contract carried the
// refusal. A Failure means the operation did not run, or ran with an unknown
// effect. Flattening those would make a caller resend a write that already
// happened.

test("a completed write carries the declared outcome word", () => {
  const plan = planDerivedRun({
    ok: true,
    value: {
      operation: "ledger.create.sales.order",
      binding: "sales.order.register",
      outcome: "created",
      payload: {table: "public.orders"},
    },
  });
  assert.equal(plan.ok, true);
  assert.deepEqual(plan.problems, []);
  assert.equal(plan.ran.completed, true);
  assert.equal(plan.ran.binding, "sales.order.register");
  assert.equal(plan.ran.outcome, "created");
});

test("a business refusal is a completed run, not a failure", () => {
  for (const outcome of ["duplicate", "conflict"]) {
    const plan = planDerivedRun({
      ok: true,
      value: {operation: "ledger.update.sales.order", binding: "sales.order.cancel", outcome},
    });
    assert.equal(plan.ok, true, outcome + " must be a completed run");
    assert.equal(plan.ran.completed, true);
    assert.equal(plan.ran.outcome, outcome);
  }
});

test("the fixture's update word is accepted", () => {
  // sales.order.cancel declares `cancelled`, which is NOT the adapter's default
  // `updated`. A hard-coded vocabulary would reject the real contract here.
  const plan = planDerivedRun({
    ok: true,
    value: {operation: "ledger.update.sales.order", binding: "sales.order.cancel", outcome: "cancelled"},
  });
  assert.equal(plan.ok, true);
  assert.deepEqual(plan.problems, []);
});

test("an outcome that is not a word is reported", () => {
  // A shaped token passes (declared words are the contract's business); only a
  // non-word is reported, because the Host and capabilityinvoke already checked
  // the word against the declaration.
  const plan = planDerivedRun({
    ok: true,
    value: {operation: "ledger.create.sales.order", binding: "sales.order.register", outcome: "not a word"},
  });
  assert.equal(plan.ok, false);
  assert.deepEqual(plan.problems, ["UNKNOWN_RUN_OUTCOME:not a word"]);
});

test("a completed run without its identity is reported", () => {
  const plan = planDerivedRun({ok: true, value: {outcome: "created"}});
  assert.equal(plan.ok, false);
  assert.deepEqual(plan.problems, ["RUN_WITHOUT_OPERATION", "RUN_WITHOUT_BINDING"]);
});

test("a failure keeps its unknown effect visible", () => {
  const plan = planDerivedRun({
    ok: false,
    failure: {
      code: "DERIVED_OPERATION_EXECUTION_FAILED",
      message: "connection lost mid-statement",
      kind: "technical_failure",
      retryable: "lookup_first",
      effectUnknown: true,
    },
  });
  // ok:true means "the answer was understood", NOT "the write succeeded".
  assert.equal(plan.ok, true);
  assert.equal(plan.ran.completed, false);
  assert.equal(plan.ran.code, "DERIVED_OPERATION_EXECUTION_FAILED");
  assert.equal(plan.ran.effectUnknown, true);
});

test("an unbound write names why nothing ran", () => {
  const plan = planDerivedRun({
    ok: false,
    failure: {code: "OPERATION_UNBOUND", message: "no execution binding"},
  });
  assert.equal(plan.ran.code, "OPERATION_UNBOUND");
  // The flag is always a boolean so a reader never has to tell "absent" from
  // "false": a refusal that did not run has a known (empty) effect.
  assert.equal(plan.ran.effectUnknown, false);
});

test("a malformed answer is reported rather than rendered", () => {
  assert.deepEqual(planDerivedRun(null).problems, ["MISSING_RUN_RESPONSE"]);
  assert.deepEqual(planDerivedRun({ok: true}).problems, ["MISSING_RUN_VALUE"]);
  assert.deepEqual(planDerivedRun({ok: false}).problems, ["MISSING_FAILURE_CODE"]);
});

test("declared words the fixtures use pass the shape check", () => {
  // The reference fixtures answer saved and cancelled; a closed list would
  // refuse declared words and grow on every new model name.
  for (const word of ["created", "duplicate", "saved", "cancelled", "conflict"]) {
    assert.equal(isPlausibleOutcomeWord(word), true, word);
  }
});

test("an outcome that is not a word fails the shape check", () => {
  for (const bad of ["", "1created", "has space", "UPPER", null, undefined, 42]) {
    assert.equal(isPlausibleOutcomeWord(bad), false, String(bad));
  }
});

// The binding is what tells a screen whether a write has an executor. Without it
// in the form, the renderer would have to offer a run control for every write
// and let the Host refuse the unbound ones - which reads to a user as "the
// button is broken" rather than "this operation has no executor".
test("the form plan carries the binding so a screen can tell a runnable write", () => {
  const plan = planOperationForm(createForm({binding: "sales.order.register"}));
  assert.equal(plan.ok, true);
  assert.equal(plan.binding, "sales.order.register");
});

test("an unbound write carries no binding", () => {
  const plan = planOperationForm(createForm());
  assert.equal(plan.ok, true);
  assert.equal(plan.binding, "");
});

test("the binding does not change what the form may edit", () => {
  // A binding says who WOULD run the operation; it does not widen the editable
  // scope. The scope rules stay as the contract derived them.
  const bound = planOperationForm(createForm({binding: "sales.order.register"}));
  const unbound = planOperationForm(createForm());
  assert.deepEqual(bound.editFields.map((f) => f.name), unbound.editFields.map((f) => f.name));
});

test("update scope refuses foreign, missing and key identities without local-name fallback", () => {
  const base = {name: "status", attribute: "sales.order.status", control: "text"};
  const plan = field => planOperationForm(createForm({
    kind: "update",
    updateScope: {derived: true, attributes: ["sales.order.status"]},
    fields: [field],
  }));
  assert.equal(plan(base).ok, true);
  for (const field of [{...base, attribute: "other.order.status"}, {...base, attribute: ""}, {...base, key: true}, {...base, role: "detail-digest"}]) {
    assert.ok(plan(field).problems.includes("EDIT_OUTSIDE_SCOPE:status"));
  }
  assert.equal(plan({...base, attribute: "other.order.status", readOnly: true}).ok, true);
});


// attributeFacet is a hand-written attribute contract facet, written from the
// contract vocabulary (not from the Go output). The tests below say what a screen
// may show: the initial value is a suggestion, "not-declared" is not an empty
// value, and the reason codes are copied rather than reworded.
function attributeFacet(overrides = {}) {
  return {
    schemaVersion: "tei.operations.attribute-contract/v0",
    derivation: {state: "not-declared", reasonCode: "no-derivation-declaration"},
    initialValue: {state: "not-declared", value: "", reasonCode: "no-value-clause"},
    required: {required: true, sources: ["attribute"]},
    editable: {editable: true, reasons: [], reasonCodes: []},
    selectionRange: {state: "not-declared", reasonCodes: ["no-value-vocabulary", "no-max-length"]},
    checks: {state: "not-declared", reasonCode: "no-check-rule", rules: []},
    onDelete: {state: "not-declared", reasonCodes: ["no-relation-key"], relations: []},
    ...overrides,
  };
}

test("planOperationForm carries the attribute contract facets without re-deriving them", () => {
  const declared = attributeFacet({
    initialValue: {state: "declared", value: "NEW", reasonCode: ""},
    selectionRange: {state: "declared", values: ["open", "closed"], maxLength: 20, reasonCodes: []},
    checks: {state: "declared", rules: [{id: "sales.order.status_present", kind: "positive", role: "constrains"}]},
    editable: {editable: false, reasons: ["the attribute is declared immutable"], reasonCodes: ["immutable-attribute"]},
    onDelete: {
      state: "declared",
      reasonCodes: [],
      relations: [{relation: "sales.order.lines", target: "sales.order_line", cardinality: "many", onDelete: "restrict", onDeleteState: "declared"}],
    },
    required: {required: false, sources: [], reasonCode: "no-requirement-declaration"},
  });
  const form = createForm({
    fields: [{name: "status", label: "status", type: "sales.order_status", control: "text", required: false, values: ["open", "closed"], attributeContract: declared}],
  });
  const plan = planOperationForm(form);
  assert.equal(plan.ok, true);
  const field = plan.fields[0];
  assert.deepEqual(field.values, ["open", "closed"]);
  assert.equal(field.facet.initialValue.state, "declared");
  assert.equal(field.facet.initialValue.value, "NEW");
  assert.equal(field.initialValueHint, "NEW");
  assert.equal(field.initialValueDisplay, "declared");
  assert.equal(initialValueText(field), "NEW");
  assert.equal(field.maxLength, 20);
  assert.deepEqual(field.checkIds, ["sales.order.status_present"]);
  assert.deepEqual(field.facet.checks.rules.map((rule) => rule.role), ["constrains"]);
  assert.deepEqual(field.editableReasonCodes, ["immutable-attribute"]);
  assert.deepEqual(field.facet.onDelete.relations.map((relation) => relation.relation), ["sales.order.lines"]);
  assert.equal(field.facet.onDelete.relations[0].onDeleteState, "declared");
});

test("an update does not propose a create initial value", () => {
  const declared = attributeFacet({initialValue: {state: "declared", value: "NEW", reasonCode: ""}});
  const form = createForm({
    kind: "update",
    operation: "order_entry.update.sales.order",
    updateScope: {derived: true, attributes: ["sales.order.status"]},
    fields: [{name: "status", label: "status", attribute: "sales.order.status", control: "text", required: true, attributeContract: declared}],
  });
  const plan = planOperationForm(form);
  assert.equal(plan.ok, true);
  assert.equal(plan.fields[0].initialValueHint, "");
  // Not proposing the value is "not applicable to this kind", which is a
  // different answer from "the World declares no value" (#8132 PR3).
  assert.equal(plan.fields[0].initialValueDisplay, "not-applicable-for-kind");
  assert.equal(initialValueText(plan.fields[0]), "適用対象外（初期値は新規作成時のみ）");
  assert.equal(plan.fields[0].facet.initialValue.value, "NEW");
});

// The 初期値 column has five distinct answers. The screen shows which one the
// contract states; it never writes the value into the input, and it does not
// collapse "explicit empty", "not declared", "not applicable to this kind" and
// "no facet" into one blank.
test("the initial-value column keeps the five answers distinct", () => {
  const cases = [
    {
      label: "declared value",
      kind: "create",
      facet: attributeFacet({initialValue: {state: "declared", value: "NEW", reasonCode: ""}}),
      want: "declared",
      text: "NEW",
    },
    {
      label: "explicit empty",
      kind: "create",
      facet: attributeFacet({initialValue: {state: "explicit-empty", value: "", reasonCode: ""}}),
      want: "explicit-empty",
      text: "明示的な空",
    },
    {
      label: "no declaration",
      kind: "create",
      facet: attributeFacet({initialValue: {state: "not-declared", value: "", reasonCode: "no-value-clause"}}),
      want: "not-declared",
      text: "宣言なし",
    },
    {
      label: "not applicable to the kind",
      kind: "read",
      facet: attributeFacet({initialValue: {state: "declared", value: "NEW", reasonCode: ""}}),
      want: "not-applicable-for-kind",
      text: "適用対象外（初期値は新規作成時のみ）",
    },
    {
      label: "no attribute contract",
      kind: "create",
      facet: null,
      want: "no-facet",
      text: "—",
    },
  ];
  for (const testCase of cases) {
    assert.ok(INITIAL_VALUE_DISPLAYS.includes(testCase.want), testCase.want);
    const form = createForm({
      kind: testCase.kind,
      target: "sales.order",
      fields: [{name: "status", label: "status", control: "text", required: true, attributeContract: testCase.facet}],
    });
    const plan = planOperationForm(form);
    assert.equal(plan.ok, true, testCase.label + ": " + plan.problems);
    const field = plan.fields[0];
    assert.equal(field.initialValueDisplay, testCase.want, testCase.label);
    assert.equal(initialValueText(field), testCase.text, testCase.label);
    // The display is not an input value: the hint stays empty for every answer
    // except a declared create value.
    if (testCase.want !== "declared") {
      assert.equal(field.initialValueHint, "", testCase.label + ": the value must not be pre-filled");
    }
  }
});

test("not-declared is kept distinct from an empty initial value", () => {
  const missing = attributeFacet({initialValue: {state: "not-declared", value: "", reasonCode: "no-value-clause"}});
  const empty = attributeFacet({initialValue: {state: "explicit-empty", value: "", reasonCode: ""}});
  const form = createForm({
    fields: [
      {name: "a", label: "a", control: "text", required: true, attributeContract: missing},
      {name: "b", label: "b", control: "text", required: true, attributeContract: empty},
    ],
  });
  const plan = planOperationForm(form);
  assert.equal(plan.ok, true);
  assert.equal(plan.fields[0].facet.initialValue.state, "not-declared");
  assert.equal(plan.fields[1].facet.initialValue.state, "explicit-empty");
});

test("unknown facet states, roles and widths are reported", () => {
  const invalid = attributeFacet({
    initialValue: {state: "mystery", value: "x"},
    checks: {state: "declared", rules: [{id: "r1", kind: "positive", role: "frobnicate"}]},
    selectionRange: {state: "declared", maxLength: 0, reasonCodes: []},
    onDelete: {state: "not-declared", reasonCodes: ["no-relation-key"], relations: [{relation: "rel", onDeleteState: "odd"}]},
  });
  const form = createForm({fields: [{name: "status", control: "text", attributeContract: invalid}]});
  const plan = planOperationForm(form);
  assert.equal(plan.ok, false);
  for (const problem of [
    "FACET_STATE_UNKNOWN:status:initialValue",
    "FACET_CHECK_ROLE_UNKNOWN:status:frobnicate",
    "FACET_MAX_LENGTH_INVALID:status",
    "FACET_STATE_UNKNOWN:status:onDeleteState",
  ]) {
    assert.ok(plan.problems.includes(problem), problem);
  }
});

test("the flat field flags must agree with the facet the screen shows", () => {
  const facet = attributeFacet({
    required: {required: false, sources: []},
    selectionRange: {state: "declared", values: ["open"], reasonCodes: []},
  });
  const form = createForm({
    fields: [{name: "status", control: "text", required: true, values: ["closed"], attributeContract: facet}],
  });
  const plan = planOperationForm(form);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("FACET_VALUES_MISMATCH:status"));
  assert.ok(plan.problems.includes("FACET_REQUIRED_MISMATCH:status"));
});

test("a create flat required flag is the value requirement from the attribute and business-key sources", () => {
  // operation-input asks for the request item (the API required array names
  // every create input); the flat flag says whether the value may be empty.
  const rows = [
    {label: "operation input only", sources: ["operation-input"], facetRequired: true, flat: false, ok: true},
    {label: "attribute required", sources: ["attribute", "operation-input"], facetRequired: true, flat: true, ok: true},
    {label: "business key", sources: ["operation-input", "business-key"], facetRequired: true, flat: true, ok: true},
    {label: "not required at all", sources: [], facetRequired: false, flat: false, ok: true},
    {label: "flat claims a value is required", sources: ["operation-input"], facetRequired: true, flat: true, ok: false,
      problem: "FACET_REQUIRED_MISMATCH:status"},
    {label: "flat hides an attribute requirement", sources: ["attribute"], facetRequired: true, flat: false, ok: false,
      problem: "FACET_REQUIRED_MISMATCH:status"},
    {label: "facet flag disagrees with its own sources", sources: ["operation-input"], facetRequired: false, flat: false, ok: false,
      problem: "FACET_REQUIRED_MISMATCH:status"},
    {label: "source outside the closed set", sources: ["vendor"], facetRequired: true, flat: false, ok: false,
      problem: "UNKNOWN_REQUIRED_SOURCE:status:vendor"},
  ];
  for (const row of rows) {
    const facet = attributeFacet({required: {required: row.facetRequired, sources: row.sources}});
    const form = createForm({
      fields: [{name: "status", attribute: "sales.order.status", control: "text", required: row.flat, attributeContract: facet}],
    });
    const plan = planOperationForm(form);
    assert.equal(plan.ok, row.ok, row.label + ": " + plan.problems);
    if (row.problem) assert.ok(plan.problems.includes(row.problem), row.label + ": " + plan.problems);
  }
});

test("a non-create form still requires the flat required flag to equal the facet flag", () => {
  // The split between presence and value is the create form's rule only.
  const facet = attributeFacet({required: {required: true, sources: ["operation-input"]}});
  const form = createForm({
    kind: "update",
    operation: "order_entry.update.sales.order",
    updateScope: {derived: true, attributes: ["sales.order.status"]},
    fields: [{name: "status", attribute: "sales.order.status", control: "text", required: false, attributeContract: facet}],
  });
  const plan = planOperationForm(form);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("FACET_REQUIRED_MISMATCH:status"), plan.problems);
});

test("the application screen plan carries the create required mismatch from its placed form", () => {
  const facet = attributeFacet({required: {required: true, sources: ["operation-input"]}});
  const form = createForm({
    fields: [{name: "status", attribute: "sales.order.status", control: "text", required: true, attributeContract: facet}],
  });
  const screen = {
    effect: "read-only", application: "app",
    authorityLimits: ["screen-is-composed-from-operation-forms-only", "screen-is-not-execution-authority", "placement-does-not-create-an-operation"],
    screens: [{target: "sales.order", kind: "maintenance", title: "Order", operations: [
      {id: form.operation, kind: "create", form},
    ]}],
    navigation: [], unplaced: [],
  };
  const plan = planApplicationScreen(screen);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes(form.operation + ":FACET_REQUIRED_MISMATCH:status"), plan.problems);
});

test("a synthetic field without an attribute facet keeps its flat required flag", () => {
  // detail_digest has no attribute identity; the create split must not demand
  // a facet for it or weaken the existing required check.
  const form = createForm({fields: [{name: "detail_digest", control: "text", required: true, readOnly: true, role: "detail-digest"}]});
  const plan = planOperationForm(form);
  assert.equal(plan.ok, true, plan.problems);
  assert.equal(plan.readOnlyFields[0].required, true);
});

test("surface plan carries declared replacements and conflicts", () => {
  // Written from the operation-surface rule v3 vocabulary: a browse/record
  // declaration replaces the derived list/read, a command without an effect is
  // listed as a declared "command" with human-gated autonomy, and two
  // declarations competing for one operation are reported as conflicts.
  const plan = planOperationSurface(surface({
    operations: [
      {
        id: "order_entry.list.sales.order",
        kind: "list",
        target: "sales.order",
        origin: "overridden",
        overriddenBy: "order_entry.recent_orders",
        autonomy: "unattended",
        basis: "sha256:list",
      },
      {
        id: "order_entry.submit_order",
        kind: "command",
        target: "sales.order.submit",
        origin: "declared",
        autonomy: "human-gated",
        basis: "declared:order_entry.submit_order",
      },
    ],
    conflicts: [
      {
        application: "order_entry",
        target: "sales.order_line",
        kind: "list",
        detail: "patterns order_entry.order_lines and order_entry.order_lines_from_day both claim this operation",
      },
    ],
    summary: {
      operations: 2,
      derived: 0,
      declared: 1,
      overridden: 1,
      unattended: 1,
      gaps: 0,
      conflicts: 1,
    },
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.conflicts.map((conflict) => conflict.kind), ["list"]);
  assert.equal(plan.targets[0].operations[0].overriddenBy, "order_entry.recent_orders");
  assert.equal(plan.summary.overridden, 1);
  assert.equal(plan.summary.declared, 1);
  assert.equal(plan.summary.conflicts, 1);
});

test("surface plan reports a summary conflict count that disagrees with the list", () => {
  const plan = planOperationSurface(surface({
    conflicts: [{application: "order_entry", target: "sales.order", kind: "list", detail: "two declarations"}],
    summary: {operations: 3, derived: 3, declared: 0, unattended: 2, gaps: 0, conflicts: 0},
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("SUMMARY_CONFLICT_COUNT"), plan.problems);
});

test("surface plan refuses an origin outside the closed vocabulary and an overridden operation without its declaration", () => {
  const unknown = planOperationSurface(surface({
    operations: [{id: "order_entry.list.sales.order", kind: "list", target: "sales.order", origin: "guessed", autonomy: "unattended"}],
    summary: {operations: 1, derived: 0, declared: 0, unattended: 1, gaps: 0},
  }));
  assert.ok(unknown.problems.includes("UNKNOWN_ORIGIN:order_entry.list.sales.order:guessed"), unknown.problems);

  const unnamed = planOperationSurface(surface({
    operations: [{id: "order_entry.list.sales.order", kind: "list", target: "sales.order", origin: "overridden", autonomy: "unattended"}],
    summary: {operations: 1, derived: 0, declared: 0, unattended: 1, gaps: 0},
  }));
  assert.ok(unnamed.problems.includes("OVERRIDDEN_WITHOUT_DECLARATION:order_entry.list.sales.order"), unnamed.problems);
});
