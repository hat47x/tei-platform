// VS Code client for the TEI read-only Language Server (E1 of #3788).
//
// This extension is a *transport*: it starts the adapter built from
// tools/reference-lsp-readonly-adapter over stdio and lets VS Code's built-in
// language client talk to it. It adds no diagnostics, no index and no
// interpretation of its own. Whatever the server answers is what the editor
// shows.
//
// It deliberately fixes the Workspace at activation time, because the server
// refuses to widen its read set from a document path.
//
// The pure parts live in command.ts so they can be tested without VS Code.

import * as vscode from "vscode";

import { resolveServerOptions, utf8ByteCharacter } from "./command";
import { applyRenamePlan } from "./applyPlan";

export { applyRenamePlan, resolveServerOptions, utf8ByteCharacter };

const languageId = "tei";

export function activate(context: vscode.ExtensionContext): void {
  const configuration = vscode.workspace.getConfiguration("tei");
  const serverPath = configuration.get<string>("lsp.serverPath", "");
  const workspace = configuration.get<string>("lsp.workspace", "");
  const sourceRoot = configuration.get<string>("lsp.sourceRoot", "");

  const options = resolveServerOptions(serverPath, workspace, sourceRoot);
  if (typeof options === "string") {
    // Report the configuration problem once, and do not start a server that
    // cannot answer. Registering a broken server would surface as empty
    // results, which is indistinguishable from an empty model.
    void vscode.window.showErrorMessage(`TEI: ${options}`);
    return;
  }

  // VS Code does not ship a language client in the base API; the documented
  // ways to reach a language server are the LanguageClient extension package or
  // vscode-languageclient. This reference client is meant to be installed next
  // to `vscode-languageclient`, so the import is resolved at runtime and a
  // missing package is reported as a clear error instead of a stack trace.
  let LanguageClient: any;
  try {
    // eslint-disable-next-line @typescript-eslint/no-var-requires
    ({ LanguageClient } = require("vscode-languageclient/node"));
  } catch (error) {
    void vscode.window.showErrorMessage(
      "TEI: vscode-languageclient is not installed; run `npm install` in this extension",
    );
    return;
  }

  const client = new LanguageClient(
    "teiReadOnlyLsp",
    "TEI read-only language service",
    {
      run: { command: options.command, args: options.args, options: { cwd: options.cwd } },
      debug: { command: options.command, args: options.args, options: { cwd: options.cwd } },
    },
    {
      documentSelector: [{ language: languageId, scheme: "file" }],
      synchronize: {
        // The server reads saved files. Watching the Workspace lets it answer
        // again after an external edit instead of keeping the first answer.
        fileEvents: vscode.workspace.createFileSystemWatcher("**/*.tei"),
      },
    },
  );

  // The IDE-side apply (§5.4.2) needs the raw plan the adapter answers
  // textDocument/rename with. The editor's own rename command turns the plan
  // into nothing applicable (the adapter is read-only), so a caller that has
  // decided to apply a plan asks for the raw plan here, converts it with
  // applyPlan.buildWorkspaceEdit, and hands it to Workspace.applyEdit. The
  // editor's save path is the write authority; the server writes nothing.
  context.subscriptions.push(
    vscode.commands.registerCommand(
      "tei.rename.plan",
      async (uri: vscode.Uri, position: { line: number; character: number }, newName: string) => {
        return client.sendRequest("textDocument/rename", {
          textDocument: { uri: uri.toString() },
          position,
          newName,
        });
      },
    ),
  );

  context.subscriptions.push(client.start());
}

export function deactivate(): void {
  // The client is disposed through context.subscriptions.
}
