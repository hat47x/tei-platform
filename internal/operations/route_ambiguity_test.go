package operations

import (
	"slices"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database"
)

// #2611: count the routes available to this application and direction before
// considering whether an individual mapping carries a usable business key.
func TestStandardOperationRouteAmbiguity(t *testing.T) {
	for _, scenario := range []string{"two databases", "unstored key on one route", "aliases renamed", "order reversed", "two aliases of one mapping", "two mappings of one database"} {
		t.Run(scenario, func(t *testing.T) {
			w := multipleMappingWorld()
			aliases := w.Applications[0].Databases
			switch scenario {
			case "unstored key on one route":
				w.Persistence[1].Columns = nil
			case "aliases renamed":
				aliases[0].Alias = "z_archive"
				aliases[1].Alias = "a_primary"
			case "order reversed":
				slices.Reverse(aliases)
				slices.Reverse(w.Persistence)
			case "two aliases of one mapping":
				aliases[0].TargetDatabase = "sales_core"
				w.Persistence = w.Persistence[:1]
			case "two mappings of one database":
				w.Applications[0].Databases = aliases[1:]
				w.Persistence[1].Database = "sales_core"
				w.Persistence[1].ID = "sales_core.legacy_order"
			}

			s := DeriveOperationSurface(w, "order_entry")
			c := compositionOf(t, DeriveStandardRecipes(w, "order_entry"), "sales.order")
			if c.State == CompositionUsable || len(c.Operations) != 0 || len(c.OperationIDs) != 0 || len(c.Gaps)+len(c.Conflicts) == 0 {
				t.Errorf("recipe must explain the unresolved routes without offering an operation: %+v", c)
			}
			for _, kind := range []string{"list", "read", "create", "update"} {
				id := "order_entry." + kind + ".sales.order"
				if op, ok := findOperation(s, id); ok {
					t.Errorf("an unselected route won %s: %+v", id, op)
				}
				gap, ok := findGap(s, "sales.order", kind)
				diagnosed := ok && gap.Detail != ""
				for _, conflict := range s.Conflicts {
					if conflict.Target == "sales.order" && conflict.Kind == kind && conflict.Detail != "" {
						diagnosed = true
					}
				}
				if !diagnosed {
					t.Errorf("missing explanation for %s: gaps=%+v conflicts=%+v", id, s.Gaps, s.Conflicts)
				}
				if _, err := BuildOperationContract(w, "order_entry", core.CanonicalID(id)); err == nil {
					t.Errorf("%s received a contract without a unique route", id)
				}
			}
		})
	}
}

func TestStandardOperationUniqueWriter(t *testing.T) {
	for _, scenario := range []string{"single mapping", "unreachable archive", "read-only archive", "separate reader and writer"} {
		t.Run(scenario, func(t *testing.T) {
			w := multipleMappingWorld()
			aliases := w.Applications[0].Databases
			readAmbiguous := false
			switch scenario {
			case "single mapping":
				w = surfaceTestWorld(database.AccessReadWrite, true)
			case "unreachable archive":
				w.Applications[0].Databases = aliases[1:]
			case "read-only archive":
				aliases[0].Access = database.AccessRead
				readAmbiguous = true
			case "separate reader and writer":
				aliases[0].Access = database.AccessRead
				aliases[1].Access = database.AccessWrite
				w.Persistence[1].Columns[0].Column = "historic_id"
			}

			const create = "order_entry.create.sales.order"
			s := DeriveOperationSurface(w, "order_entry")
			op, ok := findOperation(s, create)
			if !ok || !slices.Equal(op.Inputs, []string{"sales.order.order_id", "sales.order.status"}) {
				t.Fatalf("only sales_core accepts writes and it stores both fields: %+v", s.Operations)
			}
			c := compositionOf(t, DeriveStandardRecipes(w, "order_entry"), "sales.order")
			if !slices.Contains(c.OperationIDs, create) || (c.State == CompositionUsable) == readAmbiguous {
				t.Errorf("recipe lost the writer or misrepresented read availability: %+v", c)
			}
			contract, err := BuildOperationContract(w, "order_entry", create)
			if err != nil || len(contract.Inputs) != 2 || contract.Inputs[0].Column != "order_id" || contract.Inputs[1].Column != "status" {
				t.Fatalf("want the writer's columns order_id and status: %+v, err=%v", contract.Inputs, err)
			}
			const read = "order_entry.read.sales.order"
			_, offered := findOperation(s, read)
			reader, err := BuildOperationContract(w, "order_entry", read)
			if offered == readAmbiguous || (err == nil) == readAmbiguous {
				t.Fatalf("read ambiguity=%t, offered=%t, contract error=%v", readAmbiguous, offered, err)
			}
			if scenario == "separate reader and writer" && (len(reader.Outputs) != 1 || reader.Outputs[0].Column != "historic_id") {
				t.Fatalf("read must use only the archive's physical column: %+v", reader.Outputs)
			}
		})
	}
}

func TestUpdateUsesOnlyTheWriterRequirements(t *testing.T) {
	for _, writerHasScope := range []bool{false, true} {
		w := writeContractWorld()
		writer := w.Applications[0].Databases[0]
		reader := writer
		reader.Alias = "read_first"
		reader.Access = database.AccessRead
		if writerHasScope {
			reader.RequiredContracts = nil
		} else {
			writer.RequiredContracts = nil
		}
		w.Applications[0].Databases = append(w.Applications[0].Databases, writer)
		w.Applications[0].Databases[0] = reader
		contract := conditionContract(t, w, "app.update.sales.customer")
		if contract.UpdateScope == nil || contract.UpdateScope.Derived != writerHasScope {
			t.Fatalf("writer scope %t, got %+v", writerHasScope, contract.UpdateScope)
		}
	}
}

func TestCollectionDoesNotUseAnAmbiguousDetailWriter(t *testing.T) {
	w := collectionTestWorld(true)
	other := w.Persistence[1]
	other.ID = "sales_core.archive_line"
	w.Persistence = append(w.Persistence, other)
	s := DeriveOperationSurface(w, "order_entry")
	gap, ok := findGap(s, "sales.order", "save_collection")
	if !ok || gap.Reason != "conflict" || !strings.Contains(gap.Detail, string(other.ID)) {
		t.Fatalf("missing detail ambiguity: %+v", s.Gaps)
	}
	if _, ok := findOperation(s, "order_entry.save_collection.sales.order"); ok {
		t.Fatal("ambiguous details offered for replacement")
	}
	if _, ok := findOperation(s, "order_entry.update.sales.order"); !ok {
		t.Fatal("unique header update suppressed")
	}
}
