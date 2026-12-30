// This module reads the settings design view the Host projects, and shapes it
// for the screen that shows the settings tables as design data.
//
// The view carries the three-way owner mark per table, the design's initial
// values, and the counts a screen summarizes with. It carries no current
// operational value and no secret: the authority limits the projection states
// are what this reader preserves, and a response whose limits do not state
// them is refused rather than shown, because a screen that reads like the
// design while holding something else is worse than no screen.
//
// What this module does not do:
//
//   - It does not read a deployment's configuration or a store. The
//     comparison against a live value is a separate read against a deployment
//     Studio was given, not part of this view.
//   - It does not write. The initial value is shown for reading; editing it
//     goes through the design Source's editor.

export type SettingsTableRowView = {
  name: string;
  type: string;
  required: boolean;
  secret?: boolean;
  note?: string;
  initial?: string;
  hasInitial: boolean;
};

export type SettingsTableView = {
  sheet: string;
  owner: string;
  refresh?: string;
  delegated: boolean;
  initialCount: number;
  requiredCount: number;
  secretCount: number;
  rows: readonly SettingsTableRowView[];
};

export type SettingsDesignView = {
  tables: readonly SettingsTableView[];
  authorityLimits: readonly string[];
};

// EXPECTED_LIMIT_PHRASES are the phrases the projection's authority limits
// must state. The Host adds or drops them only through a review of what the
// screen may claim; a view that no longer states them is a different view.
export const EXPECTED_LIMIT_PHRASES = [
  "no current operational value",
  "read-only",
  "the initial value is design data",
  "authoring candidate; this view is not accepted meaning and carries no Owner acceptance",
] as const;

// OWNER_MARKS are the three words the design writes in `owner=`.
export const OWNER_MARKS = ["design", "operation", "environment"] as const;

// readSettingsDesignView shapes the Host's response. It returns null when the
// response is not a settings design view, and throws when it claims to be one
// but does not preserve the authority limits: showing a table whose limits were
// dropped would present the same shape with a different meaning.
export function readSettingsDesignView(
  raw: unknown,
): SettingsDesignView | null {
  if (!raw || typeof raw !== "object") return null;
  const candidate = raw as {
    tables?: unknown;
    authorityLimits?: unknown;
  };
  if (!Array.isArray(candidate.tables)) return null;
  if (!Array.isArray(candidate.authorityLimits)) return null;
  const limits = candidate.authorityLimits.filter(
    (line): line is string => typeof line === "string",
  );
  const joined = limits.join("\n");
  for (const phrase of EXPECTED_LIMIT_PHRASES) {
    if (!joined.includes(phrase)) {
      throw new Error("SETTINGS_DESIGN_VIEW_LIMITS_DROPPED");
    }
  }
  const tables: SettingsTableView[] = [];
  for (const table of candidate.tables) {
    if (!table || typeof table !== "object") return null;
    const t = table as Record<string, unknown>;
    if (typeof t.sheet !== "string" || typeof t.owner !== "string") return null;
    if (!(OWNER_MARKS as readonly string[]).includes(t.owner)) return null;
    if (typeof t.delegated !== "boolean") return null;
    if (!Array.isArray(t.rows)) return null;
    const rows: SettingsTableRowView[] = [];
    for (const row of t.rows) {
      if (!row || typeof row !== "object") return null;
      const r = row as Record<string, unknown>;
      if (typeof r.name !== "string" || typeof r.type !== "string") return null;
      if (typeof r.required !== "boolean" || typeof r.hasInitial !== "boolean")
        return null;
      // The optional secret mark must not coerce an invalid value to false.
      if (r.secret !== undefined && typeof r.secret !== "boolean")
        return null;
      // A secret row may describe the field, not carry its initial value.
      if (r.secret === true && (r.hasInitial || r.initial !== undefined))
        return null;
      rows.push({
        name: r.name,
        type: r.type,
        required: r.required,
        secret: r.secret === true,
        note: typeof r.note === "string" ? r.note : undefined,
        initial: typeof r.initial === "string" ? r.initial : undefined,
        hasInitial: r.hasInitial,
      });
    }
    tables.push({
      sheet: t.sheet,
      owner: t.owner,
      refresh: typeof t.refresh === "string" ? t.refresh : undefined,
      delegated: t.delegated,
      initialCount: typeof t.initialCount === "number" ? t.initialCount : 0,
      requiredCount: typeof t.requiredCount === "number" ? t.requiredCount : 0,
      secretCount: typeof t.secretCount === "number" ? t.secretCount : 0,
      rows,
    });
  }
  return { tables, authorityLimits: limits };
}

// ownerBadgeLabel is the screen's word for one owner mark. The design's own
// words stay in the badge: a screen that renames the design's marks makes the
// two vocabularies diverge.
export function ownerBadgeLabel(owner: string): string {
  switch (owner) {
    case "design":
      return "設計の定数";
    case "operation":
      return "運用が保守";
    case "environment":
      return "配置先が供給";
    default:
      return owner;
  }
}
