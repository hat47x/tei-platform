package postgres

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Catalog completeness is not a decision about whether TEI can use the type.
func TestRoutineTypeDetailsPreservesObservedDomainFacts(t *testing.T) {
	zero, noModifier := 0, -1
	nullable, notNull := false, true
	base := &RoutineTypeRef{Schema: "pg_catalog", Name: "numeric"}
	for _, tc := range []struct {
		name  string
		body  string
		want  *RoutineTypeDetails
		valid bool
	}{
		{"unknown", `null`, nil, false},
		{"missing kind", `{}`, &RoutineTypeDetails{}, false},
		{"base", `{"kind":"b"}`, &RoutineTypeDetails{Kind: "b"}, true},
		{"domain false and zero", `{"kind":"d","domainBase":{"schema":"pg_catalog","name":"numeric"},"domainTypeModifier":0,"domainNotNull":false}`, &RoutineTypeDetails{Kind: "d", DomainBase: base, DomainTypeModifier: &zero, DomainNotNull: &nullable}, true},
		{"domain true and minus one", `{"kind":"d","domainBase":{"schema":"pg_catalog","name":"numeric"},"domainTypeModifier":-1,"domainNotNull":true}`, &RoutineTypeDetails{Kind: "d", DomainBase: base, DomainTypeModifier: &noModifier, DomainNotNull: &notNull}, true},
		{"domain missing modifier", `{"kind":"d","domainBase":{"schema":"pg_catalog","name":"numeric"},"domainNotNull":false}`, &RoutineTypeDetails{Kind: "d", DomainBase: base, DomainNotNull: &nullable}, false},
		{"domain missing nullability", `{"kind":"d","domainBase":{"schema":"pg_catalog","name":"numeric"},"domainTypeModifier":0}`, &RoutineTypeDetails{Kind: "d", DomainBase: base, DomainTypeModifier: &zero}, false},
		{"domain missing base", `{"kind":"d","domainTypeModifier":0,"domainNotNull":false}`, &RoutineTypeDetails{Kind: "d", DomainTypeModifier: &zero, DomainNotNull: &nullable}, false},
		{"domain incomplete base", `{"kind":"d","domainBase":{"name":"numeric"},"domainTypeModifier":0,"domainNotNull":false}`, &RoutineTypeDetails{Kind: "d", DomainBase: &RoutineTypeRef{Name: "numeric"}, DomainTypeModifier: &zero, DomainNotNull: &nullable}, false},
		{"base with domain fact", `{"kind":"b","domainNotNull":false}`, &RoutineTypeDetails{Kind: "b", DomainNotNull: &nullable}, false},
		{"element identity", `{"kind":"b","elementType":{"schema":"pg_catalog","name":"text"}}`, &RoutineTypeDetails{Kind: "b", ElementType: &RoutineTypeRef{Schema: "pg_catalog", Name: "text"}}, true},
		{"incomplete element", `{"kind":"b","elementType":{"schema":"pg_catalog"}}`, &RoutineTypeDetails{Kind: "b", ElementType: &RoutineTypeRef{Schema: "pg_catalog"}}, false},
		{"pseudo type observed", `{"kind":"p"}`, &RoutineTypeDetails{Kind: "p"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got *RoutineTypeDetails
			if err := json.Unmarshal([]byte(tc.body), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) || validRoutineTypeDetails(got) != tc.valid {
				t.Fatalf("decoded facts = %#v, valid=%t; want %#v, valid=%t", got, validRoutineTypeDetails(got), tc.want, tc.valid)
			}
			encoded, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var roundtrip *RoutineTypeDetails
			if err := json.Unmarshal(encoded, &roundtrip); err != nil || !reflect.DeepEqual(roundtrip, tc.want) {
				t.Fatalf("roundtrip changed facts: %s, %v", encoded, err)
			}
		})
	}
}
