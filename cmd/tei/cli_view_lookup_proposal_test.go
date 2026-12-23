package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/semantic"
)

// lookupOutputFixture is the reference fixture whose record Pattern also
// declares what the selected customer row proposes for the delivery items.
func lookupOutputFixture(t *testing.T) string {
	t.Helper()
	root := referenceFixtureCopy(t)
	replaceInFixture(t, filepath.Join(root, "applications", "sale_entry", "patterns", "order-record.tei"),
		"lookup sale_entry.customer_reference sale.customer.customer_id",
		"lookup sale_entry.customer_reference sale.customer.customer_id {\n output sale.customer.postal_code -> sale.order.ship_postal\n output sale.customer.phone -> sale.order.ship_phone\n }")
	return root
}

func replaceInFixture(t *testing.T, path, from, to string) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(text), from) != 1 {
		t.Fatalf("%s does not hold %q exactly once", path, from)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(text), from, to, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func viewLookupProposal(root, format string, inputs ...string) (int, string, error) {
	args := []string{"-workspace", root, "-application", "sale_entry", "-pattern", "sale_entry.order_record", "-environment", "development", "-format", format}
	for _, input := range inputs {
		args = append(args, "-input", input)
	}
	var out bytes.Buffer
	code, err := runViewCommand(args, &out)
	return code, out.String(), err
}

func TestLookupProposalRefusesBeforeConnecting(t *testing.T) {
	t.Setenv("TEI_VIEW_PG_DSN", "")
	root := lookupOutputFixture(t)
	for label, c := range map[string]struct {
		format string
		inputs []string
		code   int
	}{
		"no key":            {"json", nil, 2},
		"a name, not a key": {"json", []string{"sale.customer.name=Hanako"}, 2},
		"print":             {"print", []string{"sale.order.customer_id=C-1"}, 2},
		"no database":       {"json", []string{"sale.order.customer_id=C-1"}, 1},
	} {
		if code, out, _ := viewLookupProposal(root, c.format, c.inputs...); code != c.code || strings.Contains(out, `"items"`) {
			t.Errorf("%s: code=%d want %d out=%s", label, code, c.code, out)
		}
	}
}

func TestLookupProposalStates(t *testing.T) {
	outputs := []application.InteractionLookupOutput{
		{SourceAttribute: "c.a", Item: "o.a"}, {SourceAttribute: "c.b", Item: "o.b"},
		{SourceAttribute: "c.c", Item: "o.c"}, {SourceAttribute: "c.d", Item: "o.d"},
	}
	long := strings.Repeat("長", 300)
	read := referenceRead{RowCount: 1, Keys: []referenceKeyRead{{TargetAttribute: "c.id", MatchedInRow: true}},
		Rows: []map[string]any{{"c.id": "1", "c.name": "undeclared", "c.a": long, "c.b": "", "c.c": nil}}}
	got, err := proposeLookupOutputs(read, "a.order", outputs)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(got.Items)
	want := `[{"item":"o.a","sourceAttribute":"c.a","state":"value","value":"` + long + `"},` +
		`{"item":"o.b","sourceAttribute":"c.b","state":"value","value":""},` +
		`{"item":"o.c","sourceAttribute":"c.c","state":"no-value"},` +
		`{"item":"o.d","sourceAttribute":"c.d","state":"not-returned"}]`
	if string(encoded) != want {
		t.Fatalf("items=%s", encoded)
	}
	read.Keys[0].MatchedInRow = false
	if got, err := proposeLookupOutputs(read, "a.order", outputs); err == nil || len(got.Items) != 0 {
		t.Fatalf("a row that does not show the selected key was proposed: %+v", got)
	}
	read.RowCount, read.Rows = 0, nil
	if got, err := proposeLookupOutputs(read, "a.order", outputs); err != nil || got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("no row is an empty answer, not a failure: %+v err=%v", got, err)
	}
}

// The text says a moment as the JSON does, and a line break stays inside its value.
func TestLookupProposalTextWritesValuesUnambiguously(t *testing.T) {
	moment := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("", 9*3600))
	var out bytes.Buffer
	if _, err := writeLookupProposalText(&out, lookupProposal{RowCount: 1, Items: []lookupProposalItem{
		{Item: "o.at", SourceAttribute: "c.at", State: lookupValue, Value: moment},
		{Item: "o.memo", SourceAttribute: "c.memo", State: lookupValue, Value: "a\nrows: 0"},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"o.at <- c.at: value 2026-01-02T03:04:05+09:00\n", `o.memo <- c.memo: value "a\nrows: 0"`} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("want %q in\n%s", want, out.String())
		}
	}
}

// With two lookups that declare outputs, the given key names decide which one
// is read; naming neither or both is refused instead of guessed.
func TestLookupProposalSelectsTheLookupByItsKey(t *testing.T) {
	loaded := loadReferenceFixture(t, lookupOutputFixture(t))
	world := loaded.World
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			data := &world.Semantics[i].Data[j]
			if data.ID == "sale.order" {
				payer := data.Relations[0]
				payer.ID, payer.Keys = "sale.order.payer", append(payer.Keys[:0:0], payer.Keys...)
				payer.Keys[0].SourceAttribute = "sale.order.payer_id"
				data.Relations = append(data.Relations, payer)
			}
		}
	}
	world.Applications[0].Patterns = append(world.Applications[0].Patterns,
		application.Pattern{ID: "sale_entry.payer_reference", Kind: application.PatternReference, Relation: "sale.order.payer"})
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if data := &world.Semantics[i].Data[j]; data.ID == "sale.order" {
				// Its key contains the customer key.
				branch := data.Relations[0]
				branch.ID = "sale.order.branch"
				branch.Keys = append(branch.Keys[:1:1], semantic.RelationKey{SourceAttribute: "sale.order.branch_no", TargetAttribute: "sale.customer.name"})
				data.Relations = append(data.Relations, branch)
			}
		}
	}
	world.Applications[0].Patterns = append(world.Applications[0].Patterns,
		application.Pattern{ID: "sale_entry.branch_reference", Kind: application.PatternReference, Relation: "sale.order.branch"})
	order := []core.CanonicalID{"sale_entry.customer_reference", "sale_entry.payer_reference", "sale_entry.branch_reference"}
	for _, c := range []struct {
		names []string
		want  core.CanonicalID
	}{
		{[]string{"sale.order.customer_id"}, order[0]},
		{[]string{"sale.order.payer_id"}, order[1]},
		{[]string{"sale.order.customer_id", "sale.order.branch_no"}, order[2]},
		{[]string{"sale.order.branch_no"}, ""},
		{nil, ""},
		{[]string{"sale.order.customer_id", "sale.order.payer_id"}, ""},
	} {
		inputs := map[string]string{}
		for _, name := range c.names {
			inputs[name] = "C-1"
		}
		if got, err := selectedLookup(world, "sale_entry", order, inputs); got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%v: got %q err=%v", c.names, got, err)
		}
	}
}

func TestLookupProposalPageNeedsTheWholeKey(t *testing.T) {
	world := loadReferenceFixture(t, lookupOutputFixture(t)).World
	proposal := lookupProposal{Application: "sale_entry", Pattern: "sale_entry.order_record", RowCount: 1}
	var page bytes.Buffer
	if _, err := writeLookupProposalHTML(&page, world, proposal, map[string]string{"sale.order.customer_id": "C-1", "sale.order.branch_no": "2"}, nil); err == nil ||
		!strings.Contains(err.Error(), "sale.order.branch_no") || page.Len() != 0 {
		t.Fatalf("a key part missing from the page was dropped: err=%v page=%s", err, page.String())
	}
	// The browser drops a line break from the read-only key and would submit another key.
	if _, err := writeLookupProposalHTML(&page, world, proposal, map[string]string{"sale.order.customer_id": "C\n1"}, nil); err == nil || page.Len() != 0 {
		t.Fatalf("a key the page cannot hold was shown: err=%v page=%s", err, page.String())
	}
}

// checkLookupProposalOnRealPostgreSQL runs inside the reference read's real
// PostgreSQL test, on the table that test prepared.
func checkLookupProposalOnRealPostgreSQL(t *testing.T, db *sql.DB, digest func() string) {
	root := lookupOutputFixture(t)
	if _, err := db.ExecContext(context.Background(), "INSERT INTO public.customers (customer_id, name, postal_code, phone) VALUES ('C-3','Hanako','','03-0000')"); err != nil {
		t.Fatal(err)
	}
	before := digest()
	propose := func(root, key string) (int, lookupProposal, string) {
		code, out, _ := viewLookupProposal(root, "json", "sale.order.customer_id="+key)
		var report struct {
			OK     bool           `json:"ok"`
			Result lookupProposal `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil || report.OK != (code == 0) {
			t.Fatalf("code=%d err=%v out=%s", code, err, out)
		}
		return code, report.Result, out
	}
	// Three customers share one display name; only the selected key decides.
	for key, want := range map[string][2]lookupProposalItem{
		"C-1": {{State: "value", Value: "100-0001"}, {State: "no-value"}},
		"C-2": {{State: "value", Value: "200-0002"}, {State: "no-value"}},
		"C-3": {{State: "value", Value: ""}, {State: "value", Value: "03-0000"}},
	} {
		want[0].Item, want[0].SourceAttribute = "sale.order.ship_postal", "sale.customer.postal_code"
		want[1].Item, want[1].SourceAttribute = "sale.order.ship_phone", "sale.customer.phone"
		code, got, out := propose(root, key)
		if code != 0 || got.RowCount != 1 || len(got.Items) != 2 || got.Items[0] != want[0] || got.Items[1] != want[1] || strings.Contains(out, "Hanako") {
			t.Errorf("%s: code=%d out=%s", key, code, out)
		}
	}
	if code, got, out := propose(root, "C-9"); code != 1 || len(got.Items) != 0 {
		t.Errorf("no row under a one contract: code=%d out=%s", code, out)
	}
	optional := lookupOutputFixture(t)
	replaceInFixture(t, filepath.Join(optional, "databases", "sale_core", "contracts", "customer.tei"), "result sale.customer one", "result sale.customer zero-or-one")
	if code, got, out := propose(optional, "C-9"); code != 0 || got.RowCount != 0 || got.Items == nil || len(got.Items) != 0 {
		t.Errorf("no row under a zero-or-one contract: code=%d out=%s", code, out)
	}
	if code, page, err := viewLookupProposal(root, "html", "sale.order.customer_id=C-1"); code != 0 ||
		!strings.Contains(page, `name="sale.order.customer_id" type="text" value="C-1" readonly>`) ||
		!strings.Contains(page, `name="sale.order.ship_postal" type="text" value="100-0001">`) ||
		!strings.Contains(page, "提案なし: sale.customer.phone に値がありません") || !strings.Contains(page, "まだ保存されていません") {
		t.Errorf("entry page: code=%d err=%v page=%s", code, err, page)
	}
	// Changing the customer keeps what was typed, also an emptied item, and moves the rest.
	for _, c := range []struct{ typed, postal, phone string }{
		{"sale.order.ship_phone=090", "200-0002", "090"},
		{"sale.order.ship_postal=", "", ""},
	} {
		code, page, err := viewLookupProposal(root, "html", "sale.order.customer_id=C-2", c.typed)
		if code != 0 || !strings.Contains(page, `name="sale.order.ship_postal" type="text" value="`+c.postal+`">`) ||
			!strings.Contains(page, `name="sale.order.ship_phone" type="text" value="`+c.phone+`">`) || strings.Contains(page, "100-0001") {
			t.Errorf("%s: code=%d err=%v page=%s", c.typed, code, err, page)
		}
	}
	if code, out, _ := viewLookupProposal(root, "json", "sale.order.customer_id=C-2", "sale.order.ship_phone=090"); code != 2 {
		t.Errorf("json answers the key only: code=%d out=%s", code, out)
	}
	// SQL that ignores the key answers with another customer's row.
	unfiltered := lookupOutputFixture(t)
	realization := filepath.Join(unfiltered, "databases", "sale_core", "query-realizations", "customer-find-by-key.sql")
	text, err := os.ReadFile(realization)
	if err != nil {
		t.Fatal(err)
	}
	where := strings.Index(strings.ToUpper(string(text)), "WHERE")
	if where < 0 {
		t.Fatal("the fixture SQL has no WHERE to change")
	}
	if err := os.WriteFile(realization, []byte(string(text)[:where]+"WHERE CAST(:customer_id AS text) IS NOT NULL ORDER BY 1 LIMIT 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, out := propose(unfiltered, "C-2"); code != 1 || strings.Contains(out, "100-0001") {
		t.Errorf("another customer's values were proposed: code=%d out=%s", code, out)
	}
	if digest() != before {
		t.Error("a proposal changed the table")
	}
}
