#!/usr/bin/env node
// Opt-in exact-checkout integration pressure. All mutations target temp copies.
// A test harness Accept is NOT a human Acceptance or production authority.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { cpSync, lstatSync, mkdtempSync, mkdirSync, readFileSync, readdirSync,
  rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";
import { runInNewContext } from "node:vm";
import { candidateFromEdit, projectWorld, navigateReferenceBusinessStep } from "./bridge.mjs";

if (process.env.TEI_STUDIO_E2E !== "1") {
  process.stderr.write("Set TEI_STUDIO_E2E=1 to run scratch-only Source Acceptance tests.\n");
  process.exit(2);
}
const root = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const baseline = join(root, "reference", "workspace");

// #2354: the result-envelope tei commands wrap their previous output in
// ({schemaVersion, ok, result}). `world` keeps its bare ir.World write, so only
// the enveloped commands are unwrapped here; the bridge keeps consuming the
// unwrapped shapes.
function unwrapEnvelope(envelope, label) {
  if (!envelope || envelope.ok !== true || envelope.result === undefined)
    throw new Error("INVALID_TEI_RESULT: " + label);
  return envelope.result;
}
const created = mkdtempSync(join(tmpdir(), "tei-studio-1124-"));
let checks = 0;
const checked = (condition, message) => { assert.ok(condition, message); checks++; };

function command(executable, args, expectedSuccess = true) {
  const r = spawnSync(executable, args, {
    cwd: root, encoding: "utf8", maxBuffer: 32 * 1024 * 1024
  });
  if (r.error) throw r.error;
  if (expectedSuccess && r.status !== 0) {
    // Shared Acceptance writes refusals and stage diagnostics to stdout.
    // Include both streams so a negative result cannot masquerade as a
    // launcher error. The test uses only scratch workspaces.
    const diagnosis = {
      exitStatus: r.status, stderr: r.stderr.slice(0, 8192),
      stdout: r.stdout.slice(0, 16384)
    };
    throw new Error(executable + " " + args.join(" ") + ": " +
      JSON.stringify(diagnosis));
  }
  if (!expectedSuccess && r.status === 0)
    throw new Error("Expected failure but succeeded: " + executable + " " + args.join(" "));
  return r;
}
const tei = (args, success = true) =>
  command("go", ["run", "./cmd/tei", ...args], success);
const acceptance = (args, success = true) =>
  command("go", ["run", "./tools/reference-shared-acceptance", ...args], success);

function walk(dir, cb, prefix = "") {
  for (const item of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, item.name), rel = join(prefix, item.name);
    if (item.isSymbolicLink() || lstatSync(path).isSymbolicLink())
      throw new Error("REFUSE_SYMLINK_IN_FIXTURE: " + rel);
    if (item.isDirectory()) walk(path, cb, rel);
    else if (item.isFile()) cb(path, rel.replaceAll("\\", "/"));
    else throw new Error("REFUSE_NONREGULAR_FIXTURE: " + rel);
  }
}
function managedDigests(dir) {
  const digests = new Map();
  walk(dir, (path, rel) => {
    if (rel.startsWith(".tei/")) return; // Decision records are derived.
    const sha = createHash("sha256").update(readFileSync(path)).digest("hex");
    digests.set(rel, sha);
  });
  return [...digests].sort((a, b) => a[0].localeCompare(b[0]));
}
function changedPaths(before, after) {
  const b = new Map(before), a = new Map(after);
  return [...new Set([...b.keys(), ...a.keys()])]
    .filter(k => b.get(k) !== a.get(k)).sort();
}
function newWorkspace(label) {
  walk(baseline, () => {}); // refuse symlinks before copying
  const workspace = join(created, label, "workspace");
  cpSync(baseline, workspace, { recursive: true, errorOnExist: true });
  return workspace;
}
function revision(workspace) {
  return JSON.parse(acceptance(["revision", "-workspace", workspace]).stdout).modelRevision;
}
function world(workspace) {
  return JSON.parse(tei(["world", "-workspace", workspace]).stdout);
}
function sourceIndex(workspace) {
  return unwrapEnvelope(JSON.parse(tei(["source-index", "-workspace", workspace]).stdout), "source-index");
}
function input(label, suffix, value) {
  const path = join(created, label + suffix);
  writeFileSync(path, JSON.stringify(value, null, 2) + "\n");
  return path;
}
// Execute the actual SCRIPT embedded in the CLI-produced offline form in a
// restricted DOM mock. Do not synthesize a visual edit JSON in the test.
function submitOfflineEditor(html, edit, baseRevision) {
  const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)];
  checked(scripts.length === 1, "editor: exactly one pinned inline script");
  const script = scripts[0][1];
  const digest = createHash("sha256").update(script).digest("base64");
  checked(html.includes("script-src &#39;sha256-" + digest + "&#39;") &&
    html.includes("connect-src &#39;none&#39;"),
    "editor: offline script is CSP-pinned and network access denied");
  const readInput = id => {
    const tag = html.match(new RegExp('<input id="' + id + '"[^>]*>'))?.[0];
    assert.ok(tag, "editor: missing expected input " + id);
    const value = tag.match(/value="([^"]*)"/)?.[1];
    assert.notEqual(value, undefined, "editor: missing initial value for " + id);
    return value;
  };
  const values = {
    "subject": readInput("subject"),
    "model-revision": readInput("model-revision"),
    "view": readInput("view"),
    "candidate-id": edit.id, "intent": edit.intent,
    "symbol": edit.symbol, "target-data": edit.targetData,
    "cardinality": edit.cardinality, "validation-id": edit.validationID,
    "application": edit.applicationUse?.application,
    "placement": edit.applicationUse?.placement
  };
  checked(values.subject === edit.subject &&
    values["model-revision"] === baseRevision &&
    values.view === edit.view,
    "editor: browser DOM uses exactly the currently inspected Source revision");
  const controls = new Map(Object.entries(values).filter(([, v]) =>
    v !== undefined).map(([key, value]) => [key, { value }]));
  if (html.includes('id="use-application"'))
    controls.set("use-application", { checked: !!edit.applicationUse });
  const result = { value: "", focus() {}, select() {} };
  const notice = { textContent: "" };
  controls.set("proposal-json", result);
  controls.set("notice", notice);
  let submit;
  controls.set("studio-edit", { addEventListener(event, handler) {
    // The form also clears a stale candidate when its input changes.
    if (event === "input") return;
    assert.equal(event, "submit");
    assert.equal(submit, undefined);
    submit = handler;
  } });
  // Available DOM controls and JSON only. No filesystem, subprocess or
  // network API can be accessed by the form script in this sandbox.
  runInNewContext(script, { document: {
    getElementById: id => controls.get(id) ?? null
  }, JSON }, { timeout: 1000 });
  assert.equal(typeof submit, "function", "editor: submit handler registered");
  let prevented = false;
  submit({ preventDefault() { prevented = true; } });
  checked(prevented && notice.textContent.includes("未審査") &&
    result.value.endsWith("\n"),
    "editor: simulated submit yields unapplied JSON only");
  return JSON.parse(result.value);
}

function testLoop(label, edit, expectedKind, expectedID, expectedPath) {
  const workspace = newWorkspace(label);
  const beforeRevision = revision(workspace);
  const before = managedDigests(workspace);
  const model = world(workspace);
  const beforeFocus = projectWorld(model, beforeRevision, edit.subject,
    { sourceIndex: sourceIndex(workspace) });
  checked(beforeFocus.authority === "derived-readonly", label + ": initial readonly");
  checked(beforeFocus.sourceNavigation.status === "source-index-backed",
    label + ": focus resolves to exact Source Index definition");

  const editorPage = command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "edit-form",
    "-workspace", workspace, "-focus", edit.subject
  ]).stdout;
  checked(editorPage.includes("<!doctype html>") &&
    editorPage.includes('id="studio-edit"') &&
    editorPage.includes('id="proposal-json"') &&
    editorPage.includes(beforeRevision) &&
    editorPage.includes(edit.subject) &&
    editorPage.includes("script-src") &&
    !editorPage.includes(workspace),
    label + ": live offline form binds exact Source revision without exposing workspace path");
  const visualEdit = submitOfflineEditor(editorPage, edit, beforeRevision);
  checked(visualEdit.origin === "studio" &&
    visualEdit.expectedModelRevision === beforeRevision &&
    visualEdit.id === edit.id &&
    visualEdit.intent === edit.intent &&
    visualEdit.operation === edit.operation &&
    (edit.view !== "table" ||
      visualEdit.applicationUse?.application === edit.applicationUse?.application),
    label + ": actual browser-generated JSON preserves the requested operation");
  const visualEditPath = input(label, ".visual-edit.json", visualEdit);
  const visualCandidate = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "propose",
    "-workspace", workspace, "-edit-file", visualEditPath
  ]).stdout);
  // The actual browser-produced input, validated through CLI propose, is
  // what enters Go Preview/Review/Accept. A directly constructed candidate
  // is used only as the independent semantic equivalence oracle.
  const proposal = candidateFromEdit(model, beforeRevision, edit);
  const path = input(label, ".candidate.json", visualCandidate);
  checked(proposal.baseModelRevision === beforeRevision, label + ": base revision");
  checked(visualCandidate.baseModelRevision === beforeRevision &&
    visualCandidate.origin.kind === "studio" &&
    visualCandidate.id === proposal.id &&
    JSON.stringify(visualCandidate.delta) === JSON.stringify(proposal.delta),
    label + ": browser-submitted form enters same Go-compatible candidate transport");

  // A tampered client can submit a value not present in the HTML <select>.
  // Studio/Shared Acceptance must validate semantic references server-side.
  const badInput = label === "er"
    ? { ...edit, targetData: "sales.nonexistent" }
    : { ...edit, applicationUse: { ...edit.applicationUse,
        application: "nonexistent_application" } };
  const tamperedFormEdit = submitOfflineEditor(editorPage, badInput, beforeRevision);
  const tamperedPath = input(label, ".tampered-form.json", tamperedFormEdit);
  const tamperedReview = command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "review-edit",
    "-workspace", workspace, "-edit-file", tamperedPath
  ], false);
  const expectedRefusal = label === "er"
    ? "INVALID_RELATION_PROPOSAL"
    : "APPLICATION_DOES_NOT_DECLARE_SEMANTIC_USE";
  checked(tamperedReview.stderr.includes(expectedRefusal),
    label + ": a forged browser reference is rejected by the Source-owned model");
  checked(JSON.stringify(managedDigests(workspace)) === JSON.stringify(before) &&
    revision(workspace) === beforeRevision,
    label + ": invalid browser references cannot mutate Source or its revision");



  const derivedEdit = input(label, ".derived-edit.json", {
    ...edit, derived: true
  });
  const rejectedDerived = command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"),
    "review-edit", "-workspace", workspace, "-edit-file", derivedEdit
  ], false);
  checked(rejectedDerived.stderr.includes("DERIVED_IS_READONLY_OR_INVALID_EDIT"),
    label + ": Derived edit fails for the expected safety reason, not an unrelated CLI crash (N05)");
  checked(JSON.stringify(managedDigests(workspace)) === JSON.stringify(before),
    label + ": Derived edit cannot produce Source changes (N05)");
  const preview = JSON.parse(acceptance([
    "preview", "-workspace", workspace, "-candidate", path
  ]).stdout);
  checked(preview.acceptable === true, label + ": Preview must be acceptable");
  checked((preview.semanticDiff || []).some(d =>
    d.kind === expectedKind && d.id === expectedID && d.change === "added"
  ), label + ": exact expected Semantic Diff");
  const review = JSON.parse(acceptance([
    "review", "-workspace", workspace, "-candidate", path, "-format", "json"
  ]).stdout);
  checked(review.previewAcceptable === true &&
    /^sha256:[0-9a-f]{64}$/.test(review.reviewFingerprint),
    label + ": review binding");
  // Two independent actors have reviewed competing proposals based on R0.
  // The first Acceptance must invalidate the other actor's earlier Review.
  const rivalEdit = { ...edit, id: edit.id + "-rival",
    origin: "ai",
    intent: edit.intent + "（別の編集者による競合提案）" };
  const rivalCandidate = candidateFromEdit(model, beforeRevision, rivalEdit);
  const rivalPath = input(label, ".rival-candidate.json", rivalCandidate);
  const rivalPreview = JSON.parse(acceptance([
    "preview", "-workspace", workspace, "-candidate", rivalPath
  ]).stdout);
  const rivalReview = JSON.parse(acceptance([
    "review", "-workspace", workspace, "-candidate", rivalPath, "-format", "json"
  ]).stdout);
  checked(rivalCandidate.id !== proposal.id &&
    rivalCandidate.origin.kind !== visualCandidate.origin.kind &&
    JSON.stringify(rivalCandidate.delta) === JSON.stringify(proposal.delta),
    label + ": independent actors enter the same Shared Acceptance transport");
  checked(rivalPreview.acceptable === true &&
    rivalPreview.currentModelRevision === beforeRevision &&
    rivalReview.previewAcceptable === true &&
    /^sha256:[0-9a-f]{64}$/.test(rivalReview.reviewFingerprint),
    label + ": competing candidate passes independent R0 Preview and Review");

  const editPath = visualEditPath;
  const studioReview = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"),
    "review-edit", "-workspace", workspace, "-edit-file", editPath
  ]).stdout);
  checked(studioReview.schema === "tei.reference.studio-review-edit/v0" &&
    studioReview.explicitAcceptance === "not-performed" &&
    studioReview.sourceWriteByThisCommand === false &&
    studioReview.modelRevision === beforeRevision,
    label + ": one-shot Studio review is read-only, not Acceptance");
  const coverageCodes = ["A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8"];
  checked(coverageCodes.every(code =>
    studioReview.review.sections?.filter(s => s.code === code).length === 1) &&
    studioReview.review.coverage &&
    studioReview.review.sections.every(s =>
      ["available", "partial", "not-evaluated"].includes(s.coverage)),
    label + ": Shared Acceptance reports all eight reviewed coverage categories");
  checked(studioReview.reviewConsistency.status === "reviewed-consistent" &&
    studioReview.reviewConsistency.readyToAccept === false,
    label + ": Preview and Review agree on R0 without conferring approval");
  checked(studioReview.preview.acceptable === true &&
    studioReview.review.reviewFingerprint === review.reviewFingerprint,
    label + ": Studio review delegates exactly to Shared Acceptance");
  checked(JSON.stringify(studioReview.candidate.delta) === JSON.stringify(proposal.delta),
    label + ": Studio review does not alter the proposed delta");
  if (label === "er") {
    const report = command(process.execPath, [
      join(root, "reference/studio-authoring/cli.mjs"),
      "inspect", "-workspace", workspace, "-focus", "relation:sales.order.lines",
      "-format", "html"
    ]).stdout;
    checked(report.includes("<!doctype html>") &&
      report.includes('id="business"') &&
      report.includes("source-index-backed") &&
      report.includes("verified-at-read"),
      "er: inspect HTML shows four lenses and the verified Source location");
    // #1120 typed graph/sourcebridge is queried through the actual Go CLI.
    // The observation scope is caller-selected; it does not qualify Business
    // Procedure or bypass the existing Source/Acceptance authority.
    const typedInspect = JSON.parse(command(process.execPath, [
      join(root, "reference/studio-authoring/cli.mjs"),
      "inspect", "-workspace", workspace,
      "-focus", "relation:sales.order.lines",
      "-typed-scope", "order-entry-reference"
    ]).stdout);
    checked(typedInspect.modelRevision === beforeRevision &&
      typedInspect.typedReferences?.schema === "tei.reference.studio-typed-trace/v0" &&
      typedInspect.typedReferences.subject.scope === "order-entry-reference" &&
      typedInspect.typedReferences.subject.subject.kind === "semantic-relation" &&
      typedInspect.typedReferences.sourceConsistency === "exact-anchor-match" &&
      typedInspect.typedReferences.authority === "candidate-read-only",
      "er: Go modelref/sourcebridge agrees with Studio Source anchor at R0");
    const typedHTML = command(process.execPath, [
      join(root, "reference/studio-authoring/cli.mjs"),
      "inspect", "-workspace", workspace,
      "-focus", "relation:sales.order.lines",
      "-typed-scope", "order-entry-reference", "-format", "html"
    ]).stdout;
    checked(typedHTML.includes('id="typed"') &&
      typedHTML.includes("candidate-read-only") &&
      typedHTML.includes("exact-anchor-match"),
      "er: browser document displays Go typed references separately without Acceptance");
    const reviewPage = command(process.execPath, [
      join(root, "reference/studio-authoring/cli.mjs"),
      "review-edit", "-workspace", workspace, "-edit-file", editPath,
      "-format", "html"
    ]).stdout;
    checked(reviewPage.includes("not-performed") &&
      reviewPage.includes("未適用") && reviewPage.includes("source") &&
      coverageCodes.every(code => reviewPage.includes(code + "　")) &&
      reviewPage.includes("承認前に確認する審査区分") &&
      reviewPage.includes('id="handoff-candidate"') &&
      reviewPage.includes(studioReview.candidate.id) &&
      reviewPage.includes(studioReview.review.reviewFingerprint) &&
      reviewPage.includes("候補・版・審査の照合済み／人の判断は未実施"),
      "er: review HTML includes unchanged candidate, review fingerprint, and unaccepted authority");
  }
  checked(JSON.stringify(managedDigests(workspace)) === JSON.stringify(before),
    label + ": Preview, Review and Studio review do not mutate Source");

  // This is an intentional, automated TEST decision in an isolated scratch.
  // It is not evidence that a person approved the content.
  const decision = JSON.parse(acceptance([
    "accept", "-workspace", workspace, "-candidate", path,
    "-expected-review-fingerprint", review.reviewFingerprint
  ]).stdout);
  checked(decision.decision === "accepted" && decision.sourceChanged === true,
    label + ": test harness Accepted source");
  checked(decision.modelRevisionBefore === beforeRevision &&
    decision.baseModelRevision === beforeRevision &&
    decision.candidateFingerprint === preview.candidateFingerprint &&
    preview.currentModelRevision === beforeRevision,
    label + ": R0 and candidate fingerprint are consistent across Preview/Decision");
  checked(decision.reviewBinding?.fingerprint === review.reviewFingerprint &&
    decision.reviewBinding?.projection?.reviewFingerprint === review.reviewFingerprint,
    label + ": Accepted Decision retains the exact reviewed projection");
  const afterRevision = revision(workspace);
  checked(decision.modelRevisionAfter === afterRevision &&
    preview.modelRevisionAfter === afterRevision,
    label + ": R1 matches accepted Decision and projected Source plan");
  checked(afterRevision !== beforeRevision, label + ": Source revision changed");
  const changed = changedPaths(before, managedDigests(workspace));
  const allowedPaths = Array.isArray(expectedPath) ? expectedPath.slice().sort() : [expectedPath];
  checked(JSON.stringify(changed) === JSON.stringify(allowedPaths),
    label + ": only the intended source file is changed: " + JSON.stringify(changed));
  const afterWorld = world(workspace);
  const after = projectWorld(afterWorld, afterRevision,
    expectedKind + ":" + expectedID, { sourceIndex: sourceIndex(workspace) });
  checked(after.modelRevision === afterRevision, label + ": new revision in projection");
  checked(after.sourceNavigation.status === "source-index-backed",
    label + ": accepted subject resolves to its exact updated Source anchor");
  const liveInspect = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"),
    "inspect", "-workspace", workspace,
    "-focus", expectedKind + ":" + expectedID
  ]).stdout);
  checked(liveInspect.modelRevision === afterRevision &&
    liveInspect.sourceNavigation.byteVerification?.status === "verified-at-read" &&
    liveInspect.sourceNavigation.byteVerification?.fingerprint ===
      liveInspect.sourceNavigation.artifactFingerprint,
    label + ": Source Index bytes and exact position are verified on live inspect");
  if (expectedKind === "relation") {
    const acceptedTyped = JSON.parse(command(process.execPath, [
      join(root, "reference/studio-authoring/cli.mjs"),
      "inspect", "-workspace", workspace,
      "-focus", "relation:" + expectedID,
      "-typed-scope", "order-entry-reference"
    ]).stdout);
    checked(acceptedTyped.modelRevision === afterRevision &&
      acceptedTyped.typedReferences?.modelRevision === afterRevision &&
      acceptedTyped.typedReferences?.subject.subject.id === expectedID &&
      acceptedTyped.typedReferences?.sourceConsistency === "exact-anchor-match" &&
      acceptedTyped.typedReferences?.authority === "candidate-read-only",
      label + ": accepted R1 Relation is reloaded by Go typed trace and matched to updated Source");
    checked(after.views.er.edges.some(v => v.id === expectedID),
      label + ": accepted Relation appears in reprojected ER");
    checked(after.views.table.value.relations.some(v => v.id === expectedID),
      label + ": accepted Relation appears in reprojected table");
  } else {
    const rule = after.views.table.value.validations.find(v => v.id === expectedID);
    checked(!!rule, label + ": accepted Validation appears in reprojected table");
    if (edit.applicationUse) {
      checked(rule.applicationSelection.some(u =>
        u.application === edit.applicationUse.application && u.status === "source-declared"),
        label + ": rule and explicit Application selection reproject together");
      checked((afterWorld.applications.find(a =>
        a.id === edit.applicationUse.application)?.validations || []).includes(expectedID),
        label + ": accepted Application declares the Validation");
      checked(after.realizationReadiness.status === "not-verified",
        label + ": Source Acceptance is not Target/Provider readiness");
    }
  }
  const beforeStale = managedDigests(workspace);
  const stale = acceptance([
    "preview", "-workspace", workspace, "-candidate", path
  ], false);
  const staleJSON = JSON.parse(stale.stdout);
  checked(staleJSON.acceptable === false &&
    (staleJSON.stages || []).some(v => v.name === "base-revision" && v.status === "fail"),
    label + ": stale revision fails closed (N06)");
  const staleAccept = acceptance([
    "accept", "-workspace", workspace, "-candidate", path,
    "-expected-review-fingerprint", review.reviewFingerprint
  ], false);
  const staleDecision = JSON.parse(staleAccept.stdout);
  checked(staleDecision.decision === "refused" && staleDecision.sourceChanged === false &&
    (staleDecision.refusals || []).some(d => d.code === "STALE_BASE_MODEL_REVISION"),
    label + ": stale Accepted Decision is explicitly refused (N06)");
  checked(JSON.stringify(managedDigests(workspace)) === JSON.stringify(beforeStale),
    label + ": stale Preview and stale Accept cannot modify newer Source");
  const staleBrowserEdit = command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "review-edit",
    "-workspace", workspace, "-edit-file", visualEditPath
  ], false);
  checked(staleBrowserEdit.stderr.includes("STUDIO_EDIT_STALE_MODEL_REVISION") &&
    JSON.stringify(managedDigests(workspace)) === JSON.stringify(beforeStale),
    label + ": visual edit created from R0 cannot silently rebase onto R1");
  // A distinct second actor's already-reviewed proposal also loses R0.
  // This demonstrates optimistic concurrency, not simultaneous OS writes.
  const rivalAccepted = JSON.parse(acceptance([
    "accept", "-workspace", workspace, "-candidate", rivalPath,
    "-expected-review-fingerprint", rivalReview.reviewFingerprint
  ], false).stdout);
  checked(rivalAccepted.decision === "refused" &&
    rivalAccepted.sourceChanged === false &&
    (rivalAccepted.refusals || []).some(r =>
      r.code === "STALE_BASE_MODEL_REVISION"),
    label + ": independently reviewed competing proposal is refused on R1 (N06)");
  checked(JSON.stringify(managedDigests(workspace)) === JSON.stringify(beforeStale) &&
    revision(workspace) === afterRevision,
    label + ": rejected competing actor cannot overwrite Accepted R1");

  return {
    schema: "tei.reference.studio-source-loop-receipt/v0",
    name: label, scenario: "V03-V04-N06",
    evidenceClass: "temporary-synthetic-scratch",
    humanAcceptance: "not-observed",
    actualProviderResult: "not-observed",
    runtimeObservation: "not-observed",
    sourceLineage: {
      baseModelRevision: beforeRevision,
      previewCurrentRevision: preview.currentModelRevision,
      previewExpectedRevisionAfter: preview.modelRevisionAfter,
      acceptedDecisionBefore: decision.modelRevisionBefore,
      acceptedDecisionAfter: decision.modelRevisionAfter,
      verifiedReloadRevision: afterRevision,
      candidateFingerprint: preview.candidateFingerprint,
      reviewFingerprint: review.reviewFingerprint
    },
    changed, acceptedSubject: expectedID,
    invalidBrowserReferenceRefused: true,
    editorTransport: {
      kind: "offline-editor-script-vm",
      sourceRevision: visualEdit.expectedModelRevision,
      candidateOrigin: visualCandidate.origin.kind,
      candidateID: visualCandidate.id,
      acceptedCandidateFingerprint: decision.candidateFingerprint,
      staleBrowserReviewRefused: true
    },
    staleCandidateRefused: true, concurrentRivalRefused: true
  };
}

// A fourth view is connected using the real #1125 Go producer; it remains a
// reference-only Business fixture, not a fourth Accepted Canonical source.
function testReferenceBusinessNavigation() {
  const workspace = newWorkspace("business-navigation");
  const before = managedDigests(workspace);
  const r0 = revision(workspace);
  const w = world(workspace);
  const dfd = JSON.parse(command("go", [
    "run", "./tools/reference-business-dfd", "-format", "json",
    "-workspace", workspace
  ]).stdout);
  checked(dfd.schemaVersion === "business-dfd-projection-v0" &&
    dfd.authority === "derived-read-only" &&
    dfd.canonicalProcedureUsed === false,
    "business: producer is explicitly noncanonical");
  const focus = "validation:sales.order_line.quantity_positive";
  const projected = projectWorld(w, r0, focus,
    { businessDFD: dfd, sourceIndex: sourceIndex(workspace) });
  checked(projected.modelRevision === r0 && projected.authority === "derived-readonly",
    "business: four lenses are one read-only World snapshot");
  checked(projected.views.table.value?.validations.some(v => v.subject === focus),
    "business: table retains exact Validation ID");
  checked(projected.views.er.edges.some(e => e.id === "sales.order.lines"),
    "business: ER retains exact Relation ID");
  checked(projected.views.function.items.some(p =>
    p.relation?.id === "sales.order.lines"),
    "business: Function retains the same Relation ID");
  const linked = projected.views.business.items.find(s => s.stepID === "BP-05");
  checked(!!linked && linked.explicitMeaning.some(v => v.subject === focus &&
    v.status === "exact-id-matches-current-world"),
    "business: Go-produced Step has an explicit Validation link");
  checked(projected.views.business.authority === "noncanonical-reference" &&
    projected.views.business.freshness === "unverified-no-model-revision-binding",
    "business: no Accepted Business or same-revision claim");
  const reverse = navigateReferenceBusinessStep(w, r0, dfd, "BP-05");
  checked(reverse.candidates.some(c =>
    c.focus === focus && c.status === "identity-match-only"),
    "business: reverse Step navigation retains exact Validation ID");
  checked(reverse.editable === false &&
    reverse.acceptanceTargetStatus === "unresolved-use-shared-acceptance",
    "business: reverse navigation cannot grant Source edit authority");
  const dfdPath = input("business-navigation", ".dfd.json", dfd);
  const cliNav = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "inspect",
    "-workspace", workspace, "-focus", "step:BP-05",
    "-business-dfd", dfdPath
  ]).stdout);
  checked(cliNav.schema === reverse.schema &&
    cliNav.modelRevision === r0 &&
    cliNav.candidates.some(c => c.focus === focus),
    "business: CLI reproduces the same read-only reverse navigation");
  // The Studio CLI now invokes the real #1125 producer itself. Its three
  // independent reference inputs are fingerprinted, but not Accepted Source.
  const goInputs = [
    "-business-procedure", join(root, "reference/business-system-design/order-entry-business-procedure.json"),
    "-business-review", join(root, "reference/business-system-design/order-entry-dfd-review-proposal.json"),
    "-business-set", join(root, "reference/business-system-design/order-entry-procedure-reference-set.json")
  ];
  const liveForward = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "inspect",
    "-workspace", workspace, "-focus", focus, ...goInputs
  ]).stdout);
  checked(liveForward.modelRevision === r0 &&
    liveForward.views.business.items.some(x => x.stepID === "BP-05") &&
    liveForward.businessObservation?.schema ===
      "tei.reference.studio-business-producer-observation/v0" &&
    liveForward.businessObservation.workspaceRevisionObserved === r0 &&
    liveForward.businessObservation.acceptedBusinessProcedure === false &&
    liveForward.businessObservation.sourceRevisionBinding === "not-established" &&
    liveForward.businessObservation.sources.length === 3,
    "business: live Go producer is source-bounded but not accepted Business");
  const liveReverse = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "inspect",
    "-workspace", workspace, "-focus", "step:BP-05", ...goInputs
  ]).stdout);
  checked(liveReverse.candidates.some(x => x.focus === focus) &&
    liveReverse.businessObservation?.workspaceRevisionObserved === r0 &&
    liveReverse.authority === "noncanonical-reference",
    "business: live Go producer supports Step reverse navigation without acceptance");
  const page = command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "inspect",
    "-workspace", workspace, "-focus", focus, ...goInputs, "-format", "html"
  ]).stdout;
  checked(page.includes("業務参照資料の観測証跡") &&
    page.includes("not-established") &&
    page.includes("go-derived-reference-observed"),
    "business: HTML exposes the Go producer evidence and unresolved source binding");
  const incomplete = command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "inspect",
    "-workspace", workspace, "-focus", focus,
    "-business-procedure", goInputs[1]
  ], false);
  checked(incomplete.stderr.includes("INVALID_INPUT"),
    "business: partially supplied Go producer input is rejected");
  // A future Business source root may contain authored files even before a
  // canonical Business schema exists. Observe physical Source Index membership
  // without upgrading any Procedure/Step to accepted semantic authority.
  const managedWorkspace = newWorkspace("business-managed-observation");
  const businessRoot = join(managedWorkspace, "business");
  mkdirSync(businessRoot, { recursive: true });
  const fixtures = [
    "order-entry-business-procedure.json",
    "order-entry-dfd-review-proposal.json",
    "order-entry-procedure-reference-set.json"
  ];
  for (const file of fixtures) cpSync(
    join(root, "reference/business-system-design", file),
    join(businessRoot, file));
  const manifest = join(managedWorkspace, "tei.workspace.yaml");
  const originalManifest = readFileSync(manifest, "utf8");
  // The manifest's `sources:` list is where a root belongs. The reference
  // manifest also carries `languages:` and `implementations:` sections after it,
  // so appending to the end would add the root to `implementations:` and the
  // load refuses an unknown entry there. Insert it after the last source root.
  const lines = originalManifest.split(String.fromCharCode(10));
  const lastRoot = lines.map((line, index) =>
    /^  - [A-Za-z0-9_.-]+$/.test(line) ? index : -1).filter(index => index >= 0).pop();
  if (lastRoot === undefined) throw new Error("the Workspace manifest has no source root to extend");
  lines.splice(lastRoot + 1, 0, "  - business");
  writeFileSync(manifest, lines.join(String.fromCharCode(10)));
  const managedIndex = sourceIndex(managedWorkspace);
  checked(fixtures.every(file => managedIndex.artifacts.some(a =>
    a.path === "business/" + file && /^sha256:[a-f0-9]{64}$/.test(a.fingerprint))),
    "business: declared Business root is visible as three actual managed Source Index artifacts");
  const managedGoInputs = [
    "-business-procedure", join(businessRoot, fixtures[0]),
    "-business-review", join(businessRoot, fixtures[1]),
    "-business-set", join(businessRoot, fixtures[2])
  ];
  const managedRevision = revision(managedWorkspace);
  const managedView = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "inspect",
    "-workspace", managedWorkspace, "-focus", focus, ...managedGoInputs
  ]).stdout);
  checked(managedView.modelRevision === managedRevision &&
    managedView.businessObservation?.workspaceRevisionObserved === managedRevision &&
    managedView.businessObservation?.sourceSetStatus === "all-input-artifacts-managed" &&
    managedView.businessObservation?.sources.length === 3 &&
    managedView.businessObservation.sources.every(x =>
      x.sourceMembership === "managed-source-artifact-verified" &&
      x.managedArtifactPath.startsWith("business/")) &&
    managedView.businessObservation.acceptedBusinessProcedure === false &&
    managedView.businessObservation.sourceRevisionBinding === "not-established",
    "business: managed Source artifacts are observed without accepting Procedure semantics");
  checked(managedView.authority === "derived-readonly" &&
    managedView.views.table.status === "available" &&
    managedView.views.er.status === "available" &&
    managedView.views.function.status === "available" &&
    managedView.views.business.authority === "noncanonical-reference" &&
    managedView.views.business.status === "reference-only" &&
    managedView.views.business.items.length > 0 &&
    managedView.views.business.items.every(item => item.status === "reference-only"),
    "business: managed DFD inputs join the four lenses at one observed revision without crossing Shared Acceptance");
  const sourceBytes = fixtures.map(file => createHash("sha256")
    .update(readFileSync(join(businessRoot, file))).digest("hex"));
  writeFileSync(manifest, originalManifest);
  const unlistedIndex = sourceIndex(managedWorkspace);
  checked(fixtures.every(file => !unlistedIndex.artifacts.some(a =>
    a.path === "business/" + file)),
    "business: withdrawing the Source root removes physical membership");
  const unlistedView = JSON.parse(command(process.execPath, [
    join(root, "reference/studio-authoring/cli.mjs"), "inspect",
    "-workspace", managedWorkspace, "-focus", focus, ...managedGoInputs
  ]).stdout);
  checked(unlistedView.businessObservation.sourceSetStatus ===
      "contains-nonmanaged-reference-inputs" &&
    unlistedView.businessObservation.sources.every(x =>
      x.sourceMembership === "external-reference-not-managed") &&
    unlistedView.businessObservation.acceptedBusinessProcedure === false &&
    fixtures.every((file, i) => createHash("sha256")
      .update(readFileSync(join(businessRoot, file))).digest("hex") === sourceBytes[i]),
    "business: same bytes become external Evidence when Source-root membership is withdrawn");
  checked(JSON.stringify(managedDigests(workspace)) === JSON.stringify(before),
    "business: DFD production and both navigation directions leave Source unchanged");
  checked(revision(workspace) === r0,
    "business: no revision changed during four-lens reference navigation");
  return {
    status: "PASS", authority: "noncanonical-reference",
    provenance: "Go-produced reference-business-dfd",
    modelRevision: r0, focus, stepID: "BP-05",
    humanAcceptance: "not-observed",
    actualProviderResult: "not-observed"
  };
}

try {
  const er = testLoop("er", {
    schema: "tei.reference.studio-edit/v0", id: "e2e-relation",
    origin: "studio", intent: "明細から受注へ戻るRelationを追加する",
    view: "er", subject: "data:sales.order_line",
    operation: "add-relation", relationID: "sales.order_line.order",
    symbol: "order", targetData: "sales.order", cardinality: "one"
  }, "relation", "sales.order_line.order", "semantic/sales/order.tei");
  const table = testLoop("table", {
    schema: "tei.reference.studio-edit/v0", id: "e2e-price-positive",
    origin: "ai", intent: "明細単価に正値Validationを追加する",
    view: "table", subject: "attribute:sales.order_line.unit_price",
    operation: "add-validation", validationID: "sales.order_line.unit_price_positive",
    validationKind: "positive",
    applicationUse: { application: "order_entry",
      placement: "applications/order-entry/application.tei" }
  }, "validation", "sales.order_line.unit_price_positive",
    ["applications/order-entry/application.tei", "semantic/sales/validation.tei"]);
  const businessReference = testReferenceBusinessNavigation();
  const checkedHead = command("git", ["rev-parse", "HEAD"]).stdout.trim();
  process.stdout.write(JSON.stringify({
    status: "PASS", scope: "temporary scratch only; no human acceptance",
    head: checkedHead, checks, cases: [er, table], businessReference,
    claimLimits: [
      "not-human-approved", "not-actual-db-provider",
      "not-web-target-execution", "not-full-repository-qualification"
    ]
  }, null, 2) + "\n");
} finally {
  rmSync(created, { recursive: true, force: true });
}
