package typemapping_test

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/typemapping"
)

// The forward table (semantic type -> storage) and the reverse table (physical
// type -> semantic type) are two directions of one correspondence. The cycle is
// deliberately NOT injective: one storage serves several meanings (`varchar` is
// a proposal for `std.code`, `std.identifier` and `std.text`), because a column
// does not say which of them it holds. The law that must hold is a retraction:
// reading a proposal back gives a meaning at least as general as the proposal,
// and projecting that meaning again does not move. This file pins that law.
//
// The tests read the tables; they do not restate them.

// TestTheProjectionIsARetraction is the core law: for every standard type with a
// proposal, projecting the proposal's storage back and then projecting again
// reaches a fixed point, and the pair at the fixed point carries the meaning.
func TestTheProjectionIsARetraction(t *testing.T) {
	for _, std := range typemapping.StdTypes {
		storage, proposed := typemapping.Preferred(std)
		if !proposed {
			continue
		}
		// Kind 0: the proposal's storage must itself carry the proposed meaning.
		// A proposal that is lossy would put a loss into advice.
		pair, known := typemapping.PairFor(std, storage)
		if !known {
			t.Fatalf("%s proposes %q, but the forward table has no such pair", std, storage)
		}
		if pair.Meaning == typemapping.MeaningLossy || pair.Meaning == typemapping.MeaningUnrepresented {
			t.Fatalf("%s proposes %q, which the table itself calls %s", std, storage, pair.Meaning)
		}

		// Kind 1: the read-back is a meaning the storage states.
		readBack, ok := typemapping.SemanticTypeForStorage(storage)
		if !ok {
			t.Fatalf("%s proposes %q, but the projection cannot describe that storage", std, storage)
		}
		readBackPair, known := typemapping.PairFor(readBack, storage)
		if !known {
			t.Fatalf("read-back %s from %q has no forward pair", readBack, storage)
		}
		if readBackPair.Meaning == typemapping.MeaningLossy || readBackPair.Meaning == typemapping.MeaningUnrepresented {
			t.Fatalf("read-back %s from %q is %s; the projection would name a meaning the storage loses",
				readBack, storage, readBackPair.Meaning)
		}

		// Kind 2: a fixed point. Projecting the read-back's own proposal lands on
		// the same meaning, so the cycle cannot oscillate or drift.
		readBackStorage, ok := typemapping.Preferred(readBack)
		if !ok {
			t.Fatalf("read-back %s has no proposal", readBack)
		}
		again, ok := typemapping.SemanticTypeForStorage(readBackStorage)
		if !ok || again != readBack {
			t.Fatalf("cycle %s -> %q -> %s -> %q -> %s does not reach a fixed point",
				std, storage, readBack, readBackStorage, again)
		}
	}
}

// TestATypeWithNoProposalIsNotProjectedFromAnyPhysicalType states the other half:
// a standard type the forward table refuses to propose must not appear as a
// projection of some physical type the table does propose. Otherwise the
// projection would offer a meaning that cannot be written back.
func TestATypeWithNoProposalIsNotProjectedFromAnyPhysicalType(t *testing.T) {
	proposable := map[typemapping.StdType]bool{}
	for _, std := range typemapping.StdTypes {
		if _, ok := typemapping.Preferred(std); ok {
			proposable[std] = true
		}
	}
	for _, entry := range typemapping.PhysicalTypes {
		if entry.Storage == "" {
			continue
		}
		std, ok := typemapping.SemanticTypeForPhysicalType(entry.Name)
		if !ok {
			t.Fatalf("physical %q realises storage %q but projects to nothing", entry.Name, entry.Storage)
		}
		if !proposable[std] {
			t.Errorf("physical %q projects to %s, which the forward table refuses to propose", entry.Name, std)
		}
	}
}

// TestTheProjectionNeverReadsAStorageTheForwardTableCallsLossy keeps the
// direction honest for every pair, not only the proposals: a physical column may
// describe a meaning lossily, and the projection must not then call it exact.
func TestTheProjectionNeverReadsAStorageTheForwardTableCallsLossy(t *testing.T) {
	for _, entry := range typemapping.PhysicalTypes {
		std, ok := typemapping.SemanticTypeForPhysicalType(entry.Name)
		if !ok {
			continue
		}
		if entry.Storage == "" {
			// A described column with no storage type (`bytea`): no pair exists,
			// so there is no meaning verdict to compare.
			continue
		}
		pair, known := typemapping.PairFor(std, entry.Storage)
		if !known {
			t.Fatalf("physical %q projects to %s with storage %q, but the forward table has no such pair",
				entry.Name, std, entry.Storage)
		}
		if pair.Meaning == typemapping.MeaningLossy || pair.Meaning == typemapping.MeaningUnrepresented {
			t.Errorf("physical %q projects to %s, but %s/%s is %s",
				entry.Name, std, std, entry.Storage, pair.Meaning)
		}
	}
}

// TestReadBackIsStatedForEveryPair keeps the read-back vocabulary from being a
// decoration: every value is reachable from a stated pair, and a pair with no
// reader says so as `unsupported` rather than as an empty answer.
func TestReadBackIsStatedForEveryPair(t *testing.T) {
	seen := map[typemapping.ReadBack]bool{}
	for _, pair := range typemapping.Correspondence().Pairs {
		readBack, ok := typemapping.ReadBackFor(pair.StdType, pair.Storage)
		if !ok {
			t.Fatalf("%s/%s has no read-back answer", pair.StdType, pair.Storage)
		}
		if !readBack.Known() {
			t.Fatalf("%s/%s answers read-back %q, which is not in the vocabulary", pair.StdType, pair.Storage, readBack)
		}
		seen[readBack] = true
		// A refused or unrepresented pair has no reader; that is the one place an
		// `unsupported` is forced, so it cannot be used to hide a working pair.
		if pair.Verdict == typemapping.VerdictRefused && readBack != typemapping.ReadBackUnsupported {
			t.Fatalf("%s/%s is refused but answers read-back %q", pair.StdType, pair.Storage, readBack)
		}
		if pair.Meaning == typemapping.MeaningUnrepresented && readBack != typemapping.ReadBackUnsupported {
			t.Fatalf("%s/%s is unrepresented but answers read-back %q", pair.StdType, pair.Storage, readBack)
		}
	}
	for _, wanted := range []typemapping.ReadBack{
		typemapping.ReadBackExact, typemapping.ReadBackConversion, typemapping.ReadBackUnsupported,
	} {
		if !seen[wanted] {
			t.Fatalf("read-back %q is asserted for no pair", wanted)
		}
	}
	// The three kinds are distinct questions, so a pair that is stored exactly can
	// still be unreadable by a rule: a moment is stored in datetime-tz and no
	// OperatorInput names it.
	if readBack, ok := typemapping.ReadBackFor(typemapping.StdDatetime, persistence.StorageDateTimeTZ); !ok || readBack != typemapping.ReadBackUnsupported {
		t.Fatalf("std.datetime/datetime-tz answers %q (ok=%t), want unsupported", readBack, ok)
	}
	if readBack, ok := typemapping.ReadBackFor(typemapping.StdDate, persistence.StorageDate); !ok || readBack != typemapping.ReadBackConversion {
		t.Fatalf("std.date/date answers %q (ok=%t), want conversion", readBack, ok)
	}
	if readBack, ok := typemapping.ReadBackFor(typemapping.StdInteger, persistence.StorageInt64); !ok || readBack != typemapping.ReadBackExact {
		t.Fatalf("std.integer/int64 answers %q (ok=%t), want exact", readBack, ok)
	}
}

// TestABinaryColumnDescribesAMeaningWithNoStorageType pins the asymmetry that
// made this table necessary: a `bytea` column is binary, and TEI has no storage
// type that carries binary. The projection says what the column is; the proposal
// has nothing to offer. Collapsing the two would either call the column unknown
// or propose a text column that corrupts bytes.
func TestABinaryColumnDescribesAMeaningWithNoStorageType(t *testing.T) {
	for _, name := range []string{"pg_catalog.bytea", "BLOB", "binary"} {
		std, ok := typemapping.SemanticTypeForPhysicalType(name)
		if !ok || std != typemapping.StdBinary {
			t.Fatalf("%q projects to %q (ok=%t), want std.binary", name, std, ok)
		}
	}
	if storage, ok := typemapping.StorageForPhysicalType("pg_catalog.bytea"); ok {
		t.Fatalf("bytea answers storage %q; no storage type carries binary", storage)
	}
	if storage, ok := typemapping.Preferred(typemapping.StdBinary); ok {
		t.Fatalf("std.binary proposes %q; it has no storage type", storage)
	}
}

// TestAFloatingPointColumnIsNotAnExactDecimal pins the over-claim this table
// removed. A `real`/`float8` column holds a binary float, and the number reader
// refuses one, so naming it `std.decimal` produced an attribute a rule could not
// read. The column has no exact semantic counterpart.
func TestAFloatingPointColumnIsNotAnExactDecimal(t *testing.T) {
	for _, name := range []string{
		"real", "float", "float4", "float8", "double precision",
		"pg_catalog.float8", "pg_catalog.float4",
	} {
		if std, ok := typemapping.SemanticTypeForPhysicalType(name); ok {
			t.Fatalf("%q is read as %s; a binary float is not an exact decimal", name, std)
		}
	}
	// The exact decimal spellings still hold, so this is not a blanket refusal of
	// numeric types.
	for _, name := range []string{"numeric", "decimal", "pg_catalog.numeric(12,3)"} {
		std, ok := typemapping.SemanticTypeForPhysicalType(name)
		if !ok || std != typemapping.StdDecimal {
			t.Fatalf("%q is read as %q (ok=%t), want std.decimal", name, std, ok)
		}
	}
}

// TestMoneyColumnDescribesAnAmountWithoutAStorageType pins the second over-claim
// this table removed. PostgreSQL's `money` type is not a decimal: measured on
// 17.12, it stores 1234.5678 as 1,235 and 0.005 as 0, so it drops the fraction,
// and its printed form carries the server's currency symbol and grouping
// (lc_monetary decides both). The column still describes an amount, so the
// projection answers `std.money`; TEI has no storage type that carries a money
// column's own behaviour, so it names no storage.
func TestMoneyColumnDescribesAnAmountWithoutAStorageType(t *testing.T) {
	std, ok := typemapping.SemanticTypeForPhysicalType("money")
	if !ok || std != typemapping.StdMoney {
		t.Fatalf("money is read as %q (ok=%t), want std.money", std, ok)
	}
	if storage, ok := typemapping.StorageForPhysicalType("money"); ok {
		t.Fatalf("money answers storage %q; no storage type carries its behaviour", storage)
	}
	// The numeric spellings that DO keep a fraction still answer std.decimal, so
	// the refusal above is about the money type, not about every amount column.
	for _, name := range []string{"numeric", "decimal"} {
		std, ok := typemapping.SemanticTypeForPhysicalType(name)
		if !ok || std != typemapping.StdDecimal {
			t.Fatalf("%q is read as %q (ok=%t), want std.decimal", name, std, ok)
		}
	}
}

// TestThePhysicalTableNamesOnlyKnownStorageTypes keeps a typo in the reverse
// table from becoming a silent "no answer": every entry names a storage type the
// vocabulary accepts, or names none at all.
func TestThePhysicalTableNamesOnlyKnownStorageTypes(t *testing.T) {
	seen := map[string]bool{}
	for _, entry := range typemapping.PhysicalTypes {
		if seen[entry.Name] {
			t.Fatalf("physical type %q is stated twice", entry.Name)
		}
		seen[entry.Name] = true
		if entry.Storage == "" && entry.Describes == "" {
			t.Fatalf("physical type %q answers neither a storage nor a meaning", entry.Name)
		}
		if entry.Storage != "" && entry.Describes != "" {
			t.Fatalf("physical type %q states both a storage and a described meaning; one of them will be ignored",
				entry.Name)
		}
		if entry.Storage != "" && !entry.Storage.Valid() {
			t.Fatalf("physical type %q names storage %q, which the vocabulary does not accept",
				entry.Name, entry.Storage)
		}
		if entry.Describes != "" && !entry.Describes.Known() {
			t.Fatalf("physical type %q describes %q, which is not a standard type",
				entry.Name, entry.Describes)
		}
	}
	// Every storage type the forward table can propose is reachable from at least
	// one physical spelling; otherwise a proposal could not be read back.
	for _, storage := range persistence.StorageTypes {
		if len(typemapping.PhysicalTypeNamesForStorage(storage)) == 0 {
			t.Fatalf("storage %q has no physical spelling in the reverse table", storage)
		}
	}
}
