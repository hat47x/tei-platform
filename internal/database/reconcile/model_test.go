package reconcile_test

import (
	"strings"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/reconcile"
	"tei/internal/database/schemadiff"
	"testing"
)

func TestBuildKeepsHistoryAndSchemaAxesSeparate(t *testing.T) {
	db := core.MustCanonicalID("sales_core")
	h := migration.HistoryComparison{Database: db, Entries: []migration.HistoryComparisonEntry{{Database: db, ID: "001", State: migration.RepoApplied}}}
	d := schemadiff.Diff{Database: "sales_core", Changes: []schemadiff.Change{{Kind: schemadiff.AddColumn, Table: "public.orders"}}}
	got := reconcile.Build(db, h, d)
	if len(got.Findings) != 1 || got.Findings[0].Kind != reconcile.FindingSchemaDrift {
		t.Fatalf("got=%#v", got)
	}
}

// The reconciliation result says when the record it compared came from a
// different server than the one the session reached. An empty observation or
// an empty record proves nothing, so nothing is claimed in those cases.
func TestWithHistoryServerReportsOnlyWhenItCanTell(t *testing.T) {
	db := core.MustCanonicalID("sales_core")
	base := reconcile.Build(db, migration.HistoryComparison{Database: db}, schemadiff.Diff{Database: "sales_core"})

	same := reconcile.WithHistoryServer(base, []string{"127.0.0.1:5432"}, "127.0.0.1:5432")
	if len(same.Findings) != 0 {
		t.Fatalf("the same server produced findings: %#v", same.Findings)
	}

	other := reconcile.WithHistoryServer(base, []string{"127.0.0.1:5432"}, "10.0.0.9:5432")
	if len(other.Findings) != 1 || other.Findings[0].Kind != reconcile.FindingHistoryFromAnotherServer {
		t.Fatalf("findings=%#v", other.Findings)
	}
	for _, want := range []string{"127.0.0.1:5432", "10.0.0.9:5432"} {
		if !strings.Contains(other.Findings[0].Detail, want) {
			t.Fatalf("the finding does not name %q: %s", want, other.Findings[0].Detail)
		}
	}

	if unknownRecord := reconcile.WithHistoryServer(base, nil, "127.0.0.1:5432"); len(unknownRecord.Findings) != 0 {
		t.Fatalf("a record with no server produced findings: %#v", unknownRecord.Findings)
	}
	if unknownSession := reconcile.WithHistoryServer(base, []string{"127.0.0.1:5432"}, ""); len(unknownSession.Findings) != 0 {
		t.Fatalf("an unknown session produced findings: %#v", unknownSession.Findings)
	}

	// A record that names several servers is reported with all of them, not
	// reduced to the first one.
	mixed := reconcile.WithHistoryServer(base, []string{"b:1", "a:1", "b:1"}, "c:1")
	if len(mixed.Findings) != 1 || !strings.Contains(mixed.Findings[0].Detail, "a:1, b:1") {
		t.Fatalf("findings=%#v", mixed.Findings)
	}
}
