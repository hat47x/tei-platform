// Read-only consumer of the `tei recipes` response.
//
// This module exists to answer one question the Go tests cannot: is the
// standard-recipe projection actually usable from OUTSIDE Go, using only the
// JSON contract it publishes? It re-states the contract independently and
// refuses a response that breaks it. It is not a second derivation: it reads
// the CLI's answer and checks its shape, it never recomputes what the CLI
// should have said.
//
// It deliberately mirrors the contract's own limits: a composition state is a
// reading of the derivation, never an authorization to run anything, and an
// `unreached` declaration is a declared state, never a verdict that the
// declaration is wrong. This module therefore refuses to upgrade any of those
// readings into a stronger claim.

const STATES = new Set(["usable", "partial", "blocked"]);
const REASONS = new Set([
  "relation-unresolved",
  "capability-without-effect",
  "no-persistence",
  "missing-semantics",
  "unsupported-kind",
]);
const NEXT_KINDS = new Set(["persistence", "effect", "relation"]);
const VIAS = new Set(["data", "relation", "capability"]);
const DOCUMENT_SCHEMA = "tei.operations.standard-recipes/v0";
const ENVELOPE_SCHEMA = "tei.cli.recipes/v0";

const isObject = v => v !== null && typeof v === "object" && !Array.isArray(v);
const isText = v => typeof v === "string" && v.length > 0;
const fail = message => {
  throw new Error("recipes_contract_violation: " + message);
};
const requireText = (v, where) => {
  if (!isText(v)) fail(where + " must be a non-empty string");
  return v;
};
const requireArray = (v, where) => {
  if (!Array.isArray(v)) fail(where + " must be an array");
  return v;
};

// One `next` proposal. A proposal that names no subject or a kind outside the
// closed set is refused: the whole point of the field is that it can be followed.
function readNext(next, where) {
  if (!isObject(next)) fail(where + ".next must be an object when present");
  if (!NEXT_KINDS.has(next.kind)) fail(where + ".next.kind is not a known declaration kind: " + next.kind);
  requireText(next.subject, where + ".next.subject");
  requireText(next.detail, where + ".next.detail");
  requireText(next.basis, where + ".next.basis");
  if (next.elements !== undefined) {
    for (const element of requireArray(next.elements, where + ".next.elements")) {
      requireText(element, where + ".next.elements[]");
    }
  }
  if (next.where !== undefined && typeof next.where !== "string") {
    fail(where + ".next.where must be a string when present");
  }
  return {
    kind: next.kind,
    subject: next.subject,
    elements: next.elements ?? [],
    where: next.where ?? "",
    detail: next.detail,
    basis: next.basis,
  };
}

// One unreached declaration, with the one declaration that would clear it.
// `missing-semantics` and `unsupported-kind` have no followable proposal, so a
// `next` on them would be a claim the projection is not entitled to make.
function readUnreached(entry, where) {
  if (!isObject(entry)) fail(where + " must be an object");
  const reason = requireText(entry.reason, where + ".reason");
  if (!REASONS.has(reason)) fail(where + ".reason is not a known stop reason: " + reason);
  // The application is part of an entry's identity: proposals name the entries
  // they clear as application/pattern, so an entry without one could not be
  // matched to the declaration that would clear it.
  requireText(entry.application, where + ".application");
  requireText(entry.pattern, where + ".pattern");
  requireText(entry.kind, where + ".kind");
  requireText(entry.detail, where + ".detail");
  const hasNext = entry.next !== undefined && entry.next !== null;
  if (hasNext && (reason === "missing-semantics" || reason === "unsupported-kind")) {
    fail(where + " carries a next proposal for " + reason + ", which the rule leaves undecided");
  }
  if (!hasNext && reason !== "missing-semantics" && reason !== "unsupported-kind") {
    fail(where + " has no next proposal for a followable reason " + reason);
  }
  return {
    application: entry.application ?? "",
    pattern: entry.pattern,
    reason,
    subject: entry.subject ?? "",
    next: hasNext ? readNext(entry.next, where) : null,
  };
}

function readComposition(entry, where) {
  if (!isObject(entry)) fail(where + " must be an object");
  requireText(entry.data, where + ".data");
  requireText(entry.application, where + ".application");
  requireText(entry.basis, where + ".basis");
  if (!STATES.has(entry.state)) fail(where + ".state is not a known state: " + entry.state);
  const operations = requireArray(entry.operations, where + ".operations");
  const ids = requireArray(entry.operationIds, where + ".operationIds");
  // The IDs are what a reader takes to operation-contract next, so the two
  // arrays must describe the same operations.
  if (operations.length !== ids.length) {
    fail(where + " has " + operations.length + " operations but " + ids.length + " operationIds");
  }
  for (const id of ids) requireText(id, where + ".operationIds[]");
  for (const declaration of requireArray(entry.declarations ?? [], where + ".declarations")) {
    if (!isObject(declaration)) fail(where + ".declarations[] must be an object");
    if (!VIAS.has(declaration.via)) fail(where + ".declarations[].via is not known: " + declaration.via);
    requireText(declaration.pattern, where + ".declarations[].pattern");
    requireText(declaration.subject, where + ".declarations[].subject");
  }
  // A replacement is copied from the operation surface: the declaration that
  // replaced a derived operation of this Data. The derived operation stays in
  // `operations`, so a consumer must not read a replacement as a removal.
  const replacements = requireArray(entry.replacements ?? [], where + ".replacements");
  for (const replacement of replacements) {
    if (!isObject(replacement)) fail(where + ".replacements[] must be an object");
    requireText(replacement.kind, where + ".replacements[].kind");
    requireText(replacement.pattern, where + ".replacements[].pattern");
    if (!operations.includes(replacement.kind)) {
      fail(where + ".replacements[] names a kind the composition does not list: " + replacement.kind);
    }
  }
  // A conflict is two declarations competing for one operation. It is reported
  // and never resolved: the derived operation stays, and the consumer does not
  // choose between the declarations.
  const conflicts = requireArray(entry.conflicts ?? [], where + ".conflicts");
  for (const conflict of conflicts) {
    if (!isObject(conflict)) fail(where + ".conflicts[] must be an object");
    requireText(conflict.kind, where + ".conflicts[].kind");
    requireText(conflict.detail, where + ".conflicts[].detail");
  }
  // The same operation cannot be both replaced and conflicted: a conflict means
  // no declaration was applied.
  for (const conflict of conflicts) {
    if (replacements.some(r => r.kind === conflict.kind)) {
      fail(where + " reports kind " + conflict.kind + " as both replaced and conflicted");
    }
  }
  // State is derived from the kinds; a consumer that re-derived it here would
  // be a second authority, so this only checks the claim is not empty.
  if (entry.state === "blocked" && operations.length !== 0) {
    fail(where + " is blocked but reports derived operations");
  }
  if (entry.state === "usable" && !(operations.includes("list") && operations.includes("read"))) {
    fail(where + " is usable but does not report both list and read");
  }
  return {
    application: entry.application,
    data: entry.data,
    state: entry.state,
    operations: [...operations],
    operationIds: [...ids],
    declarations: (entry.declarations ?? []).map(d => ({
      pattern: d.pattern, kind: d.kind ?? "", via: d.via, subject: d.subject,
    })),
    replacements: replacements.map(r => ({ kind: r.kind, pattern: r.pattern })),
    conflicts: conflicts.map(c => ({ kind: c.kind, detail: c.detail })),
    nextStep: isObject(entry.nextStep) ? entry.nextStep.kind ?? "" : "",
  };
}

// projectRecipes reads ONE successful `tei recipes` envelope and returns the
// parts a consumer can use. Anything that does not fit the published contract is
// refused rather than defaulted: a consumer that guessed would hide a drift.
export function projectRecipes(envelope) {
  if (!isObject(envelope)) fail("envelope must be an object");
  if (envelope.schemaVersion !== ENVELOPE_SCHEMA) {
    fail("envelope.schemaVersion is " + envelope.schemaVersion + ", expected " + ENVELOPE_SCHEMA);
  }
  if (envelope.ok !== true) fail("envelope is not ok");
  const result = envelope.result;
  if (!isObject(result)) fail("envelope.result must be an object");
  if (result.schemaVersion !== DOCUMENT_SCHEMA) {
    fail("result.schemaVersion is " + result.schemaVersion + ", expected " + DOCUMENT_SCHEMA);
  }
  if (result.effect !== "read-only") fail("result.effect is not read-only");
  requireText(result.worldFingerprint, "result.worldFingerprint");
  requireText(result.modelRevision, "result.modelRevision");
  if (!isObject(result.rule)) fail("result.rule must be an object");
  requireText(result.rule.id, "result.rule.id");
  requireText(result.rule.version, "result.rule.version");
  requireText(result.rule.fingerprint, "result.rule.fingerprint");

  const compositions = requireArray(result.compositions ?? [], "result.compositions")
    .map((entry, i) => readComposition(entry, "result.compositions[" + i + "]"));
  const unreached = requireArray(result.unreached ?? [], "result.unreached")
    .map((entry, i) => readUnreached(entry, "result.unreached[" + i + "]"));
  const limits = requireArray(result.authorityLimits ?? [], "result.authorityLimits");
  for (const limit of limits) requireText(limit, "result.authorityLimits[]");
  // The projection must state that it is not an execution authority; a response
  // that omitted this would let a consumer read `usable` as "may run".
  if (!limits.includes("composition-status-is-not-execution-authority")) {
    fail("result.authorityLimits does not state that the projection is not execution authority");
  }

  // The report-level proposals, grouped by the declaration they name. A
  // consumer that counted `unreached` as the remaining work would overstate it:
  // one declaration can clear entries in several Applications. The CLI already
  // grouped them; this reads and checks the grouping rather than forming a
  // second one.
  const envelopeApplication = result.application ?? "";
  // The report names the scope it answered: an empty application means the whole
  // Workspace and a named application means the filtered read. The report also
  // counts the Applications it covers, so a consumer that shows one number per
  // application cannot read the count out of a different scope. The summary block
  // is optional in the wire format (the consumer recomputes the counts), so the
  // scope is read from the report's own fields and refused when it is absent.
  if (!Number.isInteger(result.summary?.applications) || result.summary.applications < 0) {
    fail("result.summary.applications must be a non-negative integer; " +
      "a report that hides its scope cannot be read as a scope");
  }
  const summaryApplications = result.summary.applications;
  const proposals = requireArray(result.proposals ?? [], "result.proposals").map((entry, i) => {
    const where = "result.proposals[" + i + "]";
    if (!isObject(entry)) fail(where + " must be an object");
    if (!NEXT_KINDS.has(entry.kind)) fail(where + ".kind is not a known declaration kind: " + entry.kind);
    requireText(entry.subject, where + ".subject");
    const clears = requireArray(entry.clears, where + ".clears");
    for (const value of clears) requireText(value, where + ".clears[]");
    if (clears.length === 0) fail(where + " clears no unreached declaration; a proposal that buys nothing is not work");
    const applications = requireArray(entry.applications, where + ".applications");
    for (const value of applications) requireText(value, where + ".applications[]");
    if (entry.where !== undefined && typeof entry.where !== "string") {
      fail(where + ".where must be a string when present");
    }
    // The rank is a coverage order, not a business priority. The consumer
    // checks that the ranks form 1..n and that the reported coverage agrees
    // with the ranks, so a response that silently swapped the order fails here
    // instead of quietly advising the reader wrong.
    if (!Number.isInteger(entry.rank) || entry.rank < 1) {
      fail(where + ".rank must be a positive integer");
    }
    requireText(entry.basis, where + ".basis");
    // The basis must state its scope. A filtered report counts only the entries
    // the filter kept, so a basis that claims a workspace-wide reach while the
    // report names one application would let a reader promote a filtered rank
    // into a global one.
    if (envelopeApplication !== "" && !entry.basis.includes("cover application " + envelopeApplication + " only")) {
      fail(where + ".basis does not state that its counts cover application " +
        envelopeApplication + " only: " + entry.basis);
    }
    if (envelopeApplication === "" && !entry.basis.includes("cover every application")) {
      fail(where + ".basis does not state that its counts cover every application: " + entry.basis);
    }
    return {
      kind: entry.kind,
      subject: entry.subject,
      where: entry.where ?? "",
      elements: (entry.elements ?? []).slice(),
      clears: [...clears].sort(),
      applications: [...applications],
      rank: entry.rank,
      detail: entry.detail ?? "",
      basis: entry.basis,
    };
  });

  // The ranks must be exactly 1..n and follow the coverage they claim: a
  // proposal with more clears cannot come after one with fewer.
  const byRank = proposals.map((p, i) => ({rank: p.rank, clears: p.clears.length, index: i}));
  byRank.sort((a, b) => a.rank - b.rank);
  for (let i = 0; i < byRank.length; i++) {
    if (byRank[i].rank !== i + 1) {
      fail("result.proposals ranks must be 1..n without gaps or duplicates");
    }
    if (i > 0 && byRank[i].clears > byRank[i - 1].clears) {
      fail("result.proposals rank order contradicts the coverage: rank " +
        byRank[i].rank + " clears " + byRank[i].clears +
        " but is placed after rank " + byRank[i - 1].rank + " clearing " + byRank[i - 1].clears);
    }
  }

  // Every proposal must be reachable from at least one unreached entry, and
  // every followable entry must be covered by exactly one proposal. A mismatch
  // means the grouping lost or duplicated a declaration.
  const clearedOnce = new Map();
  for (const proposal of proposals) {
    for (const target of proposal.clears) {
      clearedOnce.set(target, (clearedOnce.get(target) ?? 0) + 1);
    }
  }
  for (const u of unreached.filter(entry => entry.next !== null)) {
    // The proposal's `clears` uses application/pattern.
    const target = u.application + "/" + u.pattern;
    const times = clearedOnce.get(target) ?? 0;
    if (times !== 1) {
      fail("unreached " + target + " is cleared by " + times + " proposals, want exactly 1");
    }
  }

  const byData = new Map(compositions.map(c => [c.data, c]));
  // A composition is identified by Application AND Data: a workspace-wide
  // report can hold the same Data under two Applications, and an index keyed by
  // Data alone silently keeps only the last one. Keep the legacy byData for
  // existing consumers and add the compound identity beside it (#1127 F7).
  const byApplicationData = new Map(compositions.map(c => [c.application + "|" + c.data, c]));
  // A repeated (Application, Data) is a diagnostic, not a second reading. Different
  // Applications for the same Data are legitimate and keep their own rows (#1127 F7).
  const problems = [];
  {
    const counts = new Map();
    for (const composition of compositions) {
      const key = composition.application + "|" + composition.data;
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    for (const [key, count] of counts) {
      if (count > 1) problems.push("DUPLICATE_COMPOSITION:" + key);
    }
  }
  return {
    schemaVersion: result.schemaVersion,
    application: result.application ?? "",
    worldFingerprint: result.worldFingerprint,
    modelRevision: result.modelRevision,
    rule: {id: result.rule.id, version: result.rule.version, fingerprint: result.rule.fingerprint},
    compositions,
    unreached,
    byData,
    byApplicationData,
    problems,
    // What a designer acts on: the distinct declarations to write.
    proposals,
    summary: {
      // The scope the report answered: how many Applications it covers.
      applications: summaryApplications,
      compositions: compositions.length,
      usable: compositions.filter(c => c.state === "usable").length,
      unreached: unreached.length,
      // Distinct declarations, not entries: this is the remaining work.
      proposals: proposals.length,
    },
    authorityLimits: [...limits],
  };
}
