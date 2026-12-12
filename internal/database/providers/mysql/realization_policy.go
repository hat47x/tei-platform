package mysql

import (
	"fmt"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/environment"
)

// MySQLTruthColumnType is the declared type of a boolean column.
//
// MySQL's BOOLEAN is an alias for TINYINT(1), and the alias neither enforces
// truth nor narrows the stored values: measured on 8.4.11 under
// STRICT_TRANS_TABLES, a TINYINT(1) column stores 2 as 2 and reads it back as
// 2. TINYINT(1) says what is actually stored — a small integer whose 1 and 0
// the truth reader accepts — which is the same effective treatment the SQLite
// policy gives a truth with INTEGER.
const MySQLTruthColumnType = "TINYINT(1)"

// RealizationPolicy owns deterministic MySQL Desired Physical realization
// rules that do not require a live database connection.
//
// MySQL enforces more of its declared types than SQLite does, and the
// enforcement depends on the session's sql_mode: measured on 8.4.11 with the
// server default (STRICT_TRANS_TABLES included), an over-long VARCHAR insert
// fails with error 1406 instead of truncating. The rules below assume that
// strict default; a server that silently truncates would not enforce what the
// declarations say, and that difference belongs to the server's
// configuration, not to this policy.
type RealizationPolicy struct{}

func (RealizationPolicy) Provider() environment.DatabaseProvider { return environment.ProviderMySQL }

// PhysicalType maps a canonical storage type to the MySQL declared type whose
// column stores that value as the declaration states.
//
// Measured on 8.4.11 (information_schema.COLUMNS reports the declared form
// back as COLUMN_TYPE: bigint, varchar(5), text, date, datetime(6),
// decimal(6,2), json, tinyint(1)):
//
//   - bare varchar and text both map to TEXT. MySQL requires a length on
//     VARCHAR, so the bare case cannot keep one; TEXT (64 KiB) carries the
//     value whole. A declared length goes through VarcharType, which MySQL
//     enforces.
//   - a moment maps to DATETIME(6). MySQL has no timezone-aware datetime:
//     measured on 8.4.11, the string 2026-03-31T12:34:56.789+09:00 inserted
//     into a DATETIME(6) column is stored as 2026-03-31 03:34:56.789000 — the
//     instant is converted through the session time zone and the offset is
//     gone. Microseconds survive; the zone does not. A rule that compares
//     instants compares them correctly when every writer converts the same
//     way, which is the session zone's job, not the declaration's.
//   - json maps to JSON. MySQL normalizes a stored document: measured on
//     8.4.11, {"b": 1, "a": 2} is stored and read back as {"a": 2, "b": 1} —
//     key order is sorted and duplicates are dropped. A rule comparing JSON
//     spellings compares normalized forms.
func (RealizationPolicy) PhysicalType(storage persistence.StorageType) (string, error) {
	switch storage {
	case persistence.StorageInt64:
		return "BIGINT", nil
	case persistence.StorageVarchar, persistence.StorageText:
		return "TEXT", nil
	case persistence.StorageDate:
		return "DATE", nil
	case persistence.StorageDateTimeTZ:
		return "DATETIME(6)", nil
	case persistence.StorageDecimal:
		// MySQL's bare DECIMAL is DECIMAL(10,0): it keeps no fractional digits
		// at all, so a bare decimal declaration would lose 1.5 to 2 (with the
		// strict mode refusing or rounding depending on the statement form).
		// DECIMAL(65,30) is the widest form MySQL has, and it is the honest
		// shape for "a decimal with no declared width": up to 35 integer and 30
		// fractional digits, all exact. A declared width goes through
		// DecimalType.
		return "DECIMAL(65,30)", nil
	case persistence.StorageBoolean:
		return MySQLTruthColumnType, nil
	case persistence.StorageJSON:
		return "JSON", nil
	default:
		return "", fmt.Errorf("unsupported storage type %q for provider %q", storage, environment.ProviderMySQL)
	}
}

// DecimalType reports the declared form of a decimal column that states a
// width.
//
// MySQL carries both: measured on 8.4.11, a DECIMAL(6,2) column reports
// decimal(6,2) in information_schema.COLUMNS. What the strict default does not
// do is protect the fractional digits from rounding: measured on 8.4.11,
// inserting 1.234 into DECIMAL(6,2) stores 1.23 — the value crosses the
// declared scale and MySQL rounds it without an error under
// STRICT_TRANS_TABLES (the 1264/1265 truncation errors fire on non-numeric
// and out-of-range values, not on scale rounding). The declared width is
// carried, and this rounding is the same declared-convention behaviour the
// type-mapping ledger records for PostgreSQL's numeric; a caller that needs
// exact scale rounding declares it explicitly.
func (RealizationPolicy) DecimalType(precision, scale int) (string, error) {
	if precision < 1 || precision > 65 {
		return "", fmt.Errorf("provider %q cannot realize a decimal(%d,%d) column: MySQL carries at most 65 digits of precision", environment.ProviderMySQL, precision, scale)
	}
	if scale < 0 || scale > precision {
		return "", fmt.Errorf("provider %q cannot realize a decimal(%d,%d) column: MySQL requires 0 <= scale <= precision", environment.ProviderMySQL, precision, scale)
	}
	return fmt.Sprintf("DECIMAL(%d,%d)", precision, scale), nil
}

// VarcharType reports the declared form of a varchar column that states a
// maximum length.
//
// MySQL enforces the length: measured on 8.4.11 under STRICT_TRANS_TABLES, a
// 10-character value inserted into a VARCHAR(5) column fails with error 1406
// (Data too long) and the row is not stored. The bound the declaration states
// is the bound the database applies. The byte limit (65,535 bytes for the
// whole row, in the row format MySQL 8 uses by default) is far above the
// lengths a mapping declares.
func (RealizationPolicy) VarcharType(maxLength int) (string, error) {
	if maxLength < 1 {
		return "", fmt.Errorf("provider %q cannot realize a varchar(%d) column: the declared length must be at least 1", environment.ProviderMySQL, maxLength)
	}
	return fmt.Sprintf("VARCHAR(%d)", maxLength), nil
}

// IndexDefaults reports MySQL's effective index defaults.
//
// The method is the same string the catalog reader reports, because a Desired
// index and an observed index are compared by that field: measured on 8.4.11,
// SHOW INDEX reports Index_type = BTREE for an ordinary secondary index. A
// UNIQUE index treats NULLs as distinct (any number of NULL rows may share a
// unique key), which matches the default treatment the other policies state.
func (RealizationPolicy) IndexDefaults() persistence.IndexDefaults {
	return persistence.IndexDefaults{
		Method:              "BTREE",
		UniqueNullTreatment: physical.UniqueNullTreatmentDistinct,
	}
}

// NormalizeIndexKey folds a key spelling into the form MySQL stores.
//
// MySQL cannot declare a NULL position in an index at all: NULLS FIRST and
// NULLS LAST are not in the grammar. Ascending sorts NULLs first and
// descending sorts them last, so those two combinations are MySQL's effective
// default and are folded away. The other two (ASC NULLS LAST, DESC NULLS
// FIRST) cannot be expressed, so they are kept and the renderer refuses them
// rather than silently creating an index with different ordering.
func (RealizationPolicy) NormalizeIndexKey(key physical.IndexKey, method string) physical.IndexKey {
	if !strings.EqualFold(strings.TrimSpace(method), "BTREE") {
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
