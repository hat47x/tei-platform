package workspace

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
)

func TestOperationDatabaseResolvesTheDeclaredApplicationAlias(t *testing.T) {
	doc := strings.Replace(operationSettingsDocument, "owner=operation refresh=5m", "owner=operation refresh=5m database=orders", 1)
	loaded, err := Load(operationSettingsWorkspace(t, doc))
	if err != nil {
		t.Fatal(err)
	}
	var sheet SettingsSheet
	for _, candidate := range loaded.SettingsSheets {
		if candidate.Sheet == "sales.return_reason" {
			sheet = candidate
		}
	}
	if sheet.DatabaseAlias != "orders" {
		t.Fatal("Workspace lost the declared alias")
	}
	orders := application.DatabaseRequirement{Alias: "orders", TargetDatabase: "sales_core"}
	reports := application.DatabaseRequirement{Alias: "reports", TargetDatabase: "report_core"}
	app := application.Application{ID: "shop", Databases: []application.DatabaseRequirement{reports, orders}}
	got, err := sheet.OperationDatabase(app)
	if err != nil || got.Alias != orders.Alias || got.TargetDatabase != orders.TargetDatabase {
		t.Fatalf("placement=%+v err=%v", got, err)
	}
	for _, tc := range []struct {
		name  string
		alias core.LocalName
		dbs   []application.DatabaseRequirement
		want  core.CanonicalID
	}{
		{"single omitted", "", []application.DatabaseRequirement{orders}, "sales_core"},
		{"multiple omitted", "", []application.DatabaseRequirement{reports, orders}, ""},
		{"none", "", nil, ""},
		{"unknown", "missing", []application.DatabaseRequirement{orders}, ""},
		{"duplicate", "orders", []application.DatabaseRequirement{orders, orders}, ""},
		{"unbound", "orders", []application.DatabaseRequirement{{Alias: "orders"}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := sheet
			s.DatabaseAlias = tc.alias
			a := app
			a.Databases = tc.dbs
			got, err := s.OperationDatabase(a)
			if tc.want == "" {
				if err == nil || got.TargetDatabase != "" {
					t.Fatal("ambiguous or missing placement was accepted")
				}
			} else if err != nil || got.TargetDatabase != tc.want {
				t.Fatalf("placement=%+v err=%v want=%s", got, err, tc.want)
			}
		})
	}
}
