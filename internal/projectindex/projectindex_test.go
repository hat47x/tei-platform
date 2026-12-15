package projectindex

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func files(paths ...string) []workspace.ManagedFile {
	out := make([]workspace.ManagedFile, 0, len(paths))
	for _, p := range paths {
		root := strings.SplitN(p, "/", 2)[0]
		out = append(out, workspace.ManagedFile{Path: p, SourceRoot: root})
	}
	return out
}

func indexAt(file, id, title, summary, parent string, entries, requires []string) workspace.FeatureIndex {
	dir := file
	if i := strings.LastIndexByte(dir, '/'); i >= 0 {
		dir = dir[:i]
	} else {
		dir = "."
	}
	index := workspace.FeatureIndex{File: file, Dir: dir, ID: core.CanonicalID(id), Title: title, Summary: summary, Parent: core.CanonicalID(parent), HasParent: parent != ""}
	for _, entry := range entries {
		index.Entries = append(index.Entries, workspace.FeatureIndexEntry{Path: entry})
	}
	for _, require := range requires {
		index.Requires = append(index.Requires, workspace.FeatureIndexReference{ID: core.CanonicalID(require)})
	}
	return index
}

func featureByID(t *testing.T, index Index, id core.CanonicalID) Feature {
	t.Helper()
	for _, feature := range index.Features {
		if feature.ID == id {
			return feature
		}
	}
	t.Fatalf("feature %s not found in %+v", id, index.Features)
	return Feature{}
}

func definition(subject, path string) sourceindex.Reference {
	return sourceindex.Reference{
		Subject:      sourceindex.Subject{Kind: "semantic", ID: subject},
		ArtifactPath: path,
		Role:         sourceindex.RoleDefinition,
	}
}

func usage(subject, path string) sourceindex.Reference {
	return sourceindex.Reference{
		Subject:      sourceindex.Subject{Kind: "semantic", ID: subject},
		ArtifactPath: path,
		Role:         sourceindex.RoleUsage,
	}
}

func findingsByCode(index Index, code string) []Finding {
	var out []Finding
	for _, finding := range index.Findings {
		if finding.Code == code {
			out = append(out, finding)
		}
	}
	return out
}

func TestAnUnindexedWorkspaceIsValidAndListsItsInventory(t *testing.T) {
	index := Build(files("semantic/sales/order.tei.md", "applications/order-entry/application.tei"), nil, sourceindex.Index{})
	if index.Mode != ModeUnindexed {
		t.Fatalf("mode=%q", index.Mode)
	}
	if len(index.Features) != 0 || len(index.Findings) != 0 || len(index.StartHere) != 0 {
		t.Fatalf("unindexed projection invented structure: %+v", index)
	}
	if index.Coverage.ManagedFiles != 2 || index.Coverage.OwnedFiles != 0 {
		t.Fatalf("coverage=%+v", index.Coverage)
	}
}

func TestOneIndexOwnsItsDocumentsAndOrdersTheFirstReads(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/sales/validation.tei.md"),
		[]workspace.FeatureIndex{indexAt("semantic/sales/index.tei.md", "sales", "販売", "受注の意味と規則。", "", []string{"order.tei.md", "validation.tei.md"}, nil)},
		sourceindex.Index{},
	)
	if index.Mode != ModeIndexed || len(index.Features) != 1 || len(index.Roots) != 1 {
		t.Fatalf("index=%+v", index)
	}
	feature := index.Features[0]
	if feature.ID != "sales" || feature.Parent != nil || feature.ParentSource != "root" {
		t.Fatalf("feature=%+v", feature)
	}
	if len(feature.Files) != 3 {
		t.Fatalf("files=%v, want the index and both documents", feature.Files)
	}
	if len(feature.Entries) != 2 || feature.Entries[0].Path != "semantic/sales/order.tei.md" || feature.Entries[1].Path != "semantic/sales/validation.tei.md" {
		t.Fatalf("entries=%+v", feature.Entries)
	}
	if len(index.StartHere) != 1 || index.StartHere[0].Title != "販売" || index.StartHere[0].Depth != 0 {
		t.Fatalf("startHere=%+v", index.StartHere)
	}
	for _, finding := range index.Findings {
		if finding.Code == "FEATURE_INDEX_FILE_UNOWNED" {
			t.Fatalf("the one feature's files were reported unowned: %+v", index.Findings)
		}
	}
}

func TestNestedIndexesFormThePhysicalHierarchyAndNarrowOwnership(t *testing.T) {
	index := Build(
		files(
			"semantic/index.tei.md", "semantic/domain.tei.md",
			"semantic/sales/index.tei.md", "semantic/sales/order.tei.md",
			"semantic/sales/pricing/index.tei.md", "semantic/sales/pricing/price.tei.md",
		),
		[]workspace.FeatureIndex{
			indexAt("semantic/index.tei.md", "design", "設計資産", "全体の入口。", "", nil, nil),
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売の意味。", "", nil, nil),
			indexAt("semantic/sales/pricing/index.tei.md", "pricing", "価格", "価格の規則。", "", []string{"price.tei.md"}, nil),
		},
		sourceindex.Index{},
	)
	byID := map[core.CanonicalID]Feature{}
	for _, feature := range index.Features {
		byID[feature.ID] = feature
	}
	if byID["design"].Parent != nil || byID["sales"].Parent == nil || *byID["sales"].Parent != "design" {
		t.Fatalf("physical tree: %+v", byID)
	}
	if byID["pricing"].Parent == nil || *byID["pricing"].Parent != "sales" || byID["pricing"].ParentSource != "directory" {
		t.Fatalf("physical tree: %+v", byID["pricing"])
	}
	if got := byID["sales"].Files; len(got) != 2 || got[1] != "semantic/sales/order.tei.md" {
		t.Fatalf("sales files=%v, want its index and document only", got)
	}
	if got := byID["pricing"].Files; len(got) != 2 {
		t.Fatalf("pricing files=%v", got)
	}
	if len(index.StartHere) != 3 || index.StartHere[0].ID != "design" || index.StartHere[1].ID != "sales" || index.StartHere[2].ID != "pricing" {
		t.Fatalf("startHere order=%+v", index.StartHere)
	}
}

func TestADeclaredParentCanCrossDirectories(t *testing.T) {
	index := Build(
		files("semantic/index.tei.md", "semantic/rules/index.tei.md", "semantic/rules/rule.tei.md", "semantic/sales/index.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/index.tei.md", "design", "設計資産", "全体。", "", nil, nil),
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, nil),
			indexAt("semantic/rules/index.tei.md", "rules", "規則", "規則。", "sales", nil, nil),
		},
		sourceindex.Index{},
	)
	byID := map[core.CanonicalID]Feature{}
	for _, feature := range index.Features {
		byID[feature.ID] = feature
	}
	if byID["rules"].Parent == nil || *byID["rules"].Parent != "sales" || byID["rules"].ParentSource != "declared" {
		t.Fatalf("rules=%+v", byID["rules"])
	}
	if byID["rules"].Depth != 2 {
		t.Fatalf("rules depth=%d, want 2 through the declared parent sales and its directory parent design", byID["rules"].Depth)
	}
}

func TestDuplicateFeatureIdentityIsAnErrorAndTheFirstOwnerRemains(t *testing.T) {
	index := Build(
		files("semantic/a/index.tei.md", "semantic/b/index.tei.md", "semantic/a/a.tei.md", "semantic/b/b.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/a/index.tei.md", "sales", "A", "A.", "", nil, nil),
			indexAt("semantic/b/index.tei.md", "sales", "B", "B.", "", nil, nil),
		},
		sourceindex.Index{},
	)
	if len(index.Features) != 1 || index.Features[0].File != "semantic/a/index.tei.md" {
		t.Fatalf("features=%+v", index.Features)
	}
	if len(findingsByCode(index, "FEATURE_INDEX_DUPLICATE_ID")) != 1 {
		t.Fatalf("findings=%+v", index.Findings)
	}
}

func TestAnUnknownParentFallsBackToTheDirectoryAndSaysSo(t *testing.T) {
	index := Build(
		files("semantic/index.tei.md", "semantic/sales/index.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/index.tei.md", "design", "設計", "全体。", "", nil, nil),
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "missing", nil, nil),
		},
		sourceindex.Index{},
	)
	byID := map[core.CanonicalID]Feature{}
	for _, feature := range index.Features {
		byID[feature.ID] = feature
	}
	if byID["sales"].Parent == nil || *byID["sales"].Parent != "design" || byID["sales"].ParentSource != "directory" {
		t.Fatalf("fallback=%+v", byID["sales"])
	}
	if len(findingsByCode(index, "FEATURE_INDEX_PARENT_UNKNOWN")) != 1 {
		t.Fatalf("findings=%+v", index.Findings)
	}
}

func TestAParentCycleIsBrokenAndReported(t *testing.T) {
	index := Build(
		files("semantic/a/index.tei.md", "semantic/b/index.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/a/index.tei.md", "a", "A", "A.", "b", nil, nil),
			indexAt("semantic/b/index.tei.md", "b", "B", "B.", "a", nil, nil),
		},
		sourceindex.Index{},
	)
	if len(findingsByCode(index, "FEATURE_INDEX_PARENT_CYCLE")) == 0 {
		t.Fatalf("findings=%+v", index.Findings)
	}
	byID := map[core.CanonicalID]Feature{}
	for _, feature := range index.Features {
		byID[feature.ID] = feature
	}
	// Breaking one edge is enough: the remaining chain is a valid tree, not a
	// second root. What must not survive is a cycle in which both edges stay.
	if byID["a"].Parent != nil && byID["b"].Parent != nil {
		t.Fatalf("a cycle survived with both edges: a.parent=%v b.parent=%v", byID["a"].Parent, byID["b"].Parent)
	}
	if len(index.Roots) != 1 {
		t.Fatalf("roots=%v, want the one root left after breaking the cycle", index.Roots)
	}
	if byID["a"].Depth > 1 || byID["b"].Depth > 1 {
		t.Fatalf("depth grew through the broken edge: a=%d b=%d", byID["a"].Depth, byID["b"].Depth)
	}
}

func TestAnIndexWithoutEntryRowsDerivesTheReadingOrderFromOwnership(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/sales/rules.tei.md", "semantic/sales/notes.md"),
		[]workspace.FeatureIndex{indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, nil)},
		sourceindex.Index{},
	)
	sales := featureByID(t, index, "sales")
	if len(sales.Entries) != 3 {
		t.Fatalf("entries=%+v, want the two documents and the notes file, not the index", sales.Entries)
	}
	want := []string{"semantic/sales/notes.md", "semantic/sales/order.tei.md", "semantic/sales/rules.tei.md"}
	for i, path := range want {
		if sales.Entries[i].Path != path || !sales.Entries[i].Derived || sales.Entries[i].DeclaredEntry {
			t.Fatalf("entry[%d]=%+v, want derived %s", i, sales.Entries[i], path)
		}
	}
	for _, finding := range index.Findings {
		if finding.Code == "FEATURE_INDEX_ENTRY_MISSING" || finding.Code == "FEATURE_INDEX_ENTRY_NOT_OWNED" {
			t.Fatalf("a derived entry produced an authored-entry finding: %+v", finding)
		}
	}
}

func TestADeclaredEntryRowWinsOverTheDerivedOrder(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/sales/rules.tei.md"),
		[]workspace.FeatureIndex{indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", []string{"rules.tei.md"}, nil)},
		sourceindex.Index{},
	)
	sales := featureByID(t, index, "sales")
	if len(sales.Entries) != 1 || sales.Entries[0].Path != "semantic/sales/rules.tei.md" ||
		!sales.Entries[0].DeclaredEntry || sales.Entries[0].Derived {
		t.Fatalf("entries=%+v, want the one declared row to stand alone", sales.Entries)
	}
}

func TestRejectedEntryRowsDoNotBecomeDerivedReadingOrder(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		code string
	}{
		{"missing", "missing.tei.md", "FEATURE_INDEX_ENTRY_MISSING"},
		{"outside", "../shared.tei.md", "FEATURE_INDEX_ENTRY_OUTSIDE"},
		{"child-owned", "pricing/price.tei.md", "FEATURE_INDEX_ENTRY_NOT_OWNED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			index := Build(
				files("semantic/shared.tei.md", "semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/sales/pricing/index.tei.md", "semantic/sales/pricing/price.tei.md"),
				[]workspace.FeatureIndex{
					indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", []string{tc.path}, nil),
					indexAt("semantic/sales/pricing/index.tei.md", "pricing", "価格", "価格。", "", nil, nil),
				},
				sourceindex.Index{},
			)
			sales := featureByID(t, index, "sales")
			if len(sales.Entries) != 0 {
				t.Fatalf("rejected authored row must not be replaced with derived entries: %+v", sales.Entries)
			}
			if len(findingsByCode(index, tc.code)) != 1 {
				t.Fatalf("findings=%+v, want %s", index.Findings, tc.code)
			}
			pricing := featureByID(t, index, "pricing")
			if len(pricing.Entries) != 1 || !pricing.Entries[0].Derived || pricing.Entries[0].Path != "semantic/sales/pricing/price.tei.md" {
				t.Fatalf("omitted child entry must still be derived: %+v", pricing.Entries)
			}
		})
	}
}

func TestEntriesMustExistAndBelongToTheFeature(t *testing.T) {
	index := Build(
		files("semantic/index.tei.md", "semantic/shared.tei.md", "semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/sales/pricing/index.tei.md", "semantic/sales/pricing/price.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/index.tei.md", "design", "設計", "全体。", "", []string{"shared.tei.md"}, nil),
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", []string{"order.tei.md", "missing.tei.md", "pricing/price.tei.md"}, nil),
			indexAt("semantic/sales/pricing/index.tei.md", "pricing", "価格", "価格。", "", nil, nil),
		},
		sourceindex.Index{},
	)
	codes := map[string]int{}
	for _, finding := range index.Findings {
		codes[finding.Code]++
	}
	if codes["FEATURE_INDEX_ENTRY_MISSING"] != 1 || codes["FEATURE_INDEX_ENTRY_NOT_OWNED"] != 1 {
		t.Fatalf("findings=%+v", index.Findings)
	}
	sales := featureByID(t, index, "sales")
	if len(sales.Entries) != 1 || sales.Entries[0].Path != "semantic/sales/order.tei.md" {
		t.Fatalf("entries=%+v", sales.Entries)
	}
}

func TestAnUnknownRequirementIsAnError(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/sales/order.tei.md"),
		[]workspace.FeatureIndex{indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, []string{"customer.customer"})},
		sourceindex.Index{},
	)
	sales := featureByID(t, index, "sales")
	if len(sales.Requires) != 0 || len(findingsByCode(index, "FEATURE_INDEX_REQUIRE_UNKNOWN")) != 1 {
		t.Fatalf("requires=%+v findings=%+v", sales.Requires, index.Findings)
	}
}

func TestUndeclaredObservedEdgesAreOrderedIdenticallyEachBuild(t *testing.T) {
	managed := files("semantic/a/index.tei.md", "semantic/a/a.tei.md", "semantic/b/index.tei.md", "semantic/b/b.tei.md", "semantic/c/index.tei.md", "semantic/c/c.tei.md")
	indexes := []workspace.FeatureIndex{
		indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", nil, nil),
		indexAt("semantic/b/index.tei.md", "b", "B", "B.", "", nil, nil),
		indexAt("semantic/c/index.tei.md", "c", "C", "C.", "", nil, nil),
	}
	sources := sourceindex.Index{References: []sourceindex.Reference{
		definition("b.b", "semantic/b/b.tei.md"),
		definition("c.c", "semantic/c/c.tei.md"),
		usage("b.b", "semantic/a/a.tei.md"),
		usage("c.c", "semantic/a/a.tei.md"),
	}}
	want := ""
	for i := 0; i < 20; i++ {
		index := Build(managed, indexes, sources)
		findings := findingsByCode(index, "FEATURE_INDEX_DEPENDENCY_UNDECLARED")
		if len(findings) != 2 {
			t.Fatalf("findings=%+v", index.Findings)
		}
		got := findings[0].Message + "|" + findings[1].Message
		if want == "" {
			want = got
		} else if got != want {
			t.Fatalf("build %d ordered the same edges differently:\n%s\n%s", i, got, want)
		}
	}
}

func TestADeclaredSubjectRequirementMatchesACrossFeatureUse(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/customer/index.tei.md", "semantic/customer/customer.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, []string{"customer.customer"}),
			indexAt("semantic/customer/index.tei.md", "customer", "顧客", "顧客。", "", nil, nil),
		},
		sourceindex.Index{References: []sourceindex.Reference{
			definition("customer.customer", "semantic/customer/customer.tei.md"),
			usage("customer.customer", "semantic/sales/order.tei.md"),
		}},
	)
	sales := featureByID(t, index, "sales")
	if len(sales.Requires) != 1 || !sales.Requires[0].Observed {
		t.Fatalf("requires=%+v", sales.Requires)
	}
	if len(findingsByCode(index, "FEATURE_INDEX_DEPENDENCY_UNDECLARED")) != 0 {
		t.Fatalf("findings=%+v", index.Findings)
	}
	if len(index.References) != 1 || !index.References[0].Observed {
		t.Fatalf("references=%+v", index.References)
	}
}

func TestObservedCrossFeatureUseWithoutDeclarationIsReported(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/customer/index.tei.md", "semantic/customer/customer.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, nil),
			indexAt("semantic/customer/index.tei.md", "customer", "顧客", "顧客。", "", nil, nil),
		},
		sourceindex.Index{References: []sourceindex.Reference{
			definition("customer.customer", "semantic/customer/customer.tei.md"),
			usage("customer.customer", "semantic/sales/order.tei.md"),
		}},
	)
	findings := findingsByCode(index, "FEATURE_INDEX_DEPENDENCY_UNDECLARED")
	if len(findings) != 1 || !strings.Contains(findings[0].Message, "sales") || !strings.Contains(findings[0].Message, "customer") {
		t.Fatalf("findings=%+v", index.Findings)
	}
	// The observed edge is part of the reference projection even when no
	// requires row declared it. Declared=false is the difference a reader sees.
	if len(index.References) != 1 {
		t.Fatalf("references=%+v", index.References)
	}
	reference := index.References[0]
	if reference.From != "sales" || reference.To != "customer" || reference.Declared || !reference.Observed || len(reference.Evidence) == 0 {
		t.Fatalf("reference=%+v", reference)
	}
}

func TestADeclaredFeatureRequirementWithoutUseIsReported(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/sales/order.tei.md", "semantic/customer/index.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, []string{"customer"}),
			indexAt("semantic/customer/index.tei.md", "customer", "顧客", "顧客。", "", nil, nil),
		},
		sourceindex.Index{},
	)
	sales := featureByID(t, index, "sales")
	if len(sales.Requires) != 1 || sales.Requires[0].Observed {
		t.Fatalf("requires=%+v", sales.Requires)
	}
	if len(findingsByCode(index, "FEATURE_INDEX_DEPENDENCY_UNOBSERVED")) != 1 {
		t.Fatalf("findings=%+v", index.Findings)
	}
}

func TestCoverageWarnsOnlyInsideAnIndexedRoot(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/loose.tei.md", "applications/order-entry/application.tei"),
		[]workspace.FeatureIndex{indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, nil)},
		sourceindex.Index{},
	)
	if index.Coverage.ManagedFiles != 3 || index.Coverage.OwnedFiles != 1 {
		t.Fatalf("coverage=%+v", index.Coverage)
	}
	if len(index.Coverage.Unowned) != 1 || index.Coverage.Unowned[0] != "semantic/loose.tei.md" {
		t.Fatalf("unowned=%v", index.Coverage.Unowned)
	}
	if len(findingsByCode(index, "FEATURE_INDEX_FILE_UNOWNED")) != 1 {
		t.Fatalf("findings=%+v", index.Findings)
	}
}

func TestStructuralMistakesUseTheirOwnFindingCodes(t *testing.T) {
	t.Run("one directory with two entry indexes", func(t *testing.T) {
		index := Build(
			files("semantic/a/index.tei.md", "semantic/a/other.tei.md"),
			[]workspace.FeatureIndex{
				indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", nil, nil),
				indexAt("semantic/a/other.tei.md", "b", "B", "B.", "", nil, nil),
			},
			sourceindex.Index{},
		)
		if len(findingsByCode(index, "FEATURE_INDEX_DUPLICATE_DIR")) != 1 {
			t.Fatalf("findings=%+v", index.Findings)
		}
	})
	t.Run("duplicate entry row", func(t *testing.T) {
		index := Build(
			files("semantic/a/index.tei.md", "semantic/a/x.tei.md"),
			[]workspace.FeatureIndex{indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", []string{"x.tei.md", "x.tei.md"}, nil)},
			sourceindex.Index{},
		)
		if len(findingsByCode(index, "FEATURE_INDEX_ENTRY_DUPLICATE")) != 1 {
			t.Fatalf("findings=%+v", index.Findings)
		}
	})
	t.Run("entry leaves the feature", func(t *testing.T) {
		index := Build(
			files("semantic/a/index.tei.md", "semantic/b/x.tei.md"),
			[]workspace.FeatureIndex{indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", []string{"../b/x.tei.md"}, nil)},
			sourceindex.Index{},
		)
		if len(findingsByCode(index, "FEATURE_INDEX_ENTRY_OUTSIDE")) != 1 {
			t.Fatalf("findings=%+v", index.Findings)
		}
	})
	t.Run("duplicate requirement row", func(t *testing.T) {
		index := Build(
			files("semantic/a/index.tei.md", "semantic/b/index.tei.md"),
			[]workspace.FeatureIndex{
				indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", nil, []string{"b", "b"}),
				indexAt("semantic/b/index.tei.md", "b", "B", "B.", "", nil, nil),
			},
			sourceindex.Index{},
		)
		if len(findingsByCode(index, "FEATURE_INDEX_REQUIRE_DUPLICATE")) != 1 {
			t.Fatalf("findings=%+v", index.Findings)
		}
	})
	t.Run("declared subject is never read", func(t *testing.T) {
		index := Build(
			files("semantic/a/index.tei.md", "semantic/b/index.tei.md", "semantic/b/b.tei.md"),
			[]workspace.FeatureIndex{
				indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", nil, []string{"b.b"}),
				indexAt("semantic/b/index.tei.md", "b", "B", "B.", "", nil, nil),
			},
			sourceindex.Index{References: []sourceindex.Reference{
				definition("b.b", "semantic/b/b.tei.md"),
			}},
		)
		if len(findingsByCode(index, "FEATURE_INDEX_REQUIRE_UNOBSERVED")) != 1 {
			t.Fatalf("findings=%+v", index.Findings)
		}
	})
}

func TestAFeatureAndASubjectWithTheSameIDPreferTheFeatureEdge(t *testing.T) {
	index := Build(
		files("semantic/sales/index.tei.md", "semantic/other/index.tei.md"),
		[]workspace.FeatureIndex{
			indexAt("semantic/sales/index.tei.md", "sales", "販売", "販売。", "", nil, []string{"other"}),
			indexAt("semantic/other/index.tei.md", "other", "他", "他。", "", nil, nil),
		},
		sourceindex.Index{References: []sourceindex.Reference{
			definition("other", "semantic/other/other.tei.md"),
		}},
	)
	sales := featureByID(t, index, "sales")
	if len(sales.Requires) != 1 || sales.Requires[0].Kind != "feature" {
		t.Fatalf("requires=%+v", sales.Requires)
	}
	if len(findingsByCode(index, "FEATURE_INDEX_REQUIRE_AMBIGUOUS")) != 1 {
		t.Fatalf("findings=%+v", index.Findings)
	}
}

// TestOneHundredFeaturesAcrossTenLevelsStayDeterministic is the scale case:
// the first index must not be the only affordable size. The generated tree is
// ten roots, each a chain ten levels deep, so every unit has a directory parent
// and the reading order is the pre-order of that forest.
func TestOneHundredFeaturesAcrossTenLevelsStayDeterministic(t *testing.T) {
	var managed []workspace.ManagedFile
	var indexes []workspace.FeatureIndex
	dir := "semantic"
	parent := ""
	for root := 0; root < 10; root++ {
		dir = "semantic/r" + itoa(root)
		parent = ""
		for depth := 0; depth < 10; depth++ {
			id := "r" + itoa(root)
			if parent != "" {
				id = parent + ".d" + itoa(depth)
			}
			file := dir + "/index.tei.md"
			managed = append(managed, workspace.ManagedFile{Path: file, SourceRoot: "semantic"})
			indexes = append(indexes, indexAt(file, id, "R", "R.", parent, nil, nil))
			dir += "/d" + itoa(depth)
			parent = id
		}
	}
	index := Build(managed, indexes, sourceindex.Index{})
	if len(index.Features) != 100 || len(index.Roots) != 10 || len(index.StartHere) != 100 {
		t.Fatalf("features=%d roots=%d startHere=%d", len(index.Features), len(index.Roots), len(index.StartHere))
	}
	maxDepth := 0
	for _, feature := range index.Features {
		if feature.Depth > maxDepth {
			maxDepth = feature.Depth
		}
	}
	if maxDepth != 9 {
		t.Fatalf("max depth=%d, want 9", maxDepth)
	}
	reversed := append([]workspace.FeatureIndex(nil), indexes...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	other := Build(managed, reversed, sourceindex.Index{})
	if len(other.StartHere) != len(index.StartHere) || other.StartHere[0].ID != index.StartHere[0].ID {
		t.Fatalf("input order changed the reading order")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func TestBuildIsDeterministicForTheSameInventory(t *testing.T) {
	managed := files(
		"semantic/b/index.tei.md", "semantic/b/b.tei.md",
		"semantic/a/index.tei.md", "semantic/a/a.tei.md",
	)
	indexes := []workspace.FeatureIndex{
		indexAt("semantic/b/index.tei.md", "b", "B", "B.", "", nil, nil),
		indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", nil, nil),
	}
	first := Build(managed, indexes, sourceindex.Index{})
	second := Build(managed, []workspace.FeatureIndex{indexes[1], indexes[0]}, sourceindex.Index{})
	if len(first.Features) != len(second.Features) || first.StartHere[0].ID != second.StartHere[0].ID || first.Roots[0] != second.Roots[0] {
		t.Fatalf("order changed the projection:\n%+v\n%+v", first, second)
	}
}

func TestCoverageUsesTheCompleteManifestSourceRoot(t *testing.T) {
	managed := []workspace.ManagedFile{
		{Path: "design/sales/orders/index.tei.md", SourceRoot: "design/sales"},
		{Path: "design/sales/orders/order.tei.md", SourceRoot: "design/sales"},
		{Path: "design/sales/loose.tei.md", SourceRoot: "design/sales"},
		{Path: "design/customer/customer.tei.md", SourceRoot: "design/customer"},
	}
	indexes := []workspace.FeatureIndex{
		indexAt("design/sales/orders/index.tei.md", "orders", "Orders", "Orders.", "", nil, nil),
	}
	index := Build(managed, indexes, sourceindex.Index{})
	if got := index.Coverage.IndexedRoots; len(got) != 1 || got[0] != "design/sales" {
		t.Fatalf("indexed roots=%v", got)
	}
	if got := index.Coverage.Unowned; len(got) != 1 || got[0] != "design/sales/loose.tei.md" {
		t.Fatalf("unowned=%v", got)
	}
	if index.Coverage.OwnedFiles != 2 || len(findingsByCode(index, "FEATURE_INDEX_FILE_UNOWNED")) != 1 {
		t.Fatalf("coverage=%+v findings=%+v", index.Coverage, index.Findings)
	}
}

func TestAmbiguousSubjectKindsDoNotChooseAnOwner(t *testing.T) {
	managed := files("semantic/a/index.tei.md", "semantic/a/use.tei", "semantic/b/index.tei.md", "semantic/b/data.tei", "semantic/c/index.tei.md", "semantic/c/type.tei")
	indexes := []workspace.FeatureIndex{
		indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", nil, []string{"shared.item"}),
		indexAt("semantic/b/index.tei.md", "b", "B", "B.", "", nil, nil),
		indexAt("semantic/c/index.tei.md", "c", "C", "C.", "", nil, nil),
	}
	data := sourceindex.Subject{Kind: "semantic-data", ID: "shared.item"}
	typ := sourceindex.Subject{Kind: "semantic-type", ID: "shared.item"}
	sources := sourceindex.Index{References: []sourceindex.Reference{
		{Subject: data, ArtifactPath: "semantic/b/data.tei", Role: sourceindex.RoleDefinition},
		{Subject: typ, ArtifactPath: "semantic/c/type.tei", Role: sourceindex.RoleDefinition},
		{Subject: data, ArtifactPath: "semantic/a/use.tei", Role: sourceindex.RoleUsage},
		{Subject: typ, ArtifactPath: "semantic/a/use.tei", Role: sourceindex.RoleUsage},
	}}
	for i := 0; i < 20; i++ {
		index := Build(managed, indexes, sources)
		findings := findingsByCode(index, "FEATURE_INDEX_REQUIRE_AMBIGUOUS")
		if len(findings) != 1 || findings[0].Severity != SeverityError || len(featureByID(t, index, "a").Requires) != 0 {
			t.Fatalf("ambiguous requirement resolved: %+v", index)
		}
		if len(index.References) != 2 || index.References[0].To != "b" || index.References[1].To != "c" {
			t.Fatalf("observed references=%+v", index.References)
		}
		for _, ref := range index.References {
			if ref.Declared || !ref.Observed {
				t.Fatalf("ambiguous declaration covered an observed edge: %+v", ref)
			}
		}
		if len(findingsByCode(index, "FEATURE_INDEX_DEPENDENCY_UNDECLARED")) != 2 {
			t.Fatalf("findings=%+v", index.Findings)
		}
	}
}

func TestSubjectRequirementDoesNotObserveAnotherKind(t *testing.T) {
	data := sourceindex.Subject{Kind: "semantic-data", ID: "shared.item"}
	typ := sourceindex.Subject{Kind: "semantic-type", ID: "shared.item"}
	index := Build(
		files("semantic/a/index.tei.md", "semantic/a/use.tei", "semantic/b/index.tei.md", "semantic/b/data.tei"),
		[]workspace.FeatureIndex{
			indexAt("semantic/a/index.tei.md", "a", "A", "A.", "", nil, []string{"shared.item"}),
			indexAt("semantic/b/index.tei.md", "b", "B", "B.", "", nil, nil),
		},
		sourceindex.Index{References: []sourceindex.Reference{
			{Subject: data, ArtifactPath: "semantic/b/data.tei", Role: sourceindex.RoleDefinition},
			{Subject: typ, ArtifactPath: "semantic/a/use.tei", Role: sourceindex.RoleUsage},
		}},
	)
	requires := featureByID(t, index, "a").Requires
	if len(requires) != 1 || requires[0].Observed || len(findingsByCode(index, "FEATURE_INDEX_REQUIRE_UNOBSERVED")) != 1 {
		t.Fatalf("wrong kind observed: %+v", index)
	}
}
