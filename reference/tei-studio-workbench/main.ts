import { createReadOnlyTextEditor } from "../tei-studio-editor/editor.ts";
import { codeMirrorRenderer } from "../tei-studio-editor/codemirror.ts";
import { mountReadonlyGraph } from "../tei-studio-graph/graph.ts";
import { mountCommandPanel } from "../tei-studio-command/command.ts";
import { createReadOnlyClient } from "../../cmd/tei-studio/assets/client.mjs";
import { createResponseScope } from "./responses.ts";
import {
  INSPECTOR_SELECTION_EVENT, emitInspectorSelection, inspectorSelectionFromEvent,
} from "./inspector-selection.ts";
import { readPinnedSubject, catalogIdentity } from "./pin-reader.ts";
import {
  initialPinState, pinSubject, unpinSubject, invalidatePin,
  pinRequest, acceptPinObservation,
} from "./pin-state.ts";
import { handleXeadPathKeydown } from "./keyboard.ts";
import { previewRequiredEditDraft } from "./source-locations.ts";
import {
  readCatalog,
  inspectEligibility,
  readValidation,
  relatedGraph,
  subjectKey,
  summarizeFindings,
  readXeadObservation,
  readRecipesReport,
} from "./presentation.ts";
import {
  readSettingsDesignView,
  ownerBadgeLabel,
} from "./settings-design-view.ts";
// The production Inspector is the contract-generated Reader, never a local copy.
import { readInspection } from "./inspection-reader.generated.ts";
import {
  createSourceSaveClient,
  describeFailure,
  inspectedSnapshot,
  requiredChangeTarget,
  type RequiredCellAcceptance,
  type RequiredCellChange,
} from "./source-save.ts";
import type { Entry, Subject, Finding, Catalog } from "./presentation.ts";

type Reply =
  | { ok: true; value: unknown }
  | { ok: false; failure: { code: string } };
type Client = {
  listWorkspaces(): Promise<Reply>;
  catalogWorkspace(id: string, namespace?: string): Promise<Reply>;
  validateWorkspace(id: string): Promise<Reply>;
  inspectSubject(id: string, kind: string, subject: string): Promise<Reply>;
  observeXead(id: string, relativePath: string): Promise<Reply>;
  viewRecipes(id: string, applicationID: string): Promise<Reply>;
  viewRecipesWorkspace(id: string): Promise<Reply>;
  settingsDesignView(id: string): Promise<Reply>;
};
const element = <T extends HTMLElement>(id: string) =>
  document.getElementById(id) as T;
const workspace = element<HTMLSelectElement>("workspace");
const search = element<HTMLInputElement>("search");
const list = element<HTMLDivElement>("subjects");
const notice = element<HTMLParagraphElement>("notice");
const title = element<HTMLHeadingElement>("subject-title");
let client: Client | null = null,
  entries: Entry[] = [],
  selected: Subject | null = null,
  catalogSnapshot: Catalog | null = null;
let shownWorkspace = "";
let workspaceEpoch = 0,
  inspectionEpoch = 0,
  disposed = false;
const responses = createResponseScope();
let pinState = initialPinState(), pinnedVersion: string | null = null;
// Remembers the Catalog that originally identified the pinned Subject.
// Equality is conservative evidence against silent retargeting, not a Grant.
let pinnedCatalogIdentity: string | null = null;
const pinnedCatalogMatches = () => pinnedCatalogIdentity !== null &&
  pinnedCatalogIdentity === catalogIdentity(catalogSnapshot);
let commandContext = 0;
type RequiredPreviewContext = {
  workspaceID: string;
  workspaceEpoch: number;
  inspectionEpoch: number;
  subject: Subject;
  catalog: Catalog;
  inspection: unknown;
};
let requiredPreviewContext: RequiredPreviewContext | null = null;
// The save path (#4583). The Host keeps the candidate; this screen keeps only
// the fingerprints the Host returned, and the context they were made in.
let saveClient: ReturnType<typeof createSourceSaveClient> | null = null;
let reviewedChange: { context: RequiredPreviewContext; change: RequiredCellChange } | null = null;
let acceptInFlight = false;
// Only the latest Review request may answer.
let reviewSerial = 0;
// An Accept whose outcome is unknown survives a workspace switch: the only
// allowed next step is to look it up, never to send it again.
let unknownAccept: { workspaceID: string; candidateFingerprint: string; change: RequiredCellChange } | null = null;
function currentRequiredContext(): RequiredPreviewContext | null {
  const current = requiredPreviewContext;
  if (!current || disposed || current.workspaceID !== workspace.value ||
      current.workspaceEpoch !== workspaceEpoch ||
      current.inspectionEpoch !== inspectionEpoch ||
      current.catalog !== catalogSnapshot || !selected ||
      subjectKey(current.subject) !== subjectKey(selected)) return null;
  return current;
}
function clearRequiredReview() {
  reviewedChange = null;
  element<HTMLButtonElement>("accept-required").disabled = true;
  const review = element<HTMLElement>("required-review");
  review.hidden = true;
  review.textContent = "";
}
// Accept is offered only for a Review on screen, and never while a save waits for its answer.
function syncAcceptButton() {
  const change = reviewedChange?.change;
  element<HTMLButtonElement>("accept-required").disabled =
    !change || !change.acceptable || change.writerGrant !== "granted" || acceptInFlight || unknownAccept !== null;
}
function showSaveStatus(text: string, state: string) {
  const status = element("required-save-status");
  status.textContent = text;
  status.dataset.state = state;
  // A receipt belongs to the "saved" message it came with, not to what follows.
  delete status.dataset.savedSourcePath;
  delete status.dataset.savedSourceFingerprint;
  delete status.dataset.savedSnapshotFingerprint;
  delete status.dataset.decisionRecord;
  delete status.dataset.resultBasis;
}
async function reviewRequired() {
  const serial = ++reviewSerial;
  const current = currentRequiredContext();
  clearRequiredReview();
  if (!current || !saveClient) {
    clearRequiredPreview();
    return;
  }
  let target: { dataID: string; attributeID: string }, snapshot: string;
  try {
    target = requiredChangeTarget(current.catalog, current.subject);
    snapshot = inspectedSnapshot(current.inspection);
  } catch (error) {
    showSaveStatus("Reviewを取得できません：" + (error instanceof Error ? error.message : "INVALID"), "refused");
    return;
  }
  showSaveStatus("Shared AcceptanceのReviewを取得しています。", "pending");
  const reply = await saveClient.plan(current.workspaceID, target.dataID, target.attributeID, snapshot, true);
  if (serial !== reviewSerial || currentRequiredContext() !== current) return; // a later request or selection owns the screen
  if (!reply.ok || !reply.value) {
    showSaveStatus("Reviewを取得できません：" + describeFailure(reply.failure), "refused");
    return;
  }
  const change = reply.value;
  reviewedChange = { context: current, change };
  const review = element<HTMLElement>("required-review");
  review.textContent =
    `${change.sourcePath}: ${change.before} → ${change.after}（Provider ${change.providerId}）\n` +
    `書込許可: ${change.writerGrant}\n\n${change.reviewText}`;
  review.hidden = false;
  syncAcceptButton();
  if (acceptInFlight) {
    showSaveStatus("Reviewを表示しています。前の保存の返事を待っています。", "pending");
    return;
  }
  const ready = change.acceptable && change.writerGrant === "granted" && !unknownAccept;
  showSaveStatus(ready
    ? "Reviewを表示しています。内容を確認して「受理して保存」を押すと、元の定義資産へ保存します。"
    : "このReviewは保存できません（受理不可、書込許可なし、または結果不明の保存があります）。", ready ? "reviewed" : "refused");
}
function showAccepted(result: RequiredCellAcceptance, reviewed?: RequiredCellChange) {
  const saved = result.saved!;
  const unrecorded = result.warnings?.includes("DECISION_RECORD_FAILED")
    ? "ただし受理の記録を残せませんでした。" : "";
  // Only a lookup passes the reviewed change: it reads the Source as it is now.
  const moved = reviewed && (saved.sourcePath !== reviewed.sourcePath || saved.sourceFingerprint !== reviewed.afterFingerprint)
    ? "受理は記録されていますが、現在のSourceはReviewした版と異なります。" : "";
  showSaveStatus(
    // A lookup answers for the content, not for the Accept that was sent.
    `${reviewed ? "この内容の受理は記録されています（どの適用操作によるかは区別しません）" : "保存しました"}：` +
    `${saved.sourcePath}（${saved.attributeId} required=${saved.required}）。` +
    `再読込したSourceの指紋 ${saved.sourceFingerprint}、Snapshot ${saved.snapshotFingerprint}。${moved}${unrecorded}`, "saved");
  // The driver of the Windows check reads these, not the prose.
  const status = element("required-save-status");
  status.dataset.savedSourcePath = saved.sourcePath;
  status.dataset.savedSourceFingerprint = saved.sourceFingerprint;
  status.dataset.savedSnapshotFingerprint = saved.snapshotFingerprint;
  status.dataset.decisionRecord = result.decisionRecord ?? "";
  status.dataset.resultBasis = reviewed ? "candidate-lookup" : "accept-response";
}
// The saved World changed; every projection of the old one is stale. Another
// Workspace chosen meanwhile is left as it is.
async function reloadAfterSave(workspaceID: string) {
  if (workspace.value === workspaceID) await loadWorkspace();
  else syncAcceptButton();
}
async function acceptRequired() {
  const reviewed = reviewedChange;
  if (!reviewed || !saveClient || unknownAccept || acceptInFlight) return;
  element<HTMLButtonElement>("accept-required").disabled = true;
  showSaveStatus("Shared Acceptanceで受理しています。", "pending");
  const { workspaceId, candidateFingerprint, reviewFingerprint } = reviewed.change;
  acceptInFlight = true;
  const reply = await saveClient.accept(workspaceId, candidateFingerprint, reviewFingerprint, reviewed.change);
  acceptInFlight = false;
  // The user may have asked for another Review while the save ran; keep that one.
  if (reviewedChange === reviewed) reviewedChange = null;
  if (reply.ok && reply.value?.state === "accepted" && reply.value.saved) {
    showAccepted(reply.value);
    await reloadAfterSave(workspaceId);
    return;
  }
  if (reply.failure?.effectUnknown || reply.failure?.retryable === "lookup_first") {
    unknownAccept = { workspaceID: workspaceId, candidateFingerprint, change: reviewed.change };
    element("lookup-required").hidden = false;
  }
  syncAcceptButton();
  showSaveStatus((unknownAccept ? "保存できたか分かりません：" : "保存できません：") + describeFailure(reply.failure), unknownAccept ? "unknown" : "refused");
}
async function lookupRequired() {
  const pending = unknownAccept;
  if (!pending || !saveClient) return;
  const reply = await saveClient.lookup(pending.workspaceID, pending.candidateFingerprint, pending.change);
  // A duplicate lookup may answer after this one was settled and a newer save became unknown.
  if (unknownAccept !== pending) return;
  if (!reply.ok || !reply.value) {
    const next = reply.failure?.code === "REQUIRED_CELL_ACCEPT_OUTCOME_UNKNOWN"
      ? " 受理が実行中でなければ、定義ファイルを確かめてから、Studioを起動し直してください。" : "";
    showSaveStatus("照会できません：" + describeFailure(reply.failure) + next, "unknown");
    return;
  }
  if (reply.value.state === "accepted" && reply.value.saved) {
    unknownAccept = null;
    element("lookup-required").hidden = true;
    showAccepted(reply.value, pending.change);
    await reloadAfterSave(pending.workspaceID);
    return;
  }
  unknownAccept = null;
  element("lookup-required").hidden = true;
  showSaveStatus("保存は記録されていません。Sourceを観測し直してから、改めてReviewを取得してください。", "refused");
}
function clearRequiredPreview() {
  requiredPreviewContext = null;
  clearRequiredReview();
  element<HTMLButtonElement>("review-required").disabled = true;
  element<HTMLButtonElement>("preview-required").disabled = true;
  element("required-preview-status").textContent =
    "Data属性をInspectしてから、候補を作成できます。";
  const output = element<HTMLElement>("required-preview-json");
  output.hidden = true;
  output.textContent = "";
}
function showRequiredPreview() {
  const current = requiredPreviewContext;
  const output = element<HTMLElement>("required-preview-json");
  if (!current || disposed || current.workspaceID !== workspace.value ||
      current.workspaceEpoch !== workspaceEpoch ||
      current.inspectionEpoch !== inspectionEpoch ||
      current.catalog !== catalogSnapshot || !selected ||
      subjectKey(current.subject) !== subjectKey(selected)) {
    clearRequiredPreview();
    return;
  }
  try {
    const draft = previewRequiredEditDraft(
      current.inspection, current.subject, current.catalog,
      current.workspaceID,
      `required-${current.workspaceEpoch}-${current.inspectionEpoch}`,
      "選択したData属性を必須にする候補", true,
    );
    // Keep the typed edit payload unchanged. The observed Source is diagnostic
    // information, never an editable address or a grant of write authority.
    output.textContent = JSON.stringify(draft.edit, null, 2);
    output.hidden = false;
    const observed = draft.sourceObservation;
    element("required-preview-status").textContent =
      `未審査の変更候補です。作業領域: ${draft.workspaceHint}。` +
      `Source観測: ${observed.workspaceRelativePath}:${observed.start.line}行` +
      `（指紋 ${observed.artifactFingerprint}）。` +
      "Source Indexの網羅性・原文照合・書込権限は未確認です。" +
      "Review・保存は行っていません。";
  } catch (error) {
    output.textContent = "";
    output.hidden = true;
    element<HTMLButtonElement>("preview-required").disabled = true;
    element("required-preview-status").textContent =
      "候補を作成できません：" +
      (error instanceof Error ? error.message : "INVALID_REQUIRED_EDIT");
  }
}
const editor = createReadOnlyTextEditor(element("editor"), codeMirrorRenderer, {
  id: "empty",
  version: "0",
  text: "作業領域への接続を待っています。",
});
const graph = mountReadonlyGraph(
  element("graph"),
  { width: 680, height: 240, nodes: [], edges: [] },
  {
    onSelect(key) {
      const entry = entries.find((e) => subjectKey(e.subject) === key);
      if (entry) emitInspectorSelection(element("graph"), {
        workspaceId: workspace.value, workspaceEpoch, subject: entry.subject,
      });
    },
  },
);
function unwrap(reply: Reply): unknown {
  if (!reply.ok) throw Error(reply.failure.code);
  return reply.value;
}
function showFailure(error: unknown) {
  if (disposed) return;
  const code = error instanceof Error ? error.message : "OPERATION_FAILED";
  notice.textContent = `操作を完了できませんでした：${code}`;
  notice.dataset.state = "error";
}
function showInspectionLimits(limits: readonly string[] | null, pending = "未取得") {
  const list = element<HTMLUListElement>("inspection-limits");
  const state = element<HTMLParagraphElement>("inspection-limits-state");
  list.replaceChildren();
  if (!limits) {
    state.textContent = pending;
    return;
  }
  state.textContent = "実際のInspect結果に付随する制限";
  for (const limit of limits) {
    const item = document.createElement("li");
    // Never interpret Host-provided strings as HTML.
    item.textContent = limit;
    list.append(item);
  }
}
function renderXead(raw: unknown) {
  const view = readXeadObservation(raw), result = element<HTMLDivElement>("xead-result");
  const sections = view.tables.map((table) => {
    const section = document.createElement("section");
    section.className = "xead-table";
    const heading = document.createElement("h3");
    heading.textContent = `${table.name || "名称なし"} · 元ID ${table.source.kind}:${table.source.id}`;
    const fields = document.createElement("ul");
    for (const field of table.fields) {
      const item = document.createElement("li");
      const type = field.dataType ? ` · 型参照ID ${field.dataType.kind}:${field.dataType.id}` : "";
      item.textContent = `${field.name || "名称なし"} · 元ID ${field.source.kind}:${field.source.id}${type}`;
      fields.append(item);
    }
    section.append(heading, fields);
    return section;
  });
  if (view.diagnostics.length) {
    const details = document.createElement("ul");
    details.className = "xead-diagnostics";
    for (const diagnostic of view.diagnostics) {
      const item = document.createElement("li");
      item.textContent = `コード ${diagnostic.code} · 要素 ${diagnostic.element}${diagnostic.attribute ? ` · 属性 ${diagnostic.attribute}` : ""} · 該当 ${diagnostic.occurrences}件`;
      details.append(item);
    }
    const section = document.createElement("section");
    section.className = "xead-table";
    const heading = document.createElement("h3");
    heading.textContent = "観察診断";
    section.append(heading, details);
    sections.push(section);
  }
  if (!sections.length) {
    const empty = document.createElement("p");
    empty.textContent = "表示できるテーブルまたは診断はありません。";
    sections.push(empty);
  }
  const displayedFields = view.tables.reduce((count, table) => count + table.fields.length, 0);
  const omittedTables = view.totalTables - view.tables.length;
  const omittedFields = view.totalFields - displayedFields;
  const omittedDiagnostics = view.totalDiagnostics - view.diagnostics.length;
  if (omittedTables || omittedFields || omittedDiagnostics) {
    const clipped = document.createElement("p");
    clipped.className = "hint";
    clipped.textContent = `描画件数を制限しています。未表示：テーブル ${omittedTables}件、項目 ${omittedFields}件、診断分類 ${omittedDiagnostics}件。`;
    sections.unshift(clipped);
  }
  result.replaceChildren(...sections);
  element("xead-status").textContent = `観察完了：テーブル ${view.totalTables}件、項目 ${view.totalFields}件、診断分類 ${view.totalDiagnostics}件`;
}
const xeadFailureCodes = new Set([
  "WORKSPACE_NOT_ALLOWED", "WORKSPACE_ROOT_CHANGED", "WORKSPACE_LOAD_FAILED",
  "SOURCE_INDEX_FAILED", "INVALID_SUBJECT", "UNSUPPORTED_SUBJECT_KIND",
  "SUBJECT_NOT_FOUND", "SUBJECT_AMBIGUOUS", "OPERATION_FAILED",
  "XEAD_SOURCE_READ_FAILED", "XEAD_SOURCE_TOO_LARGE", "XEAD_UNSUPPORTED_FORMAT",
  "XEAD_PARSE_FAILED", "XEAD_PROJECTION_FAILED", "HOST_TRANSPORT_FAILURE",
  "INVALID_HOST_RESPONSE", "INVALID_XEAD_RESPONSE",
]);
function xeadFailureMessage(error: unknown): string {
  const code = error instanceof Error && xeadFailureCodes.has(error.message)
    ? error.message
    : "OPERATION_FAILED";
  return `観察できませんでした：${code}`;
}
// The standard-recipe composition status reads one derivation (`tei recipes`,
// rule v6). The screen shows the derivation's readings and the boundary the
// rule states: `usable` is not a permission to run, and `rank` is a coverage
// order, never a business priority. Nothing here executes or generates.
async function viewRecipes() {
  if (disposed) return;
  if (!client) {
    element("recipes-status").textContent = "Hostに接続してから読み込んでください。";
    return;
  }
  const id = workspace.value;
  const application = element<HTMLInputElement>("recipes-application").value.trim();
  const result = element<HTMLDivElement>("recipes-result");
  responses.invalidate("recipes");
  result.replaceChildren();
  if (!id) {
    element("recipes-status").textContent = "作業領域を選択してから読み込んでください。";
    return;
  }
  // An empty application asks for the whole Workspace: the CLI's reading when
  // `-application` is omitted. The two reads are different contracts, and the
  // report states which scope it answered.
  const scope = application ? `Application ${application}` : "Workspace 全体";
  element("recipes-status").textContent = `${scope}を読み込み中…`;
  await responses.run("recipes", () =>
    application ? client!.viewRecipes(id, application) : client!.viewRecipesWorkspace(id), (reply) => {
    renderRecipes(unwrap(reply));
  }, (error) => {
    result.replaceChildren();
    element("recipes-status").textContent =
      error instanceof Error ? `読み込めませんでした：${error.message}` : "読み込めませんでした。";
  });
}

function renderRecipes(raw: unknown) {
  const view = readRecipesReport(raw), result = element<HTMLDivElement>("recipes-result");
  result.replaceChildren();
  const summaryLine = document.createElement("p");
  summaryLine.className = "hint";
  const scopeLine = view.application
    ? `範囲 Application ${view.application}`
    : `範囲 Workspace 全体（${view.summary.applications} Application）`;
  summaryLine.textContent = `${scopeLine} · 規則 ${view.rule} · 構成 ${view.compositions.length} 件（usable ${view.summary.usable} 件） · 未解決 ${view.unreached.length} 件 · 書くべき宣言 ${view.proposals.length} 件`;
  const boundary = document.createElement("p");
  boundary.className = "hint";
  boundary.textContent = "state は導出の読みであって実行許可ではありません。rank は被覆順であって業務優先ではありません。順位の数はこの報告の範囲内の数です。";
  const compositionList = document.createElement("ul");
  compositionList.className = "recipes-compositions";
  for (const composition of view.compositions) {
    const item = document.createElement("li");
    const owner = composition.application ? composition.application + " / " : "";
    item.textContent = `${owner}${composition.data} · ${composition.state} · 操作 ${composition.operations.join(",")}`;
    // The declaration's reach beside the derivation, copied from the rule's
    // readings: replacements keep the derived row, conflicts are carried and
    // never chosen, gaps name what the rule reads, and the nextStep is the one
    // derivation gap the report points at.
    const details: string[] = [];
    for (const replacement of composition.replacements) {
      details.push(`置換: ${replacement.kind} ← ${replacement.pattern}（導出行は残る）`);
    }
    for (const conflict of composition.conflicts) {
      details.push(`衝突（この規則は選ばない）: ${conflict.kind} · ${conflict.detail}`);
    }
    for (const gap of composition.gaps) {
      details.push(`gap: ${gap.kind} · ${gap.reason}`);
    }
    if (composition.nextStep) {
      details.push(`次の一手: ${composition.nextStep.kind} · ${composition.nextStep.reason}`);
    }
    if (details.length) {
      const reach = document.createElement("p");
      reach.className = "hint";
      reach.textContent = details.join("\n");
      item.append(reach);
    }
    compositionList.append(item);
  }
  const unreachedList = document.createElement("ul");
  unreachedList.className = "recipes-unreached";
  for (const entry of view.unreached) {
    const item = document.createElement("li");
    item.textContent = `${entry.pattern} · ${entry.reason}` +
      (entry.next ? ` · 次に書く宣言: ${entry.next.kind} ${entry.next.subject}` : " · 対象を名指せないため提案なし");
    unreachedList.append(item);
  }
  const proposalList = document.createElement("ul");
  proposalList.className = "recipes-proposals";
  for (const proposal of view.proposals) {
    const item = document.createElement("li");
    const reaches = proposal.applications.length > 1
      ? `（${proposal.applications.join(", ")}）`
      : "";
    item.textContent = `rank ${proposal.rank} · ${proposal.kind} ${proposal.subject}` +
      (proposal.where ? `（${proposal.where}）` : "") +
      ` · 解消 ${proposal.clears.length} 件${reaches} · ${proposal.basis}`;
    proposalList.append(item);
  }
  if (view.problems.length) {
    const problemLine = document.createElement("p");
    problemLine.className = "hint";
    problemLine.textContent = "報告の問題: " + view.problems.join(" · ");
    result.append(summaryLine, boundary, problemLine, compositionList, unreachedList, proposalList);
  } else {
    result.append(summaryLine, boundary, compositionList, unreachedList, proposalList);
  }
}
async function observeXead() {
  if (disposed) return;
  if (!client) {
    element("xead-status").textContent = "Hostに接続してから観察してください。";
    return;
  }
  if (!workspace.value) {
    element("xead-status").textContent = "作業領域を選択してから観察してください。";
    return;
  }
  const id = workspace.value, path = element<HTMLInputElement>("xead-path").value.trim();
  const result = element<HTMLDivElement>("xead-result");
  responses.invalidate("xead");
  result.replaceChildren();
  if (!path) {
    element("xead-status").textContent = "作業領域相対の .xead パスを入力してください。";
    return;
  }
  element("xead-status").textContent = "観察中…";
  await responses.run("xead", () => client!.observeXead(id, path), (reply) => {
    renderXead(unwrap(reply));
  }, (error) => {
    result.replaceChildren();
    element("xead-status").textContent = xeadFailureMessage(error);
  });
}
// The settings design view: the screen's read of the tables the design
// declares. The projection is the design's own data — owner marks, initial
// values, counts — and the reader refuses a response whose authority limits
// no longer state that, because a screen that reads like the design while
// holding something else is worse than no screen.
function renderSettingsDesignView(raw: unknown) {
  const view = readSettingsDesignView(raw);
  if (!view) throw Error("INVALID_SETTINGS_DESIGN_VIEW");
  const result = element<HTMLDivElement>("settings-result");
  const sections: HTMLElement[] = [];
  for (const table of view.tables) {
    const section = document.createElement("section");
    section.className = "xead-table";
    const heading = document.createElement("h3");
    heading.textContent = `${table.sheet} · ${ownerBadgeLabel(table.owner)}${table.refresh ? ` · 読直し ${table.refresh}` : ""}`;
    const summary = document.createElement("p");
    summary.className = "hint";
    summary.textContent = `項目 ${table.rows.length}件 · 初期値 ${table.initialCount}件 · 必須 ${table.requiredCount}件${table.secretCount ? ` · 秘密 ${table.secretCount}件` : ""}`;
    const rows = document.createElement("table");
    for (const row of table.rows) {
      const tr = document.createElement("tr");
      const name = document.createElement("td");
      name.textContent = `${row.name}${row.required ? "（必須）" : ""}${row.secret ? "（秘密）" : ""}`;
      const initial = document.createElement("td");
      initial.textContent = row.hasInitial ? row.initial ?? "" : "（設計の初期値なし）";
      const note = document.createElement("td");
      note.className = "hint";
      note.textContent = row.note ?? "";
      tr.append(name, initial, note);
      rows.append(tr);
    }
    section.append(heading, summary, rows);
    sections.push(section);
  }
  if (!sections.length) {
    const empty = document.createElement("p");
    empty.className = "hint";
    empty.textContent = "この作業領域は設定の表を宣言していません。";
    sections.push(empty);
  }
  result.replaceChildren(...sections);
  element("settings-status").textContent = `読取完了：設定の表 ${view.tables.length}件`;
}
async function loadSettingsDesignView() {
  if (disposed) return;
  if (!client) {
    element("settings-status").textContent = "Hostに接続してから読んでください。";
    return;
  }
  if (!workspace.value) {
    element("settings-status").textContent = "作業領域を選択してから読んでください。";
    return;
  }
  const id = workspace.value;
  const result = element<HTMLDivElement>("settings-result");
  responses.invalidate("settings");
  result.replaceChildren();
  element("settings-status").textContent = "読取中…";
  await responses.run("settings", () => client!.settingsDesignView(id), (reply) => {
    renderSettingsDesignView(unwrap(reply));
  }, (error) => {
    result.replaceChildren();
    const message = error instanceof Error
      && error.message === "SETTINGS_DESIGN_VIEW_LIMITS_DROPPED"
      ? "読めませんでした：権限の限界の記述が欠けている応答でした。"
      : "読めませんでした：OPERATION_FAILED";
    element("settings-status").textContent = message;
  });
}
function setFindings(findings: Finding[] | null) {
  if (!panel.setDiagnosticsForContext(commandContext, findings ?? []))
    throw Error("SELECTION_CHANGED");
  const summary = summarizeFindings(findings);
  element("diagnostic-summary").textContent = summary.text;
  return summary;
}

/** A Pin is a local reading intent, not a Host Grant or an external disclosure. */
function renderPin() {
  const intent = pinState.intent;
  const eligible = selected !== null && catalogIdentity(catalogSnapshot) !== null &&
    inspectEligibility(catalogSnapshot, selected).ok;
  const pinnedEligible = intent !== null &&
    pinnedCatalogMatches() &&
    inspectEligibility(catalogSnapshot, intent.subject).ok;
  element<HTMLButtonElement>("pin-current").disabled =
    disposed || !client || !workspace.value || !eligible;
  element<HTMLButtonElement>("unpin-current").disabled = !intent;
  // Opening a pinned Subject is an explicit foreground navigation, never
  // a side effect of the background pinned-inspection lane.
  element<HTMLButtonElement>("open-pinned").disabled =
    !intent || disposed || !client || intent.workspaceId !== workspace.value ||
    intent.workspaceEpoch !== workspaceEpoch || !pinnedEligible ||
    pinState.observation.state !== "inspected";
  // Requalification is an explicit read, not an automatic revival of old evidence.
  // Allow it after an A→B→A workspace switch only in the original workspace.
  element<HTMLButtonElement>("inspect-pinned").disabled =
    !intent || disposed || !client || intent.workspaceId !== workspace.value ||
    !pinnedEligible;
  element("pin-subject").textContent = intent
    ? `${intent.subject.kind} · ${intent.subject.id}（${intent.workspaceId}）`
    : "固定対象はありません。";
  let status = "未固定";
  if (intent) {
    if (intent.workspaceId !== workspace.value) {
      status = "別の作業領域で固定した対象です。元の作業領域に戻ると再確認できます。";
    } else if (!catalogSnapshot) {
      status = "作業領域のモデル一覧を読み込み中です。";
    } else if (!pinnedCatalogMatches()) {
      status = "モデルの版が未取得か、固定後に変わりました。現在の要素を改めて固定してください。";
    } else if (!pinnedEligible) {
      status = "固定対象が現在の一覧に見つからないか、一意に確定できません。";
    } else if (intent.workspaceEpoch !== workspaceEpoch) {
      status = "作業領域を再読込しました。以前の観測は無効です。再確認してください。";
    } else if (pinState.observation.state === "inspected") {
      status = "読取り済み。現在の開示・操作権限は未確認です。";
    } else if (pinState.observation.state === "needs-requalification") {
      status = "対象の再確認が必要です。";
    } else if (pinState.observation.state === "unavailable") {
      status = "対象を読み取れませんでした。";
    } else {
      status = "固定しました。読取り結果は未確認です。";
    }
  }
  element("pin-status").textContent = status;
  element("pin-version").textContent = pinnedVersion ?? "未取得";
}

async function refreshPinnedSubject() {
  // The selection lane changes the Editor, Graph and Notice. Never call inspect()
  // here: the pinned lane must not alter what the user is currently viewing.
  responses.invalidate("pinned-inspection");
  pinState = invalidatePin(pinState);
  pinnedVersion = null;
  const request = pinRequest(pinState);
  const catalog = catalogSnapshot;
  if (!request || !catalog || !client || disposed ||
      request.workspaceId !== workspace.value ||
      request.workspaceEpoch !== workspaceEpoch ||
      !pinnedCatalogMatches() ||
      !inspectEligibility(catalog, request.subject).ok) {
    renderPin();
    return;
  }
  renderPin();
  await responses.run("pinned-inspection",
    () => readPinnedSubject(client!, request, catalog),
    (view) => {
      if (catalogSnapshot !== catalog || !pinnedCatalogMatches()) {
        pinState = acceptPinObservation(pinState, request, { state: "needs-requalification" });
        renderPin();
        return;
      }
      const updated = acceptPinObservation(pinState, request, { state: "inspected" });
      if (updated === pinState) return;
      pinState = updated;
      pinnedVersion = view.version;
      renderPin();
    },
    (error) => {
      const reason = error instanceof Error ? error.message : "OPERATION_FAILED";
      const mustRequalify = catalogSnapshot !== catalog || !pinnedCatalogMatches() ||
        ["STALE_MODEL_PROJECTION", "INVALID_INSPECTION_RESPONSE",
         "SUBJECT_AMBIGUOUS", "SUBJECT_NOT_FOUND",
         "CATALOG_IDENTITY_UNAVAILABLE"].includes(reason);
      const state = mustRequalify ? "needs-requalification" : "unavailable";
      pinState = acceptPinObservation(pinState, request, { state });
      renderPin();
    });
}

function renderList() {
  const query = search.value.trim().toLocaleLowerCase();
  const matches = entries.filter((e) =>
    `${e.subject.id} ${e.subject.kind} ${e.symbol ?? ""}`
      .toLocaleLowerCase()
      .includes(query),
  );
  element("count").textContent = `${matches.length} 件`;
  const nodes = matches.map((entry) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "subject";
    button.setAttribute(
      "aria-pressed",
      String(
        selected !== null && subjectKey(selected) === subjectKey(entry.subject),
      ),
    );
    const name = document.createElement("span");
    name.textContent = entry.symbol || entry.subject.id;
    const detail = document.createElement("small");
    detail.textContent = `${entry.subject.kind} · ${entry.subject.id}${entry.ambiguous ? " · 対象未確定" : ""}`;
    button.append(name, detail);
    button.addEventListener(
      "click",
      () => emitInspectorSelection(button, {
        workspaceId: workspace.value, workspaceEpoch, subject: entry.subject,
      }),
    );
    return button;
  });
  list.replaceChildren(...nodes);
  if (!nodes.length) {
    const empty = document.createElement("p");
    empty.textContent = "該当する要素はありません。";
    list.append(empty);
  }
  renderPin();
}
async function inspect(subject: Subject) {
  if (!client || !workspace.value || disposed) return;
  clearRequiredPreview();
  const eligibility = inspectEligibility(catalogSnapshot, subject);
  if (!eligibility.ok) {
    // All existing selection routes meet here. Never issue an unqualified
    // Inspect for a globally ambiguous or unavailable Canonical Subject.
    responses.invalidate("inspection");
    const request = ++inspectionEpoch;
    selected = null;
    title.textContent = subject.id;
    renderList();
    editor.setDocument({
      id: "unresolved",
      version: `${workspaceEpoch}:${request}`,
      text: `候補の同一性は未確定です：${eligibility.reason}`,
    });
    graph.update({ width: 680, height: 240, nodes: [], edges: [] });
    element("graph-note").textContent = "対象の一意性が未確定のため関連図は保留しました。";
    element("source-status").textContent = "対象未確定";
    showInspectionLimits(null);
    notice.textContent = `候補の閲覧は継続できます。Inspectは保留：${eligibility.reason}`;
    notice.dataset.state = "error";
    return false;
  }
  const context = workspaceEpoch,
    request = ++inspectionEpoch,
    id = workspace.value,
    catalog = catalogSnapshot!;
  selected = subject;
  title.textContent = subject.id;
  renderList();
  element("source-status").textContent = "モデル投影を取得中";
  showInspectionLimits(null, "取得中");
  editor.setDocument({
    id: "pending",
    version: `${context}:${request}`,
    text: "選択した要素を取得しています。",
  });
  const related = relatedGraph(entries.filter((entry) => !entry.ambiguous), subject);
  graph.update(related.input);
  graph.setSelectedNode(subjectKey(subject));
  element("graph-note").textContent = related.hidden
    ? `親子関係のうち8件を表示（ほか${related.hidden}件）`
    : "選択要素と、一覧に含まれる直接の親子関係";
  return responses.run("inspection", () => client!.inspectSubject(id, subject.kind, subject.id), (reply) => {
    if (context !== workspaceEpoch || request !== inspectionEpoch ||
        catalog !== catalogSnapshot || !selected ||
        subjectKey(subject) !== subjectKey(selected)) return;
    const raw = unwrap(reply);
    const view = readInspection(raw, subject, catalog);
    if (subject.kind === "semantic-attribute") {
      requiredPreviewContext = {
        workspaceID: id, workspaceEpoch: context, inspectionEpoch: request,
        subject, catalog, inspection: raw,
      };
      element<HTMLButtonElement>("preview-required").disabled = false;
      element<HTMLButtonElement>("review-required").disabled = saveClient === null;
      element("required-preview-status").textContent =
        "現在のInspect結果から、未審査の候補を作成できます。";
    }
    editor.setDocument({
      id: `${id}/${subjectKey(subject)}`,
      version: view.version,
      text: view.text,
    });
    element("source-status").textContent = `参照情報：${view.sourceStatus}`;
    showInspectionLimits(view.authorityLimits);
    notice.textContent = "選択したモデルの投影を表示しています。";
    notice.dataset.state = "ready";
  }, (error) => {
    const stale = error instanceof Error && error.message === "STALE_MODEL_PROJECTION";
    editor.setDocument({
      id: "unavailable",
      version: `${context}:${request}`,
      text: stale
        ? "CatalogとInspectの版が一致しません。一覧を再読み込みしてください。"
        : "この要素の投影は取得できませんでした。",
    });
    if (stale) {
      graph.update({ width: 680, height: 240, nodes: [], edges: [] });
      element("graph-note").textContent =
        "参照中にモデルの更新を検出しました。一覧を再読み込みしてください。";
    }
    element("source-status").textContent = stale ? "版不一致" : "未取得";
    showInspectionLimits(null);
    throw error;
  });
}
async function validate(signal?: AbortSignal) {
  if (!client || !workspace.value) throw Error("HOST_NOT_CONNECTED");
  const context = workspaceEpoch,
    id = workspace.value;
  let outcome: { kind: "success" | "failure"; message: string } | undefined;
  await responses.run("validation", () => client!.validateWorkspace(id), (reply) => {
  if (signal?.aborted || context !== workspaceEpoch) return;
  const { errors, warnings } = setFindings(readValidation(unwrap(reply)));
  notice.textContent = errors
    ? `検証で${errors}件のエラーが見つかりました。`
    : `検証結果：エラーなし、警告${warnings}件。`;
  notice.dataset.state = errors ? "error" : "ready";
  outcome = errors
    ? {
        kind: "failure" as const,
        message: `検証エラー ${errors}件。診断を確認してください。`,
      }
    : { kind: "success" as const, message: `検証完了。警告 ${warnings}件。` };
  }, (error) => { throw error; });
  return outcome ?? { kind: "denied" as const, message: "表示対象が変わったため結果を破棄しました。" };
}
async function loadWorkspace() {
  if (!client || !workspace.value || disposed) return;
  const context = ++workspaceEpoch,
    id = workspace.value;
  // A reload of the same workspace keeps the selection the user made.
  const keep = id === shownWorkspace ? selected : null;
  shownWorkspace = id;
  clearRequiredPreview();
  responses.reset();
  pinState = invalidatePin(pinState);
  pinnedVersion = null;
  element("xead-result").replaceChildren();
  element("xead-status").textContent = "未取得";
  commandContext = panel.beginContext();
  ++inspectionEpoch;
  selected = null;
  entries = [];
  catalogSnapshot = null;
  renderList();
  setFindings(null);
  title.textContent = "モデルを読み込み中";
  element("source-status").textContent = "未取得";
  element("revision").textContent = "未取得";
  showInspectionLimits(null);
  editor.setDocument({
    id: "empty",
    version: String(context),
    text: "作業領域を読み込んでいます。",
  });
  graph.update({ width: 680, height: 240, nodes: [], edges: [] });
  element("graph-note").textContent = "作業領域を読み込み中";
  notice.textContent = "一覧を取得しています。";
  let reply: Reply | undefined;
  await responses.run("catalog", () => client!.catalogWorkspace(id, ""), (value) => { reply = value; }, (error) => { throw error; });
  if (!reply) return;
  if (disposed || context !== workspaceEpoch) return;
  const catalog = readCatalog(unwrap(reply));
  catalogSnapshot = catalog;
  entries = catalog.entries;
  element("revision").textContent = catalog.modelRevision;
  renderList();
  const initial =
    entries.find((e) => keep !== null && subjectKey(e.subject) === subjectKey(keep)) ??
    entries.find(
      (e) =>
        e.subject.kind === "semantic-data" && e.subject.id === "sales.order",
    ) ?? entries[0];
  if (initial) {
    // Failure to Inspect must not prevent independent workspace validation.
    try {
      await inspect(initial.subject);
    } catch (error) {
      if (!disposed && context === workspaceEpoch) showFailure(error);
    }
  } else {
    title.textContent = "モデルはありません";
    editor.setDocument({
      id: "empty",
      version: `${context}:loaded`,
      text: "一覧は空です。",
    });
  }
  if (context === workspaceEpoch) await validate();
}
const panel = mountCommandPanel(element("commands"), {
  commands: [
    {
      id: "validate",
      label: "作業領域を検証",
      description: "共通Go操作で診断を取得",
    },
    {
      id: "refresh",
      label: "一覧を再読み込み",
      description: "現在のモデルを再取得",
    },
    {
      id: "inspect",
      label: "選択要素を再取得",
      description: "正規化モデルの投影を更新",
    },
  ],
  async invoke(id, signal) {
    const context = workspaceEpoch;
    const selection = inspectionEpoch;
    try {
      if (!client || !workspace.value)
        return { kind: "denied", message: "Hostに接続していません。" };
      if (id === "validate") return await validate(signal);
      if (id === "refresh") {
        await loadWorkspace();
        return { kind: "success", message: "一覧を再取得しました。" };
      }
      if (id === "inspect" && selected) {
        const accepted = await inspect(selected);
        if (!accepted || signal.aborted || selection + 1 !== inspectionEpoch)
          return { kind: "denied", message: "選択が変わったため結果を破棄しました。" };
        return { kind: "success", message: "投影を再取得しました。" };
      }
      return { kind: "denied", message: "参照する要素を選択してください。" };
    } catch (error) {
      if (!signal.aborted && context === workspaceEpoch) showFailure(error);
      return {
        kind: "failure",
        message: error instanceof Error ? error.message : "OPERATION_FAILED",
      };
    }
  },
});
// The UI event is a request, not an authorization or a direct Host operation.
// Only the two known local surfaces may initiate a read-only selection.
document.addEventListener(INSPECTOR_SELECTION_EVENT, (event) => {
  const target = event.target;
  if (!(target instanceof Node) ||
      (!list.contains(target) && !element("graph").contains(target))) return;
  const subject = inspectorSelectionFromEvent(event, workspace.value, workspaceEpoch);
  if (subject) void inspect(subject).catch(showFailure);
});
workspace.addEventListener("change", () => {
  search.value = "";
  void loadWorkspace().catch(showFailure);
});
element("xead-path").addEventListener("input", () => {
  responses.invalidate("xead");
  element("xead-result").replaceChildren();
  element("xead-status").textContent = "パスが変更されました。未取得";
});
element("observe-xead").addEventListener("click", () => void observeXead());
element("load-recipes").addEventListener("click", () => void viewRecipes());
element("load-settings").addEventListener("click", () => void loadSettingsDesignView());
element("xead-path").addEventListener("keydown", (event) => {
  handleXeadPathKeydown(event, () => void observeXead());
});
element("pin-current").addEventListener("click", () => {
  if (!selected || !workspace.value || !catalogSnapshot ||
      catalogIdentity(catalogSnapshot) === null ||
      !inspectEligibility(catalogSnapshot, selected).ok)
    return;
  responses.invalidate("pinned-inspection");
  pinState = pinSubject(pinState, workspace.value, workspaceEpoch, selected);
  pinnedCatalogIdentity = catalogIdentity(catalogSnapshot);
  pinnedVersion = null;
  renderPin();
  void refreshPinnedSubject();
});
element("open-pinned").addEventListener("click", () => {
  const intent = pinState.intent;
  if (!intent || !client || disposed || intent.workspaceId !== workspace.value ||
      intent.workspaceEpoch !== workspaceEpoch || !pinnedCatalogMatches() ||
      pinState.observation.state !== "inspected" ||
      !inspectEligibility(catalogSnapshot, intent.subject).ok) return;
  // Only this user action changes Focus; it still goes through the existing
  // eligibility check and Host-owned foreground Inspector.
  void inspect(intent.subject).catch(showFailure);
});
element("unpin-current").addEventListener("click", () => {
  responses.invalidate("pinned-inspection");
  pinState = unpinSubject(pinState);
  pinnedCatalogIdentity = null;
  pinnedVersion = null;
  renderPin();
});
element("inspect-pinned").addEventListener("click", () => {
  const intent = pinState.intent;
  if (!intent || !client || disposed || intent.workspaceId !== workspace.value ||
      !pinnedCatalogMatches() ||
      !inspectEligibility(catalogSnapshot, intent.subject).ok)
    return;
  if (intent.workspaceEpoch !== workspaceEpoch) {
    // The user explicitly rebinds the *same* pinned Subject to the current
    // workspace generation; this never restores an old Reader observation.
    pinState = pinSubject(pinState, workspace.value, workspaceEpoch, intent.subject);
    pinnedVersion = null;
  }
  void refreshPinnedSubject();
});
renderPin();
search.addEventListener("input", renderList);
element("preview-required").addEventListener("click", showRequiredPreview);
element("review-required").addEventListener("click", () => void reviewRequired());
element("accept-required").addEventListener("click", () => void acceptRequired());
element("lookup-required").addEventListener("click", () => void lookupRequired());
element("validate").addEventListener(
  "click",
  () => void panel.execute("validate"),
);
window.addEventListener(
  "pagehide",
  () => {
    disposed = true;
    clearRequiredPreview();
    responses.dispose();
    ++workspaceEpoch;
    ++inspectionEpoch;
    panel.dispose();
    graph.dispose();
    editor.destroy();
  },
  { once: true },
);

async function connect() {
  // The runtime URL is served by the actual Wails Host. No local mock fallback.
  const runtimeURL = "/wails/runtime.js";
  const runtime = await import(runtimeURL);
  if (typeof runtime.Call?.ByName !== "function")
    throw Error("WAILS_RUNTIME_UNAVAILABLE");
  client = createReadOnlyClient((name: string, ...args: unknown[]) =>
    runtime.Call.ByName(name, ...args),
  ) as Client;
  saveClient = createSourceSaveClient((name: string, ...args: unknown[]) =>
    runtime.Call.ByName(name, ...args),
  );
  const refs = unwrap(await client.listWorkspaces());
  if (
    !Array.isArray(refs) ||
    !refs.every(
      (r) => r && typeof r.id === "string" && typeof r.label === "string",
    )
  )
    throw Error("INVALID_WORKSPACE_LIST");
  workspace.replaceChildren(
    ...refs.map((ref) => {
      const option = document.createElement("option");
      option.value = ref.id;
      option.textContent = `${ref.label} (${ref.id})`;
      return option;
    }),
  );
  workspace.disabled = false;
  element("connection").textContent = "実Hostに接続";
  element("connection").dataset.state = "ready";
  if (!refs.length) {
    notice.textContent = "Hostが許可した作業領域はありません。";
    return;
  }
  await loadWorkspace();
}
void connect().catch((error) => {
  element("connection").textContent = "接続できません";
  showFailure(error);
});
