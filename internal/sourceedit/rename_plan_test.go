package sourceedit

import (
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// renameIndex is built by hand from byte offsets, not by running the scanner,
// so the expectations below do not depend on the parser this package is meant
// to be checked against.
//
// The fixture mirrors the shape the reference Workspace has: an attribute is
// declared in `order.tei` and read by a validation rule in `validation.tei`.
func renameIndex(t *testing.T) (sourceindex.Index, map[string][]byte) {
	t.Helper()
	const (
		orderSrc = "namespace sales\n\ndata OrderLine {\n    attribute unitPrice type std.money\n}\n"
		ruleSrc  = "namespace sales\n\nvalidation sales.order_line.unit_price_positive positive {\n    attribute sales.order_line.unit_price\n}\n"
	)
	// "unitPrice" in orderSrc.
	declStart := strings.Index(orderSrc, "unitPrice")
	// The rule's own ID also contains the words, so the body reference is
	// selected from the `attribute` keyword rather than by first match.
	useStart := strings.Index(ruleSrc, "attribute sales.order_line.unit_price") + len("attribute ")
	index := sourceindex.Index{
		Artifacts: []sourceindex.Artifact{
			{Path: "semantic/sales/order.tei", Format: "tei", Fingerprint: sourceindex.Fingerprint([]byte(orderSrc))},
			{Path: "semantic/sales/validation.tei", Format: "tei", Fingerprint: sourceindex.Fingerprint([]byte(ruleSrc))},
		},
		References: []sourceindex.Reference{
			{
				Subject:      sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"},
				ArtifactPath: "semantic/sales/order.tei",
				Range:        mustRange(t, []byte(orderSrc), declStart, declStart+len("unitPrice")),
				Role:         sourceindex.RoleDefinition,
			},
			{
				Subject:      sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"},
				ArtifactPath: "semantic/sales/validation.tei",
				Range:        mustRange(t, []byte(ruleSrc), useStart, useStart+len("sales.order_line.unit_price")),
				Role:         sourceindex.RoleUsage,
			},
		},
	}
	return index, map[string][]byte{
		"semantic/sales/order.tei":      []byte(orderSrc),
		"semantic/sales/validation.tei": []byte(ruleSrc),
	}
}

func mustRange(t *testing.T, content []byte, start, end int) sourceindex.Range {
	t.Helper()
	rng, err := sourceindex.RangeFromOffsets(content, start, end)
	if err != nil {
		t.Fatal(err)
	}
	return rng
}

// A rename that can see the declaration and the usage replaces both, and says
// which is which. "Renamed 2 places" reads very differently when one is the
// definition and the other is the reference that would otherwise break.
func TestPlanRenameReplacesTheDeclarationAndEveryUsage(t *testing.T) {
	index, contents := renameIndex(t)
	plan := PlanRename(index, contents,
		sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"}, "price")

	if len(plan.Refusals) != 0 {
		t.Fatalf("refused: %+v", plan.Refusals)
	}
	if plan.DeclarationCount != 1 || plan.UsageCount != 1 {
		t.Fatalf("counts: declaration=%d usage=%d", plan.DeclarationCount, plan.UsageCount)
	}
	// Ordered by artifact then offset: order.tei before validation.tei.
	if len(plan.Sites) != 2 ||
		plan.Sites[0].Artifact != "semantic/sales/order.tei" ||
		plan.Sites[1].Artifact != "semantic/sales/validation.tei" {
		t.Fatalf("sites: %+v", plan.Sites)
	}
	if plan.Sites[0].Before != "unitPrice" {
		t.Fatalf("declaration before=%q", plan.Sites[0].Before)
	}
	if plan.Sites[1].Before != "sales.order_line.unit_price" {
		t.Fatalf("usage before=%q", plan.Sites[1].Before)
	}
	// Applying the plan to the supplied bytes replaces exactly those ranges.
	edited := applySites(t, contents, plan)
	if !strings.Contains(string(edited["semantic/sales/order.tei"]), "attribute price type") {
		t.Fatalf("declaration not renamed: %s", edited["semantic/sales/order.tei"])
	}
	// The usage site holds the fully qualified reference, so the whole
	// reference is replaced with the new name: this fixture renames the
	// attribute to the plain word `price`, which is what a caller asking for
	// that name gets. A caller that wants to keep the qualification supplies a
	// qualified name instead.
	if !strings.Contains(string(edited["semantic/sales/validation.tei"]), "attribute price") {
		t.Fatalf("usage not renamed: %s", edited["semantic/sales/validation.tei"])
	}
}

// A subject with no declaration has no single name to rename. Replacing its
// usages anyway would invent a definition site.
func TestPlanRenameRefusesASubjectWithNoDeclaration(t *testing.T) {
	index, contents := renameIndex(t)
	plan := PlanRename(index, contents,
		sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.not_declared"}, "x")
	if len(plan.Refusals) != 1 || plan.Refusals[0].Code != RefuseNoDeclaration {
		t.Fatalf("refusals: %+v", plan.Refusals)
	}
	if len(plan.Sites) != 0 {
		t.Fatalf("a refused plan must carry no sites: %+v", plan.Sites)
	}
}

// Two declarations of the same subject have no single name; picking one would
// rename half the identity.
func TestPlanRenameRefusesAmbiguousDeclarations(t *testing.T) {
	index, contents := renameIndex(t)
	first := index.References[0]
	index.References = append(index.References, first) // same subject, second declaration
	plan := PlanRename(index, contents,
		sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"}, "price")
	if len(plan.Refusals) != 1 || plan.Refusals[0].Code != RefuseAmbiguousDeclaration {
		t.Fatalf("refusals: %+v", plan.Refusals)
	}
	if len(plan.Sites) != 0 {
		t.Fatalf("a refused plan must carry no sites: %+v", plan.Sites)
	}
}

// The mistake this guards: supplying only the declaring file. The plan must not
// quietly return the sites it could see; the usage it could not locate is
// exactly the reference that would keep the old name.
func TestPlanRenameRefusesWhenAReferencedSourceIsMissing(t *testing.T) {
	index, contents := renameIndex(t)
	delete(contents, "semantic/sales/validation.tei")
	plan := PlanRename(index, contents,
		sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"}, "price")
	if len(plan.Refusals) != 1 || plan.Refusals[0].Code != RefuseNoUsageScan {
		t.Fatalf("refusals: %+v", plan.Refusals)
	}
	if len(plan.Sites) != 0 {
		t.Fatalf("a partial answer was returned as a plan: %+v", plan.Sites)
	}
}

// An empty new name would delete the identifier rather than rename it.
func TestPlanRenameRefusesAnEmptyNewName(t *testing.T) {
	index, contents := renameIndex(t)
	plan := PlanRename(index, contents,
		sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"}, "")
	if len(plan.Refusals) == 0 {
		t.Fatal("an empty new name was accepted")
	}
	if len(plan.Sites) != 0 {
		t.Fatalf("a refused plan must carry no sites: %+v", plan.Sites)
	}
}

// Every plan carries its non-claims, so a caller cannot read "the plan exists"
// as "the rename is safe to apply".
func TestPlanRenameStatesWhatItDoesNotEstablish(t *testing.T) {
	index, contents := renameIndex(t)
	plan := PlanRename(index, contents,
		sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.unit_price"}, "price")
	want := map[string]bool{
		"a-plan-is-not-write-authority":                                 false,
		"a-plan-does-not-assert-the-source-is-current":                  false,
		"a-plan-does-not-perform-review-or-acceptance":                  false,
		"a-renamed-plan-does-not-prove-the-rename-is-semantically-safe": false,
	}
	for _, limit := range plan.AuthorityLimits {
		want[limit] = true
	}
	for limit, found := range want {
		if !found {
			t.Errorf("authority limit %q missing: %+v", limit, plan.AuthorityLimits)
		}
	}
}

// The refusal codes are a closed set; a consumer branching on them must not
// have to guess a new one.
func TestRenameRefusalCodesAreAClosedSet(t *testing.T) {
	got := RenameRefusalCodes()
	want := []string{
		RefuseNoDeclaration, RefuseAmbiguousDeclaration,
		RefuseNoUsageScan, RefuseUnresolvedReference,
	}
	if len(got) != len(want) {
		t.Fatalf("codes=%v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("codes[%d]=%q want %q", i, got[i], want[i])
		}
	}
}

// applySites is the test's own applier. It is deliberately separate from any
// production applier so the plan's ranges are checked by a second reading.
func applySites(t *testing.T, contents map[string][]byte, plan RenamePlan) map[string][]byte {
	t.Helper()
	out := make(map[string][]byte, len(contents))
	for path, content := range contents {
		out[path] = append([]byte(nil), content...)
	}
	// Apply from the end backwards so earlier offsets stay valid.
	for i := len(plan.Sites) - 1; i >= 0; i-- {
		site := plan.Sites[i]
		content := out[site.Artifact]
		if string(content[site.Start:site.End]) != site.Before {
			t.Fatalf("%s [%d,%d) holds %q, plan expected %q",
				site.Artifact, site.Start, site.End, content[site.Start:site.End], site.Before)
		}
		after := append([]byte(nil), content[:site.Start]...)
		after = append(after, site.After...)
		after = append(after, content[site.End:]...)
		out[site.Artifact] = after
	}
	return out
}
