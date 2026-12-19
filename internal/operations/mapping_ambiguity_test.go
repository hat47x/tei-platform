package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func ambiguityWorld(aliases ...application.DatabaseRequirement) ir.World {
	return ir.World{
		Semantics:    []semantic.Namespace{{ID: "ns", Data: []semantic.Data{{ID: "ns.Sale"}}}},
		Applications: []application.Application{{ID: "app.sales", Databases: aliases}},
		Persistence: []persistence.Mapping{
			{ID: "sales_core", Database: "db.core", SemanticData: "ns.Sale"},
			{ID: "sales_archive", Database: "db.archive", SemanticData: "ns.Sale"},
		},
	}
}

func TestMappingForOperationAmbiguityNamesMappingsAndAliasesSorted(t *testing.T) {
	// aliases are declared in reverse order to prove the sentence is sorted
	world := ambiguityWorld(
		application.DatabaseRequirement{Alias: "sales", TargetDatabase: "db.core"},
		application.DatabaseRequirement{Alias: "archive", TargetDatabase: "db.archive"},
	)
	_, _, _, err := mappingForOperation(world, "app.sales", "ns.Sale")
	if err == nil {
		t.Fatal("two reachable mappings must be refused")
	}
	want := "more than one persistence mapping reachable through application app.sales's database aliases (mapping sales_archive via alias archive; mapping sales_core via alias sales), so no contract can choose one"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want it to contain %q", err.Error(), want)
	}
}

func TestMappingForOperationSingleMappingIsUnchanged(t *testing.T) {
	world := ambiguityWorld(application.DatabaseRequirement{Alias: "sales", TargetDatabase: "db.core"})
	_, mapping, aliases, err := mappingForOperation(world, "app.sales", "ns.Sale")
	if err != nil {
		t.Fatal(err)
	}
	if mapping.ID != "sales_core" || len(aliases) != 1 || aliases[0].Alias != "sales" {
		t.Fatalf("mapping = %q aliases = %v, want sales_core via sales", mapping.ID, aliases)
	}
}
