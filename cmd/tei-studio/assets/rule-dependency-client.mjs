// Bootstrap-only rule dependency port. The existing Workbench client is a
// pinned dependency; do not mutate that closure for a bootstrap-only feature.
const names = Object.freeze({
  read: "main.StudioBridge.InspectRuleDependencies",
  recheck: "main.StudioBridge.InspectRuleDependenciesAtSnapshot",
});

// Keep the renderer's accepted success shape aligned with the bounded Go
// projection. This is a transport check, not semantic validation or a grant.
const requiredAuthorityLimits = Object.freeze([
  "inspection-is-a-derived-read-only-projection",
  "source-location-is-not-semantic-acceptance",
  "source-location-is-not-write-authority",
  "local-read-is-not-disclosure-permission",
]);
const projectionFields = Object.freeze([
  "effect", "reads", "sourcePath", "sourceLine", "modelRevision",
  "snapshotFingerprint", "dependencyScope", "transitiveStatus", "authorityLimits",
]);
const readStrings = ["compared", "groupBy", "relation", "operator"];
const readFlags = ["ifPresent", "openEnded", "refutesOnSomeRows"];

function objectShape(value, required, optional = []) {
  return value !== null && typeof value === "object" && !Array.isArray(value) &&
    required.every(key => Object.hasOwn(value, key)) &&
    Object.keys(value).every(key => required.includes(key) || optional.includes(key));
}

function nonemptyString(value) {
  return typeof value === "string" && value.length > 0;
}

// Match the accepted canonical subset of sourceindex.NormalizeWorkspacePath:
// reject, rather than normalize, a claimed location. No filesystem access,
// URI resolution, or authority follows from this syntax check.
function canonicalWorkspacePath(value) {
  if (!nonemptyString(value) || /^\p{White_Space}|\p{White_Space}$/u.test(value) ||
      value.includes("\\")) return false;
  const parts = value.split("/");
  return !parts[0].includes(":") &&
    parts.every(part => part !== "" && part !== "." && part !== "..");
}

function optionalType(value, key, check) {
  return !Object.hasOwn(value, key) || check(value[key]);
}

function validInput(input) {
  return objectShape(input, ["name", "type"], ["attribute", "literal", "isLiteral", "ofEachRow", "absentAs"]) &&
    nonemptyString(input.name) && nonemptyString(input.type) &&
    optionalType(input, "isLiteral", value => typeof value === "boolean") &&
    optionalType(input, "ofEachRow", value => typeof value === "boolean") &&
    optionalType(input, "absentAs", nonemptyString) &&
    (input.isLiteral === true
      ? !Object.hasOwn(input, "attribute") && optionalType(input, "literal", value => typeof value === "string")
      : Object.hasOwn(input, "attribute") && nonemptyString(input.attribute) && !Object.hasOwn(input, "literal"));
}

function validReads(reads, ruleID) {
  return objectShape(reads, ["rule", "kind", "attribute"], [...readStrings, ...readFlags, "inputs"]) &&
    reads.rule === ruleID && nonemptyString(reads.rule) && nonemptyString(reads.kind) &&
    nonemptyString(reads.attribute) &&
    readStrings.every(key => optionalType(reads, key, nonemptyString)) &&
    readFlags.every(key => optionalType(reads, key, value => typeof value === "boolean")) &&
    optionalType(reads, "inputs", inputs => Array.isArray(inputs) && inputs.every(validInput));
}

function validAuthorityLimits(limits) {
  return Array.isArray(limits) && limits.length === requiredAuthorityLimits.length &&
    requiredAuthorityLimits.every(limit => limits.includes(limit));
}

export function createRuleDependencyClient(callByName) {
  if (typeof callByName !== "function") throw new TypeError("callByName must be a function");

  function invalid() {
    return {ok: false, failure: {code: "INVALID_HOST_RESPONSE", message: "Host returned inconsistent rule dependencies"}};
  }

  // This port displays a bounded local projection, not arbitrary Host error
  // diagnostics. Preserve the closed public codes and reconstruct the same
  // fixed messages and classifications that the Go boundary emits.
  function publicFailure(result) {
    if (Object.hasOwn(result, "value") || typeof result.failure?.code !== "string") return invalid();
    const code = result.failure.code;
    const business = {
      WORKSPACE_NOT_ALLOWED: "workspace ID is not in this host's allowlist",
      WORKSPACE_ROOT_CHANGED: "workspace root identity changed after host startup",
      INVALID_SUBJECT: "rule dependency inspection reported INVALID_SUBJECT",
      SUBJECT_NOT_FOUND: "rule dependency inspection reported SUBJECT_NOT_FOUND",
      SUBJECT_AMBIGUOUS: "rule dependency inspection reported SUBJECT_AMBIGUOUS",
      STALE_SNAPSHOT: "rule dependency inspection reported STALE_SNAPSHOT",
      SNAPSHOT_UNSUPPORTED: "rule dependency inspection reported SNAPSHOT_UNSUPPORTED",
      SNAPSHOT_REQUIRED: "an exact previous snapshot fingerprint is required",
    };
    const technical = {
      INSPECTION_PROVIDER_UNAVAILABLE: "the selected rule dependency service is unavailable",
      INSPECTION_PROVIDER_INVALID: "rule dependency service returned an inconsistent projection",
      INSPECTION_FAILED: "rule dependency inspection failed",
    };
    if (Object.hasOwn(business, code)) {
      return {ok: false, failure: {code, message: business[code], kind: "business_rejection", retryable: "not_retryable"}};
    }
    if (Object.hasOwn(technical, code)) {
      return {ok: false, failure: {code, message: technical[code], kind: "technical_failure", retryable: "lookup_first", effectUnknown: true}};
    }
    return invalid();
  }

  async function read(method, workspaceID, ruleID, expected) {
    try {
      const result = await (method === "read"
        ? callByName(names.read, workspaceID, ruleID)
        : callByName(names.recheck, workspaceID, ruleID, expected));
      if (!result || typeof result !== "object" || typeof result.ok !== "boolean") return invalid();
      if (!result.ok) return publicFailure(result);
      const value = result.value;
      if (!objectShape(result, ["ok", "workspaceId", "value"]) ||
          result.workspaceId !== workspaceID ||
          !objectShape(value, projectionFields) || value.effect !== "read-only" ||
          !validReads(value.reads, ruleID) ||
          value.dependencyScope !== "declared-direct-only" || value.transitiveStatus !== "unknown" ||
          !nonemptyString(value.snapshotFingerprint) ||
          (method === "recheck" && value.snapshotFingerprint !== expected) ||
          !canonicalWorkspacePath(value.sourcePath) ||
          !Number.isInteger(value.sourceLine) || value.sourceLine < 1 ||
          !nonemptyString(value.modelRevision) ||
          !validAuthorityLimits(value.authorityLimits)) return invalid();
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

// Present only declared facts. This table is not a graph closure, a read
// trace or an evaluation. Literal values (including the empty string) are
// bindings, not attribute IDs. Source location belongs to the rule itself.
export function ruleDependencyRows(value) {
  const reads = value.reads;
  const rows = [["規則", reads.rule], ["規則の種類", reads.kind], ["対象属性", reads.attribute]];
  for (const [key, label] of [["compared", "比較属性"], ["groupBy", "グループ属性"],
    ["relation", "関係"], ["operator", "Operator"]]) {
    if (reads[key]) rows.push([label, reads[key]]);
  }
  for (const [key, label] of [["ifPresent", "値がある場合"], ["openEnded", "開放端を許容"],
    ["refutesOnSomeRows", "一部の行による反証を許容（宣言）"]]) {
    if (reads[key] === true) rows.push([label, "あり"]);
  }
  for (const input of reads.inputs ?? []) {
    const binding = input.isLiteral === true
      ? "定数 " + JSON.stringify(input.literal ?? "")
      : "属性 " + input.attribute;
    const details = [binding, "型 " + input.type];
    if (input.ofEachRow === true) details.push("各行");
    if (input.absentAs) details.push("欠損時 " + input.absentAs);
    rows.push(["入力 " + input.name, details.join(" / ")]);
  }
  rows.push(["規則の定義位置", value.sourcePath + ":" + value.sourceLine]);
  rows.push(["ModelRevision", value.modelRevision]);
  rows.push(["Snapshot", value.snapshotFingerprint]);
  rows.push(["推移依存", "未確認（依存なしを意味しない）"]);
  return rows;
}
