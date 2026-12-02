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
  OPERATION_KINDS,
  SCREEN_KINDS,
  SCREEN_ORDER,
  TRANSITION_KINDS,
  WRITE_KINDS,
  describeField,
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
      {name: "ordered_at", label: "orderedAt", type: "std.datetime", control: "datetime-local", required: true},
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
  assert.deepEqual([...CONTROL_KINDS], ["text", "number", "date", "datetime-local", "time", "checkbox", "detail-set"]);
  assert.deepEqual([...FIELD_ROLES], ["detail-set", "detail-digest"]);
  assert.deepEqual([...AUTONOMY_CLASSES], ["unattended", "attended"]);
  assert.ok(OPERATION_KINDS.includes("save_collection"));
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
    ordered_at: "datetime-local",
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
      {name: "status", label: "status", control: "text"},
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
      {name: "order_id", label: "orderId", control: "text", required: true, key: true},
      {name: "lines", label: "明細", control: "detail-set", role: "detail-set", required: true},
      {name: "detail_digest", label: "明細ダイジェスト", control: "text", required: true, readOnly: true, role: "detail-digest"},
    ],
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.detailFields.map((field) => field.name), ["lines"]);
  assert.equal(plan.detailFields[0].required, true);
  assert.deepEqual(plan.readOnlyFields.map((field) => field.name), ["detail_digest"]);
  assert.deepEqual(plan.editFields.map((field) => field.name), ["order_id"]);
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


// ---- application screen plan ----

function screenFixture(overrides = {}) {
  const listForm = createForm({kind: "list", operation: "app.list.sales.order", fields: []});
  const readForm = createForm({kind: "read", operation: "app.read.sales.order", fields: [{name: "order_id", label: "orderId", control: "text", required: true, readOnly: true, key: true}]});
  const newForm = createForm({kind: "create", operation: "app.create.sales.order"});
  return {
    schemaVersion: "tei.operations.application-screen/v0",
    effect: "read-only",
    application: "app",
    screens: [{
      target: "sales.order",
      title: "Order",
      kind: "maintenance",
      operations: [
        {id: "app.list.sales.order", kind: "list", form: listForm},
        {id: "app.read.sales.order", kind: "read", form: readForm},
        {id: "app.create.sales.order", kind: "create", form: newForm},
      ],
    }],
    navigation: [
      {from: "app.list.sales.order", to: "app.read.sales.order", kind: "list-to-record", label: "Orderを一つ開く"},
    ],
    unplaced: [],
    authorityLimits: [
      "screen-is-composed-from-operation-forms-only",
      "screen-is-not-execution-authority",
      "placement-does-not-create-an-operation",
    ],
    ...overrides,
  };
}

test("screen vocabularies are the ones the Go composition emits", () => {
  assert.deepEqual([...SCREEN_KINDS], ["maintenance", "collection", "read-only", "record"]);
  assert.deepEqual([...TRANSITION_KINDS], ["list-to-record", "record-to-collection"]);
  assert.deepEqual([...SCREEN_ORDER], ["list", "read", "create", "update", "save_collection"]);
});

test("screen plan groups placed operations by target and keeps the navigation", () => {
  const plan = planApplicationScreen(screenFixture());
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.problems, []);
  assert.equal(plan.application, "app");
  assert.equal(plan.effect, "read-only");
  assert.deepEqual(plan.screens.map(entry => entry.target), ["sales.order"]);
  const [group] = plan.screens;
  assert.equal(group.title, "Order");
  assert.equal(group.kind, "maintenance");
  assert.deepEqual(group.operations.map(operation => operation.kind), ["list", "read", "create"]);
  // Each placed operation carries its already-planned form, so the renderer
  // needs no second request to show its fields.
  assert.ok(group.operations.every(operation => operation.form && operation.form.ok));
  assert.deepEqual(group.writeOperations.map(operation => operation.kind), ["create"]);
  assert.equal(group.hasRead, true);
  assert.deepEqual(plan.navigation, [{from: "app.list.sales.order", to: "app.read.sales.order", kind: "list-to-record", label: "Orderを一つ開く"}]);
});

test("screen plan refuses a transition to an operation nothing places", () => {
  const plan = planApplicationScreen(screenFixture({
    navigation: [{from: "app.list.sales.order", to: "app.read.sales.customer", kind: "list-to-record", label: "dead"}],
  }));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("TRANSITION_TO_UNPLACED:app.read.sales.customer"), plan.problems);
});

test("screen plan refuses a screen kind that disagrees with its operations", () => {
  // A screen labelled read-only that carries a create would tell a reader no
  // write exists here.
  const fixture = screenFixture();
  fixture.screens[0].kind = "read-only";
  const plan = planApplicationScreen(fixture);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("SCREEN_KIND_MISMATCH:sales.order:read-only!==maintenance"), plan.problems);
});

test("screen plan refuses an operation kind the fixed order does not place", () => {
  const fixture = screenFixture();
  fixture.screens[0].operations.push({id: "app.purge.sales.order", kind: "purge", form: createForm({kind: "create"})});
  const plan = planApplicationScreen(fixture);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("OPERATION_KIND_NOT_IN_SCREEN_ORDER:app.purge.sales.order:purge"), plan.problems);
});

test("screen plan refuses a vertical order the composition does not state", () => {
  const fixture = screenFixture();
  fixture.screens[0].operations.reverse();
  const plan = planApplicationScreen(fixture);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.some(problem => problem.startsWith("SCREEN_ORDER_VIOLATED:")), plan.problems);
});

test("screen plan refuses an operation placed on two screens", () => {
  const fixture = screenFixture();
  fixture.screens.push({
    target: "sales.order_line",
    title: "OrderLine",
    kind: "record",
    operations: [{id: "app.read.sales.order", kind: "read", form: createForm({kind: "read"})}],
  });
  const plan = planApplicationScreen(fixture);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("OPERATION_PLACED_TWICE:app.read.sales.order"), plan.problems);
});

test("screen plan carries an unplaced operation with its stated reason", () => {
  const plan = planApplicationScreen(screenFixture({
    unplaced: [{operation: "app.save_collection.sales.order", kind: "save_collection", reason: "the screen order does not place this operation kind"}],
  }));
  assert.equal(plan.ok, true, plan.problems);
  assert.deepEqual(plan.unplaced.map(entry => entry.operation), ["app.save_collection.sales.order"]);
  const noReason = planApplicationScreen(screenFixture({
    unplaced: [{operation: "app.x.sales.order", kind: "list", reason: ""}],
  }));
  assert.ok(noReason.problems.includes("UNPLACED_WITHOUT_REASON:app.x.sales.order"), noReason.problems);
});

test("screen plan propagates a form problem instead of rendering a broken operation", () => {
  const fixture = screenFixture();
  fixture.screens[0].operations[2].form = createForm({effect: "update:sales.order"});
  const plan = planApplicationScreen(fixture);
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("FORM:app.create.sales.order:FORM_CLAIMS_EFFECT"), plan.problems);
});

test("screen plan refuses a projection that does not state it is not authority", () => {
  const plan = planApplicationScreen(screenFixture({authorityLimits: []}));
  assert.equal(plan.ok, false);
  assert.ok(plan.problems.includes("MISSING_AUTHORITY_LIMIT"), plan.problems);
});

test("screen plan answers an absent screen with a named problem", () => {
  const plan = planApplicationScreen(null);
  assert.equal(plan.ok, false);
  assert.deepEqual(plan.problems, ["MISSING_SCREEN"]);
  assert.deepEqual(plan.screens, []);
});
