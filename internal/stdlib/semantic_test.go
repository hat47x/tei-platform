package stdlib

// SemanticNamespace is TEI's standard semantic type library: the meanings a
// rule may name without declaring them itself (std.binary … std.time). Other
// packages read it as a contract:
//
//   - the Workspace loader merges it into every loaded World
//     (internal/workspace/loader.go),
//   - validation and operations resolve standard types through it
//     (internal/validation, internal/operations),
//   - the type/storage correspondence table answers for its type ids
//     (internal/typemapping, which names `std.text`, `std.datetime` …).
//
// It carried no tests. The tests below pin what those readers assume: the
// namespace id, the exact set of standard types, that each type id is derived
// from its symbol the one way, and that all of them are primitives. A change
// to any of those is not an internal refactor: it renames meanings that
// authored rules and the correspondence table already cite.

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// TestSemanticNamespaceNamesItself pins the namespace id every reader looks up.
func TestSemanticNamespaceNamesItself(t *testing.T) {
	ns := SemanticNamespace()
	if ns.ID != core.CanonicalID("std") {
		t.Fatalf("namespace id = %q, want %q", ns.ID, "std")
	}
}

// TestSemanticNamespaceProvidesTheStandardTypes pins the whole set.
//
// The list is written out rather than counted, because the failure has to name
// the type that appeared or disappeared: a count would not say which.
func TestSemanticNamespaceProvidesTheStandardTypes(t *testing.T) {
	want := []string{
		"std.binary",
		"std.boolean",
		"std.code",
		"std.date",
		"std.datetime",
		"std.decimal",
		"std.identifier",
		"std.integer",
		"std.json",
		"std.money",
		"std.text",
		"std.time",
	}

	ns := SemanticNamespace()
	got := make([]string, 0, len(ns.Types))
	for _, typ := range ns.Types {
		got = append(got, string(typ.ID))
	}

	if len(got) != len(want) {
		t.Fatalf("the library provides %d standard types, want %d: got %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("standard type %d = %q, want %q (the library order is part of its answer)", i, got[i], want[i])
		}
	}
}

// TestSemanticTypeIDsAreDerivedFromTheirSymbols holds "std." + symbol.
//
// A reader may look a type up by its symbol or by its id; if the two stopped
// agreeing, a rule that names `text` and the correspondence table that answers
// for `std.text` would be talking about different types.
func TestSemanticTypeIDsAreDerivedFromTheirSymbols(t *testing.T) {
	ns := SemanticNamespace()
	for _, typ := range ns.Types {
		want := core.CanonicalID("std." + typ.Symbol)
		if typ.ID != want {
			t.Fatalf("type %q has id %q; a standard type id is \"std.\" + its symbol", typ.Symbol, typ.ID)
		}
	}
}

// TestSemanticNamespaceTypesArePrimitive holds Kind == TypePrimitive.
//
// The comment says these are "standard-library meanings, not kernel kinds": a
// primitive has no values and no underlying type to resolve.
func TestSemanticNamespaceTypesArePrimitive(t *testing.T) {
	ns := SemanticNamespace()
	for _, typ := range ns.Types {
		if typ.Kind != semantic.TypePrimitive {
			t.Fatalf("standard type %q has kind %q, want %q", typ.ID, typ.Kind, semantic.TypePrimitive)
		}
		if len(typ.Values) != 0 {
			t.Fatalf("standard type %q declares enumerated values %v; a primitive has none", typ.ID, typ.Values)
		}
		if typ.Underlying != "" {
			t.Fatalf("standard type %q has an underlying type %q; a primitive has none", typ.ID, typ.Underlying)
		}
	}
}

// TestSemanticNamespaceHasNoDuplicateTypes holds that each meaning appears once.
//
// Two entries with the same id would let a lookup return either one, and the
// loader merges this namespace into every World: a duplicate would be a
// duplicate declaration in every Workspace.
func TestSemanticNamespaceHasNoDuplicateTypes(t *testing.T) {
	ns := SemanticNamespace()
	seen := map[core.CanonicalID]bool{}
	for _, typ := range ns.Types {
		if seen[typ.ID] {
			t.Fatalf("standard type %q appears more than once", typ.ID)
		}
		seen[typ.ID] = true
	}
}

// TestSemanticNamespaceIsStableAcrossCalls holds that the function returns the
// same answer every time: it builds the namespace from literals, not from
// process state, so two calls must agree.
func TestSemanticNamespaceIsStableAcrossCalls(t *testing.T) {
	first, second := SemanticNamespace(), SemanticNamespace()
	if len(first.Types) != len(second.Types) {
		t.Fatalf("two calls returned %d and %d types", len(first.Types), len(second.Types))
	}
	for i := range first.Types {
		a, b := first.Types[i], second.Types[i]
		if a.ID != b.ID || a.Symbol != b.Symbol || a.Kind != b.Kind || a.Underlying != b.Underlying {
			t.Fatalf("type %d differed between two calls: %+v vs %+v", i, a, b)
		}
		if len(a.Values) != len(b.Values) {
			t.Fatalf("type %d carried %d and %d values between two calls", i, len(a.Values), len(b.Values))
		}
	}
}
