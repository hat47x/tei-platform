package targetgen_test

import (
	"path/filepath"
	"strings"
	"testing"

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
