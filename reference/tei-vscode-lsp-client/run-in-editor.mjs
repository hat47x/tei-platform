// Launcher for the in-editor check: starts a real VS Code with the extension
// under test, against a prepared Workspace, and runs src/e1-editor.test.ts
// inside that editor's extension host.
//
// The evidence lives in the exit status and the printed line: the test asks
// `vscode.languages.getDiagnostics` what the editor actually holds. A failure
// here means the editor did not end up with the server's diagnostic, which is
// the thing E1 was missing.

"use strict";

import path from "node:path";
import fs from "node:fs";
import os from "node:os";
import cp from "node:child_process";
import { runTests } from "@vscode/test-electron";

// ELECTRON_RUN_AS_NODE forces any Electron binary to behave as plain Node, so
// VS Code rejects every Chromium flag ("bad option: --no-sandbox") and the
// extension host never starts. Some agent harnesses export it; a real editor
// launch must not inherit it. This is the one environment fix the check needs.
delete process.env.ELECTRON_RUN_AS_NODE;

async function main() {
  const extensionRoot = import.meta.dirname;
  const repoRoot = path.resolve(extensionRoot, "..", "..");

  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "tei-e1-editor-"));
  const workspace = path.join(tmp, "ws");
  fs.mkdirSync(path.join(workspace, "semantic"), { recursive: true });
  fs.writeFileSync(
    path.join(workspace, "tei.workspace.yaml"),
    "workspace: e1_editor\nformatVersion: 1\nsources:\n  - semantic\n",
  );
  // A declaration the parser rejects, so "no diagnostic" cannot pass by accident.
  fs.writeFileSync(
    path.join(workspace, "semantic", "order.tei"),
    [
      "namespace sales",
      "",
      "data Order {",
      "    attribute orderId type std.identifier",
      "}",
      "relation OrderLines {",
      "    from OrderLine",
      "}",
      "",
    ].join("\n"),
  );

  // Build the server so the extension is configured with a real binary and
  // does not depend on `go run` resolving from inside the editor.
  const serverPath = path.join(tmp, process.platform === "win32" ? "tei-lsp.exe" : "tei-lsp");
  const build = cp.spawnSync("go", ["build", "-o", serverPath, "./tools/reference-lsp-readonly-adapter"], {
    cwd: repoRoot,
    stdio: "inherit",
  });
  if (build.status !== 0) {
    console.error("could not build the TEI language server");
    process.exit(1);
  }

  const userDataDir = path.join(tmp, "user-data");
  fs.mkdirSync(path.join(userDataDir, "User"), { recursive: true });

  // `@vscode/test-electron` runs the editor with ITS OWN user-data directory,
  // so a settings.json written to <tmp>/user-data/User is never read (observed:
  // the extension saw empty tei.lsp.serverPath). Workspace settings inside the
  // opened folder are read, so they are written there.
  fs.mkdirSync(path.join(workspace, ".vscode"), { recursive: true });
  fs.writeFileSync(
    path.join(workspace, ".vscode", "settings.json"),
    JSON.stringify(
      {
        "tei.lsp.serverPath": serverPath,
        "tei.lsp.workspace": workspace,
      },
      null,
      2,
    ),
  );

  process.env.TEI_E1_WORKSPACE = workspace;

  try {
    await runTests({
      version: "1.91.0",
      extensionDevelopmentPath: extensionRoot,
      extensionTestsPath: path.join(extensionRoot, "out", "e1-editor.test.js"),
      // No positional folder argument. Passing one made the extension host try
      // to require the folder as its entry module ("Cannot find module
      // ...\\ws"). Nothing here needs a workspace window: the test opens the
      // document by URI, and the server reads the fixed Workspace from
      // `tei.lsp.workspace`, so the editor's notion of "open folder" is
      // irrelevant to what is being checked.
      launchArgs: [workspace],
    });
    console.log("E1-EDITOR-PASS: the editor holds the diagnostic the TEI server published");
    process.exit(0);
  } catch (error) {
    console.error("E1-EDITOR-FAIL:", error && error.message ? error.message : error);
    process.exit(1);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

main();
