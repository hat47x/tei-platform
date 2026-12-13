package standardadapter

import (
	"strings"
	"testing"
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
