// Host-neutral JS port for the PoC A bootstrap screen.
// #3 can replace this screen without importing Go/Wails into reusable UI.
const names = Object.freeze({
  list: "main.StudioBridge.ListWorkspaces",
  catalog: "main.StudioBridge.CatalogWorkspace",
  validate: "main.StudioBridge.ValidateWorkspace",
  inspect: "main.StudioBridge.InspectSubject",
  inspectRuleDependencies: "main.StudioBridge.InspectRuleDependencies",
  inspectRuleDependenciesAtSnapshot: "main.StudioBridge.InspectRuleDependenciesAtSnapshot",
  observeXead: "main.StudioBridge.ObserveXead",
  viewPattern: "main.StudioBridge.ViewPattern",
  viewApplication: "main.StudioBridge.ViewApplication",
  viewPackage: "main.StudioBridge.ViewPackage",
  planCommand: "main.StudioBridge.PlanCommand",
  executeCommand: "main.StudioBridge.ExecuteCommand",
  executeCommandWithPeriods: "main.StudioBridge.ExecuteCommandWithPeriods",
  executeCommandWithPolicy: "main.StudioBridge.ExecuteCommandWithPolicy",
  executeCommandWithReferenceStore: "main.StudioBridge.ExecuteCommandWithReferenceStore",
});

export function createReadOnlyClient(callByName) {
  if (typeof callByName !== "function") throw new TypeError("callByName must be a function");

  async function call(method, ...args) {
    try {
      const result = await callByName(names[method], ...args);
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
  async function readRuleDependencies(method, workspaceID, ruleID, expected) {
    const result = await (expected === undefined
      ? call(method, workspaceID, ruleID)
      : call(method, workspaceID, ruleID, expected));
    if (!result.ok) return result;
    const value = result.value;
    if (result.workspaceId !== workspaceID || !value || value.effect !== "read-only" ||
        value.reads?.rule !== ruleID || value.dependencyScope !== "declared-direct-only" ||
        value.transitiveStatus !== "unknown" || typeof value.snapshotFingerprint !== "string" ||
        !value.snapshotFingerprint || (expected !== undefined && value.snapshotFingerprint !== expected)) {
      return {ok: false, failure: {code: "INVALID_HOST_RESPONSE", message: "Host returned inconsistent rule dependencies"}};
    }
    return result;
  }
  return Object.freeze({
    listWorkspaces: () => call("list"),
    catalogWorkspace: (workspaceID, namespace = "") => call("catalog", workspaceID, namespace),
    validateWorkspace: (workspaceID) => call("validate", workspaceID),
    inspectSubject: (workspaceID, kind, subjectID) => call("inspect", workspaceID, kind, subjectID),
    inspectRuleDependencies: (workspaceID, ruleID) => readRuleDependencies("inspectRuleDependencies", workspaceID, ruleID),
    inspectRuleDependenciesAtSnapshot: (workspaceID, ruleID, expected) => readRuleDependencies("inspectRuleDependenciesAtSnapshot", workspaceID, ruleID, expected),
    observeXead: (workspaceID, relativePath) => call("observeXead", workspaceID, relativePath),
    viewPattern: (workspaceID, applicationID, patternID) => call("viewPattern", workspaceID, applicationID, patternID),
    viewApplication: (workspaceID, applicationID) => call("viewApplication", workspaceID, applicationID),
    viewPackage: (workspaceID, applicationID, packageID) => call("viewPackage", workspaceID, applicationID, packageID),
    planCommand: (workspaceID, applicationID, patternID, capabilityID, inputs) => call("planCommand", workspaceID, applicationID, patternID, capabilityID, inputs),
    executeCommand: (workspaceID, applicationID, patternID, capabilityID, inputs) => call("executeCommand", workspaceID, applicationID, patternID, capabilityID, inputs),
    executeCommandWithPeriods: (workspaceID, applicationID, patternID, capabilityID, inputs, periods) => call("executeCommandWithPeriods", workspaceID, applicationID, patternID, capabilityID, inputs, periods),
    executeCommandWithPolicy: (workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed) => call("executeCommandWithPolicy", workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed),
    executeCommandWithReferenceStore: (workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed) => call("executeCommandWithReferenceStore", workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed),
  });
}





