package validation

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/environment"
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
		{"unaliased qualifier", "SELECT t.id FROM public.t ORDER BY t.id", false},
		{"left join nullable side", "SELECT a.id FROM public.t AS a LEFT JOIN public.t AS b ON a.id = b.id ORDER BY b.id", true},
		{"left join preserved side", "SELECT a.id FROM public.t AS a LEFT JOIN public.t AS b ON a.id = b.id ORDER BY a.id", false},
		{"right join nullable side", "SELECT a.id FROM public.t AS a RIGHT JOIN public.t AS b ON a.id = b.id ORDER BY a.id", true},
		{"full join", "SELECT a.id FROM public.t AS a FULL JOIN public.t AS b ON a.id = b.id ORDER BY b.id", true},
		{"inner subquery over required column", "SELECT s.id FROM (SELECT id FROM public.t ORDER BY id) AS s ORDER BY s.id NULLS LAST", false},
		{"CTE shadows a table", "WITH t AS (SELECT note AS id FROM public.t) SELECT id FROM t ORDER BY id", true},
		{"output name from the nullable side", "SELECT u.id FROM public.t AS a LEFT JOIN public.u AS u ON a.id = u.id ORDER BY id", true},
		{"output name from the preserved side", "SELECT a.id FROM public.t AS a LEFT JOIN public.t AS u ON a.id = u.id ORDER BY id", false},
		{"ambiguous output name", "SELECT a.id, b.id FROM public.t AS a JOIN public.t AS b ON a.id = b.id ORDER BY id", true},
		{"output name from a subquery", "SELECT s.id FROM (SELECT note AS id FROM public.t) AS s JOIN public.t AS a ON a.id = s.id ORDER BY id", true},
		{"name may come from a subquery", "SELECT a.note AS n FROM public.t AS a JOIN (SELECT note AS id FROM public.t) AS s ON 1 = 1 ORDER BY id", true},
		{"name may come from an unmapped table", "SELECT a.note AS n FROM public.t AS a JOIN public.u AS u ON 1 = 1 ORDER BY id", true},
		{"outer CTE shadows a table", "WITH v AS (SELECT note AS id FROM public.t) SELECT s.id FROM (SELECT id FROM v ORDER BY id) AS s ORDER BY s.id NULLS LAST", true},
		{"rollup", "SELECT id, count(*) FROM public.t GROUP BY ROLLUP (id) ORDER BY id", true},
		{"cube", "SELECT id, count(*) FROM public.t GROUP BY CUBE (id) ORDER BY 1", true},
		{"plain group by", "SELECT id, count(*) FROM public.t GROUP BY id ORDER BY id", false},
		{"schema omitted in SQL", "SELECT id FROM t ORDER BY id", false},
		{"default schema written in SQL only", "SELECT id FROM public.v ORDER BY id", false},
		{"other schema than an unqualified mapping", "SELECT id FROM audit.v ORDER BY id", true},
		{"other schema than a qualified mapping", "SELECT id FROM audit.t ORDER BY id", true},
		{"unqualified name in two schemas", "SELECT id FROM w ORDER BY id", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := "public.t"
			w := queryInputWorld()
			w.Queries[0].Source = tc.sql
			w.Queries[0].Dialect = environment.ProviderPostgres
			if tc.name == "CTE shadows a table" {
				table = "t"
			}
			w.Persistence = []persistence.Mapping{{Table: table, Columns: []persistence.ColumnMapping{
				{Column: "id", Nullability: persistence.Required},
				{Column: "note", Nullability: persistence.Optional},
			}}}
			for _, extra := range []string{"v", "a.w", "b.w"} {
				w.Persistence = append(w.Persistence, persistence.Mapping{Table: extra, Columns: []persistence.ColumnMapping{
					{Column: "id", Nullability: persistence.Required},
				}})
			}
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

// MySQL and SQL Server reject NULLS FIRST / LAST, so the check must not ask for it.
func TestValidateQueryOrderNullsOnlyForDialectsThatAcceptIt(t *testing.T) {
	for dialect, want := range map[environment.DatabaseProvider]int{
		environment.ProviderPostgres: 1, environment.ProviderSQLite: 1,
		environment.ProviderMySQL: 0, environment.ProviderSQLServer: 0,
	} {
		w := queryInputWorld()
		w.Queries[0].Dialect = dialect
		w.Queries[0].Source = "SELECT id FROM public.t ORDER BY note"
		if got := validateQueryOrderNulls(w); len(got) != want {
			t.Errorf("%s: diagnostics = %+v, want %d", dialect, got, want)
		}
	}
}

func TestValidateQueryOrderNullsReportsUnparsedSQL(t *testing.T) {
	for _, tc := range []struct {
		sql  string
		want bool
	}{
		{"SELECT id::text FROM public.t ORDER BY note", true},
		{"SELECT id::text FROM public.t -- order by note", false},
	} {
		w := queryInputWorld()
		w.Queries[0].Dialect = environment.ProviderPostgres
		w.Queries[0].Source = tc.sql
		d := diagnosticByCode(validateQueryOrderNulls(w), "ORDER_NULLS_UNVERIFIED")
		if (d != nil) != tc.want || d != nil && d.Severity != Warning {
			t.Errorf("%q: diagnostic = %+v", tc.sql, d)
		}
	}
}
