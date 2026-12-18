// Contracts for the DOM-free command palette projections.
//
// These tests exercise the pure module only: grouping, filtering and labelling
// the `[]CommandSurface` the Studio Host returns. They do not load main.js and
// need no DOM.
import test from "node:test";
import assert from "node:assert/strict";
import {filterSurfaces, groupSurfaces, surfaceAriaLabel} from "../assets/command-palette.mjs";

const SURFACES = [
    {
        surface: "CatalogWorkspace",
        command: "model catalog",
        namespace: "model",
        namespaceSummary: "model reads: catalog, inspect, trace, view, graph",
        verb: "catalog",
        schemaVersion: "tei.cli.model/v0",
    },
    {
        surface: "model trace",
        command: "model trace",
        namespace: "model",
        namespaceSummary: "model reads: catalog, inspect, trace, view, graph",
        verb: "trace",
        schemaVersion: "tei.cli.model/v0",
    },
    {
        surface: "ValidateWorkspace",
        command: "validate",
        namespace: "rule",
        namespaceSummary: "validation, decisions, scenarios and run plans",
        verb: "validate",
        schemaVersion: "tei.cli.validate/v0",
    },
    {
        surface: "InspectSubject",
        command: "inspect",
        namespace: "model",
        namespaceSummary: "model reads: catalog, inspect, trace, view, graph",
        verb: "inspect",
        schemaVersion: "tei.cli.inspect/v0",
    },
];

function groupByNamespace(groups) {
    return groups.map((group) => group.namespace);
}

function commandsOf(group) {
    return group.commands.map((surface) => surface.command);
}

test("surfaces are grouped by namespace in ascending order", () => {
    const groups = groupSurfaces(SURFACES);
    assert.deepEqual(groupByNamespace(groups), ["model", "rule"]);
    assert.deepEqual(commandsOf(groups[0]), ["inspect", "model catalog", "model trace"]);
    assert.deepEqual(commandsOf(groups[1]), ["validate"]);
});

test("commands inside a group keep the original surfaces, sorted by command", () => {
    const groups = groupSurfaces(SURFACES);
    const model = groups[0];
    assert.equal(model.commands[0].surface, "InspectSubject");
    assert.equal(model.commands[1].surface, "CatalogWorkspace");
    assert.equal(model.commands[1].schemaVersion, "tei.cli.model/v0");
});

test("a namespace summary propagates from the first non-empty surface", () => {
    const groups = groupSurfaces([
        {command: "a.first", namespace: "ns", namespaceSummary: ""},
        {command: "a.second", namespace: "ns", namespaceSummary: "the one-line summary"},
        {command: "a.third", namespace: "ns", namespaceSummary: "a later summary"},
    ]);
    assert.equal(groups.length, 1);
    assert.equal(groups[0].namespace, "ns");
    assert.equal(groups[0].namespaceSummary, "the one-line summary");
    assert.deepEqual(commandsOf(groups[0]), ["a.first", "a.second", "a.third"]);
});

test("a namespace without a summary keeps an empty summary", () => {
    const groups = groupSurfaces([
        {command: "b.command", namespace: "b", verb: "command"},
        {command: "a.command", namespace: "a"},
    ]);
    assert.deepEqual(groupByNamespace(groups), ["a", "b"]);
    assert.equal(groups[0].namespaceSummary, "");
    assert.equal(groups[1].namespaceSummary, "");
});

test("a surface without a namespace forms the empty-namespace group", () => {
    const groups = groupSurfaces([{command: "validate", surface: "ValidateWorkspace"}]);
    assert.equal(groups[0].namespace, "");
    assert.deepEqual(commandsOf(groups[0]), ["validate"]);
});

test("invalid elements are ignored and a non-array input yields no groups", () => {
    const groups = groupSurfaces([
        null,
        undefined,
        "not an object",
        42,
        ["command"],
        {},
        {command: ""},
        {command: "   "},
        {surface: "MissingCommand", namespace: "model"},
        {command: "model catalog", namespace: "model", namespaceSummary: "model reads"},
    ]);
    assert.deepEqual(groupByNamespace(groups), ["model"]);
    assert.deepEqual(commandsOf(groups[0]), ["model catalog"]);

    assert.deepEqual(groupSurfaces(null), []);
    assert.deepEqual(groupSurfaces({command: "validate"}), []);
    assert.deepEqual(groupSurfaces("validate"), []);
    assert.deepEqual(groupSurfaces([]), []);
});

test("an empty or whitespace-only query keeps every usable surface", () => {
    assert.deepEqual(filterSurfaces(SURFACES, ""), SURFACES);
    assert.deepEqual(filterSurfaces(SURFACES, "   "), SURFACES);
    assert.deepEqual(filterSurfaces(SURFACES, null), SURFACES);
    assert.deepEqual(filterSurfaces(null, "model"), []);
});

test("filtering ignores case and matches the command and surface", () => {
    assert.deepEqual(
        filterSurfaces(SURFACES, "MODEL CATALOG").map((surface) => surface.command),
        ["model catalog"],
    );
    assert.deepEqual(
        filterSurfaces(SURFACES, "catalogworkspace").map((surface) => surface.command),
        ["model catalog"],
    );
    assert.deepEqual(
        filterSurfaces(SURFACES, "VALIDATE").map((surface) => surface.command),
        ["validate"],
    );
});

test("filtering matches the namespace, namespace summary and verb", () => {
    assert.deepEqual(
        filterSurfaces(SURFACES, "rule").map((surface) => surface.command),
        ["validate"],
    );
    assert.deepEqual(
        filterSurfaces([
            {command: "rule plan", namespace: "rule", namespaceSummary: "scenarios and run plans", verb: "plan"},
        ], "scenarios").map((surface) => surface.command),
        ["rule plan"],
    );
    assert.deepEqual(
        filterSurfaces([
            {command: "model list", surface: "ListWorkspace", namespace: "model", verb: "enumerate"},
        ], "enumerate").map((surface) => surface.command),
        ["model list"],
    );
    assert.deepEqual(
        filterSurfaces([
            {command: "collection save", namespace: "application", object: "collection"},
        ], "COLLECTION").map((surface) => surface.command),
        ["collection save"],
    );
});

test("filtering drops unusable entries and returns no false match", () => {
    const filtered = filterSurfaces([null, {command: ""}, {command: "validate", namespace: "rule"}], "validate");
    assert.equal(filtered.length, 1);
    assert.equal(filtered[0].command, "validate");
    assert.deepEqual(filterSurfaces(SURFACES, "no-such-command"), []);
});

test("the label names the surface, command and namespace", () => {
    assert.equal(
        surfaceAriaLabel({surface: "CatalogWorkspace", command: "model catalog", namespace: "model"}),
        "CatalogWorkspace — model catalog (model)",
    );
    assert.equal(
        surfaceAriaLabel({surface: "model trace", command: "model trace", namespace: "model", verb: "trace"}),
        "model trace (model)",
    );
});

test("the label omits missing fields instead of printing undefined", () => {
    const labels = [
        surfaceAriaLabel({}),
        surfaceAriaLabel({surface: "OnlySurface"}),
        surfaceAriaLabel({command: "only-command", namespace: "ns"}),
        surfaceAriaLabel({surface: "X", command: "x"}),
        surfaceAriaLabel({command: "verb-only", verb: "read"}),
        surfaceAriaLabel(null),
        surfaceAriaLabel(undefined),
        surfaceAriaLabel([]),
    ];
    for (const label of labels) {
        assert.equal(typeof label, "string");
        assert.doesNotMatch(label, /undefined|null|\[object/);
    }
    assert.equal(labels[0], "");
    assert.equal(labels[1], "OnlySurface");
    assert.equal(labels[2], "only-command (ns)");
    assert.equal(labels[3], "X — x");
    assert.equal(labels[4], "verb-only");
});

test("the label does not repeat a surface name that is the command itself", () => {
    assert.equal(
        surfaceAriaLabel({surface: "validate", command: "validate", namespace: "rule"}),
        "validate (rule)",
    );
});
