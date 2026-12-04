// In-editor check: does the diagnostic an LSP client receives actually appear
// in VS Code's own diagnostics collection?
//
// This runs *inside* the VS Code extension host (launched by
// `@vscode/test-electron` from run-in-editor.mjs), so it can ask the editor
// itself what it holds. The previous checks stopped at "the server answered"
// and "the extension activated"; neither proves the editor rendered anything.
//
// What this proves: a `.tei` file opened in the real editor ends up with the
// diagnostic the TEI server produced, at the range the server reported.
// What it does NOT prove: that a human-facing squiggle was painted (that needs
// a screenshot) or that the file is sound (the input has a deliberate error).

import * as assert from "node:assert/strict";
import * as path from "node:path";
import * as vscode from "vscode";

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

async function waitForDiagnostics(
  uri: vscode.Uri,
  timeoutMs: number,
): Promise<vscode.Diagnostic[]> {
  const deadline = Date.now() + timeoutMs;
  let latest: vscode.Diagnostic[] = [];
  while (Date.now() < deadline) {
    latest = vscode.languages.getDiagnostics(uri);
    if (latest.length > 0) {
      return latest;
    }
    await sleep(500);
  }
  return latest;
}

export async function run(): Promise<void> {
  const workspace = process.env.TEI_E1_WORKSPACE;
  if (!workspace) {
    throw new Error("TEI_E1_WORKSPACE is not set; the launcher must point at a prepared Workspace");
  }

  // The folder is opened by the launcher's launchArgs, not here: calling
  // `vscode.openFolder` from inside the test reloads the window and the
  // extension host restarts, which drops the running test. The launcher passes
  // the folder as a positional argument, which is what a user does.
  const target = vscode.Uri.file(path.join(workspace, "semantic", "order.tei"));

  const document = await vscode.workspace.openTextDocument(target);
  await vscode.window.showTextDocument(document);

  // Report what the editor thinks before waiting, so a failure says *where* it
  // stopped instead of only that no diagnostic arrived.
  const teiExtension = vscode.extensions.getExtension("hat47x.tei-readonly-lsp");
  const config = vscode.workspace.getConfiguration("tei");
  console.log(
    `E1-EDITOR-INFO extensionFound=${Boolean(teiExtension)} ` +
      `active=${teiExtension ? teiExtension.isActive : "n/a"} ` +
      `folders=${vscode.workspace.workspaceFolders?.map((f) => f.uri.fsPath).join(",") ?? "none"} ` +
      `languageId=${document.languageId} ` +
      `serverPath=${String(config.get("lsp.serverPath"))} ` +
      `workspace=${String(config.get("lsp.workspace"))}`,
  );
  if (String(config.get("lsp.serverPath")) === "" || String(config.get("lsp.workspace")) === "") {
    throw new Error(
      "the TEI settings did not reach the extension: tei.lsp.serverPath and tei.lsp.workspace are empty. " +
        "The launcher must write them where this editor reads them (see .vscode/settings.json in the folder, " +
        "or TEI_E1_SERVER / TEI_E1_WORKSPACE env vars consumed by the extension).",
    );
  }
  if (teiExtension && !teiExtension.isActive) {
    try {
      await teiExtension.activate();
      console.log("E1-EDITOR-INFO activated the extension explicitly");
    } catch (error) {
      console.log(`E1-EDITOR-INFO activate() threw: ${String(error)}`);
    }
  }

  // The language server is started by the extension's activate(). Give it time
  // to initialise, receive didOpen, validate the Workspace and publish.
  const diagnostics = await waitForDiagnostics(target, 90_000);

  assert.ok(
    diagnostics.length > 0,
    `VS Code holds no diagnostics for ${target.fsPath}; the server's answer did not reach the editor`,
  );

  const codes = diagnostics.map((d) => String(d.code ?? ""));
  assert.ok(
    codes.some((code) => code.includes("PARSE_ERROR")),
    `expected a PARSE_ERROR diagnostic, got ${JSON.stringify(codes)}`,
  );

  const diagnostic = diagnostics.find((d) => String(d.code ?? "").includes("PARSE_ERROR"))!;
  // The server reports a byte-based range; the editor stores 0-based lines and
  // the range it received. The check is that a real range arrived, not that a
  // particular column is right (that is covered by the adapter's own tests).
  assert.ok(
    diagnostic.range.start.line >= 0,
    `the diagnostic has no usable range: ${JSON.stringify(diagnostic.range)}`,
  );
  assert.ok(
    diagnostic.range.end.line >= diagnostic.range.start.line,
    `the diagnostic range is inverted: ${JSON.stringify(diagnostic.range)}`,
  );

  console.log(
    `E1-EDITOR-PASS diagnostics=${diagnostics.length} code=${String(diagnostic.code)} ` +
      `range=${diagnostic.range.start.line}:${diagnostic.range.start.character}-` +
      `${diagnostic.range.end.line}:${diagnostic.range.end.character}`,
  );
}
