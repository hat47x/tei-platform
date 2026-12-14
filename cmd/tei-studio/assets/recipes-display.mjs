// Read-only projection module for the standard-recipe composition status
// (`tei recipes`, #6627〜#7338). It follows the shape of operation-form.mjs:
// the host method names, and a pure `planRecipes` that validates the envelope
// and lays the report out for a reader. It recomputes nothing the host
// derivation already said, fills nothing in, and grants nothing.
//
// The boundary it must keep on any screen: `usable` is a derivation reading,
// never a permission to run; `rank` is a coverage order within the reported
// set, never a business priority; and a filtered report counts within its
// filter, which its basis says.

// The host method the projection reads. One derivation, read twice: the CLI
// (`tei recipes`) and the Studio answer from the same rule.
export const RECIPES_CALL = Object.freeze({
  recipes: "main.StudioBridge.ViewRecipes",
});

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

const valueOf = (value) => (value === null || value === undefined ? "" : String(value));
const isObject = (v) => v !== null && typeof v === "object" && !Array.isArray(v);

// planRecipes reads one ViewRecipes response and lays the report out for a
// reader. Problems are named, never fixed: the module does not invent a state,
// a reason, a proposal, or a priority.
export function planRecipes(response) {
  const problems = [];
  if (!isObject(response)) {
    return {ok: false, problems: ["MISSING_RESPONSE"], compositions: [], unreached: [], proposals: [], summary: null};
  }
  if (response.ok !== true) problems.push("RESPONSE_NOT_OK");
  const value = response.value;
  if (!isObject(value)) {
    problems.push("MISSING_VALUE");
    return {ok: false, problems, compositions: [], unreached: [], proposals: [], summary: null};
  }
  if (valueOf(value.schemaVersion) !== "tei.operations.standard-recipes/v0") {
    problems.push("UNKNOWN_REPORT_SCHEMA:" + valueOf(value.schemaVersion));
  }
  if (valueOf(value.effect) !== "read-only") problems.push("REPORT_CLAIMS_EFFECT");
  if (!Array.isArray(value.authorityLimits) ||
      !value.authorityLimits.includes("composition-status-is-not-execution-authority")) {
    problems.push("AUTHORITY_LIMITS_MISSING");
  }

  const compositions = [];
  const seenData = new Set();
  for (const entry of Array.isArray(value.compositions) ? value.compositions : []) {
    if (!isObject(entry)) {
      problems.push("INVALID_COMPOSITION");
      continue;
    }
    const data = valueOf(entry.data);
    if (!data) {
      problems.push("COMPOSITION_WITHOUT_DATA");
      continue;
    }
    if (seenData.has(data)) {
      problems.push(`DUPLICATE_COMPOSITION:${data}`);
      continue;
    }
    seenData.add(data);
    const state = valueOf(entry.state);
    if (!STATES.has(state)) problems.push(`UNKNOWN_STATE:${data}:${state}`);
    const operations = Array.isArray(entry.operations) ? entry.operations : [];
    // The state contract: usable means list and read are both derived, blocked
    // means nothing was derived. A contradiction is named, not repaired.
    if (state === "usable" && !(operations.includes("list") && operations.includes("read"))) {
      problems.push(`USABLE_WITHOUT_LIST_AND_READ:${data}`);
    }
    if (state === "blocked" && operations.length !== 0) {
      problems.push(`BLOCKED_WITH_OPERATIONS:${data}`);
    }
    const declarations = (Array.isArray(entry.declarations) ? entry.declarations : []).map((d) => {
      const via = isObject(d) ? valueOf(d.via) : "";
      if (!VIAS.has(via)) problems.push(`UNKNOWN_DECLARATION_VIA:${data}:${via}`);
      return {
        pattern: isObject(d) ? valueOf(d.pattern) : "",
        via,
        subject: isObject(d) ? valueOf(d.subject) : "",
      };
    });
    // Surface rule v2/v7 carries the declaration's reach beside the derivation:
    // which declared patterns replace which derived operations (the derivation
    // row stays), which claims the rule refuses to choose between, and the
    // gaps it reads. The module copies these readings; it never resolves a
    // conflict or invents the choice the rule declined to make.
    const replacements = (Array.isArray(entry.replacements) ? entry.replacements : []).map((r) => {
      const kind = isObject(r) ? valueOf(r.kind) : "";
      if (!kind) problems.push(`REPLACEMENT_WITHOUT_KIND:${data}`);
      return {kind, pattern: isObject(r) ? valueOf(r.pattern) : ""};
    });
    const conflicts = (Array.isArray(entry.conflicts) ? entry.conflicts : []).map((c) => {
      const kind = isObject(c) ? valueOf(c.kind) : "";
      const detail = isObject(c) ? valueOf(c.detail) : "";
      if (!kind) problems.push(`CONFLICT_WITHOUT_KIND:${data}`);
      if (!detail) problems.push(`CONFLICT_WITHOUT_DETAIL:${data}`);
      return {kind, detail};
    });
    const gaps = (Array.isArray(entry.gaps) ? entry.gaps : []).map((g) => {
      const kind = isObject(g) ? valueOf(g.kind) : "";
      const reason = isObject(g) ? valueOf(g.reason) : "";
      if (!kind) problems.push(`GAP_WITHOUT_KIND:${data}`);
      if (!reason) problems.push(`GAP_WITHOUT_REASON:${data}`);
      return {kind, reason, detail: isObject(g) ? valueOf(g.detail) : ""};
    });
    const nextStep = isObject(entry.nextStep) ? entry.nextStep : null;
    if (nextStep && !valueOf(nextStep.kind)) problems.push(`NEXT_STEP_WITHOUT_KIND:${data}`);
    compositions.push({
      application: valueOf(entry.application),
      data,
      state,
      operations: operations.slice(),
      declarations,
      replacements,
      conflicts,
      gaps,
      nextStep: nextStep
        ? {kind: valueOf(nextStep.kind), reason: valueOf(nextStep.reason), detail: valueOf(nextStep.detail)}
        : null,
    });
  }

  const unreached = [];
  for (const entry of Array.isArray(value.unreached) ? value.unreached : []) {
    if (!isObject(entry)) {
      problems.push("INVALID_UNREACHED");
      continue;
    }
    const reason = valueOf(entry.reason);
    if (!REASONS.has(reason)) problems.push(`UNKNOWN_REASON:${valueOf(entry.pattern)}:${reason}`);
    const next = isObject(entry.next) ? entry.next : null;
    const followable = reason !== "missing-semantics" && reason !== "unsupported-kind";
    // A proposal on an undecided reason would be a claim the projection is not
    // entitled to make; the absence of one on a followable reason would drop
    // the next step. Both are named.
    if (next && !followable) problems.push(`PROPOSAL_ON_UNDECIDED:${valueOf(entry.pattern)}`);
    if (!next && followable) problems.push(`FOLLOWABLE_WITHOUT_PROPOSAL:${valueOf(entry.pattern)}`);
    unreached.push({
      application: valueOf(entry.application),
      pattern: valueOf(entry.pattern),
      reason,
      subject: valueOf(entry.subject),
      next: next ? {kind: valueOf(next.kind), subject: valueOf(next.subject), where: valueOf(next.where)} : null,
    });
  }

  const proposals = [];
  for (const entry of Array.isArray(value.proposals) ? value.proposals : []) {
    if (!isObject(entry)) {
      problems.push("INVALID_PROPOSAL");
      continue;
    }
    const kind = valueOf(entry.kind);
    if (!NEXT_KINDS.has(kind)) problems.push(`UNKNOWN_PROPOSAL_KIND:${kind}`);
    const clears = Array.isArray(entry.clears) ? entry.clears.map(valueOf) : [];
    if (clears.length === 0) problems.push(`PROPOSAL_CLEARS_NOTHING:${valueOf(entry.subject)}`);
    const rank = Number(entry.rank);
    if (!Number.isInteger(rank) || rank < 1) problems.push(`PROPOSAL_RANK_INVALID:${valueOf(entry.subject)}`);
    const basis = valueOf(entry.basis);
    if (!basis) problems.push(`PROPOSAL_WITHOUT_BASIS:${valueOf(entry.subject)}`);
    else if (!basis.includes("not which work matters first")) {
      problems.push(`PROPOSAL_BASIS_CLAIMS_PRIORITY:${valueOf(entry.subject)}`);
    }
    proposals.push({
      kind,
      subject: valueOf(entry.subject),
      where: valueOf(entry.where),
      rank,
      clears: clears.slice(),
      applications: (Array.isArray(entry.applications) ? entry.applications : []).map(valueOf),
      basis,
    });
  }

  // The ranks must be 1..n and follow the coverage they claim: a wider proposal
  // cannot come after a narrower one. A violation means the response's own
  // order lies about its rule.
  const byRank = proposals.slice().sort((a, b) => a.rank - b.rank);
  for (let i = 0; i < byRank.length; i++) {
    if (byRank[i].rank !== i + 1) problems.push("PROPOSAL_RANKS_NOT_1_TO_N");
    if (i > 0 && byRank[i].clears.length > byRank[i - 1].clears.length) {
      problems.push("PROPOSAL_ORDER_CONTRADICTS_COVERAGE");
    }
  }

  const summary = isObject(value.summary)
    ? {
        // applications is the report's scope: 1 for a filtered read and the
        // Workspace's count for the whole-Workspace read. A screen states the
        // scope it is showing; it never infers one.
        applications: Number(value.summary.applications) || 0,
        compositions: Number(value.summary.compositions) || 0,
        usable: Number(value.summary.usable) || 0,
        unreached: Number(value.summary.unreached) || 0,
        proposals: Number(value.summary.proposals) || 0,
      }
    : null;

  return {
    ok: problems.length === 0 && response.ok === true,
    problems,
    application: valueOf(value.application),
    rule: isObject(value.rule) ? valueOf(value.rule.version) : "",
    compositions,
    unreached,
    proposals,
    summary,
  };
}
