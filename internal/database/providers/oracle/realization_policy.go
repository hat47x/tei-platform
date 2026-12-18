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
		return "DATE", nil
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

// VarcharType renders a declared maximum length as Oracle's VARCHAR2(n CHAR).
// The declared length counts Unicode code points, and CHAR semantics make Oracle
// count the same unit instead of bytes. A VARCHAR2 column still cannot exceed
// 4000 bytes and a code point takes up to 4 bytes in AL32UTF8, so a length that
// the byte limit could not hold in the worst case is refused at generation time
// rather than narrowed (#6939 ruling of 2026-12-12).
func (RealizationPolicy) VarcharType(maxLength int) (string, error) {
	if maxLength < 1 || maxLength > maxOracleVarcharChars {
		return "", fmt.Errorf("varchar length %d is outside 1..%d for Oracle: VARCHAR2(n CHAR) is limited to %d bytes and a character takes up to %d bytes",
			maxLength, maxOracleVarcharChars, maxOracleVarcharBytes, maxBytesPerChar)
	}
	return fmt.Sprintf("VARCHAR2(%d CHAR)", maxLength), nil
}

const (
	// maxOracleVarcharBytes is the largest size Oracle accepts on a VARCHAR2.
	maxOracleVarcharBytes = 4000
	// maxBytesPerChar is the widest UTF-8 encoding of one code point.
	maxBytesPerChar = 4
	// maxOracleVarcharChars is the longest declared length that always fits.
	maxOracleVarcharChars = maxOracleVarcharBytes / maxBytesPerChar
)

func (RealizationPolicy) IndexDefaults() persistence.IndexDefaults {
	return persistence.IndexDefaults{}
}

func (RealizationPolicy) NormalizeIndexKey(key physical.IndexKey, _ string) physical.IndexKey {
	return key
}

var _ persistence.PhysicalRealizationPolicy = RealizationPolicy{}
