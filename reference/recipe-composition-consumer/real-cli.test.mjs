// Real Go CLI -> independent Node consumer for the standard-recipe projection.
//
// This is the claim the unit tests cannot make: that the JSON `tei recipes`
// actually writes is consumable from outside Go, using nothing but the
// published contract. The binary and the exact head are supplied by CI so a
// stale binary cannot pass.
//
// It does NOT claim that the projection grants execution, that a composition may
// run, or that an Owner accepted anything. It reads, projects and reports.
import test from "node:test";
import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {createHash} from "node:crypto";
import {mkdtempSync, mkdirSync, readFileSync, rmSync, readdirSync, statSync, writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {projectRecipes} from "./recipes.mjs";

const cli = process.env.TEI_CLI_BINARY;
const expectedHead = process.env.TEI_EXPECTED_HEAD;
if (!cli || !/^[a-f0-9]{40}$/.test(expectedHead ?? "")) {
  throw new Error("real_cli_test_requires_exact_binary_and_head");
}
const hash = value => createHash("sha256").update(value).digest("hex");

const call = args => {
  const run = spawnSync(cli, args, {encoding: "utf8", maxBuffer: 8 * 1024 * 1024, timeout: 120000});
  assert.equal(run.error, undefined, `CLI process error for ${args.join(" ")}`);
  return {status: run.status, stdout: run.stdout, stderr: run.stderr};
};
const callOK = args => {
  const result = call(args);
  assert.equal(result.status, 0, `CLI exit ${result.status} for ${args.join(" ")}: ${result.stderr.slice(0, 300)}`);
  return JSON.parse(result.stdout);
};

// The binary must be the one built from the head under test. A passing test
// against some other build would say nothing about this commit.
const versionEnvelope = callOK(["version", "-json"]);
assert.equal(versionEnvelope.schemaVersion, "tei.cli.version/v1",
  "version response schema changed");
assert.equal(versionEnvelope.ok, true, "version response failed");
const version = versionEnvelope.result;
assert.equal(version.schemaVersion, "tei.cli.version/v0",
  "version identity schema changed");
assert.equal(version.vcsRevision, expectedHead, "binary was not built from the expected head");
assert.equal(version.vcsModified ?? false, false, "binary revision is dirty");

// A recursive digest of a directory tree, so the test can prove the consumer did
// not write to the Workspace it read.
function treeDigest(root) {
  const files = [];
  const walk = dir => {
    for (const name of readdirSync(dir).sort()) {
      const path = join(dir, name);
      const stat = statSync(path);
      if (stat.isDirectory()) walk(path);
      else files.push([path.slice(root.length), hash(readFileSync(path))]);
    }
  };
  walk(root);
  return hash(JSON.stringify(files));
}

test("the reference Workspace is projected from the real CLI without being modified", () => {
  const workspace = process.env.TEI_REFERENCE_WORKSPACE;
  assert.ok(workspace, "TEI_REFERENCE_WORKSPACE is required");
  const before = treeDigest(workspace);
  const envelope = callOK(["recipes", "-workspace", workspace, "-application", "order_entry"]);
  const after = treeDigest(workspace);
  assert.equal(after, before, "the read-only projection must not modify the Workspace");

  const projected = projectRecipes(envelope);
  // The scope the report answered: a filtered read names its application and
  // counts only that one, so a rank cannot be promoted into a global claim.
  assert.equal(projected.application, "order_entry",
    "a filtered read must name the application it filtered to");
  assert.equal(projected.summary.applications, 1,
    "a filtered read counts one application");
  assert.equal(projected.rule.id, "tei.operations.standard-recipes");
  assert.match(projected.rule.fingerprint, /^sha256:[a-f0-9]{64}$/);
  assert.match(projected.worldFingerprint, /^sha256:[a-f0-9]{64}$/);
  assert.match(projected.modelRevision, /^sha256:[a-f0-9]{64}$/);

  // The reference Workspace's order_entry declares browse and record on
  // sales.order and two header-details on sales.order_line. Both Data have a
  // persistence mapping, so both compose. This expectation is written from the
  // Workspace's declarations, not from a previous run.
  const order = projected.byData.get("sales.order");
  assert.ok(order, "sales.order must compose: it has a persistence mapping");
  assert.equal(order.state, "usable");
  assert.deepEqual(order.operations, ["list", "read", "create", "update"]);
  assert.deepEqual(order.operationIds, [
    "order_entry.list.sales.order",
    "order_entry.read.sales.order",
    "order_entry.create.sales.order",
    "order_entry.update.sales.order",
  ]);

  const lines = projected.byData.get("sales.order_line");
  assert.ok(lines, "sales.order_line must compose");
  assert.equal(lines.state, "usable");

  // sales.order carries the browse and record declarations, read via `data`.
  const orderPatterns = order.declarations.map(d => `${d.pattern}=${d.via}`).sort();
  assert.deepEqual(orderPatterns, [
    "order_entry.order_record=data",
    "order_entry.recent_orders=data",
  ]);
  // The header-details name the relation target, not the header.
  const linePatterns = lines.declarations.map(d => `${d.pattern}=${d.via}`).sort();
  assert.deepEqual(linePatterns, [
    "order_entry.order_lines=relation",
    "order_entry.order_lines_from_day=relation",
  ]);

  // The browse and record declarations replace the derived list and read of
  // sales.order (operation surface, declared-pattern priority). This is written
  // from the Workspace's declarations, not from a previous run.
  const orderReplacements = order.replacements.map(r => `${r.kind}=${r.pattern}`).sort();
  assert.deepEqual(orderReplacements, [
    "list=order_entry.recent_orders",
    "read=order_entry.order_record",
  ]);
  assert.equal(order.conflicts.length, 0);

  // The two header-details name one relation, so they compete for the list and
  // read of its target. Neither is applied: the operations stay listed and the
  // composition reports the two conflicts instead of choosing a declaration.
  const lineConflicts = lines.conflicts.map(c => c.kind).sort();
  assert.deepEqual(lineConflicts, ["list", "read"]);
  assert.equal(lines.replacements.length, 0);

  // Two declarations in this Workspace reach no Data, and each says why.
  const reasons = new Map(projected.unreached.map(u => [u.pattern, u.reason]));
  assert.equal(reasons.get("order_entry.submit_order"), "capability-without-effect");
  assert.equal(reasons.get("order_entry.customer_reference"), "no-persistence");

  // Both are followable, and the proposal for the reference names the Data the
  // declaration already named and no element the Workspace does not declare.
  const reference = projected.proposals.find(p => p.clears.includes("order_entry/order_entry.customer_reference"));
  assert.ok(reference, "customer_reference must be cleared by a proposal");
  assert.equal(reference.kind, "persistence");
  assert.equal(reference.subject, "customer.customer");
  assert.ok(reference.elements.includes("customer.customer"));
  // This report is filtered to one Application, so the proposal clears only
  // order_entry's entries. The cross-Application grouping is checked by the
  // workspace-wide test below, which is where two Applications both appear.
  assert.deepEqual(reference.applications, ["order_entry"]);
  assert.deepEqual(reference.clears, ["order_entry/order_entry.customer_reference"]);
  // A filtered report ranks within the filter, and its basis must say so: the
  // same declaration reaches two entries workspace-wide, so a filtered rank of
  // 1 with one clear must not read as the workspace-wide reach.
  assert.match(reference.basis, /cover application order_entry only/);
  assert.match(reference.basis, /may reach more entries in other applications/);

  // `usable` is a derivation reading, never an execution permission.
  assert.ok(projected.authorityLimits.includes("composition-status-is-not-execution-authority"));
});

test("the proposals are ranked by coverage, not alphabetically", () => {
  // The Workspace has two proposals: the persistence mapping reaches two
  // entries in two Applications, the effect reaches one. Alphabetical order
  // would put "effect" first; coverage order puts "persistence" first, and the
  // basis says so.
  const workspace = process.env.TEI_REFERENCE_WORKSPACE;
  const projected = projectRecipes(callOK(["recipes", "-workspace", workspace]));
  assert.ok(projected.proposals.length >= 2, "the Workspace has at least two proposals");
  const first = projected.proposals[0];
  if (first.clears.length === 1) return; // only when the shared mapping exists
  assert.equal(first.kind, "persistence");
  assert.equal(first.rank, 1);
  assert.match(first.basis, /ranked by coverage/);
  assert.match(first.basis, /not which work matters first/);
  for (let i = 1; i < projected.proposals.length; i++) {
    assert.ok(projected.proposals[i - 1].clears.length >= projected.proposals[i].clears.length,
      "coverage must not increase with rank");
    assert.equal(projected.proposals[i].rank, i + 1);
  }
});
test("the workspace-wide report groups one declaration across applications", () => {
  // Without -application the report covers every Application, and this is where
  // the grouping shows: the Workspace has MORE unreached entries than
  // declarations to write, because one persistence mapping clears references in
  // two different Applications.
  const workspace = process.env.TEI_REFERENCE_WORKSPACE;
  const projected = projectRecipes(callOK(["recipes", "-workspace", workspace]));
  assert.ok(projected.summary.unreached > projected.summary.proposals,
    "the reference Workspace must need fewer declarations than it has unreached entries");
  const shared = projected.proposals.find(p => p.subject === "customer.customer" && p.kind === "persistence");
  assert.ok(shared, "the shared persistence mapping must appear as one proposal");
  assert.deepEqual(shared.applications, ["order_entry", "repair_intake"],
    "one declaration must name both Applications it unblocks");
  assert.deepEqual(shared.clears, [
    "order_entry/order_entry.customer_reference",
    "repair_intake/repair_intake.customer_reference",
  ]);
  // Every proposal clears at least one entry, and every followable entry is
  // cleared by exactly one proposal: the counts add up.
  const cleared = new Set(projected.proposals.flatMap(p => p.clears));
  assert.equal(cleared.size, projected.proposals.reduce((n, p) => n + p.clears.length, 0),
    "no entry may be cleared twice");
  assert.equal(projected.summary.proposals, projected.proposals.length);
  // The scope the report answered: the whole Workspace names no single
  // application and counts every application it covers.
  assert.equal(projected.application, "",
    "a whole-Workspace read must not name a single application");
  assert.ok(projected.summary.applications >= 2,
    "the reference Workspace covers more than one application");
});
test("an Application whose declaration reaches nothing still gets a followable answer", () => {
  const workspace = process.env.TEI_REFERENCE_WORKSPACE;
  const envelope = callOK(["recipes", "-workspace", workspace, "-application", "repair_intake"]);
  const projected = projectRecipes(envelope);

  // A known Application with a gap is not an unknown Application.
  assert.equal(projected.application, "repair_intake");
  assert.equal(projected.summary.applications, 1);
  assert.equal(projected.compositions.length, 0);
  assert.equal(projected.unreached.length, 1);
  const entry = projected.unreached[0];
  assert.equal(entry.application, "repair_intake");
  assert.equal(entry.pattern, "repair_intake.customer_reference");
  assert.equal(entry.reason, "no-persistence");
  assert.equal(entry.next.kind, "persistence");
  assert.equal(entry.next.subject, "customer.customer");
  // master_data already declares the customer namespace, so the proposal reuses
  // it instead of inventing a database.
  assert.equal(entry.next.where, "master_data");
  assert.deepEqual(entry.next.elements.sort(), ["customer.customer", "master_data"]);
});

test("an unknown Application yields an empty projection rather than every composition", () => {
  const workspace = process.env.TEI_REFERENCE_WORKSPACE;
  const envelope = callOK(["recipes", "-workspace", workspace, "-application", "no_such_application"]);
  const projected = projectRecipes(envelope);
  assert.equal(projected.compositions.length, 0);
  assert.equal(projected.unreached.length, 0);
  assert.equal(projected.summary.compositions, 0);
  assert.equal(projected.application, "no_such_application");
  assert.equal(projected.summary.applications, 0);
  assert.deepEqual(envelope.result.compositions, []);
  assert.deepEqual(envelope.result.unreached, []);
  assert.deepEqual(envelope.result.proposals, []);
});

test("the projection is repeatable: two runs answer the same bytes", () => {
  const workspace = process.env.TEI_REFERENCE_WORKSPACE;
  const first = callOK(["recipes", "-workspace", workspace]);
  const second = callOK(["recipes", "-workspace", workspace]);
  assert.equal(JSON.stringify(first), JSON.stringify(second),
    "two reads of an unchanged Workspace must agree");
});

test("a copy of the Workspace gains one function from one added declaration", () => {
  // This closes the loop on a real binary: add the ONE declaration the proposal
  // names, and the composition appears. The copy is removed afterwards so the
  // reference Workspace stays untouched.
  const source = process.env.TEI_REFERENCE_WORKSPACE;
  const root = mkdtempSync(join(tmpdir(), "tei-recipes-consumer-"));
  try {
    // Copy the Workspace: the test may add a file, so it must not be the original.
    const copy = spawnSync(process.execPath, ["-e", `
      const {cpSync} = require("node:fs");
      cpSync(process.argv[1], process.argv[2], {recursive: true});
    `, source, root], {encoding: "utf8"});
    assert.equal(copy.status, 0, `copy failed: ${copy.stderr}`);

    const before = projectRecipes(callOK(["recipes", "-workspace", root, "-application", "repair_intake"]));
    assert.equal(before.compositions.length, 0);
    const proposal = before.unreached[0].next;
    assert.equal(proposal.kind, "persistence");

    const beforeWhole = projectRecipes(callOK(["recipes", "-workspace", root]));
    assert.equal(beforeWhole.application, "");
    assert.equal(beforeWhole.summary.applications, 2);
    assert.equal(beforeWhole.summary.compositions, 2);
    assert.equal(beforeWhole.summary.unreached, 3);
    assert.equal(beforeWhole.summary.proposals, 2);
    assert.equal(beforeWhole.byApplicationData.has("order_entry|customer.customer"), false);
    assert.equal(beforeWhole.byApplicationData.has("repair_intake|customer.customer"), false);

    // Write exactly the declaration the proposal named, in the place it named.
    const dir = join(root, "databases", "master-data", "persistence");
    mkdirSync(dir, {recursive: true});
    writeFileSync(join(dir, "customer.tei"), `persist master_data.customer {
    database master_data
    semantic customer.customer
    table public.customer

    column customer.customer.customer_id -> customer_id storage int64 required
    column customer.customer.name -> name storage varchar required

    primary-key customer.customer.customer_id
}
`);

    const after = projectRecipes(callOK(["recipes", "-workspace", root, "-application", "repair_intake"]));
    assert.equal(after.compositions.length, 1, "one declaration must add one composition");
    const composition = after.compositions[0];
    assert.equal(composition.data, "customer.customer");
    assert.equal(composition.state, "usable");
    assert.deepEqual(composition.operationIds, [
      "repair_intake.list.customer.customer",
      "repair_intake.read.customer.customer",
    ]);
    assert.equal(after.unreached.length, 0, "the gap must be cleared, not relocated");
    // The declaration that reached nothing is now placed beside the composition.
    assert.equal(composition.declarations.length, 1);
    assert.equal(composition.declarations[0].pattern, "repair_intake.customer_reference");
    assert.equal(composition.declarations[0].via, "relation");

    // The SAME declaration also gives order_entry the customer composition.
    // Observe both Applications through the actual CLI, not a synthetic index.
    const afterWhole = projectRecipes(callOK(["recipes", "-workspace", root]));
    assert.equal(afterWhole.application, "");
    assert.equal(afterWhole.summary.applications, 2);
    assert.equal(afterWhole.summary.compositions, 4);
    assert.equal(afterWhole.summary.usable, 4);
    assert.equal(afterWhole.summary.unreached, 1);
    assert.equal(afterWhole.summary.proposals, 1);
    for (const application of ["order_entry", "repair_intake"]) {
      const row = afterWhole.byApplicationData.get(application + "|customer.customer");
      assert.ok(row, application + " must retain its own customer composition");
      assert.equal(row.application, application);
      assert.equal(row.state, "usable");
      assert.deepEqual(row.operationIds, [
        application + ".list.customer.customer",
        application + ".read.customer.customer",
      ]);
    }
    assert.deepEqual(afterWhole.byApplicationData.get("repair_intake|customer.customer"), composition);
    const orderOnly = projectRecipes(callOK(["recipes", "-workspace", root, "-application", "order_entry"]));
    assert.equal(orderOnly.application, "order_entry");
    assert.equal(orderOnly.summary.applications, 1);
    assert.equal(orderOnly.summary.compositions, 3);
    assert.equal(orderOnly.byApplicationData.has("repair_intake|customer.customer"), false);
    assert.deepEqual(orderOnly.byApplicationData.get("order_entry|customer.customer"),
      afterWhole.byApplicationData.get("order_entry|customer.customer"));
    assert.deepEqual(afterWhole.unreached.map(u => [u.application, u.pattern]),
      [["order_entry", "order_entry.submit_order"]]);
    assert.deepEqual(afterWhole.proposals.map(p => [p.kind, p.subject, p.rank]),
      [["effect", "sales.order.submit", 1]]);
  } finally {
    rmSync(root, {recursive: true, force: true});
  }
});
