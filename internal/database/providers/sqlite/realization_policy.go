package sqlite

import (
	"fmt"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/environment"
)

// RealizationPolicy owns deterministic SQLite Desired Physical realization
// rules that do not require a live database connection.
//
// SQLite is dynamically typed: a declared column type is a *type affinity*
// rather than a constraint on the stored value. Every decision below is
// therefore about what the declaration can actually make the database do, not
// about matching another provider's spelling.
type RealizationPolicy struct{}

func (RealizationPolicy) Provider() environment.DatabaseProvider { return environment.ProviderSQLite }

// PhysicalType maps a canonical storage type to the SQLite declared type whose
// affinity stores that value without losing it.
//
// Three cases are deliberate and are not one-to-one with PostgreSQL:
//
//   - varchar and text both map to TEXT. SQLite applies TEXT affinity to both
//     and enforces no length on either, so declaring VARCHAR(n) would suggest a
//     limit the database does not apply.
//   - datetime-tz and date map to TEXT. SQLite stores no timezone and no date
//     type. A calendar date has one spelling (YYYY-MM-DD) and the reader parses
//     it (`semantic.ParseCalendarDate`), so a day round-trips. A moment has NO
//     canonical spelling here and nothing normalizes one on write: measured on
//     modernc.org/sqlite in `:memory:`, binding a `time.Time` stores Go's
//     `String()` form (`2026-03-31 12:34:56 +0000 UTC`) while a caller's string
//     is stored as written, so five spellings of one instant coexisted in one
//     column. There is no moment reader, so a rule that reads this column as
//     `any` compares spellings, not instants. This is a limit, not a conversion.
//   - decimal maps to TEXT to keep the value exact. SQLite's NUMERIC affinity
//     for a DECIMAL declaration converts the value to REAL, which loses
//     precision: measured on 3.46.0, '123456789012345.678' read back as
//     123456789012346.0. TEXT keeps the digits. The cost is that ORDER BY and
//     comparison on the column are lexicographic, so a caller that needs numeric
//     ordering declares it explicitly (query.DerivedOrder carries an explicit
//     kind for exactly this reason).
func (RealizationPolicy) PhysicalType(storage persistence.StorageType) (string, error) {
	switch storage {
	case persistence.StorageInt64:
		return "INTEGER", nil
	case persistence.StorageVarchar, persistence.StorageText:
		return "TEXT", nil
	case persistence.StorageDateTimeTZ, persistence.StorageDate:
		// TEXT keeps a moment's exact text, which is the only shape SQLite can
		// give a calendar day or an instant. The moment is accepted in the CANONICAL
		// spelling only (UTC, fixed six-digit fraction, trailing Z; #8981): the write
		// path canonicalizes before binding, and a stored text in any other spelling
		// is refused by the digest rather than parsed into an instant. That makes
		// "a moment works on SQLite" a statement about the canonical spelling, not
		// about any text a column may hold.
		return "TEXT", nil
	case persistence.StorageDecimal:
		return "TEXT", nil
	case persistence.StorageBoolean:
		// See SQLiteTruthColumnType for why an INTEGER is the honest
		// declaration and what it does not enforce.
		return SQLiteTruthColumnType, nil
	case persistence.StorageJSON:
		return "TEXT", nil
	default:
		return "", fmt.Errorf("unsupported storage type %q for provider %q", storage, environment.ProviderSQLite)
	}
}

// DecimalType refuses a declared decimal width.
//
// PhysicalRealizationPolicy documents that a provider whose type cannot carry a
// width must return an error rather than quietly dropping it. SQLite has no
// exact decimal type at all, so there is no declared type that carries
// numeric(12,3): a NUMERIC declaration would convert the value to REAL, and a
// TEXT declaration keeps the digits but stores no width. Accepting the width
// here would let a Workspace believe the column is constrained.
func (RealizationPolicy) DecimalType(precision, scale int) (string, error) {
	return "", fmt.Errorf("provider %q cannot realize a decimal(%d,%d) column: SQLite has no exact decimal type, so the declared width would be dropped silently; declare a bare decimal (stored as TEXT) or keep the width on a provider that has one", environment.ProviderSQLite, precision, scale)
}

// VarcharType refuses a declared maximum length.
//
// SQLite stores every TEXT value with no length limit, and a declared
// VARCHAR(n) does not change that: measured on 3.46.0, a 10-character value
// inserted into a `VARCHAR(5)` column is stored whole and read back whole
// (PRAGMA table_info reports the declaration `VARCHAR(5)`, but nothing enforces
// it). PhysicalRealizationPolicy requires a provider that cannot carry a width
// to return an error rather than drop it, so accepting the length here would let
// a Workspace believe the column is bounded when the database never rejects an
// over-long value.
//
// A `CHECK (length(col) <= n)` would enforce it, but the physical model has no
// field for a column check, so the diff could never observe one: a schema whose
// check had been dropped would still compare equal. Enforcing a constraint the
// model cannot read back would make convergence mean less than it appears to.
func (RealizationPolicy) VarcharType(maxLength int) (string, error) {
	return "", fmt.Errorf("provider %q cannot realize a varchar(%d) column: SQLite applies no length limit to TEXT and a declared length is not enforced (measured on 3.46.0: a 10-character value is stored whole in a VARCHAR(5) column), so the declared bound would be dropped silently; declare a bare varchar (stored as TEXT) or keep the length on a provider that enforces one", environment.ProviderSQLite, maxLength)
}

// IndexDefaults reports SQLite's effective index defaults.
//
// The method is the same string the catalog reader reports, because a Desired
// index and an observed index are compared by that field: defaulting to
// PostgreSQL's "btree" here would make every SQLite index differ from itself.
// SQLite has exactly one index implementation, and no syntax selects another.
//
// A UNIQUE index treats NULLs as distinct (any number of NULLs may appear),
// which is the same effective treatment PostgreSQL calls the default.
func (RealizationPolicy) IndexDefaults() persistence.IndexDefaults {
	return persistence.IndexDefaults{
		Method:              "sqlite",
		UniqueNullTreatment: physical.UniqueNullTreatmentDistinct,
	}
}

// NormalizeIndexKey folds a key spelling into the form SQLite stores.
//
// SQLite's NULL position follows the direction and cannot be declared in an
// index at all: measured on 3.46.0, `CREATE INDEX ... (x NULLS LAST)` is
// rejected as "unsupported use of NULLS LAST". Ascending sorts NULLs first and
// descending sorts them last, so those two combinations are the default and are
// folded away. The other two (ASC NULLS LAST, DESC NULLS FIRST) cannot be
// expressed, so they are kept and the renderer refuses them rather than
// silently creating an index with different ordering.
func (RealizationPolicy) NormalizeIndexKey(key physical.IndexKey, method string) physical.IndexKey {
	if !strings.EqualFold(strings.TrimSpace(method), "sqlite") {
		return key
	}
	if key.Order == physical.IndexOrderAsc {
		key.Order = physical.IndexOrderDefault
	}
	switch {
	case key.Order == physical.IndexOrderDefault && key.NullsOrder == physical.IndexNullsOrderFirst:
		key.NullsOrder = physical.IndexNullsOrderDefault
	case key.Order == physical.IndexOrderDesc && key.NullsOrder == physical.IndexNullsOrderLast:
		key.NullsOrder = physical.IndexNullsOrderDefault
	}
	return key
}

// ResolveNamespace returns the namespace SQLite stores a database's tables in.
//
// SQLite has exactly one namespace in a TEI database: `main`, the attached
// database that is always present. Its catalog reports every table as
// main.<name>, so the Desired schema has to say `main` for the two to be
// compared as the same table.
//
// A mapping names the namespace the way the provider that owns the database
// writes it. The reference Workspace writes `public.orders` because its
// database is PostgreSQL, and that name does not carry over: measured on 3.46.0,
// `CREATE TABLE "public"."t"` fails with `unknown database "public"` unless a
// database is attached under that name, which TEI does not do. So a declared
// namespace is a label here, and the one namespace SQLite holds is where the
// table goes.
//
// The refusal is the case that matters: a mapping set that names two different
// namespaces asked for two namespaces, and SQLite holds one. Putting both in
// `main` would merge tables the mapping deliberately separated, so it is
// refused by name instead.
func (RealizationPolicy) ResolveNamespace(declared []string) (string, error) {
	if len(declared) > 1 {
		return "", fmt.Errorf("provider %q holds one namespace (main), but the mappings declare %d namespaces (%s), so the tables they separate cannot be realized; give the database's mappings one namespace or keep the database on a provider that holds several",
			environment.ProviderSQLite, len(declared), strings.Join(declared, ", "))
	}
	return "main", nil
}

// SQLiteTruthColumnType is the declared type of a boolean column.
//
// SQLite has no boolean type. `BOOLEAN` is a typename with NUMERIC affinity, so
// `CREATE TABLE t (flag BOOLEAN)` stores 2 happily (measured on 3.46.0: after
// inserting 2, typeof is integer and CAST to text is "2"), and a rule about
// truth would then read a value that is neither truth. INTEGER says what is
// actually stored — 1 for true, 0 for false — which is the same effective
// treatment the Oracle policy gives a truth with NUMBER(1).
//
// The limit this leaves is stated rather than hidden: neither INTEGER nor
// BOOLEAN constrains the domain, so the database does not reject a 2. A
// `CHECK (flag IN (0,1))` would reject it, but the physical model has no field
// for a column check, so the diff could never observe one: a schema whose check
// had been dropped would still compare equal to the Desired schema. Enforcing a
// domain the model cannot read back would let a reader believe convergence meant
// the enforcement was present.
const SQLiteTruthColumnType = "INTEGER"

var _ persistence.PhysicalRealizationPolicy = RealizationPolicy{}
var _ persistence.NamespaceResolutionPolicy = RealizationPolicy{}
