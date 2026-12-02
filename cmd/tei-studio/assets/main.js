import {Call} from "/wails/runtime.js";
import {createReadOnlyClient} from "./client.mjs";
import {createPreviewScope} from "./preview-scope.mjs";
import {summarizeView} from "./view-format.mjs";
import {describeField, OPERATION_CALLS, planApplicationScreen, planOperationForm, planOperationSurface} from "./operation-form.mjs";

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
const viewOperationFormButton = document.querySelector("#view-operation-form");
const viewApplicationScreenButton = document.querySelector("#view-application-screen");
const operationsState = document.querySelector("#operations-state");
const operationsOutput = document.querySelector("#operations-output");
const operationLaneScope = createPreviewScope();
let operationLaneBusy = false;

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
  const disabled = !selectedID() || operationLaneBusy;
  viewOperationSurfaceButton.disabled = disabled;
  viewOperationFormButton.disabled = disabled || !operationIDInput.value.trim();
  viewApplicationScreenButton.disabled = disabled || !applicationInput.value.trim();
}
function invalidateOperations() {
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
function renderOperationForm(plan) {
  operationsOutput.replaceChildren();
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
  operationsOutput.appendChild(meta);

  const table = document.createElement("table");
  const head = document.createElement("tr");
  for (const label of ["項目", "表示名", "契約の記述", "必須", "参照のみ", "値域"]) text(head, "th", label);
  table.appendChild(head);
  for (const field of plan.fields) {
    const row = document.createElement("tr");
    text(row, "td", field.name);
    text(row, "td", field.label);
    text(row, "td", describeField(field));
    text(row, "td", field.required ? "必須" : "");
    text(row, "td", field.readOnly ? "参照のみ" : "");
    text(row, "td", field.values.join(", "));
    if (field.key) row.setAttribute("data-business-key", "true");
    table.appendChild(row);
  }
  table.setAttribute("aria-label", "入力項目");
  operationsOutput.appendChild(table);

  if (plan.actions.length) {
    text(operationsOutput, "h3", "確定結果");
    const list = document.createElement("ul");
    for (const action of plan.actions) text(list, "li", action.message);
    operationsOutput.appendChild(list);
  }
  if (plan.rules.length) {
    text(operationsOutput, "h3", "規則");
    const list = document.createElement("ul");
    for (const rule of plan.rules) text(list, "li", rule.message);
    operationsOutput.appendChild(list);
  }
  text(operationsOutput, "h3", "投影の制限");
  const limits = document.createElement("ul");
  for (const limit of plan.limits) text(limits, "li", limit);
  operationsOutput.appendChild(limits);
}
// renderApplicationScreen shows the composed screens: which operations are
// placed on which target, and which moves the screens offer. Placement is the
// composition's, not this renderer's: an operation the composition did not place
// is listed under 未配置 with its reason instead of being shown as available.
function renderApplicationScreen(plan) {
  operationsOutput.replaceChildren();
  const meta = document.createElement("table");
  const metaHead = document.createElement("tr");
  for (const label of ["application", "effect", "画面数", "遷移数", "未配置"]) text(metaHead, "th", label);
  meta.appendChild(metaHead);
  const metaRow = document.createElement("tr");
  for (const value of [
    plan.application,
    plan.effect,
    plan.screens.length,
    plan.navigation.length,
    plan.unplaced.length,
  ]) text(metaRow, "td", value);
  meta.appendChild(metaRow);
  operationsOutput.appendChild(meta);

  for (const group of plan.screens) {
    text(operationsOutput, "h3", group.title + "（" + group.kind + "）");
    const table = document.createElement("table");
    const head = document.createElement("tr");
    for (const label of ["操作", "種別", "入力項目", "確定結果", "規則", "実行結線"]) text(head, "th", label);
    table.appendChild(head);
    for (const operation of group.operations) {
      const row = document.createElement("tr");
      text(row, "td", operation.id);
      text(row, "td", operation.kind);
      text(row, "td", operation.form ? operation.form.fields.map((field) => field.name).join(", ") : "");
      text(row, "td", operation.form ? operation.form.actions.map((action) => action.outcome).join(", ") : "");
      text(row, "td", operation.form ? operation.form.rules.map((rule) => rule.rule).join(", ") : "");
      // A binding names the capability that would execute the operation. An
      // empty value is reported as 未結線 rather than hidden, because a screen
      // that shows a write with no executor is showing a contract only.
      text(row, "td", operation.binding || "未結線");
      if (operation.binding) row.setAttribute("data-bound", "true");
      table.appendChild(row);
    }
    table.setAttribute("aria-label", group.target + " の画面");
    operationsOutput.appendChild(table);

    if (group.writeOperations.length) {
      const note = document.createElement("p");
      note.textContent = "書込み操作 " + group.writeOperations.length +
        " 件。結線の有無にかかわらず、この画面は実行権限を持ちません。";
      operationsOutput.appendChild(note);
    }
  }

  if (plan.navigation.length) {
    text(operationsOutput, "h3", "画面の遷移");
    const table = document.createElement("table");
    const head = document.createElement("tr");
    for (const label of ["開始", "終了", "種別", "表示"]) text(head, "th", label);
    table.appendChild(head);
    for (const transition of plan.navigation) {
      const row = document.createElement("tr");
      for (const value of [transition.from, transition.to, transition.kind, transition.label]) text(row, "td", value);
      table.appendChild(row);
    }
    table.setAttribute("aria-label", "画面の遷移");
    operationsOutput.appendChild(table);
  }

  if (plan.unplaced.length) {
    text(operationsOutput, "h3", "未配置の操作");
    const table = document.createElement("table");
    const head = document.createElement("tr");
    for (const label of ["操作", "種別", "理由"]) text(head, "th", label);
    table.appendChild(head);
    for (const entry of plan.unplaced) {
      const row = document.createElement("tr");
      for (const value of [entry.operation, entry.kind, entry.reason]) text(row, "td", value);
      table.appendChild(row);
    }
    operationsOutput.appendChild(table);
  }

  text(operationsOutput, "h3", "投影の制限");
  const limits = document.createElement("ul");
  for (const limit of plan.limits) text(limits, "li", limit);
  operationsOutput.appendChild(limits);
}
// The operation entrances are addressed directly rather than through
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
async function runOperations(label, action, plan, render) {
  const id = selectedID();
  if (!id || operationLaneBusy) return;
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
      render(planned);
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
// The application ID names the screen's subject and every operation ID under it,
// so editing it invalidates the operation lane as well as the view.
applicationInput.addEventListener("input", () => {
  invalidateOperations();
  updateOperationsButtons();
});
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
viewOperationSurfaceButton.addEventListener("click", () => runOperations(
  "操作面",
  (id) => callOperation(OPERATION_CALLS.surface, id, applicationInput.value.trim()),
  planOperationSurface,
  renderOperationSurface,
));
viewOperationFormButton.addEventListener("click", () => runOperations(
  "入力項目",
  (id) => callOperation(OPERATION_CALLS.form, id, applicationInput.value.trim(), operationIDInput.value.trim()),
  planOperationForm,
  renderOperationForm,
));
viewApplicationScreenButton.addEventListener("click", () => runOperations(
  "画面構成",
  (id) => callOperation(OPERATION_CALLS.screen, id, applicationInput.value.trim()),
  planApplicationScreen,
  renderApplicationScreen,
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






