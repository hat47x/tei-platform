package saveunit

import (
	"reflect"
	"testing"
)

// Delimiters, quotes and look-alike spellings stay inside their value (#8563).
func TestAKeyValueHoldingDelimitersIsNotSplit(t *testing.T) {
	columns := []keyColumn{{label: "tenant"}, {label: "number"}}
	columns[0].mapped.Attribute = "s.order.tenant"
	columns[1].mapped.Attribute = "s.order.number"
	for _, want := range [][2]string{
		{"A/B", "A=B"}, {`"x"`, `\`}, {"001", "1"}, {"受注/一", "a/number=b"}, {"", "x"},
	} {
		key := EncodeKey(
			KeyValue{Attribute: "s.order.tenant", Value: want[0]},
			KeyValue{Attribute: "s.order.number", Value: want[1]},
		)
		got, err := parseKeyString("s.order", key, columns)
		if err != nil || !reflect.DeepEqual(got, map[string]string{"tenant": want[0], "number": want[1]}) {
			t.Fatalf("values %q read back as %v (err=%v)", want, got, err)
		}
	}
	one := EncodeKey(KeyValue{Attribute: "s.order.tenant", Value: "1/number=2"})
	two := EncodeKey(KeyValue{Attribute: "s.order.tenant", Value: "1"}, KeyValue{Attribute: "s.order.number", Value: "2"})
	if one == two {
		t.Fatalf("two different keys share one identity %q", one)
	}
	if KeyText(two) != "tenant=1/number=2" {
		t.Fatalf("display=%q", KeyText(two))
	}
	// A joined string is not a key.
	if _, err := parseKeyString("s.order", "tenant=1/number=2", columns); err == nil {
		t.Fatal("a delimiter-joined key was accepted")
	}
}
