// In-editor checks: does what the TEI language server answers actually reach
// the editor's own state?
//
// These run *inside* the VS Code extension host (launched by
// `@vscode/test-electron` from run-in-editor.mjs). Earlier checks stopped at
// "the server answered over stdio" and "the extension activated"; neither shows
// the editor holds anything. These ask the editor itself.
//
// Two capabilities are checked, because they exercise different paths:
//   - diagnostics: the server pushes them, the editor stores them;
//   - definition:  the editor asks the server, and must get a real location back.
//
// What these do NOT prove: that a human-facing rendering was painted (that
// needs a screenshot), or that the Workspace is sound (the input has a
// deliberate parse error).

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
  // extension host restarts, which drops the running test.
  const target = vscode.Uri.file(path.join(workspace, "semantic", "sales", "order.tei"));
  const validation = vscode.Uri.file(path.join(workspace, "semantic", "sales", "validation.tei"));

  const document = await vscode.workspace.openTextDocument(target);
  await vscode.window.showTextDocument(document);
  // Opening the validation file is what makes the server publish the warning
  // about the undeclared physical unique constraint. The Workspace stays
  // loadable, so the definition check below has a Source Index to answer from.
  await vscode.workspace.openTextDocument(validation);

  // Report what the editor thinks before waiting, so a failure says *where* it
  // stopped instead of only that nothing arrived.
  const teiExtension = vscode.extensions.getExtension("hat47x.tei-readonly-lsp");
  const config = vscode.workspace.getConfiguration("tei");
  console.log(
    `E1-EDITOR-INFO extensionFound=${Boolean(teiExtension)} ` +
      `active=${teiExtension ? teiExtension.isActive : "n/a"} ` +
      `folders=${vscode.workspace.workspaceFolders?.map((f) => f.uri.fsPath).join(",") ?? "none"} ` +
      `languageId=${document.languageId} ` +
      `serverPath=${String(config.get("lsp.serverPath"))}`,
  );
  if (String(config.get("lsp.serverPath")) === "" || String(config.get("lsp.workspace")) === "") {
    throw new Error(
      "the TEI settings did not reach the extension: tei.lsp.serverPath and tei.lsp.workspace are empty. " +
        "The launcher must write them where this editor reads them (.vscode/settings.json in the opened folder).",
    );
  }
  if (teiExtension && !teiExtension.isActive) {
    await teiExtension.activate();
    console.log("E1-EDITOR-INFO activated the extension explicitly");
  }

  // ---- 1. diagnostics: server pushes, editor stores ----------------------
  const diagnostics = await waitForDiagnostics(validation, 90_000);
  assert.ok(
    diagnostics.length > 0,
    `VS Code holds no diagnostics for ${target.fsPath}; the server's answer did not reach the editor`,
  );
  const codes = diagnostics.map((d) => String(d.code ?? ""));
  assert.ok(
    codes.some((code) => code.includes("RULE_PHYSICAL_ENFORCEMENT_UNDECLARED")),
    `expected the undeclared physical enforcement warning, got ${JSON.stringify(codes)}`,
  );
  const diagnostic = diagnostics.find(
    (d) => String(d.code ?? "").includes("RULE_PHYSICAL_ENFORCEMENT_UNDECLARED"),
  )!;
  assert.ok(
    diagnostic.range.end.line >= diagnostic.range.start.line,
    `the diagnostic range is inverted: ${JSON.stringify(diagnostic.range)}`,
  );
  console.log(
    `E1-EDITOR-PASS diagnostics=${diagnostics.length} code=${String(diagnostic.code)} ` +
      `range=${diagnostic.range.start.line}:${diagnostic.range.start.character}-` +
      `${diagnostic.range.end.line}:${diagnostic.range.end.character}`,
  );

  // ---- 2. definition: editor asks, server must answer with a location ----
  //
  // This is the navigation half. `vscode.executeDefinitionProvider` goes
  // through the same language client the user's "Go to Definition" uses, so a
  // result here means the editor can navigate, not merely that the server
  // would answer if asked directly.
  //
  // The probe position is the `sales.order` declaration in order.tei, found by
  // searching the document for its text rather than hard-coding a line: the
  // fixture may gain or lose a line above it without breaking the check.
  const orderLine = document
    .getText()
    .split("\n")
    .findIndex((line) => line.trim().startsWith("data Order"));
  assert.ok(orderLine >= 0, "the fixture no longer declares `data Order`; the check cannot probe it");
  const orderColumn = document.lineAt(orderLine).text.indexOf("Order");
  assert.ok(orderColumn >= 0, "`data Order` has no identifier to probe");

  const definitions = await vscode.commands.executeCommand<vscode.Location[]>(
    "vscode.executeDefinitionProvider",
    target,
    new vscode.Position(orderLine, orderColumn),
  );
  assert.ok(
    definitions && definitions.length > 0,
    `the editor got no definition for sales.order at ${orderLine}:${orderColumn}; ` +
      `the definition provider did not answer through the editor`,
  );
  const definition = definitions[0];
  assert.equal(
    definition.uri.fsPath,
    target.fsPath,
    `the definition points at another file: ${definition.uri.fsPath}`,
  );
  // `sales.order` is declared by `data Order`, so the location must cover the
  // identifier on that same line, not an unrelated place in the file.
  assert.equal(
    definition.range.start.line,
    orderLine,
    `the definition points at line ${definition.range.start.line}, but the declaration is on ${orderLine}`,
  );
  console.log(
    `E1-EDITOR-PASS definition=${definition.uri.fsPath}:` +
      `${definition.range.start.line}:${definition.range.start.character}-` +
      `${definition.range.end.line}:${definition.range.end.character}`,
  );
}
