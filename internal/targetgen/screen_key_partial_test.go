package targetgen_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/targetgen"
)

// The key a row is displayed under comes from the persistence mapping, not from
// whether the declared SQL happens to read the whole relation. A filtered read is
// exactly where a person most needs the key: the list is already known to be
// incomplete, so the display position cannot stand in for the entity.
//
// Two declared readers of the same Contract fill the same identifying Attribute.
// One reads the relation plainly, the other adds a date filter. Both screens must
// carry the key; before the fix the filtered read silently dropped it because the
// coverage verdict returned before the key was read from the mapping.
func TestTheScreenKeepsTheBusinessKeyWhenTheReadIsPartial(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	const keyDeclaration = `var screenKeyAttributes = []string{"sales.order_line.order_line_id"}`
	for _, reader := range []string{
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres",
	} {
		t.Run(reader, func(t *testing.T) {
			app, err := targetgen.Generate(targetgen.Options{
				Root:     root,
				Rules:    []string{"sales.order_line.quantity_positive"},
				ReaderID: reader,
			})
			if err != nil {
				t.Fatalf("generate with %s: %v", reader, err)
			}
			carries := false
			for _, file := range app.Files {
				if strings.Contains(string(file.Content), keyDeclaration) {
					carries = true
				}
			}
			if !carries {
				t.Fatalf("the generated screen for %s carries no business key: "+
					"a row on it cannot be bound to an entity", reader)
			}
		})
	}
}

// A list Query has no header-detail relation binding, so its Reader has no
// Coverage. Its rows still have a business key from the persistence mapping of
// the Query's result Data. The screen must show that key beside the display
// position; otherwise a filtered list cannot identify any row it displays.
//
// The provisional Query below has a date
// filter, an open-status filter and a stable order. The Workspace copy adds
// only the declaration and its SQL realization; the key comes from the existing
// persistence mapping, not from a new mapping or from the row position.
func TestTheScreenKeepsTheBusinessKeyForAListQueryWithoutAHeaderDetailBinding(t *testing.T) {
	root := provisionalOrderListWorkspace(t)

	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "sales_core/sales_core.order/find_open/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate the list screen: %v", err)
	}
	if app.Reader == nil {
		t.Fatal("the list generation carried no reader")
	}
	want := []core.CanonicalID{"sales.order.order_id"}
	if !reflect.DeepEqual(app.Reader.KeyAttributes, want) {
		t.Fatalf("list reader keyAttributes=%v, want %v", app.Reader.KeyAttributes, want)
	}
	const declaration = `var screenKeyAttributes = []string{"sales.order.order_id"}`
	carries := false
	for _, file := range app.Files {
		if strings.Contains(string(file.Content), declaration) {
			carries = true
		}
	}
	if !carries {
		t.Fatal("the list screen does not show the business key from the persistence mapping")
	}
	var displayLine, projectionLine string
	for _, file := range app.Files {
		for _, line := range strings.Split(string(file.Content), "\n") {
			if strings.HasPrefix(line, "var screenAttributes =") {
				displayLine = line
			}
			if strings.HasPrefix(line, "var screenProjectionAttributes =") {
				projectionLine = line
			}
		}
	}
	if !strings.Contains(projectionLine, `"sales.order.version"`) {
		t.Fatalf("the internal typed projection does not carry the declared version: %q", projectionLine)
	}
	if !strings.Contains(displayLine, `"sales.order.total"`) {
		t.Fatalf("the visible columns lost the Rule-declared display attribute: %q", displayLine)
	}
	if strings.Contains(displayLine, `"sales.order.version"`) {
		t.Fatalf("the internal version projection leaked into visible columns: %q", displayLine)
	}
}

// A detail link is built from explicit bindings. Without a binding for a
// required detail input, or with a binding to an Attribute the list reader does
// not fill, generation stops instead of guessing from an equal name or from the
// display position.
func TestTheDetailReaderNeedsExplicitRowBindings(t *testing.T) {
	root := provisionalOrderListWorkspace(t)
	base := targetgen.Options{
		Root:           root,
		ReaderID:       "sales_core/sales_core.order/find_open/sql/postgres",
		DetailReaderID: "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres",
	}
	if _, err := targetgen.Generate(base); err == nil || !strings.Contains(err.Error(), "order_id") {
		t.Fatalf("missing detail bindings were accepted or did not name the input: %v", err)
	}
	base.DetailInputFromRow = map[string]string{"order_id": "sales.order.order_id"}
	if _, err := targetgen.Generate(base); err == nil || !strings.Contains(err.Error(), "ordered_on") {
		t.Fatalf("a missing ordered_on binding was accepted or did not name the input: %v", err)
	}
	base.DetailInputFromRow = map[string]string{
		"order_id":   "sales.order.not_read",
		"ordered_on": "sales.order.ordered_on",
	}
	if _, err := targetgen.Generate(base); err == nil || !strings.Contains(err.Error(), "does not fill") {
		t.Fatalf("a binding to an unread Attribute was accepted: %v", err)
	}
}

// provisionalOrderListWorkspace copies the reference Workspace and adds a
// date-filtered order Query with its Contract declaration, SQL
// realization and one numeric Rule. It is a read-only fixture for the list and
// detail read path, not an owner-accepted business definition.
func provisionalOrderListWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(repositoryRoot(t), "reference", "workspace"), root)

	semanticPath := filepath.Join(root, "semantic", "sales", "order.tei")
	semantic, err := os.ReadFile(semanticPath)
	if err != nil {
		t.Fatal(err)
	}
	const orderedOn = "    attribute orderedOn type std.date\n"
	if strings.Count(string(semantic), orderedOn) != 1 {
		t.Fatalf("the Order Data does not hold %q exactly once:\n%s", orderedOn, semantic)
	}
	if err := os.WriteFile(semanticPath, []byte(strings.Replace(string(semantic), orderedOn,
		orderedOn+"    attribute version type std.integer\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	persistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order.tei")
	persistence, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	const orderedOnColumn = "    column sales.order.ordered_on -> ordered_on storage date optional\n"
	if strings.Count(string(persistence), orderedOnColumn) != 1 {
		t.Fatalf("the order persistence does not hold %q exactly once:\n%s", orderedOnColumn, persistence)
	}
	persistenceText := strings.Replace(string(persistence), orderedOnColumn,
		orderedOnColumn+"    column sales.order.version -> row_version storage int64 required\n", 1)
	const orderIDColumn = "    column sales.order.order_id -> order_id storage int64 required\n"
	if strings.Count(persistenceText, orderIDColumn) != 1 {
		t.Fatalf("the order persistence does not hold %q exactly once:\n%s", orderIDColumn, persistenceText)
	}
	persistenceText = strings.Replace(persistenceText, orderIDColumn,
		"    column sales.order.order_id -> order_id storage varchar required\n", 1)
	if err := os.WriteFile(persistencePath, []byte(persistenceText), 0o644); err != nil {
		t.Fatal(err)
	}

	validationPath := filepath.Join(root, "semantic", "sales", "validation.tei")
	validation, err := os.ReadFile(validationPath)
	if err != nil {
		t.Fatal(err)
	}
	rule := "\nvalidation sales.order.total_positive positive {\n    attribute sales.order.total\n}\n"
	if err := os.WriteFile(validationPath, append(validation, []byte(rule)...), 0o644); err != nil {
		t.Fatal(err)
	}

	contractPath := filepath.Join(root, "databases", "sales-core", "contracts", "order.tei")
	contract, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	const queryAnchor = "    query find_by_id\n"
	if strings.Count(string(contract), queryAnchor) != 1 {
		t.Fatalf("the order Contract does not hold %q exactly once:\n%s", queryAnchor, contract)
	}
	query := queryAnchor + `    query find_open {
        input from type std.date
        result sales.order many
    }
`
	if err := os.WriteFile(contractPath, []byte(strings.Replace(string(contract), queryAnchor, query, 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	realizationDir := filepath.Join(root, "databases", "sales-core", "query-realizations")
	if err := os.WriteFile(filepath.Join(realizationDir, "order-find-open.tei"), []byte(`contract-query-sql-realization {
    database sales_core
    contract sales_core.order
    query find_open
    sql postgres file "order-find-open.sql"
    input from -> from
    result {
        column order_id -> sales.order.order_id
        column customer_id -> sales.order.customer_id
        column ordered_at -> sales.order.ordered_at
        column status -> sales.order.status
        column total_amount -> sales.order.total
        column row_version -> sales.order.version
        column ordered_on -> sales.order.ordered_on
    }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realizationDir, "order-find-open.sql"), []byte(`SELECT
    o.order_id,
    o.customer_id,
    o.ordered_at,
    o.status,
    o.total_amount,
    o.row_version,
    o.ordered_on
FROM public.orders AS o
WHERE o.ordered_on >= :from
  AND o.status = 'open'
ORDER BY o.ordered_on DESC, o.order_id ASC
`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
