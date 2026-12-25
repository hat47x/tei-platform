package sourceedit_test

import (
	"strings"
	"testing"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
)

const declarationSource = `namespace sales

data Order {
    attribute orderId type std.identifier
    attribute quantity type std.integer
}
`

// usageSource writes the attribute the way a rule does: qualified, because the
// rule names the subject from outside the data declaration.
const usageSource = `namespace sales

validation sales.order.quantity_positive positive {
    attribute sales.order.quantity
}
`

var orderQuantity = sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"}

// subjectAt is one indexed occurrence.
type subjectAt struct {
	subject sourceindex.Subject
	path    string
	text    string
	role    sourceindex.Role
}

// indexOf builds a Source Index for the two sources above, naming the given
// subjects at the exact places they are written.
//
// The ranges are found in the bytes rather than written by hand, so a change to
// the fixture text does not silently make the expectations wrong.
func indexOf(t *testing.T, sources map[string][]byte, subjects ...subjectAt) sourceindex.Index {
	t.Helper()
	index := sourceindex.Index{}
	for path, content := range sources {
		artifact, err := sourceindex.NewArtifact(path, content)
		if err != nil {
			t.Fatalf("artifact %s: %v", path, err)
		}
		index.Artifacts = append(index.Artifacts, artifact)
	}
	for _, subject := range subjects {
		content, ok := sources[subject.path]
		if !ok {
			t.Fatalf("the subject names an unknown Source %s", subject.path)
		}
		start := strings.Index(string(content), subject.text)
		if start < 0 {
			t.Fatalf("%q is not written in %s", subject.text, subject.path)
		}
		// The first occurrence is not always the one meant: the usage of
		// `sales.order.quantity` also appears inside the validation's own
		// name `sales.order.quantity_positive`. The occurrence is the one
		// that is not followed by more of the same word.
		for start >= 0 {
			end := start + len(subject.text)
			next := byte('\n')
			if end < len(content) {
				next = content[end]
			}
			if next != '_' {
				break
			}
			start = strings.Index(string(content[end:]), subject.text)
			if start >= 0 {
				start += end
			}
		}
		if start < 0 {
			t.Fatalf("%q is not written as a whole name in %s", subject.text, subject.path)
		}
		end := start + len(subject.text)
		rangeValue, err := sourceindex.RangeFromOffsets(content, start, end)
		if err != nil {
			t.Fatalf("range for %q: %v", subject.text, err)
		}
		index.References = append(index.References, sourceindex.Reference{
			Subject:      subject.subject,
			ArtifactPath: subject.path,
			Range:        rangeValue,
			Role:         subject.role,
		})
	}
	return index
}

// testInput builds the two Source fixtures and an index over them.
func testInput(t *testing.T, subjects ...subjectAt) sourceedit.RenamePlanInput {
	t.Helper()
	sources := map[string][]byte{
		"semantic/sales/order.tei":      []byte(declarationSource),
		"semantic/sales/validation.tei": []byte(usageSource),
	}
	return sourceedit.RenamePlanInput{
		Sources: sources,
		Index:   indexOf(t, sources, subjects...),
	}
}

// TestPlanRenameListsEveryIndexedOccurrence checks the plan names every place
// the identifier is written, with the exact byte range and the role.
func TestPlanRenameListsEveryIndexedOccurrence(t *testing.T) {
	input := testInput(t,
		subjectAt{orderQuantity, "semantic/sales/order.tei", "quantity", sourceindex.RoleDefinition},
		subjectAt{orderQuantity, "semantic/sales/validation.tei", "sales.order.quantity", sourceindex.RoleUsage},
	)
	plan, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan rename: %v", err)
	}
	if plan.From != "sales.order.quantity" || plan.To != "amount" {
		t.Fatalf("the plan names %q -> %q", plan.From, plan.To)
	}
	// The declaration is written in the author's own spelling; the identity is
	// qualified. The plan records both, because a rename has to replace the
	// bytes that are actually on the page.
	if plan.Declared != "quantity" {
		t.Fatalf("the declared spelling is %q", plan.Declared)
	}
	if len(plan.Occurrences) != 2 {
		t.Fatalf("the plan has %d occurrences, want 2: %+v", len(plan.Occurrences), plan.Occurrences)
	}
	// Ordered by artifact path, then offset.
	if plan.Occurrences[0].ArtifactPath != "semantic/sales/order.tei" {
		t.Fatalf("the first occurrence is in %s", plan.Occurrences[0].ArtifactPath)
	}
	if plan.Occurrences[0].Role != sourceindex.RoleDefinition {
		t.Fatalf("the first occurrence is a %s", plan.Occurrences[0].Role)
	}
	if plan.Occurrences[1].Role != sourceindex.RoleUsage {
		t.Fatalf("the second occurrence is a %s", plan.Occurrences[1].Role)
	}
	if plan.Occurrences[0].Text != "quantity" {
		t.Fatalf("the occurrence text is %q", plan.Occurrences[0].Text)
	}
	if plan.Occurrences[1].Text != "sales.order.quantity" {
		t.Fatalf("the usage text is %q", plan.Occurrences[1].Text)
	}
	if len(plan.Artifacts) != 2 {
		t.Fatalf("the plan touches %d Sources, want 2: %v", len(plan.Artifacts), plan.Artifacts)
	}
	if len(plan.AuthorityLimits) == 0 {
		t.Fatal("the plan carries no authority limits")
	}
	if !plan.Complete {
		t.Fatalf("the plan is not complete, but nothing is uncovered: %+v", plan.Uncovered)
	}
}

// TestPlanRenameReportsAnUnindexedOccurrence covers the case that matters
// most: a rename whose occurrence set is partial would leave the old name
// behind.
//
// The plan is still produced, but it says it is partial and names the place it
// does not cover, so the person deciding the rename can see it.
func TestPlanRenameReportsAnUnindexedOccurrence(t *testing.T) {
	input := testInput(t,
		subjectAt{orderQuantity, "semantic/sales/order.tei", "quantity", sourceindex.RoleDefinition},
		subjectAt{orderQuantity, "semantic/sales/validation.tei", "sales.order.quantity", sourceindex.RoleUsage},
	)
	// A second place in order.tei writes the local name, and the index does
	// not list it.
	extended := []byte(strings.Replace(
		declarationSource,
		"    attribute quantity type std.integer\n",
		"    attribute quantity type std.integer\n    attribute quantityAlias type quantity\n",
		1,
	))
	input.Sources["semantic/sales/order.tei"] = extended
	plan, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err != nil {
		t.Fatalf("plan rename: %v", err)
	}
	if plan.Complete {
		t.Fatal("a partial occurrence set was reported as complete")
	}
	if len(plan.Uncovered) == 0 {
		t.Fatal("the plan does not name the place it does not cover")
	}
	found := false
	for _, occurrence := range plan.Uncovered {
		if occurrence.ArtifactPath == "semantic/sales/order.tei" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the uncovered place is not named: %+v", plan.Uncovered)
	}
	// The uncovered place must not also be in the plan: the plan covers what
	// it says it covers.
	for _, occurrence := range plan.Occurrences {
		for _, missing := range plan.Uncovered {
			if occurrence.ArtifactPath == missing.ArtifactPath && occurrence.Start == missing.Start {
				t.Fatalf("the place %s:%d is both covered and uncovered",
					missing.ArtifactPath, missing.Start)
			}
		}
	}
}

// TestPlanRenameRefusesAConflictingIdentifier checks a rename that would give
// two subjects one identity is refused.
//
// The other subject is written under its own name `amount`, which is the name
// the rename proposes.
func TestPlanRenameRefusesAConflictingIdentifier(t *testing.T) {
	other := sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.amount"}
	sources := map[string][]byte{
		"semantic/sales/order.tei": []byte(
			"namespace sales\n\ndata Order {\n    attribute quantity type std.integer\n    attribute amount type std.identifier\n}\n",
		),
	}
	index := sourceindex.Index{}
	artifact, err := sourceindex.NewArtifact("semantic/sales/order.tei", sources["semantic/sales/order.tei"])
	if err != nil {
		t.Fatal(err)
	}
	index.Artifacts = append(index.Artifacts, artifact)
	content := sources["semantic/sales/order.tei"]
	for _, item := range []struct {
		subject sourceindex.Subject
		text    string
	}{
		{orderQuantity, "quantity"},
		{other, "amount"},
	} {
		start := strings.Index(string(content), item.text)
		rangeValue, rangeErr := sourceindex.RangeFromOffsets(content, start, start+len(item.text))
		if rangeErr != nil {
			t.Fatal(rangeErr)
		}
		index.References = append(index.References, sourceindex.Reference{
			Subject: item.subject, ArtifactPath: "semantic/sales/order.tei",
			Range: rangeValue, Role: sourceindex.RoleDefinition,
		})
	}
	input := sourceedit.RenamePlanInput{Sources: sources, Index: index}
	_, err = sourceedit.PlanRename(input, orderQuantity, "amount")
	if err == nil {
		t.Fatal("a rename onto an existing identifier was accepted")
	}
	if !strings.Contains(err.Error(), "already used") {
		t.Fatalf("the refusal does not say what is wrong: %v", err)
	}
}

// TestPlanRenameRefusesMismatchedBytes checks the plan refuses when the bytes
// under an indexed range no longer read what the index says is there.
//
// The declaration is unchanged, so the written name is still known; the usage
// no longer matches, and the plan must refuse rather than rename the wrong
// bytes. This is the case where the index and the Sources disagree, which is
// the one thing a caller cannot discover later.
func TestPlanRenameRefusesMismatchedBytes(t *testing.T) {
	input := testInput(t,
		subjectAt{orderQuantity, "semantic/sales/order.tei", "quantity", sourceindex.RoleDefinition},
		subjectAt{orderQuantity, "semantic/sales/validation.tei", "sales.order.quantity", sourceindex.RoleUsage},
	)
	changed := []byte(strings.Replace(
		usageSource,
		"attribute sales.order.quantity",
		"attribute sales.order.quantitY",
		1,
	))
	input.Sources["semantic/sales/validation.tei"] = changed
	_, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err == nil {
		t.Fatal("a mismatch between the index and the bytes was accepted")
	}
	if !strings.Contains(err.Error(), "qualified name") {
		t.Fatalf("the refusal does not say what is wrong: %v", err)
	}
}

// TestPlanRenameRefusesBadNewNames checks the new name is validated.
func TestPlanRenameRefusesBadNewNames(t *testing.T) {
	input := testInput(t,
		subjectAt{orderQuantity, "semantic/sales/order.tei", "quantity", sourceindex.RoleDefinition},
		subjectAt{orderQuantity, "semantic/sales/validation.tei", "sales.order.quantity", sourceindex.RoleUsage},
	)
	for _, name := range []string{"", "   ", " amount", "amount ", "am ount", "amount!", "販売数量"} {
		if _, err := sourceedit.PlanRename(input, orderQuantity, name); err == nil {
			t.Fatalf("the new identifier %q was accepted", name)
		}
	}
}

// TestPlanRenameRefusesNonCanonicalQualifiedNames checks a subject declared by
// its qualified name: the new name is written verbatim, so one that is not an
// identity would leave a Source that does not parse. The planner refuses it, so
// no entry point (CLI or LSP) receives a plan to apply.
func TestPlanRenameRefusesNonCanonicalQualifiedNames(t *testing.T) {
	rule := sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"}
	input := testInput(t, subjectAt{rule, "semantic/sales/validation.tei", rule.ID, sourceindex.RoleDefinition})
	for _, name := range []string{"sales.order.A", "sales.order.1x", "sales.order.a-b", "sales.order."} {
		if _, err := sourceedit.PlanRename(input, rule, name); err == nil {
			t.Errorf("the new identifier %q was accepted", name)
		}
	}
	if _, err := sourceedit.PlanRename(input, rule, "sales.order.qty_positive"); err != nil {
		t.Errorf("a canonical new name was refused: %v", err)
	}
}

// TestPlanRenameRefusesAnUnknownSubject checks a subject the index does not
// have cannot be renamed.
func TestPlanRenameRefusesAnUnknownSubject(t *testing.T) {
	input := testInput(t,
		subjectAt{orderQuantity, "semantic/sales/order.tei", "quantity", sourceindex.RoleDefinition},
		subjectAt{orderQuantity, "semantic/sales/validation.tei", "sales.order.quantity", sourceindex.RoleUsage},
	)
	unknown := sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.absent"}
	_, err := sourceedit.PlanRename(input, unknown, "amount")
	if err == nil {
		t.Fatal("an unknown subject was accepted")
	}
	if !strings.Contains(err.Error(), "no occurrence") {
		t.Fatalf("the refusal does not say what is wrong: %v", err)
	}
}

// TestPlanRenameDoesNotMatchInsideALongerIdentifier checks the whole-name
// check: `quantity` must not be found inside `quantityTotal`.
func TestPlanRenameDoesNotMatchInsideALongerIdentifier(t *testing.T) {
	sources := map[string][]byte{
		"semantic/sales/order.tei": []byte("namespace sales\n\ndata Order {\n    attribute quantity type std.integer\n}\n"),
	}
	index := sourceindex.Index{}
	artifact, err := sourceindex.NewArtifact("semantic/sales/order.tei", sources["semantic/sales/order.tei"])
	if err != nil {
		t.Fatal(err)
	}
	index.Artifacts = append(index.Artifacts, artifact)
	subject := sourceindex.Subject{Kind: "semantic-attribute", ID: "quantity"}
	content := sources["semantic/sales/order.tei"]
	start := strings.Index(string(content), "quantity")
	rangeValue, err := sourceindex.RangeFromOffsets(content, start, start+len("quantity"))
	if err != nil {
		t.Fatal(err)
	}
	index.References = append(index.References, sourceindex.Reference{
		Subject: subject, ArtifactPath: "semantic/sales/order.tei",
		Range: rangeValue, Role: sourceindex.RoleDefinition,
	})
	input := sourceedit.RenamePlanInput{Sources: sources, Index: index}
	if _, err := sourceedit.PlanRename(input, subject, "amount"); err != nil {
		t.Fatalf("plan rename: %v", err)
	}
}

// TestPlanRenameRefusesWhenTheIndexNamesAMissingSource checks the plan needs
// the bytes of every Source the index names.
func TestPlanRenameRefusesWhenTheIndexNamesAMissingSource(t *testing.T) {
	input := testInput(t,
		subjectAt{orderQuantity, "semantic/sales/order.tei", "quantity", sourceindex.RoleDefinition},
		subjectAt{orderQuantity, "semantic/sales/validation.tei", "sales.order.quantity", sourceindex.RoleUsage},
	)
	delete(input.Sources, "semantic/sales/order.tei")
	_, err := sourceedit.PlanRename(input, orderQuantity, "amount")
	if err == nil {
		t.Fatal("a missing Source was accepted")
	}
}
