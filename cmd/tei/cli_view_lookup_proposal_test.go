package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
		"no database":       {"json", []string{"sale.order.customer_id=C-1"}, 2},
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

// With several lookups that declare outputs, the given key names decide which are
// read. Naming none, or a name no picked key holds, is refused instead of guessed;
// only a page holds more than one selection.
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
		want  string // lookup[key attributes], in declaration order
	}{
		{[]string{"customer_id"}, "customer[customer_id]"},
		{[]string{"payer_id"}, "payer[payer_id]"},
		{[]string{"customer_id", "branch_no"}, "branch[branch_no customer_id]"},
		{[]string{"branch_no"}, ""},
		{nil, ""},
		{[]string{"customer_id", "payer_id"}, "customer[customer_id] payer[payer_id]"},
		{[]string{"customer_id", "branch_no", "payer_id"}, "payer[payer_id] branch[branch_no customer_id]"},
		{[]string{"payer_id", "branch_no"}, ""},
		{[]string{"customer_id", "payer_id", "unknown"}, ""},
	} {
		inputs := map[string]string{}
		for _, name := range c.names {
			inputs["sale.order."+name] = "value of " + name
		}
		for _, page := range []bool{true, false} {
			want := c.want
			if !page && strings.Contains(want, "] ") {
				want = ""
			}
			selected, err := selectedLookups(world, "sale_entry", order, inputs, page)
			var got []string
			for _, one := range selected {
				var names []string
				for name, value := range one.key {
					name = strings.TrimPrefix(name, "sale.order.")
					if value != "value of "+name {
						t.Errorf("%v: %s holds %q", c.names, name, value)
					}
					names = append(names, name)
				}
				slices.Sort(names)
				got = append(got, strings.TrimSuffix(strings.TrimPrefix(string(one.lookup), "sale_entry."), "_reference")+"["+strings.Join(names, " ")+"]")
			}
			if strings.Join(got, " ") != want || (err == nil) != (want != "") {
				t.Errorf("%v page=%v: got %q want %q err=%v", c.names, page, got, want, err)
			}
		}
	}
	// Two lookups over one complete key both answer on a page; neither contains the other.
	shared := loadReferenceFixture(t, sharedKeyFixture(t)).World
	for page, want := range map[bool]int{true: 2, false: 0} {
		selected, err := selectedLookups(shared, "sale_entry", []core.CanonicalID{"sale_entry.customer_reference", "sale_entry.payer_reference"}, map[string]string{"sale.order.customer_id": "C-1", "sale.order.payer_id": "C-2"}, page)
		if len(selected) != want || (err == nil) != page {
			t.Errorf("same key page=%v: got %v err=%v", page, selected, err)
		}
	}
}

// payerLookupFixture adds a second lookup with an output of its own: the payer,
// who proposes the address.
func payerLookupFixture(t *testing.T) string {
	t.Helper()
	root := orderEntryFixture(t)
	patterns := filepath.Join(root, "applications", "sale_entry", "patterns")
	replaceInFixture(t, filepath.Join(root, "semantic", "sale", "order.tei"), "    attribute shipPostal type std.code\n", "    attribute payerId type sale.customer_id\n    attribute shipPostal type std.code\n    relation payer to sale.customer one\n        key sale.order.payer_id -> sale.customer.customer_id\n")
	text, err := os.ReadFile(filepath.Join(patterns, "customer-reference.tei"))
	if err != nil {
		t.Fatal(err)
	}
	payer := strings.NewReplacer("sale_entry.customer_reference", "sale_entry.payer_reference", "sale.order.customer", "sale.order.payer").Replace(string(text))
	if err := os.WriteFile(filepath.Join(patterns, "payer-reference.tei"), []byte(payer), 0o644); err != nil {
		t.Fatal(err)
	}
	replaceInFixture(t, filepath.Join(patterns, "order-record.tei"), "        item sale.order.ship_postal\n",
		"        item sale.order.payer_id lookup sale_entry.payer_reference sale.customer.customer_id {\n output sale.customer.address_line1 -> sale.order.ship_address\n }\n        item sale.order.ship_postal\n")
	return root
}

// sharedKeyFixture gives the customer and the payer lookups one complete key: each
// row also names the other party, so both items together select both rows.
func sharedKeyFixture(t *testing.T) string {
	t.Helper()
	root := payerLookupFixture(t)
	const id = "customer_id"
	order := filepath.Join(root, "semantic", "sale", "order.tei")
	for own, other := range map[string]string{id: "payer_id", "payer_id": id} {
		line := "        key sale.order." + own + " -> sale.customer.customer_id\n"
		replaceInFixture(t, order, line, line+"        key sale.order."+other+" -> sale.customer.group_id\n")
	}
	replaceInFixture(t, filepath.Join(root, "semantic", "sale", "customer.tei"), "    attribute name type std.text\n", "    attribute groupId type sale.customer_id\n    attribute name type std.text\n")
	for _, name := range []string{"customer", "payer"} {
		replaceInFixture(t, filepath.Join(root, "applications", "sale_entry", "patterns", name+"-reference.tei"), "sale.customer.customer_id -> customer_id\n", "sale.customer.customer_id -> customer_id\n        input sale.customer.group_id -> group_id\n")
	}
	database := filepath.Join(root, "databases", "sale_core")
	replaceInFixture(t, filepath.Join(database, "contracts", "customer.tei"), "input customer_id type sale.customer_id\n", "input customer_id type sale.customer_id\n        input group_id type sale.customer_id\n")
	replaceInFixture(t, filepath.Join(database, "persistence", "customer.tei"), "customer_id storage varchar required\n", "customer_id storage varchar required\n    column sale.customer.group_id -> group_id storage varchar optional\n")
	find := filepath.Join(database, "query-realizations", "customer-find-by-key")
	replaceInFixture(t, find+".tei", "input customer_id -> customer_id\n", "input customer_id -> customer_id\n    input group_id -> group_id\n")
	replaceInFixture(t, find+".tei", "column customer_id -> sale.customer.customer_id\n", "column customer_id -> sale.customer.customer_id\n        column group_id -> sale.customer.group_id\n")
	replaceInFixture(t, find+".sql", "SELECT customer_id,", "SELECT customer_id, group_id,")
	replaceInFixture(t, find+".sql", "customer_id = :customer_id", "customer_id = :customer_id AND group_id = :group_id")
	return root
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
	// So is the key of a second lookup, which proposes nothing and arrives as a typed value.
	for _, pattern := range world.Applications[0].Patterns {
		if pattern.ID != "sale_entry.order_record" {
			continue
		}
		for i := range pattern.Interaction.Items {
			if item := &pattern.Interaction.Items[i]; item.Attribute == "sale.order.ship_address" {
				item.Lookup = &application.InteractionLookup{Pattern: "sale_entry.customer_reference", TargetAttribute: "sale.customer.customer_id"}
			}
		}
	}
	for value, shown := range map[string]bool{"C-2": true, "C\n2": false} {
		page.Reset()
		keys, typed := splitTypedItems(world, "sale_entry", "sale_entry.order_record", map[string]string{"sale.order.customer_id": "C-1", "sale.order.ship_address": value})
		_, err := writeLookupProposalHTML(&page, world, proposal, keys, typed)
		if (err == nil) != shown || strings.Contains(page.String(), `name="sale.order.ship_address" type="text" value="C-2" readonly`) != shown {
			t.Errorf("second lookup %q: err=%v page=%s", value, err, page.String())
		}
	}
}

func TestSplitTypedItemsKeepsEveryItemThatIsNoKey(t *testing.T) {
	world := loadReferenceFixture(t, lookupOutputFixture(t)).World
	keys, typed := splitTypedItems(world, "sale_entry", "sale_entry.order_record", map[string]string{
		"sale.order.customer_id": "C-1", "sale.order.order_id": "O-1", "sale.order.ship_address": "", "sale.order.ship_phone": "090", "sale.order.unknown": "x",
	})
	// A name the page does not have is left with the keys, so the read refuses it.
	if len(keys) != 2 || keys["sale.order.customer_id"] != "C-1" || keys["sale.order.unknown"] != "x" {
		t.Errorf("keys=%v", keys)
	}
	if address, kept := typed["sale.order.ship_address"]; len(typed) != 3 || typed["sale.order.order_id"] != "O-1" || typed["sale.order.ship_phone"] != "090" || !kept || address != "" {
		t.Errorf("typed=%v", typed)
	}
}

// orderEntryFixture adds the existing create command to the entry page, each
// input bound to the item it takes its value from.
func orderEntryFixture(t *testing.T) string {
	t.Helper()
	root := lookupOutputFixture(t)
	order := filepath.Join(root, "semantic", "sale", "order.tei")
	text, err := os.ReadFile(order)
	if err != nil {
		t.Fatal(err)
	}
	text = append(text, "\ncapability create_order {\n    input order_id std.identifier\n    input customer_id sale.customer_id\n    input ship_postal std.code\n    input ship_phone std.code\n    input ship_address std.text\n    outcome created sale.order\n    effect create sale.order\n}\n"...)
	if err := os.WriteFile(order, text, 0o644); err != nil {
		t.Fatal(err)
	}
	replaceInFixture(t, filepath.Join(root, "applications", "sale_entry", "patterns", "order-record.tei"), "        item sale.order.ship_address\n",
		"        item sale.order.ship_address\n        command sale.create_order {\n            input order_id sale.order.order_id\n            input customer_id sale.order.customer_id\n            input ship_postal sale.order.ship_postal\n            input ship_phone sale.order.ship_phone\n            input ship_address sale.order.ship_address\n        }\n")
	return root
}

// The values reach the declared command without a database, too.
func TestEntryPageValuesReachTheDeclaredCommand(t *testing.T) {
	root := orderEntryFixture(t)
	world := loadReferenceFixture(t, root).World
	proposal := lookupProposal{Application: "sale_entry", Pattern: "sale_entry.order_record", RowCount: 1, Items: []lookupProposalItem{
		{Item: "sale.order.ship_postal", SourceAttribute: "sale.customer.postal_code", State: lookupValue, Value: "100-0001"}}}
	keys, typed := splitTypedItems(world, "sale_entry", "sale_entry.order_record", map[string]string{"sale.order.customer_id": "C-1", "sale.order.order_id": "O<1>", "sale.order.ship_address": ""})
	var page bytes.Buffer
	if _, err := writeLookupProposalHTML(&page, world, proposal, keys, typed); err != nil {
		t.Fatal(err)
	}
	code, out := confirmEntryPage(t, root, page.String(), "-reference-store")
	var report struct {
		Result struct {
			Plan struct {
				Inputs []struct{ Name, Value string } `json:"inputs"`
			} `json:"plan"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out)
	}
	want := map[string]string{"order_id": "O<1>", "customer_id": "C-1", "ship_postal": "100-0001", "ship_phone": "", "ship_address": ""}
	if len(report.Result.Plan.Inputs) != len(want) {
		t.Fatalf("inputs=%+v", report.Result.Plan.Inputs)
	}
	for _, input := range report.Result.Plan.Inputs {
		if value, named := want[input.Name]; !named || input.Value != value {
			t.Errorf("%s=%q, want %q", input.Name, input.Value, value)
		}
	}
}

// withInitialValues declares an initial value for an item no lookup fills, and for
// one a lookup does.
func withInitialValues(t *testing.T, root string) string {
	t.Helper()
	order := filepath.Join(root, "semantic", "sale", "order.tei")
	replaceInFixture(t, order, "attribute shipAddress type std.text\n", "attribute shipAddress type std.text value \"店頭\"\n")
	replaceInFixture(t, order, "attribute shipPhone type std.code\n", "attribute shipPhone type std.code value \"000\"\n")
	return root
}

// The order of precedence: typed (also emptied), then the selected row, then the
// declared initial value, which never stands in for a missing proposal.
func TestEntryPageInitialValuesComeLast(t *testing.T) {
	world := loadReferenceFixture(t, withInitialValues(t, orderEntryFixture(t))).World
	phone := lookupProposalItem{Item: "sale.order.ship_phone", SourceAttribute: "sale.customer.phone", State: lookupNoValue}
	for label, c := range map[string]struct {
		rows           int
		items          []lookupProposalItem
		typed          map[string]string
		address, phone string
	}{
		"nothing typed":    {1, []lookupProposalItem{phone}, nil, "店頭", ""},
		"typed":            {1, []lookupProposalItem{phone}, map[string]string{"sale.order.ship_address": "港区", "sale.order.ship_phone": "090"}, "港区", "090"},
		"emptied":          {1, []lookupProposalItem{phone}, map[string]string{"sale.order.ship_address": ""}, "", ""},
		"no such customer": {0, nil, nil, "店頭", ""},
		"one row missing":  {0, []lookupProposalItem{phone}, nil, "店頭", ""},
	} {
		var page bytes.Buffer
		proposal := lookupProposal{Application: "sale_entry", Pattern: "sale_entry.order_record", RowCount: c.rows, Items: c.items}
		if _, err := writeLookupProposalHTML(&page, world, proposal, map[string]string{"sale.order.customer_id": "C-1"}, c.typed); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{"ship_address": c.address, "ship_phone": c.phone} {
			if !strings.Contains(page.String(), `name="sale.order.`+name+`" type="text" value="`+want+`"`) {
				t.Errorf("%s: %s is not %q in %s", label, name, want, page.String())
			}
		}
		// No row at all, and no row for one of several lookups, are told apart.
		if none, some := strings.Contains(page.String(), "選んだキーの行がないため"), strings.Contains(page.String(), "選んだキーの行がない参照があります"); none != (c.rows == 0 && c.items == nil) || some != (c.rows == 0 && c.items != nil) {
			t.Errorf("%s: wrong note in %s", label, page.String())
		}
	}
}

var entryField = regexp.MustCompile(`<input id="[^"]*" name="([^"]*)" type="[^"]*" value="([^"]*)"`)

// confirmEntryPage sends exactly the values the page shows, through the bindings
// the Pattern declares, to the explicit command.
func confirmEntryPage(t *testing.T, root, page string, flags ...string) (int, string) {
	t.Helper()
	shown := map[core.CanonicalID]string{}
	for _, field := range entryField.FindAllStringSubmatch(page, -1) {
		shown[core.CanonicalID(field[1])] = html.UnescapeString(field[2])
	}
	args := append([]string{"-workspace", root, "-application", "sale_entry", "-pattern", "sale_entry.order_record", "-command", "sale.create_order", "-execute", "-format", "json"}, flags...)
	for _, pattern := range loadReferenceFixture(t, root).World.Applications[0].Patterns {
		if pattern.ID != "sale_entry.order_record" {
			continue
		}
		for _, input := range pattern.Interaction.Commands[0].Inputs {
			value, found := shown[input.Attribute]
			if !found {
				t.Fatalf("the page shows no %s: %s", input.Attribute, page)
			}
			args = append(args, "-input", input.Name+"="+value)
		}
	}
	var out bytes.Buffer
	code, _ := runViewCommand(args, &out)
	return code, out.String()
}

// checkEntryConfirmOnRealPostgreSQL follows one entry to the end: select, propose,
// type, select another row, confirm. Only the confirmation writes.
func checkEntryConfirmOnRealPostgreSQL(t *testing.T, db *sql.DB, dsn string, digest func() string) {
	t.Setenv("TEI_COMMAND_STORE_PG_DSN", dsn)
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	exec("DROP TABLE IF EXISTS public.orders")
	exec("CREATE TABLE public.orders (order_id varchar PRIMARY KEY, customer_id varchar NOT NULL, ship_postal varchar, ship_phone varchar, ship_address varchar)")
	defer func() { _, _ = db.Exec("DROP TABLE IF EXISTS public.orders") }()
	orders := func() string {
		t.Helper()
		var out string
		if err := db.QueryRowContext(context.Background(), "SELECT coalesce(json_agg(o ORDER BY order_id)::text, '') FROM public.orders o").Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	root, before := orderEntryFixture(t), digest()
	const address = ` 1-2 <"北">&'=x `
	typed := []string{"sale.order.order_id=O-1", "sale.order.ship_address=" + address, "sale.order.ship_phone="}
	var page string
	for key, postal := range map[string]string{"C-1": "100-0001", "C-2": "200-0002"} {
		code, drawn, err := viewLookupProposal(root, "html", append(typed, "sale.order.customer_id="+key)...)
		if code != 0 {
			t.Fatalf("%s: code=%d err=%v page=%s", key, code, err, drawn)
		}
		for name, want := range map[string]string{"order_id": "O-1", "customer_id": key, "ship_postal": postal, "ship_phone": "", "ship_address": address} {
			if !strings.Contains(drawn, `name="sale.order.`+name+`" type="text" value="`+html.EscapeString(want)+`"`) {
				t.Errorf("%s: %s is not %q in %s", key, name, want, drawn)
			}
		}
		if key == "C-2" {
			page = drawn
		}
	}
	// A read that fails or names no page item answers with no page to confirm.
	for label, inputs := range map[string][]string{
		"no such customer": append([]string{"sale.order.customer_id=C-9"}, typed...),
		"no key":           typed,
		"unknown item":     append([]string{"sale.order.customer_id=C-2", "sale.order.unknown=x"}, typed...),
	} {
		if code, out, _ := viewLookupProposal(root, "html", inputs...); code == 0 || strings.Contains(out, "<input") {
			t.Errorf("%s: code=%d out=%s", label, code, out)
		}
	}
	if digest() != before || orders() != "" {
		t.Fatal("something was written before the confirmation")
	}
	if code, out := confirmEntryPage(t, root, page, "-postgres-store", "-allow-capability", "sale.other"); code == 0 || orders() != "" {
		t.Errorf("an unauthorized confirmation wrote: code=%d out=%s", code, out)
	}
	// The customer changes after the page was drawn: the confirmation saves what the page shows.
	exec("UPDATE public.customers SET postal_code = '999-9999' WHERE customer_id = 'C-2'")
	defer exec("UPDATE public.customers SET postal_code = '200-0002' WHERE customer_id = 'C-2'")
	changed := digest()
	code, out := confirmEntryPage(t, root, page, "-postgres-store")
	var saved []map[string]any
	if err := json.Unmarshal([]byte(orders()), &saved); code != 0 || err != nil || len(saved) != 1 {
		t.Fatalf("code=%d err=%v orders=%s out=%s", code, err, orders(), out)
	}
	for name, want := range map[string]string{"order_id": "O-1", "customer_id": "C-2", "ship_postal": "200-0002", "ship_phone": "", "ship_address": address} {
		if saved[0][name] != want {
			t.Errorf("%s: saved %#v, the page shows %q", name, saved[0][name], want)
		}
	}
	// The same number again is refused and leaves the first order as it was.
	first := orders()
	other := strings.Replace(page, "200-0002", "000-0000", 1)
	if code, out := confirmEntryPage(t, root, other, "-postgres-store"); code == 0 || orders() != first {
		t.Errorf("a second confirmation changed the order: code=%d orders=%s out=%s", code, orders(), out)
	}
	// An untouched item with a declared initial value is saved as the page shows it;
	// the customer has no phone, and the declared phone does not stand in for it.
	initial := withInitialValues(t, orderEntryFixture(t))
	code, page, err := viewLookupProposal(initial, "html", "sale.order.customer_id=C-2", "sale.order.order_id=O-2")
	if code != 0 {
		t.Fatalf("code=%d err=%v page=%s", code, err, page)
	}
	if code, out := confirmEntryPage(t, initial, page, "-postgres-store"); code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	var address2, phone2 string
	if err := db.QueryRowContext(context.Background(), "SELECT ship_address, ship_phone FROM public.orders WHERE order_id = 'O-2'").Scan(&address2, &phone2); err != nil || address2 != "店頭" || phone2 != "" {
		t.Errorf("address=%q phone=%q err=%v", address2, phone2, err)
	}
	if digest() != changed {
		t.Error("the confirmation changed the customer")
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
	// A page holds the customer and the payer together, each with its own proposals.
	two := payerLookupFixture(t)
	if _, err := db.ExecContext(context.Background(), "UPDATE public.customers SET address_line1 = 'Payer' WHERE customer_id = 'C-2'"); err != nil {
		t.Fatal(err)
	}
	for label, c := range map[string]struct {
		inputs []string
		fields map[string]string
	}{
		"both":           {[]string{"customer_id=C-1", "payer_id=C-2"}, map[string]string{"customer_id": "C-1", "payer_id": "C-2", "ship_postal": "100-0001", "ship_address": "Payer"}},
		"other customer": {[]string{"customer_id=C-3", "payer_id=C-2", "ship_postal=9"}, map[string]string{"customer_id": "C-3", "payer_id": "C-2", "ship_postal": "9", "ship_phone": "03-0000", "ship_address": "Payer"}},
		"payer only":     {[]string{"payer_id=C-2"}, map[string]string{"customer_id": "", "payer_id": "C-2", "ship_postal": "", "ship_address": "Payer"}},
		"no such payer":  {[]string{"customer_id=C-1", "payer_id=C-9"}, nil},
	} {
		var inputs []string
		for _, input := range c.inputs {
			inputs = append(inputs, "sale.order."+input)
		}
		code, page, err := viewLookupProposal(two, "html", inputs...)
		if (code == 0) != (c.fields != nil) || code != 0 && strings.Contains(page, "<input") {
			t.Errorf("%s: code=%d err=%v page=%s", label, code, err, page)
		}
		for name, want := range c.fields {
			if !strings.Contains(page, `name="sale.order.`+name+`" type="text" value="`+want+`"`) {
				t.Errorf("%s: %s is not %q in %s", label, name, want, page)
			}
		}
	}
	if code, out, _ := viewLookupProposal(two, "json", "sale.order.customer_id=C-1", "sale.order.payer_id=C-2"); code != 2 || !strings.Contains(out, "2 match") {
		t.Errorf("json answers one lookup: code=%d out=%s", code, out)
	}
	// Two lookups over one complete key: exchanging the parties exchanges the rows.
	shared := sharedKeyFixture(t)
	for _, statement := range []string{
		"ALTER TABLE public.customers ADD group_id varchar",
		"UPDATE public.customers SET group_id = CASE customer_id WHEN 'C-1' THEN 'C-2' WHEN 'C-2' THEN 'C-1' END",
	} {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ customer, payer, postal, address string }{{"C-1", "C-2", "100-0001", "Payer"}, {"C-2", "C-1", "200-0002", ""}} {
		code, page, err := viewLookupProposal(shared, "html", "sale.order.customer_id="+c.customer, "sale.order.payer_id="+c.payer)
		for name, want := range map[string]string{"customer_id": c.customer, "payer_id": c.payer, "ship_postal": c.postal, "ship_address": c.address} {
			if code != 0 || !strings.Contains(page, `name="sale.order.`+name+`" type="text" value="`+want+`"`) {
				t.Errorf("one key, %s and %s: %s is not %q: code=%d err=%v page=%s", c.customer, c.payer, name, want, code, err, page)
			}
		}
	}
	if code, out, _ := viewLookupProposal(shared, "html", "sale.order.customer_id=C-1"); code != 2 || !strings.Contains(out, "0 match") {
		t.Errorf("half of the one key was accepted: code=%d out=%s", code, out)
	}
	if _, err := db.ExecContext(context.Background(), "ALTER TABLE public.customers DROP group_id"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), "UPDATE public.customers SET address_line1 = NULL WHERE customer_id = 'C-2'"); err != nil {
		t.Fatal(err)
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
	if code, _, out := propose(unfiltered, "C-2"); code != 2 || !strings.Contains(out, "VIEW_EXECUTION_FAILED") || strings.Contains(out, "100-0001") {
		t.Errorf("another customer's values were proposed: code=%d out=%s", code, out)
	}
	if digest() != before {
		t.Error("a proposal changed the table")
	}
}
