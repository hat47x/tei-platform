package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// customerListFixture adds a list of customers to the Application whose order
// record looks a customer up.
func customerListFixture(t *testing.T) string {
	t.Helper()
	root := lookupOutputFixture(t)
	app := filepath.Join(root, "applications", "sale_entry")
	replaceInFixture(t, filepath.Join(app, "application.tei"), "uses semantic sale\n", "uses semantic sale\n    uses validation sale.customer.name_stated\n")
	for path, text := range map[string]string{
		filepath.Join(root, "semantic", "sale", "customer-rules.tei.md"): "# 顧客の規則\n\n```tei\nnamespace sale\n\nrule sale.customer.name_stated:\n  sale.customer.name is required if sale.customer.customer_id\n```\n",
		filepath.Join(app, "patterns", "customer-list.tei"):              "pattern sale_entry.customer_list browse {\n    data sale.customer\n    query sale_entry.customer_list\n}\n",
		filepath.Join(app, "queries", "customer_list.tei"):               "query sale_entry.customer_list {\n    datasource main\n    sql postgres file \"customer_list.sql\"\n    result {\n        column customer_id -> sale.customer.customer_id\n        column name -> sale.customer.name\n    }\n}\n",
		filepath.Join(app, "queries", "customer_list.sql"):               "SELECT customer_id, name FROM public.customers ORDER BY customer_id\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestBrowseSelectionTargetsFollowTheDeclaredLookup(t *testing.T) {
	world := loadReferenceFixture(t, customerListFixture(t)).World
	targets := browseSelectionTargets(world, "sale_entry", "sale.customer")
	if len(targets) != 1 || targets[0].pattern != "sale_entry.order_record" || targets[0].lookup != "sale_entry.customer_reference" {
		t.Fatalf("targets=%+v", targets)
	}
	// Neither another Data nor a lookup that proposes nothing is a target.
	if got := browseSelectionTargets(world, "sale_entry", "sale.order"); len(got) != 0 {
		t.Fatalf("a list of orders does not select a customer: %+v", got)
	}
	if got := browseSelectionTargets(loadReferenceFixture(t, referenceFixture).World, "sale_entry", "sale.customer"); len(got) != 0 {
		t.Fatalf("a lookup without output has no entry page: %+v", got)
	}
	present := func(value any) map[string]destinationField {
		return map[string]destinationField{"sale.customer.customer_id": {State: "present", Value: value}, "sale.customer.name": {State: "present", Value: "Hanako"}}
	}
	for _, value := range []string{"C-1", "007", " a=b\n' ", "C-1  "} {
		got := selectionOf(world, targets[0], present(value))
		if len(got.Inputs) != 1 || got.Inputs["sale.order.customer_id"] != value || got.Reason != "" {
			t.Errorf("%q: %+v", value, got)
		}
	}
	for label, fields := range map[string]map[string]destinationField{
		"empty": present(""), "bytes": present([]byte("C-1")), "null": {"sale.customer.customer_id": {State: "null"}}, "left out": {},
	} {
		if got := selectionOf(world, targets[0], fields); got.Inputs != nil || !strings.Contains(got.Reason, "sale.customer.customer_id") {
			t.Errorf("%s: %+v", label, got)
		}
	}
}

// A row that holds only a part of a composite key selects nothing.
func TestBrowseSelectionNeedsTheWholeKey(t *testing.T) {
	world := loadReferenceFixture(t, customerListFixture(t)).World
	target := browseSelectionTargets(world, "sale_entry", "sale.customer")[0]
	target.relation.Keys = append(slices.Clone(target.relation.Keys), semantic.RelationKey{SourceAttribute: "sale.order.ship_postal", TargetAttribute: "sale.customer.postal_code"})
	fields := map[string]destinationField{"sale.customer.customer_id": {State: "present", Value: "C-1"}, "sale.customer.postal_code": {State: "null"}}
	if got := selectionOf(world, target, fields); got.Inputs != nil || !strings.Contains(got.Reason, "sale.customer.postal_code") {
		t.Fatalf("a partial key was offered: %+v", got)
	}
	fields["sale.customer.postal_code"] = destinationField{State: "present", Value: "100-0001"}
	if got := selectionOf(world, target, fields); len(got.Inputs) != 2 || got.Inputs["sale.order.customer_id"] != "C-1" || got.Inputs["sale.order.ship_postal"] != "100-0001" {
		t.Fatalf("selection=%+v", got)
	}
}

func TestSelectionKeyTextIsTheSpellingTheReadAccepts(t *testing.T) {
	moment := time.Date(2026, 1, 2, 3, 4, 5, 600, time.FixedZone("", 9*3600))
	for _, c := range []struct {
		storage persistence.StorageType
		value   any
		want    string
	}{
		{persistence.StorageInt64, int64(-7), "-7"}, {persistence.StorageBoolean, false, "false"}, {persistence.StorageDecimal, "12.30", "12.30"},
		{persistence.StorageDate, moment, "2026-01-02"}, {persistence.StorageDateTimeTZ, moment, "2026-01-02T03:04:05.0000006+09:00"},
	} {
		if got, ok := selectionKeyText(c.storage, c.value); !ok || got != c.want {
			t.Errorf("%s %v: %q %t", c.storage, c.value, got, ok)
		}
	}
	if got, ok := selectionKeyText(persistence.StorageDecimal, 1.5); ok {
		t.Errorf("a binary float is not the stored key: %q", got)
	}
}

func TestBrowsePageShowsTheSelection(t *testing.T) {
	read := browseRead{Rows: []destinationRow{{Key: "k"}, {Key: "l"}}, Selections: map[string][]browseSelection{
		"k": {{Pattern: "a.order", Inputs: map[string]string{"a.b": "<x>&", "a.a": "1"}}}, "l": {{Pattern: "a.order", Reason: "no key"}},
	}}
	var out bytes.Buffer
	if _, err := writeBrowseReadHTML(&out, read); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<th>new entry</th>", "<code>-pattern a.order</code> <code>-input a.a=1</code> <code>-input a.b=&lt;x&gt;&amp;</code>", `<span class="reason">no key</span>`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
	out.Reset()
	read.Selections = nil
	if _, err := writeBrowseReadHTML(&out, read); err != nil || strings.Contains(out.String(), "new entry") {
		t.Errorf("a list nothing refers to must stay as it was: %v", err)
	}
}

// Two customers share one name: the row that was picked, not the name, decides
// what the new entry proposes.
func checkBrowseSelectionOnRealPostgreSQL(t *testing.T, db *sql.DB, digest func() string) {
	const key = " 7=' \"<b>"
	if _, err := db.ExecContext(context.Background(), "INSERT INTO public.customers (customer_id, name, postal_code) VALUES ($1,'Hanako','700-0007')", key); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.Exec("DELETE FROM public.customers WHERE customer_id = $1", key) }()
	before, root := digest(), customerListFixture(t)
	var out bytes.Buffer
	code, err := runViewCommand([]string{"-workspace", root, "-application", "sale_entry", "-pattern", "sale_entry.customer_list", "-environment", "development", "-format", "json"}, &out)
	var report struct {
		Result browseRead `json:"result"`
	}
	if err != nil || code != 0 || json.Unmarshal(out.Bytes(), &report) != nil {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	for picked, postal := range map[string]string{"C-1": "100-0001", "C-2": "200-0002", key: "700-0007"} {
		selections := report.Result.Selections[picked]
		if len(selections) != 1 || selections[0].Pattern != core.CanonicalID("sale_entry.order_record") || len(selections[0].Inputs) != 1 {
			t.Fatalf("%q: %+v", picked, selections)
		}
		var inputs []string
		for name, value := range selections[0].Inputs {
			inputs = append(inputs, name+"="+value)
		}
		if code, page, err := viewLookupProposal(root, "html", inputs...); code != 0 || !strings.Contains(page, `name="sale.order.ship_postal" type="text" value="`+postal+`">`) {
			t.Errorf("%q: code=%d err=%v page=%s", picked, code, err, page)
		}
	}
	if digest() != before {
		t.Error("selecting changed the table")
	}
}
