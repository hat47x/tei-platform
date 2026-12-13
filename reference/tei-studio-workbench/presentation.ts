/** Studio-specific read-only projections; no Source or acceptance implementation. */
export type Subject = { kind: string; id: string };
export type Entry = {
  subject: Subject;
  parent?: Subject;
  symbol?: string;
  sourceStatus: string;
  ambiguous: boolean;
};
export type Finding = {
  id: string;
  severity: "info" | "warning" | "error";
  message: string;
};
export type Catalog = {
  entries: Entry[];
  modelRevision: string;
  worldFingerprint: string;
  sourceIndexFingerprint: string;
};
export type XeadObservation = {
  totalTables: number;
  totalFields: number;
  totalDiagnostics: number;
  tables: Array<{
    source: { kind: string; id: string };
    name: string;
    fields: Array<{
      source: { kind: string; id: string };
      name: string;
      dataType?: { kind: string; id: string };
    }>;
  }>;
  diagnostics: Array<{
    code: string;
    element: string;
    attribute: string;
    occurrences: number;
  }>;
};
const MAX_XEAD_TABLES = 200;
const MAX_XEAD_FIELDS = 2000;
const MAX_XEAD_DIAGNOSTICS = 500;
export function summarizeFindings(findings: readonly Finding[] | null) {
  if (findings === null)
    return { verified: false, errors: 0, warnings: 0, text: "未検証" };
  const errors = findings.filter((d) => d.severity === "error").length;
  const warnings = findings.filter((d) => d.severity === "warning").length;
  return { verified: true, errors, warnings, text: `エラー ${errors}・警告 ${warnings}` };
}
function record(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value))
    throw Error("INVALID_MODEL_RESPONSE");
  return value as Record<string, unknown>;
}
function subject(value: unknown): Subject {
  const v = record(value);
  if (
    typeof v.kind !== "string" ||
    !v.kind ||
    typeof v.id !== "string" ||
    !v.id
  )
    throw Error("INVALID_SUBJECT_RESPONSE");
  return { kind: v.kind, id: v.id };
}
function optionalString(value: unknown): string {
  if (value === undefined) return "";
  if (typeof value !== "string") throw Error("INVALID_XEAD_RESPONSE");
  return value;
}
function sourceRef(value: unknown): { kind: string; id: string } {
  const v = record(value);
  if (typeof v.sourceKind !== "string" || typeof v.sourceID !== "string")
    throw Error("INVALID_XEAD_RESPONSE");
  return { kind: v.sourceKind, id: v.sourceID };
}
/** Keeps only source metadata approved for the read-only Workbench view. */
// The standard-recipe composition status (`tei recipes`, rule v6) read for a
// Workbench section. The boundary it must keep on screen: `usable` is a
// derivation reading, never a permission to run; `rank` is a coverage order,
// never a business priority; and a filtered report counts within its filter,
// which its basis says.
export type RecipesReport = {
  rule: string;
  application: string;
  compositions: {
    // The Application this composition belongs to. A workspace-wide report may
    // hold the same Data under two Applications, and each row names its own.
    application: string;
    data: string;
    state: string;
    operations: string[];
    replacements: { kind: string; pattern: string }[];
    conflicts: { kind: string; detail: string }[];
    gaps: { kind: string; reason: string; detail: string }[];
    nextStep: { kind: string; reason: string; detail: string } | null;
  }[];
  unreached: { pattern: string; reason: string; next: { kind: string; subject: string; where: string } | null }[];
  proposals: { rank: number; kind: string; subject: string; where: string; clears: string[]; applications: string[]; basis: string }[];
  summary: { applications: number; usable: number };
  // A report may repeat the same (Application, Data) composition, which is a
  // diagnostic rather than a second reading. Different Applications for the
  // same Data are legitimate and are kept separately (#1127 F7).
  problems: string[];
};

export function readRecipesReport(raw: unknown): RecipesReport {
  const value = record(raw);
  const requiredLimits = ["composition-status-is-not-execution-authority"];
  const limits = value.authorityLimits;
  if (value.effect !== "read-only" ||
      value.schemaVersion !== "tei.operations.standard-recipes/v0" ||
      !Array.isArray(limits) ||
      !requiredLimits.every((limit) => limits.includes(limit)))
    throw Error("INVALID_RECIPES_RESPONSE");
  const rule = typeof value.rule === "object" && value.rule !== null &&
    typeof (value.rule as Record<string, unknown>).version === "string"
    ? (value.rule as Record<string, unknown>).version as string
    : "";
  const compositions = (Array.isArray(value.compositions) ? value.compositions : []).map((raw) => {
    const composition = record(raw);
    const state = typeof composition.state === "string" ? composition.state : "";
    if (state !== "usable" && state !== "partial" && state !== "blocked")
      throw Error("INVALID_RECIPES_RESPONSE");
    const operations = Array.isArray(composition.operations)
      ? composition.operations.filter((entry): entry is string => typeof entry === "string")
      : [];
    if (state === "usable" && !(operations.includes("list") && operations.includes("read")))
      throw Error("INVALID_RECIPES_RESPONSE");
    if (state === "blocked" && operations.length !== 0)
      throw Error("INVALID_RECIPES_RESPONSE");
    // Surface rule v2/v7 carries the declaration's reach beside the derivation.
    // The screen copies these readings; it never resolves a conflict or picks
    // the choice the rule declined to make.
    const replacements = (Array.isArray(composition.replacements) ? composition.replacements : []).map((raw) => {
      const replacement = record(raw);
      if (typeof replacement.kind !== "string" || !replacement.kind)
        throw Error("INVALID_RECIPES_RESPONSE");
      return {
        kind: replacement.kind,
        pattern: typeof replacement.pattern === "string" ? replacement.pattern : "",
      };
    });
    const conflicts = (Array.isArray(composition.conflicts) ? composition.conflicts : []).map((raw) => {
      const conflict = record(raw);
      if (typeof conflict.kind !== "string" || !conflict.kind ||
          typeof conflict.detail !== "string" || !conflict.detail)
        throw Error("INVALID_RECIPES_RESPONSE");
      return { kind: conflict.kind, detail: conflict.detail };
    });
    const gaps = (Array.isArray(composition.gaps) ? composition.gaps : []).map((raw) => {
      const gap = record(raw);
      if (typeof gap.kind !== "string" || !gap.kind || typeof gap.reason !== "string" || !gap.reason)
        throw Error("INVALID_RECIPES_RESPONSE");
      return {
        kind: gap.kind,
        reason: gap.reason,
        detail: typeof gap.detail === "string" ? gap.detail : "",
      };
    });
    const nextStep = composition.nextStep === undefined || composition.nextStep === null
      ? null
      : record(composition.nextStep);
    if (nextStep !== null && (typeof nextStep.kind !== "string" || !nextStep.kind ||
        typeof nextStep.reason !== "string"))
      throw Error("INVALID_RECIPES_RESPONSE");
    return {
      application: typeof composition.application === "string" ? composition.application : "",
      data: typeof composition.data === "string" ? composition.data : "",
      state,
      operations,
      replacements,
      conflicts,
      gaps,
      nextStep: nextStep === null ? null : {
        kind: nextStep.kind as string,
        reason: nextStep.reason as string,
        detail: typeof nextStep.detail === "string" ? nextStep.detail : "",
      },
    };
  });
  const problems: string[] = [];
  {
    const seen = new Map<string, number>();
    for (const composition of compositions) {
      const key = composition.application + "|" + composition.data;
      seen.set(key, (seen.get(key) ?? 0) + 1);
    }
    for (const [key, count] of seen) {
      if (count > 1) problems.push("DUPLICATE_COMPOSITION:" + key);
    }
  }
  const unreached = (Array.isArray(value.unreached) ? value.unreached : []).map((raw) => {
    const entry = record(raw);
    const reason = typeof entry.reason === "string" ? entry.reason : "";
    const next = entry.next === undefined || entry.next === null ? null : record(entry.next);
    if (next !== null && (typeof next.kind !== "string" || typeof next.subject !== "string"))
      throw Error("INVALID_RECIPES_RESPONSE");
    return {
      pattern: typeof entry.pattern === "string" ? entry.pattern : "",
      reason,
      next: next === null ? null : {
        kind: next.kind as string,
        subject: next.subject as string,
        where: typeof next.where === "string" ? next.where : "",
      },
    };
  });
  const proposals = (Array.isArray(value.proposals) ? value.proposals : []).map((raw) => {
    const proposal = record(raw);
    const rank = proposal.rank;
    if (typeof rank !== "number" || !Number.isInteger(rank) || rank < 1)
      throw Error("INVALID_RECIPES_RESPONSE");
    const basis = typeof proposal.basis === "string" ? proposal.basis : "";
    if (!basis.includes("not which work matters first"))
      throw Error("INVALID_RECIPES_RESPONSE");
    return {
      rank,
      kind: typeof proposal.kind === "string" ? proposal.kind : "",
      subject: typeof proposal.subject === "string" ? proposal.subject : "",
      where: typeof proposal.where === "string" ? proposal.where : "",
      clears: Array.isArray(proposal.clears)
        ? proposal.clears.filter((entry): entry is string => typeof entry === "string")
        : [],
      // The applications whose report this declaration would change. A
      // workspace-wide read uses this to show that one declaration reaches
      // more than one application.
      applications: Array.isArray(proposal.applications)
        ? proposal.applications.filter((entry): entry is string => typeof entry === "string")
        : [],
      basis,
    };
  });
  const summary = record(value.summary);
  return {
    rule,
    application: typeof value.application === "string" ? value.application : "",
    compositions,
    unreached,
    proposals,
    summary: {
      applications: typeof summary.applications === "number" ? summary.applications : 0,
      usable: typeof summary.usable === "number" ? summary.usable : 0,
    },
    problems,
  };
}
export function readXeadObservation(raw: unknown): XeadObservation {
  const value = record(raw), observation = record(value.observation);
  const limits = value.authorityLimits;
  const requiredLimits = [
    "xead-observation-is-not-canonical-meaning",
    "xead-source-identifiers-are-not-canonical-identities",
    "xead-observation-does-not-authorize-edits-or-execution",
    "unsupported-source-constructs-remain-unresolved",
  ];
  if (value.effect !== "read-only" || value.schemaVersion !== "tei.operations.xead-observation/v0" ||
      !Array.isArray(limits) || !limits.every((limit) => typeof limit === "string") ||
      !requiredLimits.every((limit) => limits.includes(limit)))
    throw Error("INVALID_XEAD_RESPONSE");
  const tables = observation.tables === undefined ? [] : observation.tables;
  const diagnostics = observation.diagnostics === undefined ? [] : observation.diagnostics;
  if (!Array.isArray(tables) || !Array.isArray(diagnostics))
    throw Error("INVALID_XEAD_RESPONSE");
  const visibleTables: XeadObservation["tables"] = [];
  let totalFields = 0, visibleFields = 0;
  for (const [tableIndex, rawTable] of tables.entries()) {
    const table = record(rawTable);
    const fields = table.fields === undefined ? [] : table.fields;
    if (!Array.isArray(fields)) throw Error("INVALID_XEAD_RESPONSE");
    totalFields += fields.length;
    const visibleTableFields: XeadObservation["tables"][number]["fields"] = [];
    for (const rawField of fields) {
      const field = record(rawField);
      const source = sourceRef(field.source), name = optionalString(field.name);
      const dataType = field.dataType === undefined ? undefined : sourceRef(field.dataType);
      if (tableIndex < MAX_XEAD_TABLES && visibleFields < MAX_XEAD_FIELDS) {
        visibleTableFields.push({ source, name, ...(dataType === undefined ? {} : { dataType }) });
        visibleFields++;
      }
    }
    const source = sourceRef(table.source), name = optionalString(table.name);
    if (tableIndex < MAX_XEAD_TABLES) visibleTables.push({ source, name, fields: visibleTableFields });
  }
  const visibleDiagnostics: XeadObservation["diagnostics"] = [];
  for (const [index, rawDiagnostic] of diagnostics.entries()) {
    const diagnostic = record(rawDiagnostic);
    if (typeof diagnostic.code !== "string" || typeof diagnostic.element !== "string" ||
        !Number.isSafeInteger(diagnostic.occurrences) || (diagnostic.occurrences as number) < 0 ||
        (diagnostic.attribute !== undefined && typeof diagnostic.attribute !== "string"))
      throw Error("INVALID_XEAD_RESPONSE");
    if (index < MAX_XEAD_DIAGNOSTICS) {
      visibleDiagnostics.push({
        code: diagnostic.code,
        element: diagnostic.element,
        attribute: optionalString(diagnostic.attribute),
        occurrences: diagnostic.occurrences as number,
      });
    }
  }
  return {
    totalTables: tables.length,
    totalFields,
    totalDiagnostics: diagnostics.length,
    tables: visibleTables,
    diagnostics: visibleDiagnostics,
  };
}
export const subjectKey = (s: Subject) => JSON.stringify([s.kind, s.id]);
export function readCatalog(raw: unknown): Catalog {
  const v = record(raw);
  if (
    v.effect !== "read-only" ||
    !Array.isArray(v.entries) ||
    typeof v.modelRevision !== "string" ||
    typeof v.worldFingerprint !== "string" ||
    typeof v.sourceIndexFingerprint !== "string"
  )
    throw Error("INVALID_CATALOG_RESPONSE");
  const seen = new Map<string, boolean>();
  const entries = v.entries.map((rawEntry) => {
    const e = record(rawEntry),
      s = subject(e.subject),
      key = subjectKey(s);
    if (typeof e.sourceStatus !== "string" ||
        (e.ambiguous !== undefined && typeof e.ambiguous !== "boolean"))
      throw Error("INVALID_CATALOG_ENTRY");
    const ambiguous = e.ambiguous === true;
    // The Go Catalog keeps global ambiguity even for a filtered single row.
    // Duplicates are displayable only when every occurrence is flagged.
    if (seen.has(key) && (!seen.get(key) || !ambiguous))
      throw Error("INVALID_CATALOG_ENTRY");
    seen.set(key, ambiguous);
    return {
      subject: s,
      sourceStatus: e.sourceStatus,
      ambiguous,
      ...(e.parent === undefined ? {} : { parent: subject(e.parent) }),
      ...(typeof e.symbol === "string" ? { symbol: e.symbol } : {}),
    };
  });
  return {
    entries,
    modelRevision: v.modelRevision,
    worldFingerprint: v.worldFingerprint,
    sourceIndexFingerprint: v.sourceIndexFingerprint,
  };
}
/** Read-only eligibility, not Source location, editability, or Acceptance. */
export function inspectEligibility(catalog: Catalog | null, selected: Subject) {
  if (!catalog) return { ok: false as const, reason: "CATALOG_UNAVAILABLE" };
  const matches = catalog.entries.filter((entry) =>
    subjectKey(entry.subject) === subjectKey(selected));
  if (matches.length === 0)
    return { ok: false as const, reason: "SUBJECT_NOT_FOUND" };
  if (matches.length !== 1 || matches[0].ambiguous)
    return { ok: false as const, reason: "SUBJECT_AMBIGUOUS" };
  return { ok: true as const };
}

export function readValidation(raw: unknown): Finding[] {
  const v = record(raw);
  if (
    !Object.hasOwn(v, "Direct") ||
    !Object.hasOwn(v, "Diagnostics") ||
    (v.Diagnostics !== null && !Array.isArray(v.Diagnostics))
  )
    throw Error("INVALID_VALIDATION_RESPONSE");
  const diagnostics: unknown[] = [];
  if (v.Direct !== null) diagnostics.push(v.Direct);
  for (const item of (v.Diagnostics ?? []) as unknown[])
    diagnostics.push(record(item).diagnostic);
  return diagnostics.map((value, index) => {
    const d = record(value);
    if (
      !["info", "warning", "error"].includes(String(d.severity)) ||
      typeof d.code !== "string" ||
      typeof d.message !== "string"
    )
      throw Error("INVALID_DIAGNOSTIC_RESPONSE");
    return {
      id: `${index}:${d.code}`,
      severity: d.severity as Finding["severity"],
      message: `${d.code}: ${d.message}`,
    };
  });
}
// Keep exactly one product Inspector reader: generated from the current contract.
// A type-only dependency from the generated part does not create a runtime cycle.
export { readInspection } from "./inspection-reader.generated.ts";

export function relatedGraph(entries: readonly Entry[], selected: Subject) {
  const key = subjectKey(selected);
  const active = entries.find((e) => subjectKey(e.subject) === key);
  const candidates = entries.filter(
    (e) =>
      subjectKey(e.subject) === key ||
      (e.parent && subjectKey(e.parent) === key) ||
      (active?.parent && subjectKey(e.subject) === subjectKey(active.parent)),
  );
  const ordered = active
    ? [active, ...candidates.filter((e) => subjectKey(e.subject) !== key)]
    : candidates;
  const visible = ordered.slice(0, 8),
    visibleKeys = new Set(visible.map((e) => subjectKey(e.subject)));
  return {
    hidden: Math.max(0, candidates.length - visible.length),
    input: {
      width: 680,
      height: 240,
      nodes: visible.map((e, i) => ({
        id: subjectKey(e.subject),
        label: e.symbol || e.subject.id,
        x: 95 + (i % 4) * 165,
        y: 55 + Math.floor(i / 4) * 115,
      })),
      edges: visible
        .filter((e) => e.parent && visibleKeys.has(subjectKey(e.parent)))
        .map((e) => ({
          id: `parent:${subjectKey(e.subject)}`,
          source: subjectKey(e.parent!),
          target: subjectKey(e.subject),
        })),
    },
  };
}
