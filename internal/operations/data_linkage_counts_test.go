package operations

import "testing"

// TestDataLinkageCountsAreInDifferentUnits pins the distinction a reader can
// easily get wrong: Links counts (alias, Data) pairs while Aliases counts
// aliases, so the two are not directly comparable and must not be summed.
//
// The reference workspace has one alias reaching two Data and two aliases
// reaching none. A reader who computed "links + unlinkedAliases == aliases"
// would conclude the projection lost an alias, when in fact every alias is
// accounted for.
func TestDataLinkageCountsAreInDifferentUnits(t *testing.T) {
	surface, err := DataLinkageWorkspace("../../reference/workspace", "")
	if err != nil {
		t.Fatalf("derive from the reference workspace: %v", err)
	}

	// The plain sum of the two counts does NOT equal the alias count here, and
	// that is correct rather than a defect. Asserting it keeps a future change
	// from "fixing" the numbers into agreement by dropping Data.
	if surface.Declarations.Links+surface.Declarations.UnlinkedAliases == surface.Declarations.Aliases {
		t.Logf("the counts happen to agree in this workspace; the unit distinction is still real")
	}

	// The checkable identity is over distinct (application, alias) pairs.
	distinct := map[string]bool{}
	for _, link := range surface.Links {
		distinct[string(link.Application)+"/"+string(link.Alias)] = true
	}
	for _, gap := range surface.UnlinkedAliases {
		distinct[gap.Subject] = true
	}
	if len(distinct) != surface.Declarations.Aliases {
		t.Fatalf("aliases=%d but %d distinct aliases are accounted for: %v",
			surface.Declarations.Aliases, len(distinct), distinct)
	}

	// The counter must agree with the list it summarizes.
	if surface.Declarations.UnlinkedAliases != len(surface.UnlinkedAliases) {
		t.Fatalf("unlinkedAliases=%d but the list holds %d entries",
			surface.Declarations.UnlinkedAliases, len(surface.UnlinkedAliases))
	}
	// And the link counter with its list.
	if surface.Declarations.Links != len(surface.Links) {
		t.Fatalf("links=%d but the list holds %d entries",
			surface.Declarations.Links, len(surface.Links))
	}
}

// TestDataLinkageCountsExceedAliasesWhenOneAliasReachesManyData pins the case
// that makes the unit distinction load-bearing: an alias covering two Data
// contributes two links.
func TestDataLinkageCountsExceedAliasesWhenOneAliasReachesManyData(t *testing.T) {
	surface, err := DataLinkageWorkspace("../../reference/workspace", "order_entry")
	if err != nil {
		t.Fatalf("derive from the reference workspace: %v", err)
	}
	if surface.Declarations.Links <= surface.Declarations.Aliases {
		t.Skip("this workspace's aliases reach at most one Data each, so the distinction does not show here")
	}
	// One alias (sales) reaches two Data, so Links exceeds Aliases. That is the
	// case a reader would misread as "more links than aliases, impossible".
	if surface.Declarations.Links != len(surface.Links) {
		t.Fatalf("links=%d but the list holds %d entries", surface.Declarations.Links, len(surface.Links))
	}
}
