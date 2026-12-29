package reconcile_test

import (
	"testing"

	"tei/internal/database/changeclass"
	"tei/internal/database/physical"
	"tei/internal/database/reconcile"
)

// #6076: can the existing judgement answer "can the reverted Source read this database"?
func TestReview6076Controls(t *testing.T) {
	snap := func(cols ...physical.Column) physical.SchemaSnapshot {
		return physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{Schema: "public", Name: "orders", Kind: physical.TableKindTable, Columns: cols}}}
	}
	id := column("id", "pg_catalog.int8", false)
	amount := column("amount", "pg_catalog.int8", true)
	short := column("currency", "pg_catalog.varchar(3)", true)
	long := column("currency", "pg_catalog.varchar(8)", true)
	old := snap(id, amount, short)
	for _, c := range []struct {
		name  string
		newer physical.SchemaSnapshot
	}{
		{"column added", snap(id, amount, short, column("note", "pg_catalog.text", true))},
		{"required column added", snap(id, amount, short, column("note", "pg_catalog.text", false))},
		{"varchar widened", snap(id, amount, long)},
		{"column removed", snap(id, short)},
		{"data only", snap(id, amount, short)},
	} {
		forward := reconcile.BuildCompatibility(compare(t, c.newer, old), changeclass.Facts{})
		backward := reconcile.BuildCompatibility(compare(t, old, c.newer), changeclass.Facts{})
		t.Logf("SAYS %s | old->new=%s (%s) | new->old=%s", c.name, forward.Verdict, forward.Reason, backward.Verdict)
	}
}
