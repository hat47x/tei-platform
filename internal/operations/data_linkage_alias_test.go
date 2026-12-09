package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/ir"
)

// TestDataLinkageReportsAnAliasThatReachesNoData pins the check this change adds.
//
// The reference workspace declares three aliases but only two produce a link:
// both `order_entry/master` and `repair_intake/customer_master` target
// `master_data`, which is external-observed and declares no persistence mapping.
// Counting the aliases without naming the ones that reached nothing left a reader
// unable to tell "reaches nothing" from "was never examined".
func TestDataLinkageReportsAnAliasThatReachesNoData(t *testing.T) {
	surface, err := DataLinkageWorkspace("../../reference/workspace", "")
	if err != nil {
		t.Fatalf("derive from the reference workspace: %v", err)
	}

	// Every declared alias is either a link or a named gap. The distinct
	// (application, alias) pairs across both lists must equal the declaration
	// count exactly — an alias can appear in neither list only if it was
	// silently dropped.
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

	found := false
	for _, gap := range surface.UnlinkedAliases {
		if gap.Subject != "order_entry/master" && gap.Subject != "repair_intake/customer_master" {
			continue
		}
		found = true
		if gap.Reason != "alias-reaches-no-data" {
			t.Fatalf("%s reason=%q", gap.Subject, gap.Reason)
		}
		if gap.Detail == "" {
			t.Fatalf("%s carries no detail, so the reader cannot act on it", gap.Subject)
		}
	}
	if !found {
		t.Fatalf("no unlinked alias was reported: %+v", surface.UnlinkedAliases)
	}
}

// aliasWorldWhereEveryAliasReachesData is linkageWorld without the archive
// alias, whose required contract the database deliberately does not declare. Both
// remaining aliases cover a mapped Data, so every alias produces a link.
func aliasWorldWhereEveryAliasReachesData() ir.World {
	world := linkageWorld()
	for i := range world.Applications {
		var kept []application.DatabaseRequirement
		for _, requirement := range world.Applications[i].Databases {
			if requirement.Alias == "archive" {
				continue
			}
			kept = append(kept, requirement)
		}
		world.Applications[i].Databases = kept
	}
	return world
}

// TestDataLinkageReportsNoUnlinkedAliasWhenEveryAliasReachesData pins the other
// side. A workspace whose every alias produces a link must report no gap, or the
// field would be noise rather than a signal.
func TestDataLinkageReportsNoUnlinkedAliasWhenEveryAliasReachesData(t *testing.T) {
	surface := DeriveDataLinkageSurface(aliasWorldWhereEveryAliasReachesData(), "")
	if len(surface.Links) == 0 {
		t.Fatal("the fixture declares links")
	}
	if len(surface.UnlinkedAliases) != 0 {
		t.Fatalf("unlinkedAliases=%+v, want none", surface.UnlinkedAliases)
	}
}

// TestDataLinkageCountsEveryAliasExactlyOnce pins the accounting rule the new
// field makes checkable: an alias is counted once whether or not it reaches Data.
func TestDataLinkageCountsEveryAliasExactlyOnce(t *testing.T) {
	surface := DeriveDataLinkageSurface(linkageWorld(), "")
	if surface.Declarations.Aliases == 0 {
		t.Fatal("the fixture declares aliases")
	}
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
}
