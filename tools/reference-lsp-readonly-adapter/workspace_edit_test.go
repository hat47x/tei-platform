package main

import (
	"strings"
	"testing"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
)

// syntheticRenameSources は、参照Workspaceではなく合成Sourceの上で変換を確かめる
// ための二つのSourceである。参照Workspaceではほぼ全てのSubjectが参照実装（persistence
// mapping・query realization）に書かれており、Source Index が全てを列挙できないため
// 計画が部分的になる。合成Sourceでは宣言と使用の両方がIndexに載り、計画は完全になる。
var syntheticRenameSources = map[string][]byte{
	"semantic/sales/order.tei":      []byte("namespace sales\n\ndata Order {\n    attribute orderId type std.identifier\n    attribute quantity type std.integer\n}\n"),
	"semantic/sales/validation.tei": []byte("namespace sales\n\nvalidation sales.order.quantity_positive positive {\n    attribute sales.order.quantity\n}\n"),
}

// orderQuantity は合成Sourceの対象のSubjectである。
var orderQuantity = sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"}

// syntheticIndexOf は、二つのSourceにSubjectの宣言と使用を登録したSource Index を
// 作る。位置はbytesから探すので、fixtureの文を変えても期待値がずれない。
func syntheticIndexOf(t *testing.T) sourceindex.Index {
	t.Helper()
	index := sourceindex.Index{}
	for path, content := range syntheticRenameSources {
		artifact, err := sourceindex.NewArtifact(path, content)
		if err != nil {
			t.Fatalf("artifact %s: %v", path, err)
		}
		index.Artifacts = append(index.Artifacts, artifact)
	}
	type placement struct {
		path string
		text string
		role sourceindex.Role
	}
	for _, p := range []placement{
		{path: "semantic/sales/order.tei", text: "quantity", role: sourceindex.RoleDefinition},
		{path: "semantic/sales/validation.tei", text: "sales.order.quantity", role: sourceindex.RoleUsage},
	} {
		content := syntheticRenameSources[p.path]
		// The validation's own name also contains the qualified spelling
		// (`sales.order.quantity_positive`); the occurrence that means the
		// attribute is the last one, in the attribute line. The whole-name
		// scan the plan runs sees the same bytes, so the recorded range must
		// hold the attribute's occurrence, not the name's tail.
		start := strings.LastIndex(string(content), p.text)
		if start < 0 {
			t.Fatalf("%q is not written in %s", p.text, p.path)
		}
		end := start + len(p.text)
		rangeValue, err := sourceindex.RangeFromOffsets(content, start, end)
		if err != nil {
			t.Fatalf("range for %q: %v", p.text, err)
		}
		index.References = append(index.References, sourceindex.Reference{
			Subject:      orderQuantity,
			ArtifactPath: p.path,
			Range:        rangeValue,
			Role:         p.role,
		})
	}
	return index
}

// syntheticView は、テスト用の見方である。URIは合成の絶対pathから作り、位置は
// utf-8 のバイト列から数える（Adapterが宣言する符号化と同じ）。
func syntheticView(t *testing.T, sources map[string][]byte, occurrence sourceedit.RenameOccurrence) renameOccurrenceView {
	t.Helper()
	view := renameOccurrenceView{
		URI:  "file:///synthetic/" + occurrence.ArtifactPath,
		Text: occurrence.Text,
		// The production view copies the plan's replacement; so does this one.
		Replacement: occurrence.Replacement,
	}
	content := sources[occurrence.ArtifactPath]
	if occurrence.Start < 0 || occurrence.End > len(content) {
		t.Fatalf("occurrence [%d,%d) is outside %d bytes of %s", occurrence.Start, occurrence.End, len(content), occurrence.ArtifactPath)
	}
	view.Range.Start = bytePositionAt(content, occurrence.Start)
	view.Range.End = bytePositionAt(content, occurrence.End)
	return view
}

// bytePositionAt は、バイトオフセットを0始まりの行・文字へ写す。文字はバイト数で
// ある（utf-8 の符号単位）。
func bytePositionAt(content []byte, offset int) lspPosition {
	line, lineStart := 0, 0
	for i := 0; i < offset; i++ {
		if content[i] == '\n' {
			line++
			lineStart = i + 1
		}
	}
	return lspPosition{Line: line, Character: offset - lineStart}
}

// TestPlanToWorkspaceEditCoversEveryOccurrence checks the §5.4.2 conversion:
// a complete plan becomes one edit per occurrence, replacing exactly the bytes
// the plan recorded with the new name, grouped per file. The conversion is
// the first step of the IDE-side apply; who asks the editor to apply it is a
// separate decision.
func TestPlanToWorkspaceEditCoversEveryOccurrence(t *testing.T) {
	plan, err := sourceedit.PlanRename(sourceedit.RenamePlanInput{
		Sources: syntheticRenameSources,
		Index:   syntheticIndexOf(t),
	}, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.Complete {
		t.Fatalf("the synthetic plan came back partial: %+v", plan.Uncovered)
	}

	edit, err := planToWorkspaceEdit(plan, syntheticRenameSources, func(content []byte, occurrence sourceedit.RenameOccurrence) renameOccurrenceView {
		return syntheticView(t, syntheticRenameSources, occurrence)
	})
	if err != nil {
		t.Fatalf("convert: %v", err)
	}

	// Every occurrence is covered: the total edits equal the plan's
	// occurrences, and every edit replaces the old spelling with the new one.
	total := 0
	seen := map[string]int{}
	for _, change := range edit.DocumentChanges {
		if len(change.Edits) == 0 {
			t.Fatalf("the edit for %s carries no edits", change.TextDocument.URI)
		}
		for _, e := range change.Edits {
			total++
			// The declaration takes the new name; the qualified use keeps its
			// qualifier. Writing the bare name into the use would break the Source.
			if e.NewText != plan.To && e.NewText != "sales.order.amount" {
				t.Fatalf("an edit replaces with %q, want %q (declaration) or %q (qualified use)", e.NewText, plan.To, "sales.order.amount")
			}
			seen[e.NewText]++
			if e.Range.Start.Line > e.Range.End.Line ||
				(e.Range.Start.Line == e.Range.End.Line && e.Range.Start.Character > e.Range.End.Character) {
				t.Fatalf("an edit's range is inverted: %+v", e.Range)
			}
		}
	}
	if total != len(plan.Occurrences) {
		t.Fatalf("the conversion produced %d edits for %d occurrences", total, len(plan.Occurrences))
	}
	if seen["amount"] != 1 || seen["sales.order.amount"] != 1 {
		t.Fatalf("the edits do not carry one declaration spelling and one qualified spelling: %v", seen)
	}
	// The per-file grouping is stable: the files are in URI order.
	for i := 1; i < len(edit.DocumentChanges); i++ {
		if edit.DocumentChanges[i-1].TextDocument.URI > edit.DocumentChanges[i].TextDocument.URI {
			t.Fatalf("the document changes are not in URI order")
		}
	}
	// The ranges mean the planned bytes: the edit for the declaration points
	// at the identifier's own line, and the one for the qualified use points
	// at the rule's line.
	if edit.DocumentChanges[0].TextDocument.URI != "file:///synthetic/semantic/sales/order.tei" {
		t.Fatalf("the first change names %s, want the declaration's file", edit.DocumentChanges[0].TextDocument.URI)
	}
	first := edit.DocumentChanges[0].Edits[0]
	if first.Range.Start.Line != 4 {
		t.Fatalf("the declaration's edit points at line %d, want 4", first.Range.Start.Line)
	}
	// The declared spelling is the identifier's own tail (`quantity`), so the
	// edit's column is the identifier's column inside `attribute quantity`.
	if first.Range.Start.Character != 14 {
		t.Fatalf("the declaration's edit points at column %d, want 14", first.Range.Start.Character)
	}
	if len(edit.DocumentChanges) != 2 || edit.DocumentChanges[1].TextDocument.URI != "file:///synthetic/semantic/sales/validation.tei" {
		t.Fatalf("the changes name %d files, want the declaration and the use", len(edit.DocumentChanges))
	}
}

// TestPlanToWorkspaceEditRefusesAPartialPlan checks the guard the design asks
// for: a partial plan is not converted. Applying a partial plan would leave
// the uncovered places behind, and the Source would name the subject two ways.
func TestPlanToWorkspaceEditRefusesAPartialPlan(t *testing.T) {
	plan, err := sourceedit.PlanRename(sourceedit.RenamePlanInput{
		Sources: syntheticRenameSources,
		Index:   syntheticIndexOf(t),
	}, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	plan.Complete = false
	// The uncovered list is what the plan's own claim points at; one synthetic
	// entry keeps the claim honest without reaching into the Workspace.
	plan.Uncovered = []sourceedit.UncoveredOccurrence{{
		ArtifactPath: "persistence/orders.sql",
	}}

	_, err = planToWorkspaceEdit(plan, syntheticRenameSources, func(content []byte, occurrence sourceedit.RenameOccurrence) renameOccurrenceView {
		return syntheticView(t, syntheticRenameSources, occurrence)
	})
	if err == nil {
		t.Fatal("a partial plan was converted")
	}
	if !strings.Contains(err.Error(), "partial") {
		t.Fatalf("the refusal does not name the reason: %v", err)
	}
}
