package postgresquery

import (
	"reflect"
	"testing"
)

func TestReadRelationsAreTheOnesTheStatementReads(t *testing.T) {
	for _, c := range []struct {
		source string
		want   [][2]string
	}{
		{"SELECT id, product FROM public.order_lines WHERE id = :id", [][2]string{{"public", "order_lines"}}},
		{"SELECT 1 FROM Public.Orders o LEFT JOIN (\n sales.lines l\n JOIN \"Hr\".\"Staff\" s ON true) ON true",
			[][2]string{{"public", "orders"}, {"sales", "lines"}, {"Hr", "Staff"}}},
		{"SELECT 1 FROM ONLY orders", [][2]string{{"", "orders"}}},
		{"SELECT 1 FROM public.a, public.b", [][2]string{{"public", "a"}, {"public", "b"}}},
		{"SELECT 1 FROM public.a JOIN public.a x ON true", [][2]string{{"public", "a"}}},
	} {
		if got := readRelations(c.source); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.source, got, c.want)
		}
	}
}
