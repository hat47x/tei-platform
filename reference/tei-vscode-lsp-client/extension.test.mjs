// Tests for the pure helpers in command.ts.
//
// The rest of the extension is glue: it hands a command line to VS Code's
// language client. These functions are where a mistake would be invisible but
// wrong (starting the server against the wrong directory, or sending a position
// in the wrong unit), so they are extracted and tested without VS Code.

import assert from "node:assert/strict";
import Module from "node:module";
import { test } from "node:test";

import { replacementFor, resolveServerOptions, utf8ByteCharacter } from "./out/command.js";

test("an empty workspace is a configuration error, not a default", () => {
  const result = resolveServerOptions("/bin/tei-lsp", "", "/repo");
  assert.equal(typeof result, "string");
  assert.match(result, /tei\.lsp\.workspace/);
});

test("a whitespace-only workspace is also refused", () => {
  assert.equal(typeof resolveServerOptions("/bin/tei-lsp", "   ", "/repo"), "string");
});

test("without a server or a source root there is nothing to start", () => {
  const result = resolveServerOptions("", "/ws", "");
  assert.equal(typeof result, "string");
  assert.match(result, /serverPath|sourceRoot/);
});

test("an explicit serverPath is used directly with the workspace fixed", () => {
  assert.deepEqual(resolveServerOptions("/bin/tei-lsp", "/ws", ""), {
    command: "/bin/tei-lsp",
    args: ["-workspace", "/ws"],
    cwd: "/ws",
  });
});

test("the go run fallback uses the source root as cwd, never the workspace", () => {
  // `go run ./tools/...` resolves the package against the working directory.
  // Using the Workspace as cwd made the command fail to start at all, which the
  // real-editor check caught. This test pins the corrected shape.
  const result = resolveServerOptions("", "/ws", "/repo");
  assert.deepEqual(result, {
    command: "go",
    args: ["run", "./tools/reference-lsp-readonly-adapter", "-workspace", "/ws"],
    cwd: "/repo",
  });
  assert.notEqual(result.cwd, "/ws");
});

test("the server is always given exactly one -workspace argument", () => {
  for (const [serverPath, sourceRoot] of [["/bin/tei-lsp", ""], ["", "/repo"]]) {
    const result = resolveServerOptions(serverPath, "/ws", sourceRoot);
    assert.equal(typeof result, "object");
    const args = result.args;
    const index = args.indexOf("-workspace");
    assert.ok(index >= 0, `-workspace missing for serverPath=${serverPath}`);
    assert.equal(args[index + 1], "/ws");
    assert.equal(args.filter((a) => a === "-workspace").length, 1);
  }
});

test("ASCII positions are their byte offsets", () => {
  assert.equal(utf8ByteCharacter("abc", 0), 0);
  assert.equal(utf8ByteCharacter("abc", 2), 2);
  assert.equal(utf8ByteCharacter("abc", 3), 3);
});

test("a multi-byte character counts as its UTF-8 byte length", () => {
  // "あ" is 3 bytes in UTF-8 and 1 UTF-16 unit.
  assert.equal(utf8ByteCharacter("あいう", 0), 0);
  assert.equal(utf8ByteCharacter("あいう", 1), 3);
  assert.equal(utf8ByteCharacter("あいう", 2), 6);
});

test("an emoji outside the BMP counts as 4 bytes and 2 UTF-16 units", () => {
  const line = "x😀y";
  assert.equal(utf8ByteCharacter(line, 1), 1);
  assert.equal(utf8ByteCharacter(line, 3), 5);
  assert.equal(utf8ByteCharacter(line, 4), 6);
});

test("an offset past the end clamps to the whole line", () => {
  assert.equal(utf8ByteCharacter("あ", 99), 3);
});

test("each place of a rename takes its own replacement, never a guess", () => {
  const uri = "file:///ws/a.tei";
  assert.equal(replacementFor({ uri, replacement: "orderedQty" }), "orderedQty");
  assert.equal(replacementFor({ uri, replacement: "sales.order.ordered_qty" }), "sales.order.ordered_qty");
  assert.throws(() => replacementFor({ uri }), /no replacement/);
  assert.throws(() => replacementFor({ uri, replacement: "" }), /no replacement/);
});

// applyPlan.ts imports `vscode`, which exists only inside the editor. This stub
// has just the calls it makes, over in-memory documents.
const documents = new Map();
const vscodeStub = {
  Uri: { parse: (value) => value },
  Range: class { constructor(...at) { this.at = at; } },
  WorkspaceEdit: class { edits = []; replace(...edit) { this.edits.push(edit); } },
  workspace: {
    openTextDocument: async (uri) => documents.get(uri),
    applyEdit: async (edit) => { vscodeStub.applied.push(edit.edits); return true; },
  },
  applied: [],
};
const load = Module._load;
Module._load = (request, ...rest) => (request === "vscode" ? vscodeStub : load(request, ...rest));
const { applyRenamePlan } = Module.createRequire(import.meta.url)("./out/applyPlan.js");

function renameFixture({ text = "quantity", isDirty = false, ...overrides } = {}) {
  const uri = "file:///ws/a.tei";
  documents.set(uri, { isDirty, getText: ({ at }) => text.slice(at[1], at[3]) });
  vscodeStub.applied = [];
  return {
    subject: { kind: "semantic-attribute", id: "s.o.quantity" }, from: "quantity", declared: "quantity",
    to: "amount", complete: true, applicable: true, authorityLimits: [],
    occurrences: [{ uri, range: { start: { line: 0, character: 0 }, end: { line: 0, character: 8 } },
      text: "quantity", role: "definition", replacement: "amount" }],
    ...overrides,
  };
}

test("a verified plan that still holds is handed to the editor", async () => {
  const plan = renameFixture();
  assert.equal(await applyRenamePlan(plan, async () => structuredClone(plan)), true);
  assert.equal(vscodeStub.applied.length, 1);
  assert.equal(vscodeStub.applied[0][0][2], "amount");
});

test("nothing is written when the plan is not verified, stale, or meets another buffer", async () => {
  const cases = {
    partial: [{ complete: false }],
    "refused by the server": [{ applicable: false, refusal: "verification_failed" }],
    "a server that does not verify": [{ applicable: undefined }],
    "the server now answers another plan": [{}, (plan) => ({ ...plan, occurrences: [...plan.occurrences, ...plan.occurrences] })],
    "the server now refuses": [{}, () => { throw new Error("differs from the saved file"); }],
    "unsaved buffer": [{ isDirty: true }],
    "another text at the place": [{ text: "alternate" }],
  };
  for (const [name, [overrides, again = (plan) => plan]] of Object.entries(cases)) {
    const plan = renameFixture(overrides);
    await assert.rejects(applyRenamePlan(plan, async () => again(plan)), undefined, name);
    assert.equal(vscodeStub.applied.length, 0, name);
  }
});
