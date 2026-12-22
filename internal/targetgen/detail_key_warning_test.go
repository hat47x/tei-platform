package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// A detail link carries only the values its bindings name. When they leave out
// part of the list row's business key, two rows can share one link and the
// detail cannot say which row was chosen. The generation still succeeds, since
// a detail about a parent or another related entity is a legitimate design, but
// it says what the link does not carry.
const detailKeyWarningMark = "does not carry the whole business key of the list row"
const detailKeyUnknownMark = "whether the link identifies the list row is not established"

func TestGenerationWarnsWhenTheDetailLinkLeavesOutPartOfTheListKey(t *testing.T) {
	const customer = "sales.order.customer_id"
	for _, test := range []struct {
		name string
		// extraKey is a second identifying Attribute added to the list Data's
		// persistence mapping; empty keeps the single key order_id.
		extraKey string
		// orderFrom is the list Attribute bound to the detail input order_id.
		orderFrom string
		want      string
		names     []string
		omits     []string
	}{
		{name: "the whole single key is carried", orderFrom: "sales.order.order_id"},
		{name: "part of a composite key is missing", extraKey: customer, orderFrom: "sales.order.order_id",
			want: detailKeyWarningMark, names: []string{customer}, omits: []string{"sales.order.order_id"}},
		{name: "another Attribute stands in for the key", orderFrom: customer,
			want: detailKeyWarningMark, names: []string{"sales.order.order_id"}},
		{name: "the list does not read its whole key", extraKey: "sales.order.external_id", orderFrom: "sales.order.order_id",
			want: detailKeyUnknownMark},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := provisionalOrderListWorkspace(t)
			if test.extraKey != "" {
				addOrderKeyAttribute(t, root, test.extraKey)
			}
			options := targetgen.Options{
				Root:           root,
				ReaderID:       "sales_core/sales_core.order/find_open/sql/postgres",
				DetailReaderID: "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres",
				DetailInputFromRow: map[string]string{
					"order_id":   test.orderFrom,
					"ordered_on": "sales.order.ordered_on",
				},
			}
			app, err := targetgen.Generate(options)
			if err != nil {
				t.Fatalf("the warning must not refuse the generation: %v", err)
			}
			var found []string
			for _, warning := range app.Warnings {
				if strings.Contains(warning, detailKeyWarningMark) || strings.Contains(warning, detailKeyUnknownMark) {
					found = append(found, warning)
				}
			}
			if test.want == "" {
				if len(found) != 0 {
					t.Fatalf("a link that carries the whole key is warned about: %q", found)
				}
				return
			}
			if len(found) != 1 || !strings.Contains(found[0], test.want) {
				t.Fatalf("detail link warnings=%q, want one saying %q", found, test.want)
			}
			for _, name := range append([]string{options.ReaderID, options.DetailReaderID}, test.names...) {
				if !strings.Contains(found[0], name) {
					t.Fatalf("the warning does not name %s: %q", name, found[0])
				}
			}
			for _, name := range test.omits {
				if strings.Contains(found[0], name) {
					t.Fatalf("the warning names %s, which the link carries: %q", name, found[0])
				}
			}
		})
	}
}

// A generation without a detail reader has no detail link to warn about.
func TestAGenerationWithoutADetailReaderCarriesNoDetailKeyWarning(t *testing.T) {
	root := provisionalOrderListWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "sales_core/sales_core.order/find_open/sql/postgres",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, warning := range app.Warnings {
		if strings.Contains(warning, detailKeyWarningMark) || strings.Contains(warning, detailKeyUnknownMark) {
			t.Fatalf("a generation with no detail link carries its warning: %q", warning)
		}
	}
}

// addOrderKeyAttribute makes the Order mapping's key composite.
func addOrderKeyAttribute(t *testing.T, root, attribute string) {
	t.Helper()
	path := filepath.Join(root, "databases", "sales-core", "persistence", "order.tei")
	mapping, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(mapping)
	const key = "    primary-key sales.order.order_id\n"
	if strings.Count(text, key) != 1 {
		t.Fatalf("the order persistence does not hold %q exactly once:\n%s", key, text)
	}
	text = strings.Replace(text, key, key+"    primary-key "+attribute+"\n", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
