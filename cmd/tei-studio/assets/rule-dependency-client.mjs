// Bootstrap-only rule dependency port. The existing Workbench client is a
// pinned dependency; do not mutate that closure for a bootstrap-only feature.
const names = Object.freeze({
  read: "main.StudioBridge.InspectRuleDependencies",
  recheck: "main.StudioBridge.InspectRuleDependenciesAtSnapshot",
});

export function createRuleDependencyClient(callByName) {
  if (typeof callByName !== "function") throw new TypeError("callByName must be a function");

  function invalid() {
    return {ok: false, failure: {code: "INVALID_HOST_RESPONSE", message: "Host returned inconsistent rule dependencies"}};
  }

  async function read(method, workspaceID, ruleID, expected) {
    try {
      const result = await (method === "read"
        ? callByName(names.read, workspaceID, ruleID)
        : callByName(names.recheck, workspaceID, ruleID, expected));
      if (!result || typeof result !== "object" || typeof result.ok !== "boolean") return invalid();
      if (!result.ok) {
        if (typeof result.failure?.code !== "string" || Object.hasOwn(result, "value")) return invalid();
        return result;
      }
      const value = result.value;
      if (Object.hasOwn(result, "failure") || result.workspaceId !== workspaceID ||
          !value || value.effect !== "read-only" || value.reads?.rule !== ruleID ||
          value.dependencyScope !== "declared-direct-only" || value.transitiveStatus !== "unknown" ||
          typeof value.snapshotFingerprint !== "string" || !value.snapshotFingerprint ||
          (method === "recheck" && value.snapshotFingerprint !== expected)) return invalid();
      return result;
    } catch {
      return {ok: false, failure: {code: "HOST_TRANSPORT_FAILURE", message: "Wails service is unavailable"}};
    }
  }
  return Object.freeze({
    inspectRuleDependencies: (workspaceID, ruleID) => read("read", workspaceID, ruleID),
    inspectRuleDependenciesAtSnapshot: (workspaceID, ruleID, expected) => {
      if (typeof expected !== "string" || !expected || expected.trim() !== expected) {
        return Promise.resolve({ok: false, failure: {code: "SNAPSHOT_REQUIRED", message: "An exact previous snapshot fingerprint is required"}});
      }
      return read("recheck", workspaceID, ruleID, expected);
    },
  });
}
