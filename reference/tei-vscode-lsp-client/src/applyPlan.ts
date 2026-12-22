// The IDE-side apply of a rename plan (§5.4.2 of #3788).
//
// The adapter answers textDocument/rename with a *plan* — the places that
// would have to change — and never a WorkspaceEdit, because applying a rename
// is the acceptance the plan says is still needed. The editor is where the
// write authority lives: the caller that decides to apply a plan builds the
// edit here and hands it to VS Code's Workspace.applyEdit, whose save path
// goes through the existing review and acceptance machinery. The server
// writes nothing; the plan-to-edit conversion is the caller's decision.
//
// The plan's own guard is kept: a partial plan (Complete false) is refused.
// Applying a partial plan would leave the uncovered places behind, and the
// Source would name the subject two ways — the failure the plan refuses to
// risk. The same guard lives in the adapter's planToWorkspaceEdit; keeping it
// here means a caller cannot route around it.

import * as vscode from "vscode";

import { replacementFor } from "./command";

// renamePlan is the shape the adapter answers textDocument/rename with.
// The occurrence ranges are computed from the same bytes the plan was
// computed from, so an edit built from them replaces exactly the bytes the
// plan means.
export interface renamePlan {
  subject: { kind: string; id: string };
  from: string;
  declared: string;
  to: string;
  complete: boolean;
  occurrences: Array<{
    uri: string;
    range: {
      start: { line: number; character: number };
      end: { line: number; character: number };
    };
    text: string;
    role: string;
    replacement?: string;
  }>;
  uncovered?: Array<{ uri: string }>;
  authorityLimits: string[];
}

// buildWorkspaceEdit converts a complete plan into a WorkspaceEdit. The
// conversion is mechanical: one edit per occurrence, replacing exactly the
// bytes the plan recorded (occurrence.text) with that occurrence's own
// replacement, at the range the plan carries. The ranges mean the plan's bytes;
// a caller that applies them against a buffer whose bytes differ would
// rewrite the wrong span, so the caller re-plans instead of forcing it.
export function buildWorkspaceEdit(plan: renamePlan): vscode.WorkspaceEdit {
  if (!plan.complete) {
    throw new Error(
      `the rename plan is partial: ${plan.uncovered?.length ?? 0} place(s) the index does not list would keep the old name`,
    );
  }
  const edit = new vscode.WorkspaceEdit();
  for (const occurrence of plan.occurrences) {
    const uri = vscode.Uri.parse(occurrence.uri);
    const range = new vscode.Range(
      occurrence.range.start.line,
      occurrence.range.start.character,
      occurrence.range.end.line,
      occurrence.range.end.character,
    );
    edit.replace(uri, range, replacementFor(occurrence));
  }
  return edit;
}

// applyRenamePlan decides to apply a plan: it converts it and hands the edit
// to VS Code, which applies it to the editor's buffers. The answer says
// whether the editor applied it — an editor can refuse (a file was changed
// since the plan, a buffer could not be saved), and the refusal is the
// caller's to handle, not something to hide.
export async function applyRenamePlan(plan: renamePlan): Promise<boolean> {
  const workspaceEdit = buildWorkspaceEdit(plan);
  return vscode.workspace.applyEdit(workspaceEdit);
}
