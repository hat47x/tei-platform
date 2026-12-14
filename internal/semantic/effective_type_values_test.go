package semantic

import (
	"testing"

	"tei/internal/core"
)

// effectiveValuesTypes is a hand-written type table: a vocabulary type, an
// alias that inherits it, an alias that narrows it with its own values, a
// primitive with no vocabulary, and a pair of aliases that lead to each other.
func effectiveValuesTypes() map[core.CanonicalID]Type {
	return map[core.CanonicalID]Type{
		"std.status":    {ID: "std.status", Kind: TypeAlias, Underlying: "std.code", Values: []string{"open", "closed"}},
		"std.order":     {ID: "std.order", Kind: TypeAlias, Underlying: "std.status"},
		"std.open_only": {ID: "std.open_only", Kind: TypeAlias, Underlying: "std.status", Values: []string{"open"}},
		"std.code":      {ID: "std.code", Kind: TypePrimitive},
		"std.left":      {ID: "std.left", Kind: TypeAlias, Underlying: "std.right"},
		"std.right":     {ID: "std.right", Kind: TypeAlias, Underlying: "std.left"},
	}
}

func TestEffectiveTypeValuesReadsItsOwnVocabulary(t *testing.T) {
	values, declared := EffectiveTypeValues(effectiveValuesTypes(), "std.status")
	if !declared || len(values) != 2 || values[0] != "open" || values[1] != "closed" {
		t.Fatalf("values=%v declared=%v", values, declared)
	}
}

// An alias that states no values shows the vocabulary it inherits, so a screen
// reading an alias does not present a type with no allowed values when the
// declaration narrowed one.
func TestEffectiveTypeValuesInheritsAlongTheAliasChain(t *testing.T) {
	values, declared := EffectiveTypeValues(effectiveValuesTypes(), "std.order")
	if !declared || len(values) != 2 || values[1] != "closed" {
		t.Fatalf("values=%v declared=%v", values, declared)
	}
}

// A narrowing alias states its own vocabulary: the base's wider set is not
// merged with it, because the declaration called this alias narrower.
func TestEffectiveTypeValuesOwnValuesWinOverTheBase(t *testing.T) {
	values, declared := EffectiveTypeValues(effectiveValuesTypes(), "std.open_only")
	if !declared || len(values) != 1 || values[0] != "open" {
		t.Fatalf("values=%v declared=%v", values, declared)
	}
}

func TestEffectiveTypeValuesReportsNoVocabulary(t *testing.T) {
	for _, id := range []core.CanonicalID{"std.code", "std.unknown", "std.left"} {
		if values, declared := EffectiveTypeValues(effectiveValuesTypes(), id); declared {
			t.Fatalf("%s declared values %v; none is declared", id, values)
		}
	}
}

// The returned vocabulary is a copy: a consumer that appends to the values must
// not change the type table another consumer reads.
func TestEffectiveTypeValuesReturnsACopy(t *testing.T) {
	types := effectiveValuesTypes()
	values, _ := EffectiveTypeValues(types, "std.status")
	values[0] = "mutated"
	again, _ := EffectiveTypeValues(types, "std.status")
	if again[0] != "open" {
		t.Fatalf("the type table was mutated through the returned slice: %v", again)
	}
}

func TestTypeIndexKeepsTheFirstDeclarationOfOneID(t *testing.T) {
	index := TypeIndex([]Namespace{
		{ID: "first", Types: []Type{{ID: "std.code", Kind: TypePrimitive}}},
		{ID: "second", Types: []Type{{ID: "std.code", Kind: TypeAlias, Underlying: "std.text"}}},
	})
	if index["std.code"].Kind != TypePrimitive {
		t.Fatalf("TypeIndex picked the later declaration: %+v", index["std.code"])
	}
}

func TestEffectiveTypeValuesEmptySliceInherits(t *testing.T) {
	types := effectiveValuesTypes()
	alias := types["std.order"]
	alias.Values = []string{}
	types["std.order"] = alias
	values, declared := EffectiveTypeValues(types, "std.order")
	if !declared || len(values) != 2 || values[0] != "open" || values[1] != "closed" {
		t.Fatalf("values=%v declared=%v", values, declared)
	}
}
