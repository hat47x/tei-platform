// The workspace-wide recipes report may hold the same Data under two
// Applications. Each composition must keep its own Application: a row without
// it cannot say which reader the derivation came from (#1127 F7).
import test from "node:test";
import assert from "node:assert/strict";
import {readRecipesReport} from "./presentation.ts";

test("a workspace-wide report keeps the Application of every composition", () => {
  const report = readRecipesReport({
    effect: "read-only",
    schemaVersion: "tei.operations.standard-recipes/v0",
    authorityLimits: ["composition-status-is-not-execution-authority"],
    rule: {version: "v8"},
    application: "",
    compositions: [
      {application: "order_entry", data: "customer.customer", state: "usable", operations: ["list", "read"]},
      {application: "repair_intake", data: "customer.customer", state: "usable", operations: ["list", "read"]},
    ],
    unreached: [],
    proposals: [],
    summary: {applications: 2, usable: 2},
  });
  assert.equal(report.compositions.length, 2);
  assert.deepEqual(report.compositions.map((c) => c.application), ["order_entry", "repair_intake"]);
  assert.deepEqual(report.compositions.map((c) => c.data), ["customer.customer", "customer.customer"]);
});

test("reversing the order does not drop either Application", () => {
  const base = {
    effect: "read-only",
    schemaVersion: "tei.operations.standard-recipes/v0",
    authorityLimits: ["composition-status-is-not-execution-authority"],
    rule: {version: "v8"},
    application: "",
    unreached: [],
    proposals: [],
    summary: {applications: 2, usable: 2},
  };
  const composition = (application) => ({
    application, data: "customer.customer", state: "usable", operations: ["list", "read"],
  });
  for (const order of [["order_entry", "repair_intake"], ["repair_intake", "order_entry"]]) {
    const report = readRecipesReport({...base, compositions: order.map(composition)});
    assert.deepEqual(report.compositions.map((c) => c.application), order);
  }
});

test('a repeated (Application, Data) is diagnosed, not silently shown as two readings', () => {
  const report = readRecipesReport({
    effect: 'read-only',
    schemaVersion: 'tei.operations.standard-recipes/v0',
    authorityLimits: ['composition-status-is-not-execution-authority'],
    rule: {version: 'v8'},
    application: '',
    compositions: [
      {application: 'order_entry', data: 'sales.order', state: 'usable', operations: ['list', 'read']},
      {application: 'order_entry', data: 'sales.order', state: 'usable', operations: ['list', 'read']},
    ],
    unreached: [],
    proposals: [],
    summary: {applications: 1, usable: 2},
  });
  assert.deepEqual(report.problems, ['DUPLICATE_COMPOSITION:order_entry|sales.order']);
  assert.equal(report.compositions.length, 2, 'the rows are kept so the reader sees both claims');
});

test('the same Data under different Applications is not a duplicate', () => {
  const report = readRecipesReport({
    effect: 'read-only',
    schemaVersion: 'tei.operations.standard-recipes/v0',
    authorityLimits: ['composition-status-is-not-execution-authority'],
    rule: {version: 'v8'},
    application: '',
    compositions: [
      {application: 'order_entry', data: 'customer.customer', state: 'usable', operations: ['list', 'read']},
      {application: 'repair_intake', data: 'customer.customer', state: 'usable', operations: ['list', 'read']},
    ],
    unreached: [],
    proposals: [],
    summary: {applications: 2, usable: 2},
  });
  assert.deepEqual(report.problems, []);
});

test("a filtered report keeps its scope and each row's Application", () => {
  const report = readRecipesReport({
    effect: "read-only",
    schemaVersion: "tei.operations.standard-recipes/v0",
    authorityLimits: ["composition-status-is-not-execution-authority"],
    rule: {version: "v8"},
    application: "order_entry",
    compositions: [
      {application: "order_entry", data: "sales.order", state: "usable", operations: ["list", "read"]},
    ],
    unreached: [],
    proposals: [],
    summary: {applications: 1, usable: 1},
  });
  assert.equal(report.application, "order_entry");
  assert.deepEqual(report.compositions.map((c) => c.application), ["order_entry"]);
});

test("two Applications keep their own states and are not mixed", () => {
  const report = readRecipesReport({
    effect: "read-only",
    schemaVersion: "tei.operations.standard-recipes/v0",
    authorityLimits: ["composition-status-is-not-execution-authority"],
    rule: {version: "v8"},
    application: "",
    compositions: [
      {application: "order_entry", data: "customer.customer", state: "usable", operations: ["list", "read"]},
      {application: "repair_intake", data: "customer.customer", state: "partial", operations: ["list"]},
    ],
    unreached: [],
    proposals: [],
    summary: {applications: 2, usable: 1},
  });
  assert.deepEqual(report.compositions.map((c) => c.state), ["usable", "partial"]);
  assert.deepEqual(report.compositions.map((c) => c.application), ["order_entry", "repair_intake"]);
});
