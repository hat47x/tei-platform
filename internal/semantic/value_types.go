package semantic

import "tei/internal/core"

// followAlias reports whether id is one of roots, or an alias that leads to
// one. A cycle of aliases leads nowhere.
func followAlias(types map[core.CanonicalID]Type, id core.CanonicalID, roots ...core.CanonicalID) bool {
	seen := map[core.CanonicalID]bool{}
	for id != "" && !seen[id] {
		for _, root := range roots {
			if id == root {
				return true
			}
		}
		seen[id] = true
		typ, known := types[id]
		if !known || typ.Kind != TypeAlias {
			return false
		}
		id = typ.Underlying
	}
	return false
}

// RootType follows an alias to the type it stands for. An unknown type, or a
// cycle of aliases, answers the last type reached.
func RootType(types map[core.CanonicalID]Type, id core.CanonicalID) core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	for !seen[id] {
		seen[id] = true
		typ, known := types[id]
		if !known || typ.Kind != TypeAlias || typ.Underlying == "" {
			break
		}
		id = typ.Underlying
	}
	return id
}

// IsNumberType reports whether a type is a number: std.integer, std.decimal,
// std.money, or an alias of one. It is the rule the validator applies to a
// rule that reads a number.
func IsNumberType(types map[core.CanonicalID]Type, id core.CanonicalID) bool {
	return followAlias(types, id, "std.integer", "std.decimal", "std.money")
}

// IsCalendarDateType reports whether a type is a calendar date: std.date or
// an alias of it. A moment in time (std.datetime) is not one.
func IsCalendarDateType(types map[core.CanonicalID]Type, id core.CanonicalID) bool {
	return followAlias(types, id, "std.date")
}

// IsMomentType reports whether a type is a moment in time: std.datetime or an
// alias of it. A calendar date (std.date) is not one; which day a moment falls
// on depends on a zone the record does not hold.
func IsMomentType(types map[core.CanonicalID]Type, id core.CanonicalID) bool {
	return followAlias(types, id, "std.datetime")
}

// IsTextType reports whether a type is a text: std.text or an alias of it.
func IsTextType(types map[core.CanonicalID]Type, id core.CanonicalID) bool {
	return followAlias(types, id, "std.text")
}

// IsTruthType reports whether a type is a truth: std.boolean or an alias of it.
func IsTruthType(types map[core.CanonicalID]Type, id core.CanonicalID) bool {
	return followAlias(types, id, "std.boolean")
}

// TypeIndex maps every declared type of the namespaces by canonical ID. A
// duplicate ID keeps the first declaration: the validator reports the duplicate
// separately, so this index neither hides it nor picks a winner.
func TypeIndex(namespaces []Namespace) map[core.CanonicalID]Type {
	out := map[core.CanonicalID]Type{}
	for _, namespace := range namespaces {
		for _, typ := range namespace.Types {
			if _, exists := out[typ.ID]; exists {
				continue
			}
			out[typ.ID] = typ
		}
	}
	return out
}

// EffectiveTypeValues returns the value vocabulary the declared type states. A
// type that states values states its own; an alias that states none inherits
// the vocabulary of the type it is declared from, walking the alias chain. The
// second result is false when no type on the chain states a nonempty vocabulary.
// An empty Values slice is treated as unstated; this reader does not represent
// an explicitly empty allowed set.
func EffectiveTypeValues(types map[core.CanonicalID]Type, id core.CanonicalID) ([]string, bool) {
	seen := map[core.CanonicalID]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		typ, known := types[id]
		if !known {
			return nil, false
		}
		if len(typ.Values) > 0 {
			return append([]string(nil), typ.Values...), true
		}
		if typ.Kind != TypeAlias {
			return nil, false
		}
		id = typ.Underlying
	}
	return nil, false
}
