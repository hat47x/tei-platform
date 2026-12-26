package submit_test

import (
	"testing"

	"tei/internal/security/effectcommit/submit"
)

// TestOutcomeMappingKeepsEveryDispositionVisible fixes U6's smallest step: the
// table states the current reading of every disposition, and a disposition with no
// declared outcome is listed as unmapped rather than silently dropped.
func TestOutcomeMappingKeepsEveryDispositionVisible(t *testing.T) {
	declared := []string{"saved", "conflict", "not_sent"}
	reading := map[submit.Disposition]string{
		submit.Committed:    "saved",
		submit.Replayed:     "saved",
		submit.NotCommitted: "conflict",
		// Uncertain, Failed and NotRecorded are deliberately left out.
	}
	table := submit.BuildOutcomeMapping(declared, reading)
	if table.SchemaVersion != "tei.effectcommit.outcome-mapping/v0" {
		t.Fatalf("schemaVersion=%q", table.SchemaVersion)
	}
	if table.Effect != "read-only" {
		t.Fatalf("effect=%q", table.Effect)
	}
	if len(table.Dispositions) != len(submit.Dispositions) {
		t.Fatalf("dispositions=%d", len(table.Dispositions))
	}
	for _, meaning := range table.Dispositions {
		if meaning.Reason == "" {
			t.Fatalf("disposition %s has no reading", meaning.Disposition)
		}
		// EffectKnown is false exactly for the ones that do not establish the effect.
		wantKnown := meaning.Disposition != submit.Uncertain && meaning.Disposition != submit.Failed && meaning.Disposition != submit.NotRecorded
		if meaning.EffectKnown != wantKnown {
			t.Fatalf("disposition %s effectKnown=%v", meaning.Disposition, meaning.EffectKnown)
		}
	}
	if len(table.Mappings) != 3 {
		t.Fatalf("mappings=%+v", table.Mappings)
	}
	// The three dispositions the reading left out must be visible as unmapped.
	wantUnmapped := map[submit.Disposition]bool{
		submit.Uncertain: true, submit.Failed: true, submit.NotRecorded: true,
	}
	if len(table.Unmapped) != len(wantUnmapped) {
		t.Fatalf("unmapped=%v", table.Unmapped)
	}
	for _, disposition := range table.Unmapped {
		if !wantUnmapped[disposition] {
			t.Fatalf("unexpected unmapped disposition %s", disposition)
		}
	}
	// An operation that maps uncertain to a success outcome must not be possible:
	// the reading names an outcome the operation declares, but uncertain is not a
	// business outcome, so the table keeps it out of the mapping while the reason
	// says why.
	for _, mapping := range table.Mappings {
		if mapping.Disposition == submit.Uncertain || mapping.Disposition == submit.Failed {
			t.Fatalf("a non-business disposition was mapped: %+v", mapping)
		}
		if mapping.Reason == "" {
			t.Fatalf("mapping %s has no reason", mapping.Disposition)
		}
	}
	// The authority limits say this is not an approval.
	found := false
	for _, limit := range table.AuthorityLimits {
		if limit == "the-table-records-the-current-reading-not-an-owner-approval" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the table does not state that it is not an approval: %v", table.AuthorityLimits)
	}
}

// TestOutcomeMappingRefusesAnUndeclaredOutcome fixes the fail-closed side: a
// reading that names an outcome the operation never declares is not accepted as a
// mapping.
func TestOutcomeMappingRefusesAnUndeclaredOutcome(t *testing.T) {
	table := submit.BuildOutcomeMapping([]string{"saved"}, map[submit.Disposition]string{
		submit.Committed: "saved",
		submit.Replayed:  "replayed-but-never-declared",
	})
	if len(table.Mappings) != 1 || table.Mappings[0].Disposition != submit.Committed {
		t.Fatalf("mappings=%+v", table.Mappings)
	}
	found := false
	for _, disposition := range table.Unmapped {
		if disposition == submit.Replayed {
			found = true
		}
	}
	if !found {
		t.Fatalf("an undeclared outcome was accepted: %+v", table)
	}
}

// TestDispositionsCoverBothEntries fixes the entry-point vocabularies: Execute and
// Lookup cannot answer the same set, and neither may omit a disposition the other
// has without saying so.
func TestDispositionsCoverBothEntries(t *testing.T) {
	all := map[submit.Disposition]bool{}
	for _, disposition := range submit.Dispositions {
		all[disposition] = true
	}
	for _, disposition := range append(append([]submit.Disposition(nil), submit.ExecuteDispositions...), submit.LookupDispositions...) {
		if !all[disposition] {
			t.Fatalf("entry vocabulary names %s, which is not a disposition", disposition)
		}
	}
	// Lookup does not write, so it cannot report Committed, NotCommitted or Uncertain.
	for _, disposition := range submit.LookupDispositions {
		if disposition == submit.Committed || disposition == submit.NotCommitted || disposition == submit.Uncertain {
			t.Fatalf("lookup vocabulary includes %s", disposition)
		}
	}
	for _, disposition := range submit.Dispositions {
		if !disposition.Valid() {
			t.Fatalf("disposition %s is not valid", disposition)
		}
	}
}
