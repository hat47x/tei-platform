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

// A resource name authorizes one row, so two keys must not share it (#8607).
func TestAKeyResourceNamesOneRow(t *testing.T) {
	key := func(a, b string) string {
		return EncodeKey(KeyValue{Attribute: "s.order.a", Value: a}, KeyValue{Attribute: "s.order.b", Value: b})
	}
	first, second := key("1/b=2", "3"), key("1", "2/b=3")
	if KeyText(first) != KeyText(second) {
		t.Fatalf("the readable forms differ, so this pair proves nothing: %q %q", KeyText(first), KeyText(second))
	}
	for _, trial := range []struct{ key, want string }{
		{first, "escaped/a=1%2Fb=2/b=3"},
		{second, "escaped/a=1/b=2%2Fb=3"},
		{key("SL-1", "x=y 受注"), "a=SL-1/b=x=y 受注"},
		{key("/", "%2F"), "escaped/a=%2F/b=%252F"},
		// Without a slash the name is the one main gave the row, so a grant
		// for the literal text "%2F" must not name the row holding "/".
		{key("A%2FB", "100%"), "a=A%2FB/b=100%"},
		{key("A%25B", "1"), "a=A%25B/b=1"},
		{key("A/B", "100%"), "escaped/a=A%2FB/b=100%25"},
		{key("escaped", "1"), "a=escaped/b=1"},
		{key("", ""), "a=/b="},
	} {
		if got, ok := KeyResource(trial.key); !ok || got != trial.want {
			t.Errorf("resource of %q = %q (ok=%v), want %q", trial.key, got, ok, trial.want)
		}
	}
	if got, ok := KeyResource("a=1/b=2"); ok || got != "" {
		t.Errorf("a joined text became the resource %q", got)
	}
}
