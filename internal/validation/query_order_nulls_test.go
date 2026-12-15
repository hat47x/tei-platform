package validation

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
)

func TestValidateQueryOrderNulls(t *testing.T) {
	for _, tc := range []struct {
		name, sql string
		want      bool
	}{
		{"required key", "SELECT id FROM public.t ORDER BY id", false},
		{"nullable key", "SELECT id FROM public.t ORDER BY\n  note", true},
		{"nullable key with placement", "SELECT id FROM public.t ORDER BY note DESC NULLS LAST", false},
		{"aliased required key", "SELECT x.id FROM public.t AS x ORDER BY x.id", false},
		{"unmapped key", "SELECT id FROM public.t ORDER BY other", true},
		{"unmapped table", "SELECT id FROM public.u ORDER BY id", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := queryInputWorld()
			w.Queries[0].Source = tc.sql
			w.Persistence = []persistence.Mapping{{Table: "public.t", Columns: []persistence.ColumnMapping{
				{Column: "id", Nullability: persistence.Required},
				{Column: "note", Nullability: persistence.Optional},
			}}}
			d := diagnosticByCode(validateQueryOrderNulls(w), "ORDER_NULLS_UNSPECIFIED")
			if (d != nil) != tc.want {
				t.Fatalf("diagnostic = %+v, want present=%v", d, tc.want)
			}
			if d != nil && tc.name == "nullable key" && !strings.Contains(d.Message, "line 2 column 3") {
				t.Fatalf("message lacks position: %s", d.Message)
			}
		})
	}
}
