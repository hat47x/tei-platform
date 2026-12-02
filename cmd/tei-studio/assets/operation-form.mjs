// Derive a screen plan from the operation surface and the per-operation form.
//
// The two projections come from the Go derivation (`tei operations`,
// `tei operation-form`): a field carries a control kind, a required flag, a
// business-key flag, a role, and the declared choice values. This module does
// not decide any of those. It maps what the contract declares onto a rendering
// plan, and it reports a contract it cannot map instead of guessing a widget.
//
// Keeping the mapping here (rather than inline in main.js) is what makes the
// mapping testable without a DOM, and what lets the closed vocabularies below be
// pinned by a test on both sides.
//
// The plan is display only. Nothing here authorizes an operation: the surface's
// autonomy class is not a runtime grant, and a form is not an execution
// authority.

// CONTROL_KINDS is the closed set of control kinds the Go derivation emits
// (`controlFor` plus the detail-set role). A value outside it is reported,
// because a screen that guesses a widget for an unknown kind would show a
// control the contract never described.
export const CONTROL_KINDS = Object.freeze([
  "text",
  "number",
  "date",
  "datetime-local",
  "time",
  "checkbox",
  "detail-set",
]);

// FIELD_ROLES is the closed set of non-plain roles a field can carry.
export const FIELD_ROLES = Object.freeze(["detail-set", "detail-digest"]);

// OPERATION_KINDS is the closed set of derived operation kinds.
//
// It is exactly what `internal/operations` builds an operation ID for:
// operationID(app.ID, "<kind>", ...). "delete" is deliberately absent: the
// derivation emits a `retire` GAP for a lifecycle-declaring Data, not a delete
// operation, and listing a kind nothing produces would make this list a claim
// rather than a contract. A test reads both sources and fails if they disagree.
export const OPERATION_KINDS = Object.freeze([
  "list",
  "read",
  "create",
  "update",
  "save_collection",
]);

// AUTONOMY_CLASSES is the closed set the surface reports. "unattended" is a
// classification of a derived operation, never a permission to run it.
export const AUTONOMY_CLASSES = Object.freeze(["unattended", "attended"]);

// WRITE_KINDS are the operation kinds that declare an effect. A derived
// operation of one of these kinds must never be classified unattended.
export const WRITE_KINDS = Object.freeze(["create", "update", "save_collection"]);

const FORM_AUTHORITY_LIMIT = "form-is-not-execution-authority";
const SURFACE_AUTHORITY_LIMIT = "operation-surface-is-not-execution-authority";

// OPERATION_CALLS is the Wails method name for each operation-surface entrance.
//
// These two names are kept out of client.mjs on purpose: that file is part of a
// byte-pinned Studio source closure (tools/reference-studio-static-composition),
// and editing it would invalidate an exact-source qualification that has nothing
// to do with this panel. main.js binds the same {ok,value}/{ok:false,failure}
// envelope check client.mjs performs, against these names.
export const OPERATION_CALLS = Object.freeze({
  surface: "main.StudioBridge.ViewOperationSurface",
  form: "main.StudioBridge.ViewOperationForm",
  screen: "main.StudioBridge.ViewApplicationScreen",
});

function valueOf(value) {
  return value === null || value === undefined ? "" : String(value);
}

function strings(values) {
  return Array.isArray(values) ? values.map(valueOf) : [];
}

function isWriteKind(kind) {
  return WRITE_KINDS.includes(kind);
}

// planOperationSurface groups the derived operations by their target so a reader
// can see what one Data offers before choosing an operation. A gap keeps the
// reason the derivation stated; the plan never fills one in.
export function planOperationSurface(surface) {
  const problems = [];
  if (!surface || typeof surface !== "object") {
    return {ok: false, problems: ["MISSING_SURFACE"], targets: [], gaps: [], summary: null, limits: []};
  }
  const operations = Array.isArray(surface.operations) ? surface.operations : [];
  const gaps = Array.isArray(surface.gaps) ? surface.gaps : [];

  const byTarget = new Map();
  const seen = new Set();
  for (const operation of operations) {
    if (!operation || typeof operation !== "object") {
      problems.push("INVALID_OPERATION");
      continue;
    }
    const id = valueOf(operation.id);
    const kind = valueOf(operation.kind);
    const target = valueOf(operation.target);
    const autonomy = valueOf(operation.autonomy);
    if (!id) {
      problems.push("OPERATION_WITHOUT_ID");
      continue;
    }
    if (seen.has(id)) {
      problems.push(`DUPLICATE_OPERATION:${id}`);
      continue;
    }
    seen.add(id);
    if (!OPERATION_KINDS.includes(kind)) problems.push(`UNKNOWN_OPERATION_KIND:${id}:${kind}`);
    if (!AUTONOMY_CLASSES.includes(autonomy)) problems.push(`UNKNOWN_AUTONOMY:${id}:${autonomy}`);
    // The invariant that makes the autonomy class readable: a kind that declares
    // an effect cannot be reported as running without a person.
    if (isWriteKind(kind) && autonomy === "unattended") {
      problems.push(`UNATTENDED_WRITE:${id}`);
    }
    const effects = strings(operation.effects);
    if (isWriteKind(kind) && effects.length === 0) {
      problems.push(`WRITE_WITHOUT_EFFECT:${id}`);
    }
    if (!byTarget.has(target)) byTarget.set(target, []);
    byTarget.get(target).push({
      id,
      kind,
      target,
      origin: valueOf(operation.origin),
      autonomy,
      effects,
      inputs: strings(operation.inputs),
      preconditions: strings(operation.preconditions),
      binding: valueOf(operation.binding),
      period: valueOf(operation.period),
      basis: valueOf(operation.basis),
    });
  }

  const targets = Array.from(byTarget.keys()).sort().map((target) => {
    const rows = byTarget.get(target).slice().sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
    return {target, operations: rows};
  });

  const plannedGaps = gaps
    .filter((gap) => gap && typeof gap === "object")
    .map((gap) => ({
      target: valueOf(gap.target),
      kind: valueOf(gap.kind),
      reason: valueOf(gap.reason),
      detail: valueOf(gap.detail),
    }));
  for (const gap of plannedGaps) {
    if (!gap.reason) problems.push(`GAP_WITHOUT_REASON:${gap.target}:${gap.kind}`);
  }

  // The summary is a count the surface publishes. Recomputing it here is what
  // catches a summary that disagrees with the list a screen actually shows.
  const summary = surface.summary && typeof surface.summary === "object" ? surface.summary : null;
  if (summary) {
    const derived = operations.filter((operation) => operation && operation.origin === "derived").length;
    const unattended = operations.filter((operation) => operation && operation.autonomy === "unattended").length;
    if (summary.operations !== operations.length) problems.push("SUMMARY_OPERATION_COUNT");
    if (summary.derived !== derived) problems.push("SUMMARY_DERIVED_COUNT");
    if (summary.unattended !== unattended) problems.push("SUMMARY_UNATTENDED_COUNT");
    if (summary.gaps !== gaps.length) problems.push("SUMMARY_GAP_COUNT");
  }

  const limits = strings(surface.authorityLimits);
  if (!limits.includes(SURFACE_AUTHORITY_LIMIT)) problems.push("MISSING_AUTHORITY_LIMIT");

  return {
    ok: problems.length === 0,
    problems,
    effect: valueOf(surface.effect),
    application: valueOf(surface.application),
    targets,
    gaps: plannedGaps,
    summary: summary
      ? {
          operations: summary.operations,
          derived: summary.derived,
          declared: summary.declared,
          unattended: summary.unattended,
          gaps: summary.gaps,
        }
      : null,
    limits,
  };
}

// planOperationForm turns one derived form into the fields a screen renders.
// Every field comes from the contract; the plan adds only the grouping a reader
// needs (the business key, the editable fields, the detail set, the read-only
// fields) and never a field the contract does not carry.
export function planOperationForm(form) {
  const problems = [];
  if (!form || typeof form !== "object") {
    return {ok: false, problems: ["MISSING_FORM"], fields: [], actions: [], rules: [], limits: []};
  }
  if (valueOf(form.effect) !== "read-only") {
    // A form that claims an effect would read as an execution authority.
    problems.push("FORM_CLAIMS_EFFECT");
  }
  const kind = valueOf(form.kind);
  if (kind && !OPERATION_KINDS.includes(kind)) problems.push(`UNKNOWN_OPERATION_KIND:${kind}`);

  const updateScope = form.updateScope && typeof form.updateScope === "object" ? form.updateScope : null;
  const scopeDerived = Boolean(updateScope && updateScope.derived === true);

  const fields = [];
  const names = new Set();
  for (const raw of Array.isArray(form.fields) ? form.fields : []) {
    if (!raw || typeof raw !== "object") {
      problems.push("INVALID_FIELD");
      continue;
    }
    const name = valueOf(raw.name);
    if (!name) {
      problems.push("FIELD_WITHOUT_NAME");
      continue;
    }
    if (names.has(name)) {
      problems.push(`DUPLICATE_FIELD:${name}`);
      continue;
    }
    names.add(name);
    const control = valueOf(raw.control);
    if (!CONTROL_KINDS.includes(control)) problems.push(`UNKNOWN_CONTROL:${name}:${control}`);
    const role = valueOf(raw.role);
    if (role && !FIELD_ROLES.includes(role)) problems.push(`UNKNOWN_ROLE:${name}:${role}`);
    // A detail set is a set of rows. Rendering it as a scalar control would
    // present one value for many rows.
    if (role === "detail-set" && control !== "detail-set") problems.push(`DETAIL_SET_AS_SCALAR:${name}`);
    const values = strings(raw.values);
    const required = raw.required === true;
    const readOnly = raw.readOnly === true;
    const key = raw.key === true;
    if (values.length > 0 && control === "checkbox") problems.push(`CHOICE_ON_BOOLEAN:${name}`);
    // Required applies to the entire detail set, not to a scalar widget.
    fields.push({
      name,
      label: valueOf(raw.label) || name,
      type: valueOf(raw.type),
      control,
      role,
      required,
      readOnly,
      key,
      values,
    });
  }

  // An update whose writable scope the contract did not derive must show every
  // field read-only. Offering an edit the contract does not scope is the failure
  // this check exists for.
  if (kind === "update" && !scopeDerived) {
    for (const field of fields) {
      if (!field.readOnly) problems.push(`EDIT_SCOPE_NOT_DERIVED:${field.name}`);
    }
  }

  const limits = strings(form.authorityLimits);
  if (!limits.includes(FORM_AUTHORITY_LIMIT)) problems.push("MISSING_AUTHORITY_LIMIT");

  const actions = (Array.isArray(form.actions) ? form.actions : [])
    .filter((action) => action && typeof action === "object")
    .map((action) => ({
      outcome: valueOf(action.outcome),
      payload: valueOf(action.payload),
      message: valueOf(action.message) || valueOf(action.outcome),
    }));
  const rules = (Array.isArray(form.messages) ? form.messages : [])
    .filter((message) => message && typeof message === "object")
    .map((message) => ({
      rule: valueOf(message.rule),
      kind: valueOf(message.kind),
      message: valueOf(message.message) || valueOf(message.rule),
    }));

  return {
    ok: problems.length === 0,
    problems,
    operation: valueOf(form.operation),
    title: valueOf(form.title) || valueOf(form.operation),
    kind,
    target: valueOf(form.target),
    effect: valueOf(form.effect),
    businessKey: strings(form.businessKey),
    scopeDerived,
    scopeAttributes: scopeDerived ? strings(updateScope.attributes) : [],
    fields,
    keyFields: fields.filter((field) => field.key),
    detailFields: fields.filter((field) => field.role === "detail-set"),
    editFields: fields.filter((field) => !field.readOnly && field.role !== "detail-set"),
    readOnlyFields: fields.filter((field) => field.readOnly),
    actions,
    rules,
    limits,
  };
}

// describeField is the one-line description a screen shows next to a control, so
// the reader sees the declared type and the flags instead of inferring them from
// the widget alone.
export function describeField(field) {
  const parts = [];
  if (field.type) parts.push(field.type);
  parts.push(field.control);
  if (field.key) parts.push("業務キー");
  if (field.required) parts.push("必須");
  if (field.readOnly) parts.push("参照のみ");
  if (field.role === "detail-set") parts.push("明細集合");
  return parts.join(" / ");
}

// SCREEN_KINDS is the closed set of screen shapes the composition reports.
// maintenance has writable operations, collection has a detail-set save,
// read-only has only a list, record has neither.
export const SCREEN_KINDS = Object.freeze(["maintenance", "collection", "read-only", "record"]);

// TRANSITION_KINDS is the closed set of moves the composition offers.
export const TRANSITION_KINDS = Object.freeze(["list-to-record", "record-to-collection"]);

// SCREEN_ORDER is the vertical order operations take on one screen. An operation
// whose kind is not here must be reported as unplaced, not dropped.
export const SCREEN_ORDER = Object.freeze(["list", "read", "create", "update", "save_collection"]);

const SCREEN_AUTHORITY_LIMIT = "screen-is-not-execution-authority";

// planApplicationScreen turns the composed application screen into what a
// renderer needs: one group per target Data, the operations in vertical order,
// and the transitions between them.
//
// The composition already placed the operations; this function does not reorder
// or re-place them. What it adds is the checks a renderer would otherwise have
// to make for itself: an operation kind outside SCREEN_ORDER, a transition that
// names an operation no screen carries, and a screen whose kind disagrees with
// the operations it holds.
export function planApplicationScreen(screen) {
  const problems = [];
  if (!screen || typeof screen !== "object") {
    return {ok: false, problems: ["MISSING_SCREEN"], screens: [], navigation: [], unplaced: [], limits: []};
  }
  if (valueOf(screen.effect) !== "read-only") problems.push("SCREEN_CLAIMS_EFFECT");
  if (!valueOf(screen.application)) problems.push("MISSING_APPLICATION");

  const screens = [];
  const placed = new Map();
  for (const raw of Array.isArray(screen.screens) ? screen.screens : []) {
    if (!raw || typeof raw !== "object") {
      problems.push("INVALID_SCREEN");
      continue;
    }
    const target = valueOf(raw.target);
    if (!target) {
      problems.push("SCREEN_WITHOUT_TARGET");
      continue;
    }
    const kind = valueOf(raw.kind);
    if (!SCREEN_KINDS.includes(kind)) problems.push(`UNKNOWN_SCREEN_KIND:${target}:${kind}`);
    const operations = [];
    let previousRank = -1;
    for (const rawOperation of Array.isArray(raw.operations) ? raw.operations : []) {
      if (!rawOperation || typeof rawOperation !== "object") {
        problems.push(`INVALID_SCREEN_OPERATION:${target}`);
        continue;
      }
      const id = valueOf(rawOperation.id);
      const operationKind = valueOf(rawOperation.kind);
      if (!id) {
        problems.push(`SCREEN_OPERATION_WITHOUT_ID:${target}`);
        continue;
      }
      if (placed.has(id)) problems.push(`OPERATION_PLACED_TWICE:${id}`);
      placed.set(id, target);
      const rank = SCREEN_ORDER.indexOf(operationKind);
      if (rank < 0) {
        problems.push(`OPERATION_KIND_NOT_IN_SCREEN_ORDER:${id}:${operationKind}`);
      } else if (rank < previousRank) {
        // The composition promises a fixed vertical order; a screen that breaks
        // it would render operations in an order nothing states.
        problems.push(`SCREEN_ORDER_VIOLATED:${target}:${operationKind}`);
      } else {
        previousRank = rank;
      }
      // Every placed operation carries its own form, so the renderer needs no
      // second request to show the fields of the operation it places.
      const form = rawOperation.form;
      const plannedForm = form && typeof form === "object" ? planOperationForm(form) : null;
      if (plannedForm && !plannedForm.ok) {
        for (const problem of plannedForm.problems) problems.push(`FORM:${id}:${problem}`);
      }
      operations.push({
        id,
        kind: operationKind,
        binding: valueOf(rawOperation.binding),
        form: plannedForm,
      });
    }
    // The screen kind must agree with the operations actually placed. A screen
    // labelled read-only that carries a create would tell a reader no write
    // exists here.
    const expected = expectedScreenKind(operations.map((operation) => operation.kind));
    if (kind && expected && kind !== expected) {
      problems.push(`SCREEN_KIND_MISMATCH:${target}:${kind}!==${expected}`);
    }
    screens.push({
      target,
      title: valueOf(raw.title) || target,
      kind,
      operations,
      hasRead: operations.some((operation) => operation.kind === "read"),
      writeOperations: operations.filter((operation) => WRITE_KINDS.includes(operation.kind)),
    });
  }

  const navigation = [];
  for (const raw of Array.isArray(screen.navigation) ? screen.navigation : []) {
    if (!raw || typeof raw !== "object") {
      problems.push("INVALID_TRANSITION");
      continue;
    }
    const from = valueOf(raw.from);
    const to = valueOf(raw.to);
    const kind = valueOf(raw.kind);
    if (!TRANSITION_KINDS.includes(kind)) {
      problems.push(`UNKNOWN_TRANSITION_KIND:${kind}`);
      continue;
    }
    // A transition to an operation nothing places is a dead link on a screen.
    if (!placed.has(from)) problems.push(`TRANSITION_FROM_UNPLACED:${from}`);
    if (!placed.has(to)) problems.push(`TRANSITION_TO_UNPLACED:${to}`);
    navigation.push({from, to, kind, label: valueOf(raw.label)});
  }

  const unplaced = [];
  for (const raw of Array.isArray(screen.unplaced) ? screen.unplaced : []) {
    if (!raw || typeof raw !== "object") {
      problems.push("INVALID_UNPLACED");
      continue;
    }
    const reason = valueOf(raw.reason);
    if (!reason) problems.push(`UNPLACED_WITHOUT_REASON:${valueOf(raw.operation)}`);
    unplaced.push({operation: valueOf(raw.operation), kind: valueOf(raw.kind), reason});
  }

  const limits = strings(screen.authorityLimits);
  if (!limits.includes(SCREEN_AUTHORITY_LIMIT)) problems.push("MISSING_AUTHORITY_LIMIT");

  return {
    ok: problems.length === 0,
    problems,
    application: valueOf(screen.application),
    effect: valueOf(screen.effect),
    screens,
    navigation,
    unplaced,
    limits,
  };
}

// expectedScreenKind recomputes the composition's own rule from the operations a
// screen holds, so a stale label is detected instead of shown.
function expectedScreenKind(kinds) {
  if (kinds.includes("save_collection")) return "collection";
  if (kinds.some((kind) => WRITE_KINDS.includes(kind))) return "maintenance";
  if (kinds.includes("list")) return "read-only";
  return "record";
}
