package receiptjournal_test

import (
	"strings"
	"testing"

	"tei/internal/receiptjournal"
)

// The expectations here are written from the Owner decision of 2026-12-12
// (#8096): the deployment names the table from the generated application's
// startup settings, this package never creates schema, and a name it cannot
// state safely is a configuration error rather than a guess.

func TestANameThisPackageCanStateIsAccepted(t *testing.T) {
	for _, name := range []string{"receipts", "public.receipts", "receipt_journal", "receipts2"} {
		table, err := receiptjournal.New(name)
		if err != nil {
			t.Fatalf("%q was refused: %v", name, err)
		}
		if string(table) != name {
			t.Fatalf("table = %q, want %q", table, name)
		}
	}
}

func TestANameThisPackageCannotStateIsRefused(t *testing.T) {
	cases := []struct {
		name   string
		banned string
	}{
		{"", "needs a table name"},
		{"public.", "empty part"},
		{".receipts", "empty part"},
		{"a.b.c", "one schema-qualified name"},
		{"public.receipts; drop table x", "plain identifier"},
		{`public."receipts"`, "plain identifier"},
		{"public.re-ceipts", "plain identifier"},
	}
	for _, c := range cases {
		_, err := receiptjournal.New(c.name)
		if err == nil {
			t.Fatalf("%q was accepted", c.name)
		}
		if !strings.Contains(err.Error(), c.banned) {
			t.Fatalf("%q refused with %q, want it to name %q", c.name, err.Error(), c.banned)
		}
	}
}

func TestTheDDLIsReturnedNotExecuted(t *testing.T) {
	table, err := receiptjournal.New("public.receipts")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ddl := table.DDL()
	for _, want := range []string{"CREATE TABLE IF NOT EXISTS public.receipts", "operation_id text PRIMARY KEY", "request_digest text NOT NULL", "outcome text NOT NULL", "recorded_at timestamptz NOT NULL"} {
		if !strings.Contains(ddl, want) {
			t.Fatalf("the DDL does not state %q:\n%s", want, ddl)
		}
	}
	// The DDL is a string this package hands back: nothing in the package owns a
	// connection, so a composition that ran it would be inventing schema.
	if strings.Contains(ddl, "DROP") || strings.Contains(ddl, "ALTER") {
		t.Fatalf("the DDL goes beyond creating the table:\n%s", ddl)
	}
}

func TestARecordNeedsThePartsAReplayIsToldFromADifferentRequestBy(t *testing.T) {
	table, err := receiptjournal.New("public.receipts")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_ = table // the checks below are the value-level contract of Record
	for _, c := range []struct {
		name    string
		receipt receiptjournal.Receipt
		want    string
	}{
		{"no identity", receiptjournal.Receipt{RequestDigest: "sha256:x", Outcome: "updated"}, "operation identity"},
		{"no request digest", receiptjournal.Receipt{OperationID: "op", Outcome: "updated"}, "request"},
		{"no outcome", receiptjournal.Receipt{OperationID: "op", RequestDigest: "sha256:x"}, "outcome"},
	} {
		err := table.Record(nil, nil, c.receipt)
		if err == nil {
			t.Fatalf("%s was accepted", c.name)
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s refused with %q, want it to name %q", c.name, err.Error(), c.want)
		}
	}
}
