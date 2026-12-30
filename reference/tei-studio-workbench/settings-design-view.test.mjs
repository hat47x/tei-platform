import test from "node:test";
import assert from "node:assert/strict";
import {
  readSettingsDesignView,
  ownerBadgeLabel,
  EXPECTED_LIMIT_PHRASES,
} from "./settings-design-view.ts";

const limits = [
  "declared structure and the design's initial values only; no current operational value, deployment configuration, or secret is read",
  "read-only; this view does not write a settings file, a message file, or a store",
  "the initial value is design data shown for reading; editing it goes through the design Source's editor",
  "authoring candidate; this view is not accepted meaning and carries no Owner acceptance",
];

const view = {
  tables: [
    {
      sheet: "sales.tax_rate",
      owner: "design",
      delegated: false,
      initialCount: 1,
      requiredCount: 1,
      secretCount: 0,
      rows: [
        {
          name: "standard",
          type: "std.decimal",
          required: true,
          initial: "0.10",
          hasInitial: true,
        },
      ],
    },
    {
      sheet: "sales.stock_message",
      owner: "operation",
      refresh: "1m",
      delegated: true,
      initialCount: 1,
      requiredCount: 1,
      secretCount: 1,
      rows: [
        {
          name: "short",
          type: "std.text",
          required: false,
          initial: "在庫が足りません",
          hasInitial: true,
        },
        { name: "api_key", type: "std.text", required: true, secret: true, hasInitial: false },
      ],
    },
  ],
  authorityLimits: limits,
};

test("readSettingsDesignView shapes a full view", () => {
  const read = readSettingsDesignView(view);
  assert.ok(read);
  assert.equal(read.tables.length, 2);
  assert.equal(read.tables[0].owner, "design");
  assert.equal(read.tables[0].rows[0].initial, "0.10");
  assert.equal(read.tables[1].rows[1].secret, true);
  assert.equal(read.authorityLimits.length, 4);
});

test("readSettingsDesignView returns null for a non-view", () => {
  assert.equal(readSettingsDesignView(null), null);
  assert.equal(readSettingsDesignView("view"), null);
  assert.equal(readSettingsDesignView({}), null);
  assert.equal(readSettingsDesignView({ tables: "three" }), null);
});

test("readSettingsDesignView refuses a view whose limits were dropped", () => {
  for (const drop of EXPECTED_LIMIT_PHRASES) {
    const broken = {
      ...view,
      authorityLimits: limits.filter((line) => !line.includes(drop)),
    };
    assert.throws(
      () => readSettingsDesignView(broken),
      /SETTINGS_DESIGN_VIEW_LIMITS_DROPPED/,
      `limits without "${drop}" were accepted`,
    );
  }
});

test("readSettingsDesignView refuses an unknown owner mark", () => {
  const broken = {
    ...view,
    tables: [{ ...view.tables[0], owner: "operator" }],
  };
  assert.equal(readSettingsDesignView(broken), null);
});

test("readSettingsDesignView refuses a row with a non-boolean hasInitial", () => {
  const broken = {
    ...view,
    tables: [
      {
        ...view.tables[0],
        rows: [{ name: "standard", type: "std.decimal", required: true, hasInitial: "yes" }],
      },
    ],
  };
  assert.equal(readSettingsDesignView(broken), null);
});

test("readSettingsDesignView refuses secret initial values instead of displaying them", () => {
  for (const row of [
    { ...view.tables[1].rows[1], hasInitial: true, initial: "synthetic-test-value" },
    { ...view.tables[1].rows[1], initial: "synthetic-test-value" },
    { ...view.tables[1].rows[1], hasInitial: true },
  ]) {
    const broken = { ...view, tables: [{ ...view.tables[1], rows: [row] }] };
    assert.equal(readSettingsDesignView(broken), null);
  }
  const read = readSettingsDesignView(view);
  assert.equal(read.tables[1].rows[1].initial, undefined);
  assert.equal(read.tables[1].rows[1].hasInitial, false);
});

test("readSettingsDesignView refuses a non-boolean secret mark", () => {
  for (const secret of ["true", "false", 1, 0, null, {}, []]) {
    const row = { ...view.tables[0].rows[0], secret, initial: "synthetic-test-value" };
    const broken = { ...view, tables: [{ ...view.tables[0], rows: [row] }] };
    assert.equal(readSettingsDesignView(broken), null);
  }
  for (const secret of [undefined, false]) {
    const row = { ...view.tables[0].rows[0], secret };
    const valid = { ...view, tables: [{ ...view.tables[0], rows: [row] }] };
    const read = readSettingsDesignView(valid);
    assert.equal(read.tables[0].rows[0].secret, false);
    assert.equal(read.tables[0].rows[0].initial, "0.10");
  }
});

test("readSettingsDesignView refuses missing Owner acceptance limit", () => {
  assert.throws(
    () => readSettingsDesignView({ ...view, authorityLimits: limits.slice(0, 3) }),
    /SETTINGS_DESIGN_VIEW_LIMITS_DROPPED/,
  );
});

test("ownerBadgeLabel keeps the design's three words apart", () => {
  assert.equal(ownerBadgeLabel("design"), "設計の定数");
  assert.equal(ownerBadgeLabel("operation"), "運用が保守");
  assert.equal(ownerBadgeLabel("environment"), "配置先が供給");
  // An unknown mark is shown as written, not renamed or dropped.
  assert.equal(ownerBadgeLabel("other"), "other");
});
