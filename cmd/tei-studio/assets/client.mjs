// Host-neutral JS port for the PoC A bootstrap screen.
// #3 can replace this screen without importing Go/Wails into reusable UI.
const names = Object.freeze({
  list: "main.StudioBridge.ListWorkspaces",
  catalog: "main.StudioBridge.CatalogWorkspace",
  validate: "main.StudioBridge.ValidateWorkspace",
  inspect: "main.StudioBridge.InspectSubject",
  viewRecipes: "main.StudioBridge.ViewRecipes",
  viewRecipesWorkspace: "main.StudioBridge.ViewRecipesWorkspace",
  inspectAtSnapshot: "main.StudioBridge.InspectSubjectAtSnapshot",
  observeXead: "main.StudioBridge.ObserveXead",
  graphProjection: "main.StudioBridge.GraphProjection",
  viewPattern: "main.StudioBridge.ViewPattern",
  viewApplication: "main.StudioBridge.ViewApplication",
  viewPackage: "main.StudioBridge.ViewPackage",
  settingsProjection: "main.StudioBridge.SettingsProjection",
  settingsDesignView: "main.StudioBridge.SettingsDesignView",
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
  return Object.freeze({
    listWorkspaces: () => call("list"),
    catalogWorkspace: (workspaceID, namespace = "") => call("catalog", workspaceID, namespace),
    validateWorkspace: (workspaceID) => call("validate", workspaceID),
    inspectSubject: (workspaceID, kind, subjectID) => call("inspect", workspaceID, kind, subjectID),
    // The standard-recipe status reads one derivation; its rank is a coverage
    // order and never a business priority or an execution grant.
    viewRecipes: (workspaceID, applicationID) => call("viewRecipes", workspaceID, applicationID),
    // The whole-Workspace read is the CLI's reading when no application is
    // named. Its counts cover every application, which the basis states.
    viewRecipesWorkspace: (workspaceID) => call("viewRecipesWorkspace", workspaceID),
    // A snapshot match only requalifies a read; it is never a Writer Grant.
    inspectSubjectAtSnapshot: (workspaceID, kind, subjectID, expectedSnapshotFingerprint) =>
      call("inspectAtSnapshot", workspaceID, kind, subjectID, expectedSnapshotFingerprint),
    observeXead: (workspaceID, relativePath) => call("observeXead", workspaceID, relativePath),
    // A rendering of one figure is display state only; the surface ids it
    // returns mean nothing outside the returned document.
    graphProjection: (workspaceID, figure, layout = "", width = 0, height = 0) =>
      call("graphProjection", workspaceID, figure, layout, width, height),
    viewPattern: (workspaceID, applicationID, patternID) => call("viewPattern", workspaceID, applicationID, patternID),
    viewApplication: (workspaceID, applicationID) => call("viewApplication", workspaceID, applicationID),
    viewPackage: (workspaceID, applicationID, packageID) => call("viewPackage", workspaceID, applicationID, packageID),
    settingsProjection: (workspaceID) => call("settingsProjection", workspaceID),
    settingsDesignView: (workspaceID) => call("settingsDesignView", workspaceID),
    planCommand: (workspaceID, applicationID, patternID, capabilityID, inputs) => call("planCommand", workspaceID, applicationID, patternID, capabilityID, inputs),
    executeCommand: (workspaceID, applicationID, patternID, capabilityID, inputs) => call("executeCommand", workspaceID, applicationID, patternID, capabilityID, inputs),
    executeCommandWithPeriods: (workspaceID, applicationID, patternID, capabilityID, inputs, periods) => call("executeCommandWithPeriods", workspaceID, applicationID, patternID, capabilityID, inputs, periods),
    executeCommandWithPolicy: (workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed) => call("executeCommandWithPolicy", workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed),
    executeCommandWithReferenceStore: (workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed) => call("executeCommandWithReferenceStore", workspaceID, applicationID, patternID, capabilityID, inputs, periods, allowed),
  });
}





