package postgres

import (
	"strings"
	"testing"
)

var oldPairs = map[[2]string]bool{
	{"pg_catalog.varchar", "pg_catalog.text"}: true, {"pg_catalog.text", "pg_catalog.varchar"}: true,
	{"pg_catalog.date", "pg_catalog.timestamptz"}: true, {"pg_catalog.timestamptz", "pg_catalog.date"}: true,
	{"pg_catalog.int8", "pg_catalog.numeric"}: true,
}
var oldDeclarable = map[string]bool{
	"pg_catalog.bool": true, "pg_catalog.date": true, "pg_catalog.int8": true, "pg_catalog.jsonb": true,
	"pg_catalog.numeric": true, "pg_catalog.text": true, "pg_catalog.timestamptz": true, "pg_catalog.varchar": true,
}

func oldJoins(from, to string) bool {
	a, _, _ := strings.Cut(from, "(")
	b, _, _ := strings.Cut(to, "(")
	return !oldDeclarable[a] || !oldDeclarable[b] || a == b || oldPairs[[2]string{a, b}]
}

func TestReview9400(t *testing.T) {
	names := []string{"", "pg_catalog.varchar(20)", "pg_catalog.numeric(12,2)", "pg_catalog.int4", "pg_catalog.bpchar(3)", "public.status", "text"}
	for n := range oldDeclarable {
		names = append(names, n)
	}
	refused := 0
	for _, a := range names {
		for _, b := range names {
			if oldJoins(a, b) != foreignKeyJoins(a, b) {
				t.Errorf("%s -> %s differs", a, b)
			}
			if !foreignKeyJoins(a, b) {
				refused++
			}
		}
	}
	t.Logf("%d pairs, %d refused", len(names)*len(names), refused)
}
