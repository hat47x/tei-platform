// Pure helpers for the TEI read-only LSP client (E1 of #3788).
//
// These are separated from extension.ts on purpose: extension.ts imports the
// `vscode` module, which only exists inside the editor process, so nothing in it
// can be tested with plain `node --test`. Everything here is a pure function of
// its arguments and is tested by extension.test.mjs.
//
// No function here starts a process, reads a file, or knows about VS Code.

export interface ServerOptions {
  command: string;
  args: string[];
  cwd: string;
}

/**
 * Resolve how to start the server.
 *
 * Three shapes, in order of preference:
 *
 *  1. `serverPath` set: run that binary. This is the only shape that needs no
 *     Go toolchain at runtime and is what a user should configure.
 *  2. `serverPath` empty and `sourceRoot` set: build-and-run from a repository
 *     checkout. `go run ./tools/reference-lsp-readonly-adapter` resolves the
 *     package against the *working directory*, so the cwd must be the
 *     repository root, not the Workspace. Passing the Workspace as cwd made
 *     the command fail to start at all; the E1 check caught that.
 *  3. Neither: a configuration error.
 *
 * An empty Workspace is always a configuration error. The server would have
 * nothing to read and every request would answer empty, which looks like "the
 * model is empty" rather than "you did not configure it".
 */
export function resolveServerOptions(
  serverPath: string,
  workspace: string,
  sourceRoot: string,
): ServerOptions | string {
  if (workspace.trim() === "") {
    return "tei.lsp.workspace is not set: the server needs a TEI Workspace to read";
  }
  if (serverPath.trim() !== "") {
    return {
      command: serverPath,
      args: ["-workspace", workspace],
      cwd: sourceRoot.trim() === "" ? workspace : sourceRoot,
    };
  }
  if (sourceRoot.trim() === "") {
    return "tei.lsp.serverPath or tei.lsp.sourceRoot must be set: neither names a server to start";
  }
  return {
    command: "go",
    args: ["run", "./tools/reference-lsp-readonly-adapter", "-workspace", workspace],
    // go run resolves the package path against the cwd, so this must be the
    // repository checkout, never the Workspace.
    cwd: sourceRoot,
  };
}

/**
 * The bytes to write at one place of a rename plan. It differs per place: a
 * usage keeps its qualifier, so the plan's `to` must never be written instead.
 */
export function replacementFor(occurrence: { uri: string; replacement?: string }): string {
  if (!occurrence.replacement) {
    throw new Error(`the rename plan has no replacement for a place in ${occurrence.uri}`);
  }
  return occurrence.replacement;
}

/**
 * Convert a VS Code document position to the server's byte-based position.
 *
 * The server declares `positionEncoding: "utf-8"`, so a conforming client sends
 * byte offsets while VS Code reports UTF-16 code units. This conversion is
 * written down and tested rather than assumed, because getting it wrong is
 * invisible on ASCII lines and wrong on every other line.
 */
export function utf8ByteCharacter(lineText: string, codeUnitOffset: number): number {
  const prefix = lineText.slice(0, codeUnitOffset);
  return Buffer.byteLength(prefix, "utf8");
}
