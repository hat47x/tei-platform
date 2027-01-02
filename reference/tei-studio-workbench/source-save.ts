/**
 * The Workbench side of Studio's one-cell required change (#4583).
 *
 * The Host owns every decision: the selected Provider plans the cell, Shared
 * Acceptance reviews and accepts it, and an operator grant decides whether
 * this Studio may write. This module only addresses those methods and checks
 * their envelope. It never sends a path, an offset or Source bytes; a request
 * carries IDs and fingerprints the Host itself returned.
 *
 * client.mjs is byte-pinned by an exact Studio source closure, so the three
 * methods are named here with the same envelope rule client.mjs applies.
 */
import type { Catalog, Subject } from "./presentation.ts";

export const SOURCE_SAVE_CALLS = Object.freeze({
  plan: "main.StudioBridge.PlanRequiredCellChange",
  accept: "main.StudioBridge.AcceptRequiredCellChange",
  lookup: "main.StudioBridge.LookupRequiredCellChange",
});

export type HostFailure = {
  code: string;
  message?: string;
  retryable?: string;
  effectUnknown?: boolean;
};
export type HostReply<T> = { ok: boolean; value?: T; failure?: HostFailure };

export type RequiredCellChange = {
  workspaceId: string;
  dataId: string;
  attributeId: string;
  required: boolean;
  providerId: string;
  sourcePath: string;
  before: string;
  after: string;
  beforeFingerprint: string;
  afterFingerprint: string;
  snapshotFingerprint: string;
  candidateFingerprint: string;
  reviewFingerprint: string;
  reviewText: string;
  acceptable: boolean;
  writerGrant: string;
};

export type SavedSource = {
  workspaceId: string;
  dataId: string;
  attributeId: string;
  required: boolean;
  sourcePath: string;
  sourceFingerprint: string;
  modelRevision: string;
  snapshotFingerprint: string;
};

export type RequiredCellAcceptance = {
  state: "accepted" | "not-recorded";
  candidateFingerprint: string;
  decisionRecord?: string;
  warnings?: string[];
  saved?: SavedSource;
};

const RETRY_POLICIES = ["retryable", "not_retryable", "lookup_first"];
const SAVED_TEXT = ["dataId", "attributeId", "sourcePath", "sourceFingerprint", "modelRevision", "snapshotFingerprint"] as const;

/** The cell a Review was asked for or shown for: an answer about any other is not an answer. */
export type RequiredCell = Pick<RequiredCellChange, "dataId" | "attributeId" | "required">;

/** What an Accept must have written: the Host checks the same two before it answers. */
export type ReviewedCell = RequiredCell & Pick<RequiredCellChange, "sourcePath" | "afterFingerprint">;

function savedIn(saved: SavedSource | undefined, workspaceID: string, cell: RequiredCell): boolean {
  return !!saved && saved.workspaceId === workspaceID &&
    saved.dataId === cell.dataId && saved.attributeId === cell.attributeId && saved.required === cell.required &&
    SAVED_TEXT.every((key) => typeof saved[key] === "string" && saved[key] !== "");
}

// The screen reads these after it has stopped tracking the save, so a wrong
// type must be refused here, not thrown there.
function recordReadable(value: RequiredCellAcceptance): boolean {
  return (value.warnings === undefined || (Array.isArray(value.warnings) && value.warnings.every((w) => typeof w === "string"))) &&
    (value.decisionRecord === undefined || typeof value.decisionRecord === "string");
}

// A Review is shown and then accepted by these; one missing or mistyped is no
// Review. writerGrant is left to the screen, which allows only "granted".
const REVIEW_TEXT = ["providerId", "sourcePath", "before", "after", "reviewText"] as const;
const REVIEW_IDS = ["sourcePath", "afterFingerprint", "candidateFingerprint", "reviewFingerprint"] as const;

function reviewReadable(change: RequiredCellChange): boolean {
  return typeof change.acceptable === "boolean" &&
    REVIEW_TEXT.every((key) => typeof change[key] === "string") &&
    REVIEW_IDS.every((key) => typeof change[key] === "string" && change[key] !== "");
}

type CallByName = (name: string, ...args: unknown[]) => Promise<unknown>;

function envelope<T>(result: unknown): HostReply<T> {
  const r = result as HostReply<T> | null;
  if (r === null || typeof r !== "object" || typeof r.ok !== "boolean" ||
      (r.ok && !Object.hasOwn(r, "value")) ||
      (!r.ok && (!r.failure || typeof r.failure.code !== "string")))
    return { ok: false, failure: { code: "INVALID_HOST_RESPONSE", message: "Host returned an invalid envelope" } };
  return r;
}

export function createSourceSaveClient(callByName: CallByName) {
  if (typeof callByName !== "function") throw new TypeError("callByName must be a function");
  async function call<T>(name: string, ...args: unknown[]): Promise<HostReply<T>> {
    try {
      return envelope<T>(await callByName(name, ...args));
    } catch {
      // A transport failure after Accept was sent is an unknown outcome, not
      // a refusal: the caller must look it up before doing anything else.
      return { ok: false, failure: { code: "HOST_TRANSPORT_FAILURE", message: "Wails service is unavailable", effectUnknown: true } };
    }
  }
  // Only a complete answer about this candidate, or a Host failure that says
  // how to retry, settles anything. Everything else may follow a write.
  async function outcome(recorded: boolean, name: string, cell: RequiredCell | ReviewedCell, workspaceID: string, candidate: string, ...rest: unknown[]): Promise<HostReply<RequiredCellAcceptance>> {
    const reply = await call<RequiredCellAcceptance>(name, workspaceID, candidate, ...rest);
    const value = reply.value;
    // Success carries no failure. A refusal carries no receipt, except the
    // Host's answer to a repeated Accept: nothing written now, saved before.
    const coherent = reply.ok ? reply.failure === undefined
      : value === undefined || (!recorded && reply.failure?.code === "REQUIRED_CELL_ALREADY_ACCEPTED" &&
        value?.candidateFingerprint === candidate && value.state === "accepted" && savedIn(value.saved, workspaceID, cell));
    const answered = coherent && (reply.ok
      ? value?.candidateFingerprint === candidate && recordReadable(value) &&
        ((value.state === "accepted" && savedIn(value.saved, workspaceID, cell) &&
          // A lookup reads the Source as it is now, which later edits may have changed.
          (recorded || (value.saved!.sourcePath === (cell as ReviewedCell).sourcePath &&
            value.saved!.sourceFingerprint === (cell as ReviewedCell).afterFingerprint))) || (recorded && value.state === "not-recorded" &&
          // The Host sends the candidate alone: a receipt beside "not recorded" contradicts it.
          value.saved === undefined && value.decisionRecord === undefined && value.warnings === undefined))
      : reply.failure?.effectUnknown === true || RETRY_POLICIES.includes(reply.failure?.retryable ?? ""));
    return answered ? reply : { ok: false, failure: { code: "INVALID_HOST_RESPONSE", message: "Host answered neither saved nor refused", effectUnknown: true } };
  }
  return Object.freeze({
    async plan(workspaceID: string, dataID: string, attributeID: string, snapshot: string, required: boolean): Promise<HostReply<RequiredCellChange>> {
      const reply = await call<RequiredCellChange>(SOURCE_SAVE_CALLS.plan, workspaceID, dataID, attributeID, snapshot, required);
      const change = reply.value;
      // A plan writes nothing and leaves nothing to look up, whatever stopped it.
      if (!reply.ok) return { ok: false, failure: { ...reply.failure!, effectUnknown: false, retryable: "not_retryable" } };
      return (reply.failure === undefined && change?.workspaceId === workspaceID && change.dataId === dataID &&
          change.attributeId === attributeID && change.snapshotFingerprint === snapshot && change.required === required &&
          reviewReadable(change))
        ? reply : { ok: false, failure: { code: "INVALID_HOST_RESPONSE", message: "Host reviewed another change than the one asked for" } };
    },
    accept: (workspaceID: string, candidateFingerprint: string, reviewFingerprint: string, cell: ReviewedCell) =>
      outcome(false, SOURCE_SAVE_CALLS.accept, cell, workspaceID, candidateFingerprint, reviewFingerprint),
    lookup: (workspaceID: string, candidateFingerprint: string, cell: RequiredCell) =>
      outcome(true, SOURCE_SAVE_CALLS.lookup, cell, workspaceID, candidateFingerprint),
  });
}

/**
 * The Data that owns an attribute, taken from the Catalog's typed parent of
 * that exact attribute entry. An attribute ID is never split to guess its
 * owner, and an ambiguous or missing entry is refused.
 */
export function requiredChangeTarget(catalog: Catalog, selected: Subject): { dataID: string; attributeID: string } {
  if (selected.kind !== "semantic-attribute" || !selected.id)
    throw Error("REQUIRED_CHANGE_NEEDS_ATTRIBUTE");
  const matches = catalog.entries.filter(
    (e) => e.subject.kind === selected.kind && e.subject.id === selected.id);
  if (matches.length !== 1 || matches[0].ambiguous)
    throw Error("REQUIRED_CHANGE_ATTRIBUTE_NOT_UNIQUE");
  const parent = matches[0].parent;
  if (!parent || parent.kind !== "semantic-data" || !parent.id)
    throw Error("REQUIRED_CHANGE_OWNER_UNRESOLVED");
  return { dataID: parent.id, attributeID: selected.id };
}

/** The snapshot a plan must be bound to: the one the Inspect reply carried. */
export function inspectedSnapshot(inspection: unknown): string {
  const value = (inspection as { snapshotFingerprint?: unknown } | null)?.snapshotFingerprint;
  if (typeof value !== "string" || !/^sha256:[0-9a-f]{64}$/.test(value))
    throw Error("REQUIRED_CHANGE_SNAPSHOT_MISSING");
  return value;
}

export function describeFailure(failure: HostFailure | undefined): string {
  if (!failure) return "不明な失敗";
  const lookup = failure.effectUnknown || failure.retryable === "lookup_first"
    ? "（結果が不明です。再送せず、結果を照会してください）" : "";
  return `${failure.code}${failure.message ? "：" + failure.message : ""}${lookup}`;
}
