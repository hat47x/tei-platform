package saveunit

import (
	"testing"

	"tei/internal/core"
)

// A key is the same key in any attribute order (#8563).
func TestSameAttributeSetIgnoresOrder(t *testing.T) {
	a := []core.CanonicalID{"s.d.a", "s.d.b"}
	if !sameAttributeSet(a, []core.CanonicalID{"s.d.b", "s.d.a"}) {
		t.Fatal("reordered key must be the same set")
	}
	if sameAttributeSet(a, []core.CanonicalID{"s.d.a"}) || sameAttributeSet(a, []core.CanonicalID{"s.d.a", "s.d.c"}) {
		t.Fatal("different keys must differ")
	}
	if a[0] != "s.d.a" {
		t.Fatal("input must not be reordered")
	}
}
