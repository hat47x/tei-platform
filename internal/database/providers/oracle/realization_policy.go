package oracle

import (
	"fmt"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/environment"
)

// RealizationPolicy owns the offline Oracle Desired Physical realization rules
// that TEI already supported before a connected Oracle Provider exists.
type RealizationPolicy struct{}

func (RealizationPolicy) Provider() environment.DatabaseProvider { return environment.ProviderOracle }

func (RealizationPolicy) PhysicalType(storage persistence.StorageType) (string, error) {
	switch storage {
	case persistence.StorageInt64:
		return "NUMBER(19)", nil
	case persistence.StorageVarchar:
		return "VARCHAR2(255)", nil
	case persistence.StorageText:
		return "CLOB", nil
	case persistence.StorageDateTimeTZ:
		return "TIMESTAMP WITH TIME ZONE", nil
	case persistence.StorageDate:
		// Oracle's DATE holds a time of day, unlike a calendar day. Declaring
		// that type for a calendar day would claim the time is always midnight,
		// which nothing here establishes: the day a value lands on would depend
		// on whatever wrote the time. The calendar day is therefore refused on
		// Oracle until a measurement settles it (#8981 judgment 5), instead of
		// being adopted automatically.
		return "", fmt.Errorf(
			"provider %q cannot realize a calendar-day column: Oracle's DATE holds a time of day, and no measurement establishes that it keeps a day exactly",
			environment.ProviderOracle,
		)
	case persistence.StorageDecimal:
		return "NUMBER", nil
	case persistence.StorageBoolean:
		// Oracle has no boolean column type, so a truth is stored as the number
		// 1 or 0 and read back as a number. The reader takes a bool where the
		// provider hands one back; this provider hands a number, so the value is
		// converted where it is read rather than spelled as text.
		return "NUMBER(1)", nil
	case persistence.StorageJSON:
		return "CLOB", nil
	default:
		return "", fmt.Errorf("unsupported storage type %q for provider %q", storage, environment.ProviderOracle)
	}
}

// DecimalType renders a declared decimal width as Oracle's NUMBER(p,s).
func (RealizationPolicy) DecimalType(precision, scale int) (string, error) {
	if precision < 1 || scale < 0 || scale > precision {
		return "", fmt.Errorf("decimal width (%d,%d) is not a valid Oracle NUMBER", precision, scale)
	}
	return fmt.Sprintf("NUMBER(%d,%d)", precision, scale), nil
}

// VarcharType renders a declared maximum length as Oracle's VARCHAR2(n).
// Oracle measures a VARCHAR2 length in bytes by default, so a declaration in
// characters can exceed the column's capacity for multibyte text. The
// byte-semantics variant (`VARCHAR2(n CHAR)`) is a separate decision this
// policy does not take on its own; the caller is told the width was carried as
// a plain VARCHAR2 so the difference stays visible.
func (RealizationPolicy) VarcharType(maxLength int) (string, error) {
	if maxLength < 1 || maxLength > maxOracleVarcharLength {
		return "", fmt.Errorf("varchar length %d is outside 1..%d for Oracle", maxLength, maxOracleVarcharLength)
	}
	return fmt.Sprintf("VARCHAR2(%d)", maxLength), nil
}

// maxOracleVarcharLength is the largest length Oracle accepts on a VARCHAR2
// declaration.
const maxOracleVarcharLength = 4000

func (RealizationPolicy) IndexDefaults() persistence.IndexDefaults {
	return persistence.IndexDefaults{}
}

func (RealizationPolicy) NormalizeIndexKey(key physical.IndexKey, _ string) physical.IndexKey {
	return key
}

var _ persistence.PhysicalRealizationPolicy = RealizationPolicy{}
