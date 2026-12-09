package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/typemapping"
)

// The reference Workspace is TEI's own shipped example, so a disagreement
// between its declared storage and the table's proposal is a disagreement
// between two things TEI ships. Measured with `tei type-storage -workspace
// reference/workspace`, there are exactly four:
//
//	sales.order.customer_id          stored int64, proposed varchar
//	sales.order.external_id          stored varchar, proposed text
//	sales.order.order_id             stored int64, proposed varchar
//	sales.order_line.order_line_id   stored int64, proposed varchar
//
// All four are `declared-convention`, not `exact`, so the command is not
// reporting disagreement about whether meaning survives — it is reporting that
// the author chose a storage the table would not have proposed. The expected set
// below is written from that measurement.
//
// The int64 identifier choice has a measured cost: on PostgreSQL 17.12,
// `'007'::int8` is 7 (the leading zero is silently lost) and `'A-42'::int8` is
// refused ("invalid input syntax for type bigint"). So the shipped example can
// hold neither a zero-padded identifier nor a non-numeric one. That is the
// `declared-convention` note, and it is stated here rather than left implicit.
func TestTheReferenceWorkspaceDisagreesWithTheProposalInExactlyFourPlaces(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	outPath := filepath.Join(t.TempDir(), "type-storage.json")
	if err := runTypeStorageCommand(root, "", outPath); err != nil {
		t.Fatalf("type-storage: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var answer storageProposal
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("the answer is not JSON: %v", err)
	}
	if answer.Workspace == nil {
		t.Fatal("no workspace answer")
	}

	type drift struct {
		attribute   string
		stored      persistence.StorageType
		proposed    persistence.StorageType
		wantMeaning typemapping.Meaning
	}
	want := []drift{
		{"sales.order.customer_id", persistence.StorageInt64, persistence.StorageVarchar, typemapping.MeaningDeclaredConvention},
		{"sales.order.external_id", persistence.StorageVarchar, persistence.StorageText, typemapping.MeaningDeclaredConvention},
		{"sales.order.order_id", persistence.StorageInt64, persistence.StorageVarchar, typemapping.MeaningDeclaredConvention},
		{"sales.order_line.order_line_id", persistence.StorageInt64, persistence.StorageVarchar, typemapping.MeaningDeclaredConvention},
	}

	if len(answer.Workspace.StoredButNotProposed) != len(want) {
		t.Fatalf("the reference Workspace disagrees in %d places (%v); the measured count is %d",
			len(answer.Workspace.StoredButNotProposed), answer.Workspace.StoredButNotProposed, len(want))
	}

	seen := map[string]storageDrift{}
	for _, d := range answer.Workspace.StoredButNotProposed {
		seen[string(d.Attribute)] = d
	}
	for _, w := range want {
		d, ok := seen[w.attribute]
		if !ok {
			t.Errorf("%s is not reported as a disagreement", w.attribute)
			continue
		}
		if d.Stored != w.stored {
			t.Errorf("%s: stored %q, want %q", w.attribute, d.Stored, w.stored)
		}
		if d.Proposed != w.proposed {
			t.Errorf("%s: proposed %q, want %q", w.attribute, d.Proposed, w.proposed)
		}
		// Nothing here is `exact`. If a line becomes exact, the command is
		// claiming the stored form preserves the meaning outright, which the
		// measurement above contradicts.
		if d.Meaning != w.wantMeaning {
			t.Errorf("%s: meaning %q, want %q", w.attribute, d.Meaning, w.wantMeaning)
		}
		if d.Meaning == typemapping.MeaningExact {
			t.Errorf("%s is reported as exact; the measured meaning is declared-convention", w.attribute)
		}
	}
}
