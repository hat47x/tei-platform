import {Call} from "/wails/runtime.js";
import {createReadOnlyClient} from "./client.mjs";
import {createPreviewScope} from "./preview-scope.mjs";
import {summarizeView} from "./view-format.mjs";
import {describeField, initialValueText, OPERATION_CALLS, planApplicationScreen, planDerivedRun, planOperationForm, planOperationSurface, WRITE_KINDS} from "./operation-form.mjs";

const api = createReadOnlyClient((name, ...args) => Call.ByName(name, ...args));
const workspace = document.querySelector("#workspace");
const state = document.querySelector("#state");
const output = document.querySelector("#output");
const xeadPath = document.querySelector("#xead-path");
const observeButton = document.querySelector("#observe");
const previewState = document.querySelector("#preview-state");
const previewResult = document.querySelector("#preview-result");
const previewScope = createPreviewScope();
const viewScope = createPreviewScope();
const commandScope = createPreviewScope();
const operationScope = createPreviewScope();
let viewBusy = false;
let commandBusy = false;
let operationBusy = false;
const applicationInput = document.querySelector("#application-id");
const patternInput = document.querySelector("#pattern-id");
const viewApplicationButton = document.querySelector("#view-application");
const viewPatternButton = document.querySelector("#view-pattern");
const viewPackageButton = document.querySelector("#view-package");
const packageInput = document.querySelector("#package-id");
const viewState = document.querySelector("#view-state");
const viewOutput = document.querySelector("#view-output");
const capabilityInput = document.querySelector("#command-capability");
const commandInputs = document.querySelector("#command-inputs");
const commandPeriods = document.querySelector("#command-periods");
const commandAllowed = document.querySelector("#command-allowed");
const commandReferenceStore = document.querySelector("#command-reference-store");
const planCommandButton = document.querySelector("#plan-command");
const executeCommandButton = document.querySelector("#execute-command");
const commandState = document.querySelector("#command-state");
const commandOutput = document.querySelector("#command-output");
const actions = ["catalog", "validate", "inspect"].map((id) => document.getElementById(id));
const operationIDInput = document.querySelector("#operation-id");
const viewOperationSurfaceButton = document.querySelector("#view-operation-surface");
const viewApplicationScreenButton = document.querySelector("#view-application-screen");
const viewOperationFormButton = document.querySelector("#view-operation-form");
const operationsState = document.querySelector("#operations-state");
const operationsOutput = document.querySelector("#operations-output");
const operationLaneScope = createPreviewScope();
let operationLaneBusy = false;
// Saves whose answers have not arrived yet keep the operation lane from
// rendering another form. Showing the form again while they run would put an
// enabled form beside the held ones, so the same operation could be sent twice.
// The lane stays held until the last answer, not the first.
let derivedOperationsInFlight = 0;

function display(label, response) {
  state.textContent = response.ok ? label + "：Operation応答（診断の有無は結果を参照）"
    : label + "：" + response.failure.code;
  output.textContent = JSON.stringify(response, null, 2);
}
function selectedID() { return workspace.value; }
function parseInputs(value) {
  const out = {};
  for (const part of value.split(",")) {
    const index = part.indexOf("=");
    if (index <= 0) continue;
    out[part.slice(0, index).trim()] = part.slice(index + 1).trim();
  }
  return out;
}
function displayCommand(label, response) {
  commandState.textContent = response.ok ? label + "：Command応答" : label + "：" + response.failure.code;
  commandOutput.textContent = JSON.stringify(response, null, 2);
}
function updateCommandButtons() {
  const disabled = !selectedID() || commandBusy;
  planCommandButton.disabled = disabled;
  executeCommandButton.disabled = disabled;
}
function invalidateCommand() {
  commandScope.reset();
  commandBusy = false;
  commandState.textContent = "";
  commandOutput.textContent = "";
  updateCommandButtons();
}
async function runCommand(label, action) {
  const id = selectedID();
  if (!id || commandBusy) return;
  commandBusy = true;
  updateCommandButtons();
  commandState.textContent = "実行中…";
  const current = await commandScope.run(
    () => action(id),
    (response) => displayCommand(label, response),
    () => { commandState.textContent = "失敗: HOST_TRANSPORT_FAILURE"; commandOutput.textContent = ""; });
  if (current) {
    commandBusy = false;
    updateCommandButtons();
  }
}

function renderView(value) {
  viewOutput.replaceChildren();
  for (const section of summarizeView(value)) {
    text(viewOutput, "h3", section.title);
    if (Array.isArray(section.header) && section.header.length) {
      const table = document.createElement("table");
      const head = document.createElement("tr");
      for (const label of section.header) text(head, "th", label);
      table.appendChild(head);
      for (const row of section.rows || []) {
        const tr = document.createElement("tr");
        for (const cell of row) text(tr, "td", cell);
        table.appendChild(tr);
      }
      viewOutput.appendChild(table);
    } else {
      for (const row of section.rows || []) text(viewOutput, "p", row.join("："));
    }
  }
}
function displayView(label, response) {
  viewState.textContent = response.ok ? label + "：ビュー応答" : label + "：" + response.failure.code;
  if (!response.ok) {
    viewOutput.textContent = JSON.stringify(response, null, 2);
    return;
  }
  renderView(response.value);
}
function updateViewButtons() {
  const disabled = !selectedID() || viewBusy;
  viewApplicationButton.disabled = disabled;
  viewPatternButton.disabled = disabled;
  viewPackageButton.disabled = disabled;
}
function invalidateView() {
  viewScope.reset();
  viewBusy = false;
  viewState.textContent = "";
  viewOutput.replaceChildren();
  updateViewButtons();
}
async function runView(label, action) {
  const id = selectedID();
  if (!id || viewBusy) return;
  viewBusy = true;
  updateViewButtons();
  viewState.textContent = "実行中…";
  const current = await viewScope.run(
    () => action(id),
    (response) => displayView(label, response),
    () => { viewState.textContent = "失敗: HOST_TRANSPORT_FAILURE"; viewOutput.replaceChildren(); });
  if (current) {
    viewBusy = false;
    updateViewButtons();
  }
}

function clearPreview() {
  previewState.textContent = "";
  previewResult.replaceChildren();
}
function text(parent, tag, value) {
  const node = document.createElement(tag);
  node.textContent = String(value ?? "");
  parent.appendChild(node);
  return node;
}
function renderObservation(value) {
  const observation = value?.observation;
  if (!observation || typeof observation !== "object") {
    previewResult.replaceChildren();
    previewState.textContent = "失敗: INVALID_HOST_RESPONSE";
    return;
  }
  previewResult.replaceChildren();
  const tables = Array.isArray(observation.tables) ? observation.tables : [];
  for (const table of tables) {
    text(previewResult, "h3", `${table.name || "（名称なし）"} — ${table.source?.sourceKind || "Table"}:${table.source?.sourceID || ""}`);
    const grid = document.createElement("table");
    const head = document.createElement("tr");
    for (const label of ["フィールド", "Source ID", "Data type ID"]) text(head, "th", label);
    grid.appendChild(head);
    for (const field of Array.isArray(table.fields) ? table.fields : []) {
      const row = document.createElement("tr");
      text(row, "td", field.name || "（名称なし）");
      text(row, "td", field.source?.sourceID || "");
      text(row, "td", field.dataType?.sourceID || "");
      grid.appendChild(row);
    }
    previewResult.appendChild(grid);
  }
  const diagnostics = Array.isArray(observation.diagnostics) ? observation.diagnostics : [];
  text(previewResult, "h3", "診断");
  if (!diagnostics.length) text(previewResult, "p", "診断なし");
  for (const diagnostic of diagnostics) {
    text(previewResult, "p", [diagnostic.code, diagnostic.element, diagnostic.attribute,
      `件数 ${diagnostic.occurrences}`].filter(Boolean).join(" / "));
  }
  previewState.textContent = "限定観察結果（読取専用・非Canonical）";
}
function invalidatePreview() {
  previewScope.reset();
  clearPreview();
  observeButton.disabled = !selectedID() || !xeadPath.value.trim();
}
function updateOperationButtons() {
  for (const button of actions) button.disabled = !selectedID() || operationBusy;
}

// The operation surface and the per-operation form are two read projections over
// the same World the CLI reads. The screen renders what the derivation states; it
// never names a control, a required flag or an outcome the contract does not
// carry, and a projection whose plan reports a problem is shown as a problem
// instead of being rendered as if it were complete.
function updateOperationsButtons() {
  const disabled = !selectedID() || operationLaneBusy || derivedOperationsInFlight > 0;
  viewOperationSurfaceButton.disabled = disabled;
  viewApplicationScreenButton.disabled = disabled;
  viewOperationFormButton.disabled = disabled || !operationIDInput.value.trim();
  // Changing one of these clears the form, and the answer of a save still running with it.
  workspace.disabled = applicationInput.disabled = operationIDInput.disabled = derivedOperationsInFlight > 0;
}
// The three values that choose a form; a save is sent only while they are what it was drawn with.
const operationScopeKey = () => JSON.stringify([selectedID(), applicationInput.value.trim(), operationIDInput.value.trim()]);
function invalidateOperations() {
  // A script can raise "input" on a disabled field; the running save's form stays.
  if (derivedOperationsInFlight > 0) return;
  operationLaneScope.reset();
  operationLaneBusy = false;
  operationsState.textContent = "";
  operationsOutput.replaceChildren();
  updateOperationsButtons();
}
function displayOperationsFailure(label, response) {
  operationsState.textContent = label + "：" + response.failure.code;
  const pre = document.createElement("pre");
  pre.textContent = JSON.stringify(response.failure, null, 2);
  operationsOutput.replaceChildren(pre);
}
function renderProblems(label, problems) {
  operationsState.textContent = label + "：契約の表示計画に問題があります（" + problems.length + "件）";
  operationsOutput.replaceChildren();
  const list = document.createElement("ul");
  for (const problem of problems) text(list, "li", problem);
  operationsOutput.appendChild(list);
}
function renderOperationSurface(plan) {
  operationsOutput.replaceChildren();
  const meta = document.createElement("table");
  const metaHead = document.createElement("tr");
  for (const label of ["application", "effect", "操作数", "導出", "宣言", "無人", "未導出"]) text(metaHead, "th", label);
  meta.appendChild(metaHead);
  const metaRow = document.createElement("tr");
  for (const value of [
    plan.application,
    plan.effect,
    plan.summary ? plan.summary.operations : "",
    plan.summary ? plan.summary.derived : "",
    plan.summary ? plan.summary.declared : "",
    plan.summary ? plan.summary.unattended : "",
    plan.summary ? plan.summary.gaps : "",
  ]) text(metaRow, "td", value);
  meta.appendChild(metaRow);
  operationsOutput.appendChild(meta);

  for (const entry of plan.targets) {
    text(operationsOutput, "h3", entry.target);
    const table = document.createElement("table");
    const head = document.createElement("tr");
    for (const label of ["操作", "種別", "由来", "無人/有人", "効果", "入力"]) text(head, "th", label);
    table.appendChild(head);
    for (const operation of entry.operations) {
      const row = document.createElement("tr");
      text(row, "td", operation.id);
      text(row, "td", operation.kind);
      text(row, "td", operation.origin);
      text(row, "td", operation.autonomy);
      text(row, "td", operation.effects.join(", "));
      text(row, "td", operation.inputs.join(", "));
      table.appendChild(row);
    }
    table.setAttribute("aria-label", entry.target + " の操作");
    operationsOutput.appendChild(table);
  }

  if (plan.gaps.length) {
    text(operationsOutput, "h3", "導出できなかった操作");
    const table = document.createElement("table");
    const head = document.createElement("tr");
    for (const label of ["対象", "種別", "理由", "詳細"]) text(head, "th", label);
    table.appendChild(head);
    for (const gap of plan.gaps) {
      const row = document.createElement("tr");
      for (const value of [gap.target, gap.kind, gap.reason, gap.detail]) text(row, "td", value);
      table.appendChild(row);
    }
    operationsOutput.appendChild(table);
  }

  text(operationsOutput, "h3", "投影の制限");
  const limits = document.createElement("ul");
  for (const limit of plan.limits) text(limits, "li", limit);
  operationsOutput.appendChild(limits);
}
function renderOperationForm(plan, output = operationsOutput) {
  output.replaceChildren();
  const meta = document.createElement("table");
  const metaHead = document.createElement("tr");
  for (const label of ["operation", "種別", "対象", "effect", "業務キー", "更新範囲"]) text(metaHead, "th", label);
  meta.appendChild(metaHead);
  const metaRow = document.createElement("tr");
  for (const value of [
    plan.operation,
    plan.kind,
    plan.target,
    plan.effect,
    plan.businessKey.join(", "),
    plan.scopeDerived ? plan.scopeAttributes.join(", ") : "未導出",
  ]) text(metaRow, "td", value);
  meta.appendChild(metaRow);
  output.appendChild(meta);

  const table = document.createElement("table");
  const head = document.createElement("tr");
  for (const label of ["項目", "定義ID", "表示名", "契約の記述", "必須", "参照のみ", "値域", "初期値", "最大長", "検査", "編集不可の理由", "関連削除"]) text(head, "th", label);
  table.appendChild(head);
  for (const field of plan.fields) {
    const row = document.createElement("tr");
    text(row, "td", field.name);
    text(row, "td", field.attribute || "—");
    text(row, "td", field.label);
    text(row, "td", describeField(field));
    text(row, "td", field.required ? "必須" : "");
    text(row, "td", field.readOnly ? "参照のみ" : "");
    text(row, "td", field.values.join(", "));
    // The values below come from the field's attribute contract. The screen does
    // not derive them: the 初期値 column shows which of five answers the contract
    // states (a declared suggestion, an explicit empty, no declaration, a kind
    // that takes no initial value, or no facet), and editability reason codes as
    // the contract states them. The value itself is never written into the input.
    text(row, "td", initialValueText(field));
    text(row, "td", field.maxLength ? String(field.maxLength) : "");
    text(row, "td", field.checkIds.join(", "));
    text(row, "td", field.readOnly ? field.editableReasons.join(" / ") : "");
    text(row, "td", field.facet ? field.onDeleteState : "");
    if (field.key) row.setAttribute("data-business-key", "true");
    table.appendChild(row);
  }
  table.setAttribute("aria-label", "入力項目");
  output.appendChild(table);

  if (plan.actions.length) {
    text(output, "h3", "確定結果");
    const list = document.createElement("ul");
    for (const action of plan.actions) text(list, "li", action.message);
    output.appendChild(list);
  }
  if (plan.rules.length) {
    text(output, "h3", "規則");
    const list = document.createElement("ul");
    for (const rule of plan.rules) text(list, "li", rule.message);
    output.appendChild(list);
  }
  text(output, "h3", "投影の制限");
  const limits = document.createElement("ul");
  for (const limit of plan.limits) text(limits, "li", limit);
  output.appendChild(limits);

  // Execution controls exist only for a write operation that DECLARES a binding.
  // A read has no binding, and an unbound write has none either; offering a run
  // control for either would present an action the Host refuses.
  if (WRITE_KINDS.includes(plan.kind) && plan.binding) {
    renderExecutionControls(output, plan);
  }
}

// renderExecutionControls draws the inputs a derived write needs and the button
// that runs it.
//
// The inputs are keyed by the model's attribute identity, not by the short
// display name, because that is the identity the binding reads. A field the
// contract made read-only is not offered: the Host reads the operation's
// declared inputs only.
function renderExecutionControls(output, plan) {
  text(output, "h3", "実行");
  const form = document.createElement("form");
  form.setAttribute("aria-label", "実行入力");
  form.scopeKey = operationScopeKey();
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    runDerivedOperation(output, plan, form);
  });

  const inputs = [];
  for (const field of plan.editFields) {
    if (!field.attribute) continue; // a synthetic input has no model identity
    const label = document.createElement("label");
    text(label, "span", field.label || field.name);
    const input = document.createElement("input");
    input.type = "text";
    input.name = field.attribute;
    input.setAttribute("data-attribute", field.attribute);
    if (field.required) input.required = true;
    // The declared width is a contract of the value, not a widget preference:
    // render it as the input's maxlength so a longer value cannot be typed.
    if (field.typing) holdToPattern(input, new RegExp(field.typing, "u"));
    else if (field.maxLength) input.maxLength = field.maxLength;
    // An initial value is a SUGGESTION for a new record. It goes into the
    // placeholder, never into input.value: pre-filling the control would submit a
    // value the caller never entered as if it were their input.
    if (plan.kind === "create" && field.initialValueHint) {
      input.placeholder = "初期値の提案: " + field.initialValueHint;
    }
    label.appendChild(input);
    form.appendChild(label);
    inputs.push(input);
    if (plan.asksReadValues) renderReadValue(form, field, inputs);
  }
  // The business key identifies the row a write changes. It is not part of the
  // update scope (a key names a row; the scope names what may change), so it is
  // not an editable field - yet without it the Host cannot build a WHERE clause
  // and the write is refused with a technical failure. Offering it read here is
  // what makes the run control usable for an update; for a create the key is
  // usually among the editable fields already, so dedupe by attribute identity.
  const offered = new Set(plan.editFields.filter((f) => f.attribute).map((f) => f.attribute));
  for (const name of plan.businessKey) {
    const field = (plan.fields || []).find((f) => f.name === name && f.attribute);
    if (!field || offered.has(field.attribute)) continue;
    offered.add(field.attribute);
    const label = document.createElement("label");
    text(label, "span", (field.label || field.name) + "（業務キー）");
    const input = document.createElement("input");
    input.type = "text";
    input.name = field.attribute;
    input.setAttribute("data-attribute", field.attribute);
    input.required = true;
    if (field.typing) holdToPattern(input, new RegExp(field.typing, "u"));
    else if (field.maxLength) input.maxLength = field.maxLength;
    label.appendChild(input);
    form.appendChild(label);
    inputs.push(input);
  }
  // An update of a versioned row must state the version the caller read; without
  // it the save cannot tell a stale caller from a current one and refuses.
  if (plan.versionInput) {
    const label = document.createElement("label");
    text(label, "span", "読んだときの版");
    const input = document.createElement("input");
    input.type = "text";
    input.name = plan.versionInput;
    input.setAttribute("data-attribute", plan.versionInput);
    input.required = true;
    label.appendChild(input);
    form.appendChild(label);
    inputs.push(input);
  }
  // A save_collection carries two more inputs the contract derives, and the
  // run control cannot work without either: the digest the caller states for
  // the detail set it read (the guard compares it), and the replacement detail
  // set itself. The digest is declared read-only (it names what the caller
  // must state, not a value the model owns), and the detail set is a set of
  // rows, so neither appears among the editable fields.
  for (const field of plan.detailFields) {
    if (!field.attribute || offered.has(field.attribute)) continue;
    offered.add(field.attribute);
    const label = document.createElement("label");
    text(label, "span", (field.label || field.name) + "（明細集合・JSON配列）");
    const input = document.createElement("textarea");
    input.name = field.attribute;
    input.setAttribute("data-attribute", field.attribute);
    input.setAttribute("data-detail-set", "true");
    if (field.required) input.required = true;
    label.appendChild(input);
    form.appendChild(label);
    inputs.push(input);
  }
  // A detail set that is one of several many relations cannot be identified
  // by the parent key alone. The refusal is kept (the derivation refuses the
  // ambiguity) and the UI says so instead of offering a digest for the wrong
  // relation (#8364 supplement, 2026-12-11).
  const multipleDetailSets = (plan.detailFields || []).length > 1;
  for (const field of plan.detailDigestFields) {
    const label = document.createElement("label");
    text(label, "span", (field.label || field.name) + "（ガード用ダイジェスト）");
    const input = document.createElement("input");
    input.type = "text";
    input.name = field.name;
    input.setAttribute("data-digest-input", field.name);
    if (field.required) input.required = true;
    if (multipleDetailSets) {
      input.disabled = true;
      input.placeholder = "未対応: 複数の many relation を一つのダイジェストで識別できません";
      label.appendChild(input);
      form.appendChild(label);
      inputs.push(input);
      continue;
    }
    label.appendChild(input);
    form.appendChild(label);
    inputs.push(input);
    // The digest is READ, not typed: the screen asks the Host for the digest of
    // the detail set as it is stored right now, and offers that as the value.
    // The caller states it back when saving, and the guard refuses if another
    // writer moved the set in between.
    //
    // It is NOT fetched on every change/blur of the parent key: a late answer
    // could overwrite the value after the caller moved on, and an automatic
    // refetch during editing moves the meaning of the digest away from the row
    // the caller read. The digest is pinned to one read (the snapshot) and only
    // an explicit control fetches it again. See fetchDigest below.
    // The digest Host takes one parent key. A composite business key cannot
    // name the row by one value, so the control is shown as unsupported rather
    // than picking one input (the refusal stays; the UI names it).
    if ((plan.businessKey || []).length !== 1) {
      input.disabled = true;
      input.placeholder = "未対応: 親キーを一つに定められません（複合キー）";
      label.appendChild(input);
      form.appendChild(label);
      inputs.push(input);
      continue;
    }
    const refresh = document.createElement("button");
    refresh.type = "button";
    refresh.textContent = "明細ダイジェストを再取得";
    refresh.setAttribute("data-digest-refresh", field.name);
    refresh.addEventListener("click", () => fetchDigest(input, field.name, form, plan));
    label.appendChild(refresh);
  }

  const button = document.createElement("button");
  button.type = "submit";
  button.textContent = "実行";
  button.setAttribute("data-execute-operation", plan.operation);
  form.appendChild(button);

  const result = document.createElement("p");
  result.setAttribute("data-execute-result", plan.operation);
  form.appendChild(result);

  output.appendChild(form);
  output.appendChild(result);
}

// holdToPattern keeps text out that the declared type cannot hold, typed,
// dropped or pasted. After one refusal nothing more goes in at the caret and
// saving is refused, until the reader changes the value: "1.0" in an integer
// must not become 10, and a click must not turn what is left into the answer.
// Deleting always works, so an old value that no longer fits can be corrected.
function holdToPattern(input, pattern) {
  let stopped = false;
  let refused = false;
  let kept = "";
  const stop = (value) => {
    stopped = true;
    kept = value;
    input.setCustomValidity("この項目に入らない文字があるため、入力を止めました。残っている値を直してから、続けてください（空の欄ではBackspaceキーを押します）。");
    input.reportValidity();
  };
  const release = () => {
    stopped = false;
    input.setCustomValidity("");
  };
  input.addEventListener("beforeinput", (event) => {
    refused = false;
    if (event.isComposing || !event.inputType.startsWith("insert") || event.inputType === "insertLineBreak") return;
    const {value, selectionStart: start, selectionEnd: end} = input;
    const typedOn = stopped && start === end && !/^insertFrom/.test(event.inputType);
    if (!typedOn && event.data !== null && pattern.test(value.slice(0, start) + event.data + value.slice(end))) return;
    event.preventDefault();
    refused = true;
    stop(value);
  });
  input.addEventListener("input", (event) => {
    if (!stopped || event.isComposing) return;
    if (refused) input.value = kept; // a browser may not let the insertion be cancelled
    else if (input.value !== kept) release();
  });
  // Nothing is left to change in an empty field.
  input.addEventListener("keydown", (event) => {
    if (stopped && input.value === "" && (event.key === "Backspace" || event.key === "Delete")) release();
  });
  // An IME's text cannot be stopped while it is composed.
  let before = "";
  input.addEventListener("compositionstart", () => { before = input.value; });
  input.addEventListener("compositionend", () => {
    if (input.value === before || (!stopped && pattern.test(input.value))) return;
    input.value = before;
    stop(before);
  });
}

// renderReadValue asks for the value the caller read before the edit. The save
// compares it, so another writer's change is answered as a conflict instead of
// being overwritten. A box left untouched says nothing and is not sent, so the
// Host refuses the update. An empty text and no value are each said by a check.
function renderReadValue(form, field, inputs) {
  const name = field.label || field.name;
  const label = document.createElement("label");
  text(label, "span", name + "（読んだときの値）");
  const input = document.createElement("input");
  input.type = "text";
  input.name = "expected:" + field.attribute;
  input.setAttribute("data-attribute", "expected:" + field.attribute);
  label.appendChild(input);
  form.appendChild(label);
  inputs.push(input);
  const boxes = [];
  const offer = (marker, words) => {
    const line = document.createElement("label");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.setAttribute(marker, "expected:" + field.attribute);
    box.addEventListener("change", () => {
      for (const other of boxes) if (box.checked && other !== box) other.checked = false;
      input.disabled = boxes.some((each) => each.checked);
    });
    boxes.push(box);
    line.appendChild(box);
    text(line, "span", name + words);
    form.appendChild(line);
  };
  offer("data-read-null", "は、読んだときに値がなかった（NULL）");
  // A number or a date has no empty text to have been read.
  if (field.control === "text") offer("data-read-empty", "は、読んだときに空の文字だった");
}

// runDerivedOperation sends the entered values to the Host and shows what came
// back.
//
// A business refusal (duplicate, stale expected state) is an ANSWER, not a
// failure: the operation ran and the contract said no. The panel keeps that
// distinction, because a reader who saw "duplicate" must not retry the write.
async function runDerivedOperation(output, plan, form) {
  // A disabled button does not stop requestSubmit(), so the form itself refuses
  // a second send while one is running or its result is unknown.
  if (form.saveHeld) return;
  // A display request still being read keeps the old form on screen. A save
  // started from it would be interrupted when the read's answer replaces the
  // form and its result, so the lane waits for the read to finish first.
  if (operationLaneBusy) return;
  // A value set by script raises no event, so the form can outlive its scope.
  if (form.scopeKey !== operationScopeKey()) {
    form.scopeKey = null; // putting the values back does not revive it
    const result = output.querySelector('[data-execute-result="' + plan.operation + '"]');
    if (result) result.textContent = "実行できず: Workspace、Application、Operationのいずれかが変わったため、操作の形を表示し直してください";
    return;
  }
  const inputs = {};
  for (const input of form.querySelectorAll("input[data-attribute]")) {
    const name = input.getAttribute("data-attribute");
    if (name.startsWith("expected:") && input.value === "") continue;
    inputs[name] = input.value;
  }
  for (const box of form.querySelectorAll("input[data-read-null]")) {
    if (box.checked) inputs[box.getAttribute("data-read-null")] = null;
  }
  for (const box of form.querySelectorAll("input[data-read-empty]")) {
    if (box.checked) inputs[box.getAttribute("data-read-empty")] = "";
  }
  // A detail set arrives as JSON the caller typed into its textarea. It is
  // parsed here rather than sent as a string, because the Host reads a set of
  // rows: sending the literal text would turn a syntax error in the JSON into
  // a database error instead of the input problem it is. A set the caller did
  // not type is left absent, so the Host answers with its reason rather than
  // with an empty replacement.
  for (const area of form.querySelectorAll("textarea[data-attribute]")) {
    const attribute = area.getAttribute("data-attribute");
    const text = area.value.trim();
    if (!text) continue;
    try {
      inputs[attribute] = JSON.parse(text);
    } catch {
      const result = output.querySelector('[data-execute-result="' + plan.operation + '"]');
      if (result) result.textContent = "実行できず: " + attribute + " はJSON配列として解釈できません";
      return;
    }
  }
  // The guard's digest is keyed by the input NAME the contract declares
  // (detail_digest), not by an attribute identity: it names what the caller
  // must state, and the Host passes it through to the binding under that name.
  //
  // A digest is a claim about ONE parent row. If the caller changes the business
  // key after the read, the old digest names a different row, so the save is
  // refused here and the caller is told to refetch (the Host would otherwise
  // see a conflict, which is a business answer rather than the stale-screen
  // problem this check names).
  for (const input of form.querySelectorAll("input[data-digest-input]")) {
    const snapshotKey = input.getAttribute("data-digest-snapshot-key");
    if (snapshotKey) {
      const parent = businessKeyInput(form, plan);
      if (parent && parent.value.trim() !== snapshotKey) {
        const result = output.querySelector('[data-execute-result="' + plan.operation + '"]');
        if (result) result.textContent = "実行できず: 親キーが変わったため明細ダイジェストを再取得してください";
        return;
      }
    }
    inputs[input.getAttribute("data-digest-input")] = input.value;
  }
  const result = output.querySelector('[data-execute-result="' + plan.operation + '"]');
  const button = form.querySelector('[data-execute-operation="' + plan.operation + '"]');
  form.saveHeld = true;
  if (button) button.disabled = true;
  if (result) result.textContent = "実行中…";

  derivedOperationsInFlight += 1;
  updateOperationsButtons();
  let response;
  try {
    response = await callOperation(
      OPERATION_CALLS.execute,
      selectedID(),
      applicationInput.value.trim(),
      plan.operation,
      inputs,
    );
  } finally {
    derivedOperationsInFlight -= 1;
    updateOperationsButtons();
  }
  const planned = planDerivedRun(response);
  // A second click after an unknown result could save twice, so the button stays
  // off until the form is shown again. A reply that cannot be read is unknown too.
  const effectUnknown = !planned.ok || planned.ran.effectUnknown === true;
  const unknown = effectUnknown ? "（効果は不明：再送せず照会してください。続けるには、保存済みかを確かめてから、操作の形を表示し直します）" : "";
  form.saveHeld = effectUnknown;
  if (button) button.disabled = effectUnknown;

  if (!planned.ok) {
    if (result) result.textContent = "実行結果の形式が不正です: " + planned.problems.join(", ") + unknown;
    return;
  }
  const ran = planned.ran;
  if (!ran) {
    if (result) result.textContent = "実行結果がありません";
    return;
  }
  if (!ran.completed) {
    // The operation did not run, or ran and could not be attributed. The Host
    // says whether the effect is unknown, and that changes what a reader may do
    // next: an unknown effect must be looked up, not resent.
    if (result) result.textContent = "実行できず: " + ran.code + " / " + ran.message + unknown;
    const refused = ran.input && form.querySelector('[data-attribute="' + ran.input + '"]');
    if (refused) {
      refused.setCustomValidity(ran.message);
      refused.reportValidity();
      // A field left invalid would block the next submit.
      refused.addEventListener("input", () => refused.setCustomValidity(""), {once: true});
    }
    return;
  }
  if (result) result.textContent = "結果: " + ran.outcome + "（binding: " + ran.binding + "）";
}
function renderApplicationScreen(plan) {
  operationsOutput.replaceChildren();
  text(operationsOutput, "h3", plan.application + " / " + plan.effect);
  for (const screen of plan.screens) {
    text(operationsOutput, "h3", screen.title + " (" + screen.target + " / " + screen.kind + ")");
    for (const operation of screen.operations) {
      const section = document.createElement("section");
      renderOperationForm(operation.form, section);
      operationsOutput.appendChild(section);
    }
  }
  text(operationsOutput, "h3", "画面遷移（定義）");
  for (const edge of plan.navigation) text(operationsOutput, "p", edge.label + "：" + edge.from + " → " + edge.to);
  text(operationsOutput, "h3", "配置できなかった操作");
  for (const gap of plan.unplaced) text(operationsOutput, "p", gap.operation + "：" + gap.reason);
  for (const limit of plan.limits) text(operationsOutput, "p", limit);
}
// The two operation-surface entrances are addressed directly rather than through
// client.mjs: that file is byte-pinned by tools/reference-studio-static-composition
// as part of a qualified Studio source closure, so adding a name there would
// invalidate an unrelated exact-source qualification. The envelope check below is
// the same one createReadOnlyClient performs, so a malformed Host reply cannot
// reach the renderer either way.
async function callOperation(methodName, ...args) {
  try {
    const result = await Call.ByName(methodName, ...args);
    if (result === null || typeof result !== "object" || typeof result.ok !== "boolean" ||
        (result.ok && !Object.hasOwn(result, "value")) ||
        (!result.ok && (!result.failure || typeof result.failure.code !== "string"))) {
      return {ok: false, failure: {code: "INVALID_HOST_RESPONSE", message: "Host returned an invalid envelope"}};
    }
    return result;
  } catch {
    // Never display arbitrary exception text from runtime/Host to the UI.
    return {ok: false, failure: {code: "HOST_TRANSPORT_FAILURE", message: "Wails service is unavailable"}};
  }
}
async function runOperations(label, action, plan) {
  const id = selectedID();
  if (!id || operationLaneBusy || derivedOperationsInFlight > 0) return;
  operationLaneBusy = true;
  updateOperationsButtons();
  operationsState.textContent = "実行中…";
  const current = await operationLaneScope.run(
    () => action(id),
    (response) => {
      if (!response.ok) {
        displayOperationsFailure(label, response);
        return;
      }
      const planned = plan(response.value);
      if (!planned.ok) {
        renderProblems(label, planned.problems);
        return;
      }
      operationsState.textContent = label + "：導出結果";
      if (planned.screens) renderApplicationScreen(planned);
      else if (planned.targets) renderOperationSurface(planned);
      else renderOperationForm(planned);
    },
    () => { operationsState.textContent = "失敗: HOST_TRANSPORT_FAILURE"; operationsOutput.replaceChildren(); });
  if (current) {
    operationLaneBusy = false;
    updateOperationsButtons();
  }
}
function invalidateOperation() {
  operationScope.reset();
  operationBusy = false;
  state.textContent = "";
  output.textContent = "";
  updateOperationButtons();
}
workspace.addEventListener("change", () => {
  invalidatePreview();
  invalidateView();
  invalidateCommand();
  invalidateOperation();
  invalidateOperations();
});
xeadPath.addEventListener("input", invalidatePreview);
operationIDInput.addEventListener("input", invalidateOperations);
applicationInput.addEventListener("input", invalidateOperations);
for (const input of [applicationInput, patternInput, packageInput]) {
  input.addEventListener("input", invalidateView);
}
for (const input of [applicationInput, patternInput, capabilityInput,
  commandInputs, commandPeriods, commandAllowed]) {
  input.addEventListener("input", invalidateCommand);
}
for (const input of [document.querySelector("#kind"), document.querySelector("#subject-id")]) {
  input.addEventListener("input", invalidateOperation);
}

observeButton.addEventListener("click", async () => {
  const id = selectedID();
  const relativePath = xeadPath.value.trim();
  if (!id || !relativePath) return;
  clearPreview();
  previewState.textContent = "観察中…";
  await previewScope.run(() => api.observeXead(id, relativePath), (response) => {
    if (!response?.ok) {
      previewResult.replaceChildren();
      const code = typeof response?.failure?.code === "string" ? response.failure.code : "INVALID_HOST_RESPONSE";
      previewState.textContent = `失敗: ${code}`;
      return;
    }
    renderObservation(response.value);
  }, () => {
    previewResult.replaceChildren();
    previewState.textContent = "失敗: HOST_TRANSPORT_FAILURE";
  });
});
viewApplicationButton.addEventListener("click", () => runView("application", (id) => api.viewApplication(id, applicationInput.value.trim())));
planCommandButton.addEventListener("click", () => runCommand("plan", (id) => api.planCommand(id, applicationInput.value.trim(), patternInput.value.trim(), capabilityInput.value.trim(), parseInputs(commandInputs.value))));
executeCommandButton.addEventListener("click", () => runCommand("execute", (id) => {
  const args = [id, applicationInput.value.trim(), patternInput.value.trim(), capabilityInput.value.trim(), parseInputs(commandInputs.value), parseInputs(commandPeriods.value), commandAllowed.value.split(",").map((item) => item.trim()).filter(Boolean)];
  // Applying the effect to the in-memory store is what lets the after-change
  // phases run; without it those phases are reported as skipped. The store is
  // dropped at the end of the call and the response says it is not persisted.
  if (commandReferenceStore.checked) return api.executeCommandWithReferenceStore(...args);
  return api.executeCommandWithPolicy(...args);
}));
viewPatternButton.addEventListener("click", () => runView("pattern", (id) => api.viewPattern(id, applicationInput.value.trim(), patternInput.value.trim())));
viewPackageButton.addEventListener("click", () => runView("package", (id) => api.viewPackage(id, applicationInput.value.trim(), packageInput.value.trim())));
viewApplicationScreenButton.addEventListener("click", () => runOperations(
  "画面構成",
  (id) => callOperation(OPERATION_CALLS.screen, id, applicationInput.value.trim()),
  planApplicationScreen,
));
viewOperationSurfaceButton.addEventListener("click", () => runOperations(
  "操作面",
  (id) => callOperation(OPERATION_CALLS.surface, id, applicationInput.value.trim()),
  planOperationSurface,
));
viewOperationFormButton.addEventListener("click", () => runOperations(
  "入力項目",
  (id) => callOperation(OPERATION_CALLS.form, id, applicationInput.value.trim(), operationIDInput.value.trim()),
  planOperationForm,
));
for (const action of actions) {
  action.addEventListener("click", async () => {
    const id = selectedID();
    if (!id || operationBusy) return;
    const kind = document.querySelector("#kind").value;
    const subjectID = document.querySelector("#subject-id").value;
    operationBusy = true;
    updateOperationButtons();
    state.textContent = "実行中…";
    const current = await operationScope.run(() => {
      if (action.id === "catalog") return api.catalogWorkspace(id);
      if (action.id === "validate") return api.validateWorkspace(id);
      return api.inspectSubject(id, kind, subjectID);
    }, (response) => display(action.id, response),
    () => { state.textContent = "失敗: HOST_TRANSPORT_FAILURE"; output.textContent = ""; });
    if (current) {
      operationBusy = false;
      updateOperationButtons();
    }
  });
}

const listed = await api.listWorkspaces();
if (!listed.ok) {
  display("workspaces", listed);
} else {
  for (const item of listed.value) {
    const option = document.createElement("option");
    option.value = item.id;
    option.textContent = item.label + " (" + item.id + ")";
    workspace.appendChild(option);
  }
  display("workspaces", listed);
  updateOperationButtons();
  observeButton.disabled = !selectedID() || !xeadPath.value.trim();
  updateViewButtons();
  updateCommandButtons();
  updateOperationsButtons();
}







// businessKeyInput returns the input the DECLARED business key fills. DOM order
// never decides which input is the parent key (#8364): an update's key is the
// attribute named by the contract, read here from the plan.
function businessKeyInput(form, plan) {
  const names = plan.businessKey || [];
  if (names.length !== 1) return null; // the digest Host takes one parent key
  const name = names[0];
  const field = (plan.fields || []).find((candidate) => candidate.name === name && candidate.attribute);
  if (!field) return null;
  return form.querySelector('input[data-attribute="' + field.attribute + '"]');
}

// fetchDigest reads the digest of the detail set the parent row stores NOW and
// pins it to the parent key that was read. A later response for an older key is
// dropped (generation token), so a slow answer cannot overwrite a newer read.
//
// The digest is keyed by the parent row, so it cannot be fetched before the
// caller names the row. A Host without a write service answers
// DIGEST_UNSERVICEABLE, which is shown in the digest input's own line rather
// than silently left blank, so a reader sees why the save cannot run.
async function fetchDigest(input, digestName, form, plan) {
  const parentKeyInput = businessKeyInput(form, plan);
  if (!parentKeyInput) {
    input.value = "";
    input.placeholder = "取得できず: 親キーを一つに定められません（複合キーは未対応）";
    input.setAttribute("data-digest-snapshot-key", "");
    return;
  }
  const key = parentKeyInput.value.trim();
  if (!key) {
    input.value = "";
    input.placeholder = "";
    input.setAttribute("data-digest-snapshot-key", "");
    return;
  }
  const generation = (fetchDigest.generation = (fetchDigest.generation || 0) + 1);
  const response = await callOperation(
    OPERATION_CALLS.digest,
    selectedID(),
    applicationInput.value.trim(),
    plan.operation,
    key,
  );
  // Drop a response that belongs to a read the caller already replaced.
  if (generation !== fetchDigest.generation) return;
  if (parentKeyInput.value.trim() !== key) return;
  if (response.ok && response.value && typeof response.value.digest === "string") {
    input.value = response.value.digest;
    input.placeholder = "";
    input.setAttribute("data-digest-snapshot-key", key);
  } else {
    input.value = "";
    input.placeholder = typeof response.failure?.code === "string"
      ? "取得できず: " + response.failure.code
      : "取得できず: HOST_TRANSPORT_FAILURE";
    input.setAttribute("data-digest-snapshot-key", "");
  }
}
