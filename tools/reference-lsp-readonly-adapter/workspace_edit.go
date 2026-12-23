package main

import (
	"fmt"
	"sort"

	"tei/internal/sourceedit"
)

// workspaceEditResult is the WorkspaceEdit this adapter can offer an editor:
// every planned occurrence, as a per-file set of precise text edits. The
// shape follows LSP 3.17's WorkspaceEdit with documentChanges, because that
// is the shape an editor already knows how to apply.
//
// This type is NOT sent anywhere by itself. Converting a plan into this shape
// is the first step of §5.4.2; who asks the editor to apply it, and when, is
// the caller's decision.
type workspaceEditResult struct {
	// DocumentChanges are the per-file edits, ordered by URI so the answer
	// does not depend on the plan's internal order.
	DocumentChanges []textDocumentEdit `json:"documentChanges"`
}

// textDocumentEdit is one file's edits, in LSP's shape: the file's URI and
// the edits, each replacing exactly the bytes the plan recorded with that
// occurrence's replacement.
type textDocumentEdit struct {
	TextDocument optionalVersionedTextDocumentIdentifier `json:"textDocument"`
	Edits        []textEdit                              `json:"edits"`
}

// optionalVersionedTextDocumentIdentifier names a document. The version is
// omitted: this adapter does not hold editor buffer versions, and an editor
// that checks versions would refuse an edit whose version it cannot confirm.
// The design's guard is elsewhere — the plan is computed from one read of the
// bytes, and the same read feeds the ranges.
type optionalVersionedTextDocumentIdentifier struct {
	URI string `json:"uri"`
}

// textEdit is one replacement, in LSP's shape.
type textEdit struct {
	Range struct {
		Start lspPosition `json:"start"`
		End   lspPosition `json:"end"`
	} `json:"range"`
	NewText string `json:"newText"`
}

// planToWorkspaceEdit converts a complete rename plan into the editor's shape.
//
// The conversion is mechanical: every planned occurrence becomes one edit
// that replaces exactly the bytes the plan recorded (the plan's Text) with
// that occurrence's replacement (a usage keeps its qualifier), at the range
// the plan's byte offsets mean. The bytes
// the ranges are computed from are the same bytes the plan was computed from,
// so the ranges cannot point into different bytes than the offsets mean.
//
// A partial plan is not converted. Applying a partial plan would leave the
// uncovered places behind, and the Source would name the subject two ways —
// the failure the plan refuses to risk. The caller decides what to show a
// person when the plan is partial; this function's answer is that there is
// nothing to apply.
func planToWorkspaceEdit(plan sourceedit.RenamePlan, sources map[string][]byte, view func(content []byte, occurrence sourceedit.RenameOccurrence) renameOccurrenceView) (workspaceEditResult, error) {
	if !plan.Complete {
		return workspaceEditResult{}, fmt.Errorf("the plan is partial: %d place(s) the index does not list would keep the old name", len(plan.Uncovered))
	}
	if len(plan.Occurrences) == 0 {
		return workspaceEditResult{}, fmt.Errorf("the plan has no occurrences")
	}

	byURI := map[string][]renameOccurrenceView{}
	for _, occurrence := range plan.Occurrences {
		view := view(sources[occurrence.ArtifactPath], occurrence)
		byURI[view.URI] = append(byURI[view.URI], view)
	}

	uris := make([]string, 0, len(byURI))
	for uri := range byURI {
		uris = append(uris, uri)
	}
	sort.Strings(uris)

	result := workspaceEditResult{DocumentChanges: make([]textDocumentEdit, 0, len(uris))}
	for _, uri := range uris {
		views := byURI[uri]
		// Occurrences are ordered by offset within a file (the plan orders
		// them); the edits keep that order, which is the order an editor can
		// apply without one edit shifting another.
		edit := textDocumentEdit{
			TextDocument: optionalVersionedTextDocumentIdentifier{URI: uri},
			Edits:        make([]textEdit, 0, len(views)),
		}
		for _, view := range views {
			e := textEdit{NewText: view.Replacement}
			e.Range.Start = view.Range.Start
			e.Range.End = view.Range.End
			edit.Edits = append(edit.Edits, e)
		}
		result.DocumentChanges = append(result.DocumentChanges, edit)
	}
	return result, nil
}
