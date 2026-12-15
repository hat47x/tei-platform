package standardadapter

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// TestTheRequestIdentityNamesTheWholeTarget fixes #8096 A5's core: the confirmed
// request identity includes the operation's Application, the Capability, the
// detail Relation, the typed parent key, the stated digest and the rows. Any
// one of them changing makes a DIFFERENT request, so an operation identity
// reused for another target cannot come back as `replayed`.
func TestTheRequestIdentityNamesTheWholeTarget(t *testing.T) {
	base := collectionRequest{
		Application:  "order_entry",
		Capability:   "sales.order.save_all",
		Relation:     "sales.order.lines",
		ParentKey:    collectionParentKey{Attribute: "sales.order.order_id", Value: int64(9101)},
		StatedDigest: "sha256:aaa",
		Rows:         []any{map[string]any{"line": "1"}},
	}
	digest := func(request collectionRequest) string {
		t.Helper()
		d, err := (&CollectionAdapter{}).requestDigest(request)
		if err != nil {
			t.Fatalf("digest: %v", err)
		}
		return d
	}
	first := digest(base)
	if digest(base) != first {
		t.Fatal("the same request produced two digests")
	}

	changed := []struct {
		name   string
		mutate func(*collectionRequest)
	}{
		{"parent value", func(r *collectionRequest) { r.ParentKey.Value = int64(9102) }},
		{"parent attribute", func(r *collectionRequest) { r.ParentKey.Attribute = "sales.order.customer_id" }},
		{"application", func(r *collectionRequest) { r.Application = "repair_intake" }},
		{"capability", func(r *collectionRequest) { r.Capability = "sales.order.save_lines" }},
		{"relation", func(r *collectionRequest) { r.Relation = "sales.order.extras" }},
		{"stated digest", func(r *collectionRequest) { r.StatedDigest = "sha256:bbb" }},
		{"rows", func(r *collectionRequest) { r.Rows = []any{map[string]any{"line": "2"}} }},
		{"empty set", func(r *collectionRequest) { r.Rows = []any{} }},
	}
	for _, testCase := range changed {
		request := base
		if testCase.name == "rows" || testCase.name == "empty set" {
			request.Rows = append([]any(nil), base.Rows...)
		}
		testCase.mutate(&request)
		if got := digest(request); got == first {
			t.Fatalf("%s change kept the digest: two different targets would replay each other", testCase.name)
		}
	}

	// A typed parent key keeps 9101 and "9101" apart: the identity is typed,
	// not a string spelling (#8563).
	stringKey := base
	stringKey.ParentKey.Value = "9101"
	if got := digest(stringKey); got == first {
		t.Fatal("an int parent key and a string parent key produced one identity")
	}
}

// TestAnUnserializableRequestIsRefused fixes A5c: a value the fixed structure
// cannot serialize is refused with a reason, never folded into a placeholder
// digest that would record a result nobody can describe.
func TestAnUnserializableRequestIsRefused(t *testing.T) {
	_, err := (&CollectionAdapter{}).requestDigest(collectionRequest{
		Capability: "sales.order.save_all",
		ParentKey:  collectionParentKey{Attribute: "sales.order.order_id", Value: int64(9101)},
		Rows:       []any{map[string]any{"callback": func() {}}},
	})
	if err == nil {
		t.Fatal("an unserializable request produced a digest")
	}
	if !strings.Contains(err.Error(), "cannot be serialized") {
		t.Fatalf("error=%q, want it to name serialization", err)
	}
}

// TestAKeyShapeTheAdapterCannotMatchIsRefused fixes the fail-closed shapes of
// #8095 decision 4: no primary key and a composite primary key are refused
// before the write, each with its own diagnostic code.
func TestAKeyShapeTheAdapterCannotMatchIsRefused(t *testing.T) {
	mapping := func(keys ...core.CanonicalID) persistence.Mapping {
		return persistence.Mapping{
			ID:           "school.enrollment",
			SemanticData: "school.enrollment",
			Columns: []persistence.ColumnMapping{
				{Attribute: "school.enrollment.course_id", Column: "course_id", Storage: "int64"},
				{Attribute: "school.enrollment.enrollment_id", Column: "enrollment_id", Storage: "int64"},
				{Attribute: "school.enrollment.student_id", Column: "student_id", Storage: "int64"},
			},
			PrimaryKey: keys,
		}
	}
	row := map[string]any{"school.enrollment.enrollment_id": int64(11), "school.enrollment.student_id": int64(501)}
	cases := []struct {
		name   string
		detail persistence.Mapping
		code   string
	}{
		{"no primary key", mapping(), "COLLECTION_INPUT_KEY_NOT_DECLARED"},
		{"composite primary key", mapping("school.enrollment.enrollment_id", "school.enrollment.student_id"), "COLLECTION_INPUT_KEY_COMPOSITE"},
	}
	for _, testCase := range cases {
		err := validateDetailRows(testCase.detail, "school.enrollment.course_id", int64(1), []any{row}, nil)
		var collectionErr *CollectionInputError
		if !errors.As(err, &collectionErr) {
			t.Fatalf("%s: error=%v, want a CollectionInputError", testCase.name, err)
		}
		if collectionErr.Code != testCase.code {
			t.Fatalf("%s: code=%q, want %q", testCase.name, collectionErr.Code, testCase.code)
		}
	}
}
