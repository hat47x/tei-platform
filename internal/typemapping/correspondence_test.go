package typemapping_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/stdlib"
	"tei/internal/typemapping"
	"tei/internal/validation"
)

// The point of this file is that the correspondence table must not become a
// second validator. Every refusal the table states has to be the refusal
// internal/validation actually reports, for every standard type and every
// storage type, and every pair the table calls silent must be silent.
//
// The expectation is written from the table's own rule and checked against
// validation's diagnostic output; neither side is generated from the other.

// stdWorld holds one attribute of the given standard type stored with the given
// storage. The prelude is the real one, so an alias resolves the way the
// command resolves it.
func stdWorld(stdType typemapping.StdType, storage persistence.StorageType) ir.World {
	world := ir.World{
		Semantics: []semantic.Namespace{stdlib.SemanticNamespace(), {
			ID: "probe",
			Data: []semantic.Data{{
				ID:     "probe.record",
				Symbol: "Record",
				Attributes: []semantic.Attribute{{
					ID:      "probe.record.value",
					Symbol:  "value",
					TypeRef: core.CanonicalID(stdType),
				}},
			}},
		}},
		Databases: []database.Database{{
			ID:           "probe_store",
			Kind:         "relational",
			Ownership:    database.OwnershipManagedHere,
			SemanticUses: []core.CanonicalID{"probe"},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "probe_store.record",
			Database:     "probe_store",
			SemanticData: "probe.record",
			Table:        "public.record",
			Columns: []persistence.ColumnMapping{{
				Attribute:   "probe.record.value",
				Column:      "value",
				Storage:     storage,
				Nullability: persistence.Required,
			}},
			PrimaryKey: []core.CanonicalID{"probe.record.value"},
		}},
	}
	return world
}

// persistenceCodes returns the codes validation reports for the persistence
// mapping of one world. Only the three storage-vs-type checks are of interest
// here; another diagnostic about the fixture itself would hide the answer, so a
// fixture with a second error fails the test.
func persistenceCodes(world ir.World) (codes []string, other []string) {
	for _, diagnostic := range validation.Validate(world) {
		if strings.HasPrefix(diagnostic.Code, "PERSISTENCE_") {
			codes = append(codes, diagnostic.Code)
			continue
		}
		other = append(other, diagnostic.Code)
	}
	return codes, other
}

// TestTheRefusedPairsAreTheOnesValidationRefuses pins the two sides together for
// the whole matrix: for every standard type and every storage type, the table's
// verdict has to agree with what validation reports.
func TestTheRefusedPairsAreTheOnesValidationRefuses(t *testing.T) {
	table := typemapping.Correspondence()
	if table.SchemaVersion != typemapping.CorrespondenceSchemaVersion {
		t.Fatalf("schemaVersion=%q", table.SchemaVersion)
	}
	if len(table.Pairs) == 0 {
		t.Fatal("the correspondence has no rows; the classifier or the storage list changed")
	}
	seen := map[string]bool{}
	for _, pair := range table.Pairs {
		key := string(pair.StdType) + "/" + string(pair.Storage)
		if seen[key] {
			t.Fatalf("pair %s is stated twice", key)
		}
		seen[key] = true

		codes, other := persistenceCodes(stdWorld(pair.StdType, pair.Storage))
		if len(other) != 0 {
			t.Fatalf("%s/%s: the fixture has unrelated diagnostics %v; fix the fixture before trusting the storage answer",
				pair.StdType, pair.Storage, other)
		}

		switch pair.Verdict {
		case typemapping.VerdictRefused:
			if pair.RefusalCode == "" {
				t.Fatalf("%s/%s: refused without a refusal code", pair.StdType, pair.Storage)
			}
			if !contains(codes, pair.RefusalCode) {
				t.Fatalf("%s/%s: the table says validation refuses it with %s, but validation reported %v",
					pair.StdType, pair.Storage, pair.RefusalCode, codes)
			}
			if len(codes) != 1 {
				t.Fatalf("%s/%s: expected exactly the stated refusal, got %v", pair.StdType, pair.Storage, codes)
			}
		case typemapping.VerdictSilent:
			if len(codes) != 0 {
				t.Fatalf("%s/%s: the table says validation is silent, but validation reported %v",
					pair.StdType, pair.Storage, codes)
			}
			if pair.RefusalCode != "" {
				t.Fatalf("%s/%s: a silent pair carries a refusal code %q", pair.StdType, pair.Storage, pair.RefusalCode)
			}
		default:
			t.Fatalf("%s/%s: unknown verdict %q", pair.StdType, pair.Storage, pair.Verdict)
		}
	}

	// Every combination is stated: the table must not leave a hole a reader
	// would fill by assuming "no row means fine".
	for _, std := range typemapping.StdTypes {
		for _, storage := range persistence.StorageTypes {
			if !seen[string(std)+"/"+string(storage)] {
				t.Fatalf("%s/%s has no row", std, storage)
			}
		}
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// TestTheLossyPairsAreLossyForAStatedReason keeps the meaning judgement from
// becoming a silent adjective: a pair that is not exact has to say what the
// declaration has to add or lose.
func TestTheLossyPairsAreLossyForAStatedReason(t *testing.T) {
	for _, pair := range typemapping.Correspondence().Pairs {
		switch pair.Meaning {
		case typemapping.MeaningExact:
			if pair.Note != "" {
				t.Fatalf("%s/%s: an exact pair carries a note %q", pair.StdType, pair.Storage, pair.Note)
			}
		case typemapping.MeaningDeclaredConvention, typemapping.MeaningLossy, typemapping.MeaningUnrepresented:
			if strings.TrimSpace(pair.Note) == "" {
				t.Fatalf("%s/%s is %s without saying why", pair.StdType, pair.Storage, pair.Meaning)
			}
		default:
			t.Fatalf("%s/%s: unknown meaning %q", pair.StdType, pair.Storage, pair.Meaning)
		}
	}
}

// TestEveryStandardTypeIsResolvableThroughTheRealPrelude pins ResolveStdType
// against the standard library itself: every std type the prelude declares
// resolves to its own name, and an alias to it resolves the same way.
func TestEveryStandardTypeIsResolvableThroughTheRealPrelude(t *testing.T) {
	namespaces := []semantic.Namespace{stdlib.SemanticNamespace(), {
		ID: "probe",
		Types: []semantic.Type{
			{ID: "probe.alias", Symbol: "Alias", Kind: semantic.TypeAlias, Underlying: "std.money"},
			{ID: "probe.alias2", Symbol: "Alias2", Kind: semantic.TypeAlias, Underlying: "probe.alias"},
			{ID: "probe.own", Symbol: "Own", Kind: semantic.TypePrimitive},
		},
	}}
	types := typemapping.TypesOf(namespaces)
	for _, std := range typemapping.StdTypes {
		got, ok := typemapping.ResolveStdType(types, core.CanonicalID(std))
		if !ok || got != std {
			t.Fatalf("%s resolves to %q (ok=%t)", std, got, ok)
		}
	}
	for alias, want := range map[core.CanonicalID]typemapping.StdType{
		"probe.alias":  typemapping.StdMoney,
		"probe.alias2": typemapping.StdMoney,
	} {
		got, ok := typemapping.ResolveStdType(types, alias)
		if !ok || got != want {
			t.Fatalf("%s resolves to %q (ok=%t), want %q", alias, got, ok, want)
		}
	}
	// A foreign primitive is a different meaning, and an unknown ID is not a
	// type at all: neither may be reported as a standard type.
	for _, id := range []core.CanonicalID{"probe.own", "probe.missing", "std.nosuchtype"} {
		if got, ok := typemapping.ResolveStdType(types, id); ok {
			t.Fatalf("%s resolved to %q; it must not be read as a standard type", id, got)
		}
	}
}

// TestEveryStandardTypeHasAnAnswerForEveryStorage pins the shape of the table:
// a standard type without a preferred storage says so, rather than the caller
// assuming one exists.
func TestEveryStandardTypeHasAnAnswerForEveryStorage(t *testing.T) {
	for _, std := range typemapping.StdTypes {
		for _, storage := range persistence.StorageTypes {
			if _, ok := typemapping.PairFor(std, storage); !ok {
				t.Fatalf("%s/%s has no answer", std, storage)
			}
		}
	}
	// The types with no meaning-carrying storage are named, so a caller that
	// wants a proposal learns "none" rather than getting a guess.
	for _, std := range []typemapping.StdType{
		typemapping.StdTime, typemapping.StdBinary,
	} {
		if storage, ok := typemapping.Preferred(std); ok {
			t.Fatalf("%s proposed %q; it has no storage that carries its meaning", std, storage)
		}
	}
	for _, std := range []typemapping.StdType{
		// boolean has no boolean storage, so its proposal is the text spelling
		// the reader accepts; the table calls that a declared convention rather
		// than an exact match, which the loop below checks.
		typemapping.StdBoolean,
		typemapping.StdDate, typemapping.StdDatetime, typemapping.StdInteger,
		typemapping.StdDecimal, typemapping.StdMoney, typemapping.StdText,
		typemapping.StdIdentifier, typemapping.StdCode, typemapping.StdJSON,
	} {
		storage, ok := typemapping.Preferred(std)
		if !ok {
			t.Fatalf("%s has no proposal", std)
		}
		pair, ok := typemapping.PairFor(std, storage)
		if !ok {
			t.Fatalf("%s/%s has no answer", std, storage)
		}
		if pair.Meaning == typemapping.MeaningLossy || pair.Meaning == typemapping.MeaningUnrepresented {
			t.Fatalf("%s proposes %q, which the table itself calls %s", std, storage, pair.Meaning)
		}
	}
}

// TestTheHazardsAreNamed keeps the sentences a reader needs: a classification
// per pair cannot say that money has no unit or that a moment has no reader.
func TestTheHazardsAreNamed(t *testing.T) {
	table := typemapping.Correspondence()
	joined := strings.Join(table.Hazards, "\n")
	for _, want := range []string{"std.money", "std.datetime", "std.boolean"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the hazards do not name %s:\n%s", want, joined)
		}
	}
	if len(table.AuthorityLimits) == 0 {
		t.Fatal("the table states no authority limits")
	}
}

// TestTheBooleanHazardAgreesWithTheTable keeps the one sentence that can go
// stale on its own: the hazard list once said std.boolean has no storage type
// of its own, while Preferred(std.boolean) answers boolean and the table
// classifies that pair as exact. A reader who trusts the sentence would skip a
// column that carries the meaning, so the sentence has to follow the table.
func TestTheBooleanHazardAgreesWithTheTable(t *testing.T) {
	table := typemapping.Correspondence()
	joined := strings.Join(table.Hazards, "\n")
	if strings.Contains(joined, "std.boolean, std.time and std.binary have no storage") {
		t.Fatalf("the hazards still say std.boolean has no storage type, but the table proposes one:\n%s", joined)
	}
	storage, ok := typemapping.Preferred(typemapping.StdBoolean)
	if !ok {
		t.Fatal("std.boolean has no proposed storage, so the hazard sentence would be right after all")
	}
	if storage != persistence.StorageBoolean {
		t.Fatalf("std.boolean is proposed as %q, not boolean", storage)
	}
	found := false
	for _, pair := range table.Pairs {
		if pair.StdType == typemapping.StdBoolean && pair.Storage == persistence.StorageBoolean {
			found = true
			if pair.Meaning != typemapping.MeaningExact || pair.Verdict != typemapping.VerdictSilent {
				t.Fatalf("std.boolean in a boolean column is %q/%q, not exact/silent",
					pair.Meaning, pair.Verdict)
			}
		}
	}
	if !found {
		t.Fatal("the table states no std.boolean -> boolean pair, so the hazard sentence has nothing to follow")
	}
}
