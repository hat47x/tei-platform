package postgres

import (
	"fmt"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/environment"
)

// RealizationPolicy owns deterministic PostgreSQL Desired Physical realization
// rules that do not require a live database connection.
type RealizationPolicy struct{}

func (RealizationPolicy) Provider() environment.DatabaseProvider { return environment.ProviderPostgres }

func (RealizationPolicy) PhysicalType(storage persistence.StorageType) (string, error) {
	switch storage {
	case persistence.StorageInt64:
		return "pg_catalog.int8", nil
	case persistence.StorageVarchar:
		return "pg_catalog.varchar", nil
	case persistence.StorageText:
		return "pg_catalog.text", nil
	case persistence.StorageDateTimeTZ:
		return "pg_catalog.timestamptz", nil
	case persistence.StorageDate:
		return "pg_catalog.date", nil
	case persistence.StorageDecimal:
		return "pg_catalog.numeric", nil
	case persistence.StorageJSON:
		return "pg_catalog.jsonb", nil
	case persistence.StorageBoolean:
		// PostgreSQL names its boolean type `bool`; `boolean` is the SQL
		// spelling and is not a type name the DDL can create. I measured both
		// (`'pg_catalog.bool'::regtype` resolves, `'pg_catalog.boolean'::regtype`
		// does not), so the generated DDL states the name that exists.
		return "pg_catalog.bool", nil
	default:
		return "", fmt.Errorf("unsupported storage type %q for provider %q", storage, environment.ProviderPostgres)
	}
}

// DecimalType renders a declared decimal width as PostgreSQL's numeric(p,s).
func (RealizationPolicy) DecimalType(precision, scale int) (string, error) {
	if precision < 1 || scale < 0 || scale > precision {
		return "", fmt.Errorf("decimal width (%d,%d) is not a valid PostgreSQL numeric", precision, scale)
	}
	return fmt.Sprintf("pg_catalog.numeric(%d,%d)", precision, scale), nil
}

// VarcharType renders a declared maximum length as PostgreSQL's varchar(n).
// PostgreSQL accepts a length up to 10485760 on a varchar; a declaration past
// that is refused here rather than being truncated to something the database
// would accept, because a silently narrower column is a constraint the Source
// never stated.
func (RealizationPolicy) VarcharType(maxLength int) (string, error) {
	if maxLength < 1 || maxLength > maxPostgresVarcharLength {
		return "", fmt.Errorf("varchar length %d is outside 1..%d for PostgreSQL", maxLength, maxPostgresVarcharLength)
	}
	return fmt.Sprintf("pg_catalog.varchar(%d)", maxLength), nil
}

// maxPostgresVarcharLength is the largest length PostgreSQL accepts on a
// varchar declaration.
const maxPostgresVarcharLength = 10485760

func (RealizationPolicy) IndexDefaults() persistence.IndexDefaults {
	return persistence.IndexDefaults{
		Method:              "btree",
		UniqueNullTreatment: physical.UniqueNullTreatmentDistinct,
	}
}

func (RealizationPolicy) NormalizeIndexKey(key physical.IndexKey, method string) physical.IndexKey {
	if !strings.EqualFold(strings.TrimSpace(method), "btree") {
		return key
	}

	desc := key.Order == physical.IndexOrderDesc
	if key.Order == physical.IndexOrderAsc {
		key.Order = physical.IndexOrderDefault
	}
	if !desc && key.NullsOrder == physical.IndexNullsOrderLast {
		key.NullsOrder = physical.IndexNullsOrderDefault
	} else if desc && key.NullsOrder == physical.IndexNullsOrderFirst {
		key.NullsOrder = physical.IndexNullsOrderDefault
	}
	return key
}

var _ persistence.PhysicalRealizationPolicy = RealizationPolicy{}
