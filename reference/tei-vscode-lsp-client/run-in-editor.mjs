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
  // Use the repository's own reference Workspace rather than a synthetic
  // fixture. Two reasons, both found by trying the synthetic one first:
  //
  //   - A Workspace with a *parse error* has no Source Index, so the server
  //     cannot answer `textDocument/definition` at all. The diagnostics and
  //     the navigation both need the same Workspace to be loadable.
  //   - The reference Workspace carries a real warning
  //     (RULE_PHYSICAL_ENFORCEMENT_UNDECLARED on semantic/sales/validation.tei),
  //     so the diagnostics check does not pass on a clean Workspace.
  //
  // The reference Workspace is read-only here; nothing is written to it. The
  // editor opens a *copy* under the temp dir, not the tracked tree: a file
  // added to the tracked reference Workspace would change the model revision
  // that `tools/reference-first-web-target` pins as its acceptance baseline,
  // and every session that touches reference/workspace pays for it.
  const workspace = path.join(tmp, "workspace");
  fs.cpSync(path.join(repoRoot, "reference", "workspace"), workspace, { recursive: true });
  fs.writeFileSync(
    path.join(workspace, "semantic", "sales", "emoji-probe.tei.md"),
    [
      "# 絵文字の位置の確かめ\ud83d\ude00",
      "",
      "```tei",
      "namespace sales",
      "",
      "operator sales.emoji_probe:",
      "  takes value: text",
      "```",
      "",
    ].join("\n"),
  );

  // A renameable subject with usages in another file, for the apply check.
  fs.writeFileSync(
    path.join(workspace, "semantic", "sales", "rename-probe.tei"),
    "namespace sales\n\ndata RenameProbe {\n    attribute probeId type std.identifier\n    attribute threshold type std.integer\n    attribute capacity type std.integer\n}\n",
  );
  fs.writeFileSync(
    path.join(workspace, "semantic", "sales", "rename-probe-rules.tei"),
    "namespace sales\n\nvalidation sales.rename_probe.first_ok positive {\n    attribute sales.rename_probe.threshold\n}\n\nvalidation sales.rename_probe.second_ok positive {\n    attribute sales.rename_probe.threshold\n}\n",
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


  // The settings must live in a folder the editor opens, but that folder must
  // NOT be the reference Workspace itself: writing .vscode/settings.json into
  // the repository would modify a tracked area. So the editor opens a small
  // scratch folder, and the TEI Workspace it points the server at is the
  // reference one. The document under test is opened by absolute path.
  const openedFolder = path.join(tmp, "editor");
  fs.mkdirSync(path.join(openedFolder, ".vscode"), { recursive: true });
  fs.writeFileSync(
    path.join(openedFolder, ".vscode", "settings.json"),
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
  // Where the in-editor test writes the captured screen, so the rendering can
  // be looked at by a person.
  process.env.TEI_E1_SCREENSHOT = path.join(tmp, "render.png");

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
      launchArgs: [openedFolder],
    });
    console.log(
      "E1-EDITOR-PASS: the editor holds the diagnostic the TEI server published," +
        " and navigation, references, the outline and completion all work through the editor",
    );
    process.exit(0);
  } catch (error) {
    console.error("E1-EDITOR-FAIL:", error && error.message ? error.message : error);
    process.exit(1);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

main();
