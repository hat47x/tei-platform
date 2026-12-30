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
  "time",
  "checkbox",
  "detail-set",
]);

// FIELD_ROLES is the closed set of non-plain roles a field can carry.
export const FIELD_ROLES = Object.freeze(["detail-set", "detail-digest"]);

// REQUIRED_SOURCES is the closed set of reasons the attribute contract gives
// for a required attribute. "operation-input" asks for the request item (the
// API required array names every create input); "attribute" and "business-key"
// ask for a value that cannot be empty. A source outside this set is reported
// instead of silently counting as one of the two.
export const REQUIRED_SOURCES = Object.freeze(["attribute", "operation-input", "business-key"]);
const REQUIRED_SOURCE_SET = new Set(REQUIRED_SOURCES);

// FACET_STATES is the closed set of attribute-contract states the Go derivation
// emits. "not-declared" means no declaration exists; it is never "forbidden" and
// must not be rendered as an empty value or a false flag.
export const FACET_STATES = Object.freeze(["declared", "explicit-empty", "not-declared"]);

// CHECK_ROLES is the closed set of roles an attribute check can carry: the rule
// constrains the attribute's own value, or reads the attribute as its second
// subject.
export const CHECK_ROLES = Object.freeze(["constrains", "reads"]);

// OPERATION_KINDS is the closed set of derived operation kinds.
//
// It is exactly what `internal/operations` builds an operation ID for:
// operationID(app.ID, "<kind>", ...). "delete" is deliberately absent: the
// derivation emits a `retire` GAP for a lifecycle-declaring Data, not a delete
// operation, and listing a kind nothing produces would make this list a claim
// rather than a contract. A test reads both sources and fails if they disagree.
// "command" is the declared-rule vocabulary (surface rule v2, W3): a declared
// command with an unresolved effect is carried as a kind=command declared
// operation, never as a write the panel offers to run. Listing a kind nothing
// produces would make this list a claim rather than a contract. A test reads
// both sources and fails if they disagree.
export const OPERATION_KINDS = Object.freeze([
  "list",
  "read",
  "create",
  "update",
  "save_collection",
  "command",
]);

// AUTONOMY_CLASSES is the closed set the surface reports. "unattended" is a
// classification of a derived operation, never a permission to run it.
// "human-gated" is the class of an operation whose effects this rule does not
// read (interaction hooks or commands): a person decides, and the unread
// effects are reported as gaps.
export const AUTONOMY_CLASSES = Object.freeze(["unattended", "attended", "human-gated"]);

// ORIGINS is the closed set of operation origins the surface reports. A screen
// that showed an origin outside it would invent a third state beside a derived
// operation, a declaration and a declared replacement.
export const ORIGINS = Object.freeze(["derived", "declared", "overridden"]);

const ORIGIN_SET = new Set(ORIGINS);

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
  // The write entrance. It takes an operation the surface already showed, so a
  // screen cannot name a capability it never displayed. A host that composes no
  // write service answers EXECUTION_UNSERVICEABLE, which the panel shows as the
  // state it is rather than as a failure the caller could retry.
  execute: "main.StudioBridge.ExecuteDerivedOperation",
  // The digest READ half: the screen asks it for the digest of the detail set
  // the caller is looking at, and states that same digest back when saving.
  digest: "main.StudioBridge.StoredDerivedDigest",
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

function isFacetState(value) {
  return FACET_STATES.includes(valueOf(value));
}

// The five things a screen may say about a field's declared initial value
// (#8132 PR3). They are distinct answers, not formatting: a declared value, an
// explicitly empty value, no declaration, a kind that takes no initial value
// (only a new record does), and a field with no attribute contract at all.
// The screen shows one of them and never writes the value into the input.
export const INITIAL_VALUE_DISPLAYS = [
  "declared",
  "explicit-empty",
  "not-declared",
  "not-applicable-for-kind",
  "no-facet",
];

function initialValueDisplayFor(kind, facet) {
  if (!facet) return "no-facet";
  // An initial value is a suggestion for a NEW record, so kinds other than
  // create do not show it. This is "not applicable", not "not declared": the
  // World may well declare the value; the operation simply does not use it.
  if (kind !== "create") return "not-applicable-for-kind";
  switch (facet.initialValue.state) {
    case "declared":
      return "declared";
    case "explicit-empty":
      return "explicit-empty";
    case "not-declared":
      return "not-declared";
    default:
      // The facet validation already reports an unknown state; the screen says
      // that it cannot read it instead of choosing one of the five answers.
      return "unknown-state";
  }
}

// initialValueText is the one wording table for the five answers above, so the
// DOM and any other consumer cannot label the same state differently.
export function initialValueText(field) {
  switch (field.initialValueDisplay) {
    case "declared":
      return field.initialValueHint;
    case "explicit-empty":
      return "明示的な空";
    case "not-declared":
      return "宣言なし";
    case "not-applicable-for-kind":
      return "適用対象外（初期値は新規作成時のみ）";
    case "no-facet":
      return "—";
    default:
      return "状態不明";
  }
}

// facetReasonCodes reads a facet's reason codes (one code or a list) as strings.
// The module does not keep a second copy of the closed code set: the Go side and
// its design table own that vocabulary, and a screen that hardcoded it here would
// make the two vocabularies drift.
function facetReasonCodes(value) {
  if (Array.isArray(value)) return value.map(valueOf).filter((code) => code.length > 0);
  const code = valueOf(value);
  return code ? [code] : [];
}

// fieldFacet validates one field's attribute contract and returns the parts a
// screen may show, or problems. It copies the contract's values; every state,
// reason code, limit and rule below is read from the facet, not recomputed.
function fieldFacet(raw, name, problems) {
  const facet = raw.attributeContract;
  if (facet === null || facet === undefined) return null;
  if (typeof facet !== "object" || Array.isArray(facet)) {
    problems.push(`INVALID_ATTRIBUTE_CONTRACT:${name}`);
    return null;
  }
  const initialValue = facet.initialValue && typeof facet.initialValue === "object" ? facet.initialValue : null;
  if (!initialValue || !isFacetState(initialValue.state)) {
    problems.push(`FACET_STATE_UNKNOWN:${name}:initialValue`);
  }
  const selectionRange = facet.selectionRange && typeof facet.selectionRange === "object" ? facet.selectionRange : null;
  if (!selectionRange || !isFacetState(selectionRange.state)) {
    problems.push(`FACET_STATE_UNKNOWN:${name}:selectionRange`);
  }
  const checks = facet.checks && typeof facet.checks === "object" ? facet.checks : null;
  if (!checks || !isFacetState(checks.state)) {
    problems.push(`FACET_STATE_UNKNOWN:${name}:checks`);
  }
  const onDelete = facet.onDelete && typeof facet.onDelete === "object" ? facet.onDelete : null;
  if (!onDelete || !isFacetState(onDelete.state)) {
    problems.push(`FACET_STATE_UNKNOWN:${name}:onDelete`);
  }
  const editable = facet.editable && typeof facet.editable === "object" ? facet.editable : null;
  if (!editable || typeof editable.editable !== "boolean") {
    problems.push(`FACET_EDITABLE_INVALID:${name}`);
  }
  const required = facet.required && typeof facet.required === "object" ? facet.required : null;
  if (!required || typeof required.required !== "boolean") {
    problems.push(`FACET_REQUIRED_INVALID:${name}`);
  }
  const maxLength = selectionRange ? selectionRange.maxLength : null;
  if (maxLength !== null && maxLength !== undefined && (!Number.isInteger(maxLength) || maxLength < 1)) {
    problems.push(`FACET_MAX_LENGTH_INVALID:${name}`);
  }
  const checkRules = [];
  for (const rule of Array.isArray(checks?.rules) ? checks.rules : []) {
    if (!rule || typeof rule !== "object" || !valueOf(rule.id)) {
      problems.push(`FACET_CHECK_RULE_INVALID:${name}`);
      continue;
    }
    const role = valueOf(rule.role);
    if (!CHECK_ROLES.includes(role)) problems.push(`FACET_CHECK_ROLE_UNKNOWN:${name}:${role}`);
    checkRules.push({id: valueOf(rule.id), kind: valueOf(rule.kind), role});
  }
  const relations = [];
  for (const relation of Array.isArray(onDelete?.relations) ? onDelete.relations : []) {
    if (!relation || typeof relation !== "object" || !valueOf(relation.relation)) {
      problems.push(`FACET_RELATION_INVALID:${name}`);
      continue;
    }
    if (!isFacetState(relation.onDeleteState)) {
      problems.push(`FACET_STATE_UNKNOWN:${name}:onDeleteState`);
    }
    relations.push({
      relation: valueOf(relation.relation),
      target: valueOf(relation.target),
      cardinality: valueOf(relation.cardinality),
      onDelete: valueOf(relation.onDelete),
      onDeleteState: valueOf(relation.onDeleteState),
      onDeleteReasonCodes: facetReasonCodes(relation.onDeleteReasonCode),
    });
  }
  return {
    derivation: {
      state: isFacetState(facet.derivation?.state) ? valueOf(facet.derivation.state) : (problems.push(`FACET_STATE_UNKNOWN:${name}:derivation`), ""),
      reasonCodes: facetReasonCodes(facet.derivation?.reasonCode),
    },
    initialValue: {
      state: isFacetState(initialValue?.state) ? valueOf(initialValue.state) : "",
      value: valueOf(initialValue?.value),
      reasonCodes: facetReasonCodes(initialValue?.reasonCode),
    },
    required: {
      required: Boolean(required?.required),
      sources: strings(required?.sources),
      reasonCodes: facetReasonCodes(required?.reasonCode),
    },
    editable: {
      editable: Boolean(editable?.editable),
      reasons: strings(editable?.reasons),
      reasonCodes: strings(editable?.reasonCodes),
    },
    selectionRange: {
      state: isFacetState(selectionRange?.state) ? valueOf(selectionRange.state) : "",
      values: strings(selectionRange?.values),
      maxLength: Number.isInteger(maxLength) && maxLength > 0 ? maxLength : null,
      reasonCodes: strings(selectionRange?.reasonCodes),
    },
    checks: {
      state: isFacetState(checks?.state) ? valueOf(checks.state) : "",
      reasonCodes: facetReasonCodes(checks?.reasonCode),
      rules: checkRules,
    },
    onDelete: {
      state: isFacetState(onDelete?.state) ? valueOf(onDelete.state) : "",
      reasonCodes: strings(onDelete?.reasonCodes),
      relations,
    },
  };
}

// planOperationSurface groups the derived operations by their target so a reader
// can see what one Data offers before choosing an operation. A gap keeps the
// reason the derivation stated; the plan never fills one in.
export function planOperationSurface(surface) {
  const problems = [];
  if (!surface || typeof surface !== "object") {
    return {ok: false, problems: ["MISSING_SURFACE"], targets: [], gaps: [], summary: null, limits: []};
  }
  if (valueOf(surface.effect) !== "read-only") problems.push("SURFACE_CLAIMS_EFFECT");
  const operations = Array.isArray(surface.operations) ? surface.operations : [];
  const gaps = Array.isArray(surface.gaps) ? surface.gaps : [];
  const conflicts = Array.isArray(surface.conflicts) ? surface.conflicts : [];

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
    // The origin vocabulary is closed: a screen that shows an origin outside it
    // would be inventing a third state beside "derived", "declared" and
    // "overridden".
    const origin = valueOf(operation.origin);
    if (origin && !ORIGIN_SET.has(origin)) problems.push(`UNKNOWN_ORIGIN:${id}:${origin}`);
    if (origin === "overridden" && !valueOf(operation.overriddenBy)) {
      problems.push(`OVERRIDDEN_WITHOUT_DECLARATION:${id}`);
    }
    // The invariant that makes the autonomy class readable: a kind that declares
    // an effect cannot be reported as running without a person.
    if (isWriteKind(kind) && autonomy === "unattended") {
      problems.push(`UNATTENDED_WRITE:${id}`);
    }
    // A declared command is human-gated: the surface has not resolved its
    // effect, so the panel must never present it as running without a person.
    if (kind === "command" && autonomy !== "human-gated") {
      problems.push(`COMMAND_NOT_HUMAN_GATED:${id}`);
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
      origin,
      overriddenBy: valueOf(operation.overriddenBy),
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

  // A conflict is two declarations competing for one operation: the derived
  // operation stays listed and the screen must be able to say that nobody chose
  // between them. Dropping the conflicts would make the plan read as complete.
  const plannedConflicts = conflicts
    .filter((conflict) => conflict && typeof conflict === "object")
    .map((conflict) => ({
      application: valueOf(conflict.application),
      target: valueOf(conflict.target),
      kind: valueOf(conflict.kind),
      detail: valueOf(conflict.detail),
    }));
  const surfaceApplication = valueOf(surface.application);
  for (const conflict of plannedConflicts) {
    if (!conflict.kind) problems.push(`CONFLICT_WITHOUT_KIND:${conflict.target}`);
    if (!conflict.detail) problems.push(`CONFLICT_WITHOUT_DETAIL:${conflict.target}:${conflict.kind}`);
    if (conflict.application && surfaceApplication && conflict.application !== surfaceApplication) {
      problems.push(`CONFLICT_OUTSIDE_APPLICATION:${conflict.application}:${conflict.target}`);
    }
  }

  // The summary is a count the surface publishes. Recomputing it here is what
  // catches a summary that disagrees with the list a screen actually shows.
  const summary = surface.summary && typeof surface.summary === "object" ? surface.summary : null;
  if (summary) {
    const derived = operations.filter((operation) => operation && operation.origin === "derived").length;
    const declared = operations.filter((operation) => operation && operation.origin === "declared").length;
    const overridden = operations.filter((operation) => operation && operation.origin === "overridden").length;
    const unattended = operations.filter((operation) => operation && operation.autonomy === "unattended").length;
    if (summary.operations !== operations.length) problems.push("SUMMARY_OPERATION_COUNT");
    if (summary.derived !== derived) problems.push("SUMMARY_DERIVED_COUNT");
    if (summary.unattended !== unattended) problems.push("SUMMARY_UNATTENDED_COUNT");
    if (summary.gaps !== gaps.length) problems.push("SUMMARY_GAP_COUNT");
    // The declaration counts are optional for a reader of an older surface, but
    // when the surface states them a disagreement is reported.
    if (typeof summary.overridden === "number" && summary.overridden !== overridden) {
      problems.push("SUMMARY_OVERRIDDEN_COUNT");
    }
    if (typeof summary.declared === "number" && summary.declared !== declared) {
      problems.push("SUMMARY_DECLARED_COUNT");
    }
    if (typeof summary.conflicts === "number" && summary.conflicts !== conflicts.length) {
      problems.push("SUMMARY_CONFLICT_COUNT");
    }
  }

  const limits = strings(surface.authorityLimits);
  if (!limits.includes(SURFACE_AUTHORITY_LIMIT)) problems.push("MISSING_AUTHORITY_LIMIT");

  // The plan echoes only the summary fields the surface states, so an older
  // surface without the declaration counts does not gain invented fields.
  let plannedSummary = null;
  if (summary) {
    plannedSummary = {
      operations: summary.operations,
      derived: summary.derived,
      declared: summary.declared,
      unattended: summary.unattended,
      gaps: summary.gaps,
    };
    if (typeof summary.overridden === "number") plannedSummary.overridden = summary.overridden;
    if (typeof summary.conflicts === "number") plannedSummary.conflicts = summary.conflicts;
  }

  return {
    ok: problems.length === 0,
    problems,
    effect: valueOf(surface.effect),
    application: valueOf(surface.application),
    targets,
    gaps: plannedGaps,
    conflicts: plannedConflicts,
    summary: plannedSummary,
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
    // On a create the flat flag says the value cannot be empty; it is true
    // only for an attribute or business-key requirement. On every other kind
    // it still agrees with the facet's required flag.
    const required = raw.required === true;
    const readOnly = raw.readOnly === true;
    const key = raw.key === true;
    if (values.length > 0 && control === "checkbox") problems.push(`CHOICE_ON_BOOLEAN:${name}`);
    const facet = fieldFacet(raw, name, problems);
    if (facet) {
      if (facet.selectionRange.values.length && JSON.stringify(facet.selectionRange.values) !== JSON.stringify(values)) {
        problems.push(`FACET_VALUES_MISMATCH:${name}`);
      }
      if (kind === "create") {
        for (const source of facet.required.sources) {
          if (!REQUIRED_SOURCE_SET.has(source)) problems.push(`UNKNOWN_REQUIRED_SOURCE:${name}:${source}`);
        }
        const anySource = facet.required.sources.length > 0;
        const valueRequired = facet.required.sources.includes("attribute") || facet.required.sources.includes("business-key");
        if (facet.required.required !== anySource) problems.push(`FACET_REQUIRED_MISMATCH:${name}`);
        if (required !== valueRequired) problems.push(`FACET_REQUIRED_MISMATCH:${name}`);
      } else if (facet.required.required !== required) {
        problems.push(`FACET_REQUIRED_MISMATCH:${name}`);
      }
    }
    // Required applies to the entire detail set, not to a scalar widget.
    fields.push({
      name,
      attribute: valueOf(raw.attribute),
      label: valueOf(raw.label) || name,
      type: valueOf(raw.type),
      control,
      role,
      required,
      readOnly,
      key,
      values,
      // The facet is the contract's own attribute contract. The screen reads the
      // initial value, the declared width, the checks and the editability reasons
      // from here; it does not recompute them from the flat flags.
      facet,
      initialValueHint: kind === "create" && facet &&
        (facet.initialValue.state === "declared" || facet.initialValue.state === "explicit-empty")
        ? facet.initialValue.value
        : "",
      // The screen's one answer about the initial value: declared value,
      // explicit empty, no declaration, not applicable to this kind, or no
      // facet. The hint above stays for the placeholder; this is what the
      // 初期値 column says.
      initialValueDisplay: initialValueDisplayFor(kind, facet),
      maxLength: facet ? facet.selectionRange.maxLength : null,
      typing: valueOf(raw.typing),
      checkIds: facet ? facet.checks.rules.map((rule) => rule.id) : [],
      editableReasons: facet ? facet.editable.reasons : [],
      editableReasonCodes: facet ? facet.editable.reasonCodes : [],
      onDeleteState: facet ? facet.onDelete.state : "",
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

  if (kind === "update" && scopeDerived) {
    const allowed = new Set(strings(updateScope.attributes));
    for (const field of fields) {
      if (field.readOnly) continue;
      if (field.key || field.role || !field.attribute || !allowed.has(field.attribute)) {
        problems.push(`EDIT_OUTSIDE_SCOPE:${field.name}`);
      }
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

  // The version the caller read is a precondition, not a field: the save compares
  // it and writes the next one, so its attribute is never offered as a value.
  const version = (Array.isArray(form.readPreconditions) ? form.readPreconditions : [])
    .find((precondition) => precondition && precondition.role === "read-version");
  // Without a version, the save compares the value read for each edited field.
  const readState = (Array.isArray(form.readPreconditions) ? form.readPreconditions : [])
    .some((precondition) => precondition && precondition.role === "read-state" && precondition.required === true);

  return {
    ok: problems.length === 0,
    problems,
    operation: valueOf(form.operation),
    title: valueOf(form.title) || valueOf(form.operation),
    kind,
    target: valueOf(form.target),
    effect: valueOf(form.effect),
    businessKey: strings(form.businessKey),
    // The binding names the capability that WOULD execute this operation. A
    // screen uses it to decide whether to offer a run control; it is not an
    // authorisation, and the Host resolves the binding again when it runs.
    binding: valueOf(form.binding),
    scopeDerived,
    scopeAttributes: scopeDerived ? strings(updateScope.attributes) : [],
    fields,
    keyFields: fields.filter((field) => field.key),
    detailFields: fields.filter((field) => field.role === "detail-set"),
    detailDigestFields: fields.filter((field) => field.role === "detail-digest"),
    editFields: fields.filter((field) => !field.readOnly && field.role !== "detail-set" &&
      !(version && field.attribute === valueOf(version.attribute))),
    versionInput: version ? valueOf(version.name) : "",
    asksReadValues: kind === "update" && readState && !version,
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

// Compose the declared screen without deriving new operations or transitions.
export function planApplicationScreen(screen) {
  const problems = [], screens = [], navigation = [], unplaced = [];
  const ids = new Set(), targets = new Set();
  if (!screen || typeof screen !== "object") {
    return {ok: false, problems: ["MISSING_SCREEN"], screens, navigation, unplaced};
  }
  if (screen.effect !== "read-only") problems.push("SCREEN_CLAIMS_EFFECT");
  const limits = strings(screen.authorityLimits);
  for (const limit of ["screen-is-composed-from-operation-forms-only", "screen-is-not-execution-authority", "placement-does-not-create-an-operation"]) {
    if (!limits.includes(limit)) problems.push("MISSING_SCREEN_LIMIT:" + limit);
  }
  if (!Array.isArray(screen.screens)) problems.push("INVALID_SCREENS");
  for (const entry of Array.isArray(screen.screens) ? screen.screens : []) {
    const target = valueOf(entry?.target), kind = valueOf(entry?.kind);
    if (!target || targets.has(target)) problems.push("INVALID_SCREEN_TARGET:" + target);
    targets.add(target);
    if (!["collection", "maintenance", "read-only", "record"].includes(kind)) problems.push("UNKNOWN_SCREEN_KIND:" + kind);
    const operations = [];
    if (!Array.isArray(entry?.operations) || !entry.operations.length) problems.push("EMPTY_SCREEN:" + target);
    for (const placement of Array.isArray(entry?.operations) ? entry.operations : []) {
      const id = valueOf(placement?.id), form = planOperationForm(placement?.form);
      if (!id || ids.has(id)) problems.push("INVALID_PLACEMENT_ID:" + id);
      ids.add(id);
      if (id !== form.operation || placement?.kind !== form.kind || target !== form.target) problems.push("PLACEMENT_MISMATCH:" + id);
      for (const problem of form.problems) problems.push(id + ":" + problem);
      operations.push({id, kind: valueOf(placement?.kind), binding: valueOf(placement?.binding), form});
    }
    // The screen kind is a reader-facing claim: "read-only" tells a reader that
    // no write exists here, and "maintenance" tells them one does. The
    // composition computes the kind from the operations it places, but this
    // projection must not carry a label that disagrees with what it shows. The
    // rule below is the composition's own (collection if a collection save is
    // placed, maintenance if any write is, read-only if a list is, else record),
    // restated here so a producer that mislabels a screen is reported instead of
    // rendered.
    const expected = expectedScreenKind(operations.map((operation) => operation.kind));
    if (kind && expected !== kind) problems.push("SCREEN_KIND_MISMATCH:" + target + ":" + kind + "!=" + expected);
    screens.push({target, kind, title: valueOf(entry?.title), operations});
  }
  for (const edge of Array.isArray(screen.navigation) ? screen.navigation : []) {
    if (!ids.has(edge?.from) || !ids.has(edge?.to)) problems.push("UNPLACED_TRANSITION");
    navigation.push({from: valueOf(edge?.from), to: valueOf(edge?.to), kind: valueOf(edge?.kind), label: valueOf(edge?.label)});
  }
  for (const gap of Array.isArray(screen.unplaced) ? screen.unplaced : []) {
    if (!gap?.reason) problems.push("UNPLACED_WITHOUT_REASON");
    unplaced.push({operation: valueOf(gap?.operation), kind: valueOf(gap?.kind), reason: valueOf(gap?.reason)});
  }
  return {ok: problems.length === 0, problems, application: valueOf(screen.application), effect: valueOf(screen.effect), screens, navigation, unplaced, limits};
}

// expectedScreenKind restates the composition's own rule
// (internal/operations/application_screen.go: screenKind) from the kinds a screen
// actually places. It exists so a screen label that disagrees with its contents
// is reported; it does not decide which operations are placed.
function expectedScreenKind(kinds) {
  if (kinds.includes("save_collection")) return "collection";
  if (kinds.some((kind) => WRITE_KINDS.includes(kind))) return "maintenance";
  if (kinds.includes("list")) return "read-only";
  return "record";
}

// The outcome-word check is on the shape, not on a closed list: The adapter answers with the capability's DECLARED word, so this
// list is deliberately not the adapter's defaults: it names the words the
// reference contract actually uses (created/duplicate for create,
// cancelled/conflict for update) plus the generic updated. A word outside this
// set means the projection and the contract disagree and must be reported.
// The renderer cannot know which words a capability declares - the Host derives
// them from the declaration (see the write composition) and capabilityinvoke
// checks the answer against that declaration before it reaches here. So a fixed
// list would refuse a declared word the reference fixtures use (saved,
// cancelled) and would grow every time a model names a new one. What the panel
// can still assert is the shape: an outcome must be a non-empty declared-ish
// token, and the run value carries the binding it belongs to, so a reader sees
// exactly which contract answered.
export function isPlausibleOutcomeWord(value) {
  return typeof value === "string" && /^[a-z][a-z0-9_-]*$/.test(value);
}

// planDerivedRun turns the Host's answer to ExecuteDerivedOperation into what a
// panel shows.
//
// A business refusal is a VALUE: the operation ran and answered with a declared
// word. A Failure means it did not run, or ran with an unknown effect, and the
// plan keeps that distinction instead of flattening both into "error".
export function planDerivedRun(response) {
  if (!response || typeof response !== "object") {
    return {ok: false, problems: ["MISSING_RUN_RESPONSE"], ran: null};
  }
  // The Host's envelope: ok=false carries a classified failure.
  if (response.ok === false) {
    const failure = response.failure && typeof response.failure === "object" ? response.failure : null;
    if (!failure || !valueOf(failure.code)) {
      return {ok: false, problems: ["MISSING_FAILURE_CODE"], ran: null};
    }
    // An unknown effect is not a refusal: the caller must look the result up,
    // not resend. The plan keeps that flag so the panel can say so. The renderer
    // makes the two codes below itself, when the Host's reply did not arrive or
    // could not be read: the Host may have saved by then.
    return {
      ok: true,
      problems: [],
      ran: {
        completed: false,
        code: valueOf(failure.code),
        message: valueOf(failure.message),
        kind: valueOf(failure.kind),
        retryable: valueOf(failure.retryable),
        effectUnknown: failure.effectUnknown === true ||
          ["HOST_TRANSPORT_FAILURE", "INVALID_HOST_RESPONSE"].includes(failure.code),
        input: valueOf(failure.input),
      },
    };
  }
  const value = response.value;
  if (!value || typeof value !== "object") {
    return {ok: false, problems: ["MISSING_RUN_VALUE"], ran: null};
  }
  const problems = [];
  const operation = valueOf(value.operation);
  const binding = valueOf(value.binding);
  const outcome = valueOf(value.outcome);
  if (!operation) problems.push("RUN_WITHOUT_OPERATION");
  if (!binding) problems.push("RUN_WITHOUT_BINDING");
  if (!outcome) {
    problems.push("RUN_WITHOUT_OUTCOME");
  } else if (!isPlausibleOutcomeWord(outcome)) {
    // The contract's word is checked by capabilityinvoke before it reaches here;
    // a value outside this list means the letter of that check was satisfied
    // while the vocabulary moved, which is worth reporting rather than rendering.
    problems.push("UNKNOWN_RUN_OUTCOME:" + outcome);
  }
  return {
    ok: problems.length === 0,
    problems,
    ran: {
      completed: true,
      operation,
      binding,
      outcome,
      payload: value.payload,
    },
  };
}
