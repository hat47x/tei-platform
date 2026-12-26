package operations

import (
	"reflect"
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/ir"
)

const (
	writerTestOperation = "order_entry.update.sales.order"
	writerTestChoice    = "development/sales/sales_core.order"
)

func writerSelectionWorld() ir.World {
	w := immutableAttributeWorld()
	app := &w.Applications[0]
	app.Databases[0].Alias = "sales"
	other := app.Databases[0]
	other.Alias = "alternative"
	app.Databases = append(app.Databases, other)
	w.Environments = []environment.Environment{{
		ID: "development",
		Instances: []environment.DatabaseInstance{
			{ID: "sales_core.a", Definition: "sales_core", Provider: environment.ProviderPostgres},
			{ID: "sales_core.b", Definition: "sales_core", Provider: environment.ProviderPostgres},
		},
		Bindings: []environment.ApplicationDatabaseBinding{
			{Application: "order_entry", Alias: "sales", Instance: "sales_core.a"},
			{Application: "order_entry", Alias: "alternative", Instance: "sales_core.b"},
		},
	}}
	legacy, archive, line := w.Persistence[0], w.Persistence[0], w.Persistence[0]
	legacy.ID, legacy.Table = "sales_core.legacy", "legacy_orders"
	archive.ID, archive.Database = "archive.order", "archive"
	line.ID, line.SemanticData, line.Table = "sales_core.line", "sales.line", "lines"
	w.Persistence = append(w.Persistence, legacy, archive, line)
	return w
}

func TestSelectUpdateWriterIsolatesOneAliasAndMapping(t *testing.T) {
	w := writerSelectionWorld()
	if _, err := DeriveDeclaredUpdate(w, "order_entry", writerTestOperation); err == nil {
		t.Fatal("ambiguous writer was derived without a selection")
	}
	for _, tc := range []struct{ choice, alias, mapping string }{
		{writerTestChoice, "sales", "sales_core.order"},
		{"development/alternative/sales_core.legacy", "alternative", "sales_core.legacy"},
	} {
		selected, err := SelectUpdateWriter(w, "order_entry", writerTestOperation, tc.choice)
		if err != nil {
			t.Fatal(err)
		}
		aliases := selected.Applications[0].Databases
		if len(aliases) != 1 || string(aliases[0].Alias) != tc.alias {
			t.Fatalf("wrong alias for %s: %+v", tc.choice, aliases)
		}
		if len(selected.Persistence) != 2 || string(selected.Persistence[0].ID) != tc.mapping || selected.Persistence[1].ID != "sales_core.line" {
			t.Fatalf("wrong mappings for %s: %+v", tc.choice, selected.Persistence)
		}
		if _, err := DeriveDeclaredUpdate(selected, "order_entry", writerTestOperation); err != nil {
			t.Fatalf("selected update must keep the HTTP binding: %v", err)
		}
		if !reflect.DeepEqual(w, writerSelectionWorld()) {
			t.Fatal("selection changed the source World")
		}
	}
}

func TestSelectUpdateWriterRefusesInvalidSelection(t *testing.T) {
	for _, writer := range []string{"", "development/sales", "development//sales_core.order", writerTestChoice + "/extra", "other/sales/sales_core.order", "development/missing/sales_core.order", "development/sales/archive.order", "development/sales/sales_core.line"} {
		if _, err := SelectUpdateWriter(writerSelectionWorld(), "order_entry", writerTestOperation, writer); err == nil {
			t.Errorf("accepted invalid writer %q", writer)
		}
	}
	for _, id := range []core.CanonicalID{"order_entry.create.sales.order", "order_entry.approve_order", "other.update.sales.order", "order_entry.update.sales.line"} {
		if _, err := SelectUpdateWriter(writerSelectionWorld(), "order_entry", id, writerTestChoice); err == nil {
			t.Errorf("accepted invalid operation %s", id)
		}
	}
}

func TestSelectUpdateWriterNeverFallsBack(t *testing.T) {
	for _, name := range []string{"read only", "unknown access", "duplicate alias", "duplicate environment", "binding for another app", "duplicate binding", "unknown instance", "duplicate instance", "wrong definition", "wrong provider", "duplicate mapping", "no write contract"} {
		t.Run(name, func(t *testing.T) {
			w := writerSelectionWorld()
			app, env := &w.Applications[0], &w.Environments[0]
			switch name {
			case "read only":
				app.Databases[0].Access = database.AccessRead
			case "unknown access":
				app.Databases[0].Access = ""
			case "duplicate alias":
				app.Databases = append(app.Databases, app.Databases[0])
			case "duplicate environment":
				w.Environments = append(w.Environments, *env)
			case "binding for another app":
				env.Bindings[0].Application = "other"
			case "duplicate binding":
				env.Bindings = append(env.Bindings, env.Bindings[0])
			case "unknown instance":
				env.Bindings[0].Instance = "sales_core.unknown"
			case "duplicate instance":
				env.Instances = append(env.Instances, env.Instances[0])
			case "wrong definition":
				env.Instances[0].Definition = "archive"
			case "wrong provider":
				env.Instances[0].Provider = environment.ProviderOracle
			case "duplicate mapping":
				w.Persistence = append(w.Persistence, w.Persistence[0])
			case "no write contract":
				app.Databases[0].RequiredContracts = nil
			}
			if _, err := SelectUpdateWriter(w, "order_entry", writerTestOperation, writerTestChoice); err == nil {
				t.Fatal("accepted an invalid explicit selection")
			}
		})
	}
}

func TestUpdateVersionComesOnlyFromTheSelectedMapping(t *testing.T) {
	w := writerSelectionWorld()
	w.Persistence[0].VersionAttribute = "sales.order.revision"
	w.Persistence[1].VersionAttribute = ""
	for _, tc := range []struct {
		writer    string
		versioned bool
	}{
		{writerTestChoice, true}, {"development/alternative/sales_core.legacy", false},
	} {
		selected, err := SelectUpdateWriter(w, "order_entry", writerTestOperation, tc.writer)
		if err != nil {
			t.Fatal(err)
		}
		d, err := DeriveDeclaredUpdate(selected, "order_entry", writerTestOperation)
		if err != nil || d.Versioned != tc.versioned {
			t.Fatalf("writer %s: versioned=%t, err=%v", tc.writer, d.Versioned, err)
		}
	}
}
