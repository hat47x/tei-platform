// Tests for the pure helpers in command.ts.
//
// The rest of the extension is glue: it hands a command line to VS Code's
// language client. These functions are where a mistake would be invisible but
// wrong (starting the server against the wrong directory, or sending a position
// in the wrong unit), so they are extracted and tested without VS Code.

import assert from "node:assert/strict";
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
