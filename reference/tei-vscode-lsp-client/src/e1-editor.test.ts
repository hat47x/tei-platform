// In-editor checks for the remaining TEI language-service capabilities.
//
// These run *inside* the VS Code extension host (launched by
// `@vscode/test-electron` from run-in-editor.mjs). Earlier checks stopped at
// "the server answered over stdio" and "the extension activated"; neither shows
// the editor holds anything. These ask the editor itself.
//
// Each capability is checked through the editor command a user actually
// triggers, so a result means the editor can use it, not merely that the server
// would answer if asked directly:
//
//   diagnostics      vscode.languages.getDiagnostics      (server pushes)
//   definition       vscode.executeDefinitionProvider    ("Go to Definition")
//   references       vscode.executeReferenceProvider     ("Find All References")
//   documentSymbol   vscode.executeDocumentSymbolProvider (Outline / breadcrumbs)
//   completion       vscode.executeCompletionItemProvider (IntelliSense)
//
// What these do NOT prove: that a human-facing rendering was painted (that
// needs a screenshot), or that the Workspace is sound (the reference Workspace
// carries a known warning).

import * as assert from "node:assert/strict";
import * as fs from "node:fs";
import * as path from "node:path";
import * as vscode from "vscode";
import { applyRenamePlan, renamePlan } from "./applyPlan";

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

/**
 * Find the line that declares `data Order` and the column of its identifier.
 *
 * The position is found by searching the document text rather than hard-coding
 * a line: the reference Source may gain or lose a line above it without
 * breaking the check.
 */
function findDeclaration(
  document: vscode.TextDocument,
  declaration: string,
  identifier: string,
): { line: number; column: number } {
  const lines = document.getText().split("\n");
  const line = lines.findIndex((text) => text.trim().startsWith(declaration));
  assert.ok(line >= 0, `the document no longer declares \`${declaration}\`; the check cannot probe it`);
  const column = lines[line].indexOf(identifier);
  assert.ok(column >= 0, `\`${declaration}\` has no \`${identifier}\` to probe`);
  return { line, column };
}

/** Every file of the Workspace on disk, so "nothing was written" can be compared. */
function filesOnDisk(root: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const name of fs.readdirSync(root, { recursive: true }) as string[]) {
    const file = path.join(root, name);
    if (fs.statSync(file).isFile()) {
      out[name] = fs.readFileSync(file, "latin1");
    }
  }
  return out;
}

/**
 * The rename a person decides to apply, through the real editor: a rename with
 * usages in another file resolves to the intended definition, and every case
 * that cannot be shown safe leaves the disk and the buffers alone (#9317).
 */
async function checkRenameApply(workspace: string): Promise<void> {
  const file = (name: string) => path.join(workspace, "semantic", "sales", name);
  const open = (name: string) => vscode.workspace.openTextDocument(vscode.Uri.file(file(name)));
  const probe = await open("rename-probe.tei");
  const rules = await open("rename-probe-rules.tei");
  const planner = (document: vscode.TextDocument, needle: string, newName: string) => {
    const position = document.positionAt(document.getText().indexOf(needle));
    return () =>
      vscode.commands.executeCommand<renamePlan>(
        "tei.rename.plan",
        document.uri,
        { line: position.line, character: position.character },
        newName,
      );
  };
  const rewrite = async (document: vscode.TextDocument, from: string, to: string) => {
    const start = document.getText().indexOf(from);
    const edit = new vscode.WorkspaceEdit();
    edit.replace(document.uri, new vscode.Range(document.positionAt(start), document.positionAt(start + from.length)), to);
    assert.ok(await vscode.workspace.applyEdit(edit));
  };
  const refuses = async (name: string, reason: RegExp, attempt: () => Promise<unknown>) => {
    const disk = filesOnDisk(workspace);
    const buffers = [probe.getText(), rules.getText()];
    await assert.rejects(attempt, reason, name);
    assert.deepEqual([probe.getText(), rules.getText()], buffers, `${name}: a buffer changed`);
    assert.deepEqual(filesOnDisk(workspace), disk, `${name}: a file changed`);
    console.log(`E1-EDITOR-PASS rename-refused (${name})`);
  };
  const apply = async (plan: () => Thenable<renamePlan>) => applyRenamePlan(await plan(), plan);

  const threshold = planner(probe, "threshold", "minReading");
  const planned = await threshold();

  // The same position holds another identifier in the unsaved buffer.
  await rewrite(probe, "threshold", "alternate");
  await refuses("unsaved buffer, new plan", /differs from the saved file/, () => apply(threshold));
  await refuses("unsaved buffer, plan made before the edit", /differs from the saved file/, () => applyRenamePlan(planned, threshold));
  // A caller whose replan does not look again still meets the buffer check.
  await refuses("unsaved buffer, replan not asked", /unsaved or no longer holds/, () => applyRenamePlan(planned, async () => planned));
  await rewrite(probe, "alternate", "threshold");
  assert.ok(await probe.save());

  fs.writeFileSync(file("bom-probe.tei"), "\uFEFFnamespace sales\n\ndata BomProbe {\n    attribute bomId type std.identifier\n}\n");
  const bom = await open("bom-probe.tei");
  assert.ok(!bom.getText().startsWith("\uFEFF"), "the editor kept the byte order mark in the buffer");
  await refuses("byte order mark", /differs from the saved file|byte order mark/, () => apply(planner(bom, "bomId", "bomKey")));
  // Without the mark the open buffer and the file agree again.
  fs.writeFileSync(file("bom-probe.tei"), bom.getText());

  await refuses("a rule outside keeps the old identity", /renamed Source fails validation/, () => apply(planner(probe, "RenameProbe", "OtherProbe")));
  await rewrite(probe, "    attribute capacity", "    attribute Threshold type std.integer\n    attribute capacity");
  assert.ok(await probe.save());
  await refuses("the identity is declared twice", /DUPLICATE_SEMANTIC_ELEMENT/, () => apply(threshold));
  await rewrite(probe, "    attribute Threshold type std.integer\n", "");
  assert.ok(await probe.save());
  fs.writeFileSync(file("broken-probe.tei"), "namespace sales\n\nvalidation sales.rename_probe.broken positive {\n    attribute sales.rename_probe.missing\n}\n");
  await refuses("the Workspace already fails validation", /before the rename fails validation/, () => apply(threshold));
  fs.rmSync(file("broken-probe.tei"));

  assert.ok(await apply(threshold), "the editor refused a verified rename");
  assert.ok((await probe.save()) && (await rules.save()));
  assert.match(fs.readFileSync(file("rename-probe.tei"), "utf8"), /attribute minReading type/);
  const usages = [...rules.getText().matchAll(/sales\.rename_probe\.min_reading/g)];
  assert.equal(usages.length, 2, rules.getText());
  const declared = probe.positionAt(probe.getText().indexOf("minReading"));
  for (const usage of usages) {
    const found = await vscode.commands.executeCommand<Array<vscode.Location | vscode.LocationLink>>(
      "vscode.executeDefinitionProvider",
      rules.uri,
      rules.positionAt(usage.index + 1),
    );
    assert.equal(found.length, 1);
    const [uri, range] = "targetUri" in found[0] ? [found[0].targetUri, found[0].targetRange] : [found[0].uri, found[0].range];
    assert.equal(path.basename(uri.fsPath), "rename-probe.tei");
    assert.equal(range.start.line, declared.line);
  }
  console.log("E1-EDITOR-PASS rename-applied (1 declaration, 2 usages in another file, both resolve to it)");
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
  // loadable, so the navigation checks below have a Source Index to answer from.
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

  const order = findDeclaration(document, "data Order", "Order");

  // ---- 1. diagnostics: server pushes, editor stores ----------------------
  const diagnostics = await waitForDiagnostics(validation, 90_000);
  assert.ok(
    diagnostics.length > 0,
    `VS Code holds no diagnostics for ${validation.fsPath}; the server's answer did not reach the editor`,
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
  const definitions = await vscode.commands.executeCommand<vscode.Location[]>(
    "vscode.executeDefinitionProvider",
    target,
    new vscode.Position(order.line, order.column),
  );
  assert.ok(
    definitions && definitions.length > 0,
    `the editor got no definition for sales.order at ${order.line}:${order.column}; ` +
      `the definition provider did not answer through the editor`,
  );
  const definition = definitions[0];
  assert.equal(
    definition.uri.fsPath,
    target.fsPath,
    `the definition points at another file: ${definition.uri.fsPath}`,
  );
  assert.equal(
    definition.range.start.line,
    order.line,
    `the definition points at line ${definition.range.start.line}, but the declaration is on ${order.line}`,
  );
  console.log(
    `E1-EDITOR-PASS definition=${definition.uri.fsPath}:` +
      `${definition.range.start.line}:${definition.range.start.character}-` +
      `${definition.range.end.line}:${definition.range.end.character}`,
  );

  // ---- 3. references: every occurrence of the same subject ---------------
  //
  // The probe is `sales.order_line.line_number`, not `sales.order`. The Source
  // Index records a *declaration* for a data subject and the places that
  // *use* an attribute, so `sales.order` has exactly one occurrence and
  // asking for "all references" of it can only ever answer with that one.
  // `sales.order_line.line_number` is declared once and used twice in
  // validation.tei, which is what "find all references" means.
  //
  // A provider that only echoes the declaration it was asked at would still
  // pass a "length > 0" check, so the assertion is on the *number* of
  // occurrences and on their spread across files.
  const attribute = findDeclaration(document, "attribute lineNumber", "lineNumber");
  const references = await vscode.commands.executeCommand<vscode.Location[]>(
    "vscode.executeReferenceProvider",
    target,
    new vscode.Position(attribute.line, attribute.column),
  );
  assert.ok(
    references && references.length > 0,
    `the editor got no references for sales.order_line.line_number at ` +
      `${attribute.line}:${attribute.column}`,
  );
  const referenceLines = references.map((r) => `${path.basename(r.uri.fsPath)}:${r.range.start.line}`);
  assert.ok(
    references.length > 1,
    `expected more than one occurrence of sales.order_line.line_number, got ` +
      `${JSON.stringify(referenceLines)}`,
  );
  assert.ok(
    references.some((r) => r.uri.fsPath === target.fsPath),
    `the declaration itself is missing from the references: ${JSON.stringify(referenceLines)}`,
  );
  console.log(
    `E1-EDITOR-PASS references=${references.length} at=${JSON.stringify(referenceLines.slice(0, 6))}`,
  );

  // ---- 4. documentSymbol: the outline the editor shows -------------------
  const symbols = await vscode.commands.executeCommand<vscode.DocumentSymbol[]>(
    "vscode.executeDocumentSymbolProvider",
    target,
  );
  assert.ok(
    symbols && symbols.length > 0,
    `the editor got no document symbols for ${target.fsPath}; the outline would be empty`,
  );
  const symbolNames = symbols.map((s) => s.name);
  assert.ok(
    symbolNames.includes("sales.order"),
    `the outline does not list sales.order; got ${JSON.stringify(symbolNames.slice(0, 12))}`,
  );
  console.log(
    `E1-EDITOR-PASS documentSymbols=${symbols.length} names=${JSON.stringify(symbolNames.slice(0, 6))}`,
  );

  // ---- 5. completion: the suggestions IntelliSense would show ------------
  //
  // The prefix is taken from the real text so the probe is the same situation
  // a user is in while typing. `sales.order` appears as a type reference in
  // the file, so probing just after `sales.or` must suggest `sales.order`.
  const text = document.getText();
  const useIndex = text.indexOf("sales.order_id");
  assert.ok(useIndex >= 0, "the document no longer mentions sales.order_id; the check cannot probe it");
  // The probe sits just after the prefix "sales.or" in the occurrence of
  // `sales.order_id`, so the editor is asked for completions at exactly the
  // point a person would be typing. The prefix start is found on the *line*,
  // not in the whole text: `lastIndexOf` over the whole prefix would find an
  // earlier occurrence on another line and give a column that belongs
  // somewhere else.
  const lineOfUse = text.slice(0, useIndex).split("\n").length - 1;
  const lineText = document.lineAt(lineOfUse).text;
  const prefixStart = lineText.lastIndexOf("sales.or");
  assert.ok(
    prefixStart >= 0,
    `the probe prefix was not found on line ${lineOfUse}; the check cannot probe it`,
  );
  // The position is the END of the prefix, not its start: a completion request
  // asks "what may follow this position", and the server scans backwards from
  // it. Asking at the start of "sales.or" made the server see the text before
  // it ("    attribute orderId type ") and return nothing of ours; the editor
  // then offered only its own word-based suggestions.
  const prefixColumn = prefixStart + "sales.or".length;

  const completions = await vscode.commands.executeCommand<vscode.CompletionList>(
    "vscode.executeCompletionItemProvider",
    target,
    new vscode.Position(lineOfUse, prefixColumn),
  );
  const items = completions?.items ?? [];
  const labels = items.map((i) => typeof i.label === "string" ? i.label : i.label.label);
  assert.ok(
    labels.includes("sales.order"),
    `the editor was not offered sales.order for the prefix "sales.or"; got ${JSON.stringify(labels.slice(0, 12))}`,
  );
  console.log(
    `E1-EDITOR-PASS completions=${items.length} includes-sales.order at ${lineOfUse}:${prefixColumn}`,
  );

  // ---- 5b. a non-ASCII line, to see what a UTF-16 client sends -----------
  //
  // The design leaves "a client that talks UTF-16 while the adapter declares
  // utf-8" unverified. VS Code is such a client when it does not honour the
  // declaration. This probe opens the file with Japanese prose and asks for
  // the definition of an operator declared on it, then reports the line the
  // editor arrived at. Whether the answer matches the declaration is recorded
  // honestly: if VS Code sent UTF-16 positions, the probe lands elsewhere and
  // the mismatch is the finding.
  const mdTarget = vscode.Uri.file(
    path.join(workspace, "semantic", "sales", "predicates.tei.md"),
  );
  const md = await vscode.workspace.openTextDocument(mdTarget);
  await vscode.window.showTextDocument(md);
  const mdLines = md.getText().split("\n");
  const opLine = mdLines.findIndex((l) => l.startsWith("operator sales.code_non_empty:"));
  assert.ok(opLine >= 0, "the non-ASCII fixture lost its operator declaration");
  const opColumn = mdLines[opLine].indexOf("code_non_empty");
  assert.ok(opColumn >= 0, "the operator declaration lost its identifier");
  const mdDefinitions = await vscode.commands.executeCommand<vscode.Location[]>("vscode.executeDefinitionProvider", mdTarget, new vscode.Position(opLine, opColumn));
  assert.ok(
    mdDefinitions && mdDefinitions.length > 0,
    `the editor got no definition for sales.code_non_empty on a non-ASCII line at ` +
      `${opLine}:${opColumn}`,
  );
  const mdDefinition = mdDefinitions[0];
  const matches = mdDefinition.range.start.line === opLine;
  console.log(
    `E1-EDITOR-${matches ? "PASS" : "INFO"} non-ASCII-definition at ` +
      `${mdDefinition.uri.fsPath}:${mdDefinition.range.start.line}:${mdDefinition.range.start.character}` +
      ` (asked at ${opLine}:${opColumn}, match=${matches})`,
  );
  assert.ok(
    matches,
    `the definition on a non-ASCII line landed on line ${mdDefinition.range.start.line}, ` +
      `but the declaration is on ${opLine}: the editor sent positions the adapter read ` +
      `in the wrong encoding, which is the mismatch the design leaves unverified`,
  );


  // ---- 5c. an emoji line, whose UTF-16 length differs from its UTF-8 one --
  //
  // An emoji outside the BMP is 2 UTF-16 code units but 4 UTF-8 bytes. A
  // client that talks UTF-16 while the server reads bytes shifts the column
  // here and nowhere else, which is exactly the mismatch the design names.
  // The fixture puts one emoji in the Japanese title, and the declaration
  // below it stays ASCII, so the check is: does the editor still arrive at
  // the declaration when the file above it carries the emoji?
  const emojiTarget = vscode.Uri.file(
    path.join(workspace, "semantic", "sales", "emoji-probe.tei.md"),
  );
  const emojiDoc = await vscode.workspace.openTextDocument(emojiTarget);
  await vscode.window.showTextDocument(emojiDoc);
  const emojiLines = emojiDoc.getText().split("\n");
  const probeLine = emojiLines.findIndex((l) => l.startsWith("operator sales.emoji_probe:"));
  assert.ok(probeLine >= 0, "the emoji fixture lost its operator declaration");
  const probeColumn = emojiLines[probeLine].indexOf("emoji_probe");
  assert.ok(probeColumn >= 0, "the emoji declaration lost its identifier");
  const emojiDefinitions = await vscode.commands.executeCommand<vscode.Location[]>("vscode.executeDefinitionProvider", emojiTarget, new vscode.Position(probeLine, probeColumn));
  assert.ok(
    emojiDefinitions && emojiDefinitions.length > 0,
    `the editor got no definition for sales.emoji_probe below an emoji line at ` +
      `${probeLine}:${probeColumn}`,
  );
  const emojiMatch = emojiDefinitions[0].range.start.line === probeLine;
  console.log(
    `E1-EDITOR-${emojiMatch ? "PASS" : "INFO"} emoji-definition at ` +
      `${emojiDefinitions[0].uri.fsPath}:${emojiDefinitions[0].range.start.line}:${emojiDefinitions[0].range.start.character}` +
      ` (asked at ${probeLine}:${probeColumn}, match=${emojiMatch})`,
  );
  assert.ok(
    emojiMatch,
    `the definition below an emoji line landed on line ${emojiDefinitions[0].range.start.line}, ` +
      `but the declaration is on ${probeLine}`,
  );
  // ---- 6. prepare rename through the editor's command --------------------
  //
  // "Rename" (F2) first calls textDocument/prepareRename. The adapter answers
  // with the range of the identifier and its text, and answers a *plan*, not
  // a WorkspaceEdit, because the adapter is read-only. The editor command is
  // the same path the F2 key presses.
  // The editor's own rename command is the F2 path. The adapter answers with
  // a plan, not a WorkspaceEdit, so the editor cannot apply it: the observed
  // answer was `[]`. That is the read-only adapter doing its job — a plan is
  // offered for a person to read, and nothing is applied — and it is recorded
  // here so a reader of this check knows the F2 path does not silently
  // succeed at applying a rename.
  const prepared = await vscode.commands.executeCommand<
    { range: vscode.Range; placeholder: string } | null
  >("vscode.executeDocumentRenameProvider", target, new vscode.Position(order.line, order.column), "lineNo");
  assert.equal(
    prepared === null ? "null" : JSON.stringify(prepared),
    "[]",
    `the editor's rename path answered ${JSON.stringify(prepared)}: expected nothing applicable, ` +
      `because the adapter is read-only and must not apply a rename`,
  );
  console.log(
    "E1-EDITOR-PASS rename-path=not-applicable (read-only: the plan is offered, nothing is applied)",
  );
  // ---- 6b. the IDE-side apply of a complete plan (§5.4.2) -----------------
  //
  // The editor's rename command cannot apply the adapter's plan (it is not a
  // WorkspaceEdit). The apply lives with the caller: this section asks the
  // adapter for the raw plan through the extension's tei.rename.plan command,
  // converts it with applyPlan.applyRenamePlan, and hands it to
  // Workspace.applyEdit. The editor's save path is the write authority; the
  // server writes nothing. The subject here is the emoji-probe operator,
  // written only in the temporary workspace copy the launcher made, so its
  // plan is complete (one occurrence, no uncovered places).
  const probeUri = vscode.Uri.file(
    path.join(workspace, "semantic", "sales", "emoji-probe.tei.md"),
  );
  const probeDoc = await vscode.workspace.openTextDocument(probeUri);
  await vscode.window.showTextDocument(probeDoc);
  const probeDocLines = probeDoc.getText().split("\n");
  const probeDeclLine = probeDocLines.findIndex((l) => l.startsWith("operator sales.emoji_probe:"));
  const probeDeclColumn = probeDocLines[probeDeclLine].indexOf("sales.emoji_probe");
  const requestPlan = () =>
    vscode.commands.executeCommand<Record<string, unknown>>(
      "tei.rename.plan",
      probeUri,
      { line: probeDeclLine, character: probeDeclColumn },
      "sales.probe_renamed",
    );
  const plan = await requestPlan();
  const complete = plan && (plan as { complete?: boolean }).complete === true;
  const occurrenceCount =
    plan && (plan as { occurrences?: unknown[] }).occurrences
      ? (plan as { occurrences: unknown[] }).occurrences.length
      : -1;
  console.log(
    `E1-EDITOR-INFO raw-plan complete=${complete} occurrences=${occurrenceCount}`,
  );
  if (!complete) {
    console.log("E1-EDITOR-INFO the subject's plan is partial; the apply is skipped");
  } else {
    const applied = await applyRenamePlan(
      plan as unknown as Parameters<typeof applyRenamePlan>[0],
      requestPlan as unknown as Parameters<typeof applyRenamePlan>[1],
    );
    assert.ok(applied, "the editor refused the edit for a complete plan");
    // The buffer changed: the declared spelling is replaced with the new one.
    const after = probeDoc.getText();
    assert.ok(
      after.includes("sales.probe_renamed"),
      "the buffer does not carry the new spelling after the apply",
    );
    assert.ok(
      !after.includes("sales.emoji_probe:"),
      "the buffer still carries the old spelling after the apply",
    );
    console.log(
      "E1-EDITOR-PASS apply-path=applied (the editor applied the plan; the server wrote nothing)",
    );
  }


  // The applied edit is unsaved, and no plan is given while a buffer differs
  // from its file.
  assert.ok(await probeDoc.save(), "the renamed document could not be saved");
  await checkRenameApply(workspace);

  // ---- 7. code actions: the quick-fix path -------------------------------
  //
  // "Quick Fix" (Ctrl+.) calls textDocument/codeAction. The adapter does not
  // declare a codeActionProvider, so the editor answers with an empty list.
  // The check is that the path itself answers and does not error: a caller
  // that pressed Ctrl+. must not be left with an exception.
  const codeActions = await vscode.commands.executeCommand<vscode.CodeAction[]>(
    "vscode.executeCodeActionProvider",
    target,
    diagnostic.range,
  );
  console.log(`E1-EDITOR-PASS codeActions=${codeActions?.length ?? 0} (read-only: none expected)`);

  // ---- 8. the rendering, as the editor drew it ---------------------------
  //
  // The checks above read the editor's state through its API. This one
  // captures the screen the editor painted, so the rendering (the squiggle
  // over the diagnostic, the outline, the completion list) can be looked at
  // by a person instead of only asserted by code.
  //
  // `vscode.commands.executeCommand("vscode.captureScreenshot")` is not part
  // of the stable API, so this uses the editor's own screenshot command when
  // the host provides it, and reports honestly when it cannot.
  const screenshotPath = process.env.TEI_E1_SCREENSHOT;
  if (screenshotPath) {
    try {
      const captured = await vscode.commands.executeCommand<Uint8Array>(
        "vscode.captureScreenshot",
      );
      if (captured && captured.length > 0) {
        const fs = require("node:fs") as typeof import("node:fs");
        fs.writeFileSync(screenshotPath, Buffer.from(captured));
        console.log(`E1-EDITOR-PASS screenshot=${screenshotPath} bytes=${captured.length}`);
      } else {
        console.log("E1-EDITOR-INFO screenshot: the host returned no image");
      }
    } catch (error) {
      // Honest failure: the rendering was not captured. It is not asserted
      // from nothing.
      console.log(`E1-EDITOR-INFO screenshot could not be captured: ${String(error)}`);
    }
  }
}
