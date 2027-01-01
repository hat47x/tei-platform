package schematosemantic

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
)

// Reverse engineering turns an observed physical schema into a candidate TEI
// data model. It cannot produce accepted meaning: a physical constraint is a
// fact about storage, and whether a column is a business key, whether a
// nullable column is optional in the domain, and whether a table is a Data at
// all are Owner decisions.
//
// This file is the part of that judgement that can be stated mechanically: how
// much of the observed structure this projection could account for, what it
// had to leave out, and which storage type each column maps to for the
// provider that would realize it. An incomplete reverse engineering that says
// so is useful; one that silently drops columns is not.
//
// It reports, it does not decide. Proposing the result as accepted meaning is a
// separate, Owner-held step.

// CoverageStatus is the reverse-engineering outcome for the observed schema as
// a whole. It is never "complete" while any table, column or constraint had to
// be dropped: an account that hides its gaps reads as a faithful model.
type CoverageStatus string

const (
	// CoverageComplete means every observed table, column and constraint
	// reached the candidate model.
	CoverageComplete CoverageStatus = "complete"
	// CoveragePartial means the candidate model exists but something observed
	// was left out or could not be mapped. The gaps are listed.
	CoveragePartial CoverageStatus = "partial"
	// CoverageEmpty means there was nothing to project.
	CoverageEmpty CoverageStatus = "empty"
)

// CoverageStatuses lists every status in report order.
var CoverageStatuses = []CoverageStatus{CoverageComplete, CoveragePartial, CoverageEmpty}

func (c CoverageStatus) Valid() bool {
	for _, valid := range CoverageStatuses {
		if c == valid {
			return true
		}
	}
	return false
}

// SchemaObjectKind names the kind of observed object a gap is about.
type SchemaObjectKind string

const (
	ObjectTable      SchemaObjectKind = "table"
	ObjectColumn     SchemaObjectKind = "column"
	ObjectConstraint SchemaObjectKind = "constraint"
	ObjectIndex      SchemaObjectKind = "index"
)

// SchemaObjectKinds lists every object kind in report order.
var SchemaObjectKinds = []SchemaObjectKind{ObjectTable, ObjectColumn, ObjectConstraint, ObjectIndex}

func (k SchemaObjectKind) Valid() bool {
	for _, valid := range SchemaObjectKinds {
		if k == valid {
			return true
		}
	}
	return false
}

// Gap is one observed object the projection could not carry into the candidate
// model, with the reason. It is deliberately per object: a count would let a
// reader believe the gaps are interchangeable.
type Gap struct {
	Kind   SchemaObjectKind `json:"kind"`
	Object string           `json:"object"`
	Reason string           `json:"reason"`
}

// ColumnTypeMapping records how one observed column's physical type was read.
//
// A storage type of "" means the projection did not recognise the physical
// type. It is reported and the column still reaches the candidate model with
// the catch-all type, so a reader can see both that the column exists and that
// its type is authoritative only in the database.
type ColumnTypeMapping struct {
	Table        string `json:"table"`
	Column       string `json:"column"`
	PhysicalType string `json:"physicalType"`
	// Storage is the persistence storage type that would realize this column
	// for the target provider, or "" when it could not be determined.
	Storage persistence.StorageType `json:"storage,omitempty"`
	// Precision and Scale carry the declared decimal width an observed column
	// has. They are nil for a bare decimal and for every non-decimal column. A
	// reverse engineering that drops them produces a mapping that rebuilds a
	// different column, so they are read here and reported.
	Precision *int `json:"precision,omitempty"`
	Scale     *int `json:"scale,omitempty"`
	// MaxLength is the declared length of an observed varchar, nil without one.
	MaxLength *int `json:"maxLength,omitempty"`
	// RealizedPhysicalType is what the provider's realization policy would
	// write back for that storage type. Equal to PhysicalType when the round
	// trip is faithful.
	RealizedPhysicalType string `json:"realizedPhysicalType,omitempty"`
	// RoundTrips reports whether the observed physical type is the one the
	// provider's own policy would produce for the mapped storage type. A false
	// value is the reverse-engineering finding that matters: the model would
	// not rebuild the table it was read from.
	RoundTrips bool `json:"roundTrips"`
	// Reason explains a false RoundTrips or an empty Storage.
	Reason string `json:"reason,omitempty"`
}

// CoverageReport is what one reverse engineering of an observed schema
// accounted for.
type CoverageReport struct {
	Database string         `json:"database"`
	Status   CoverageStatus `json:"status"`
	// Counts are the observed objects, not the projected ones, so a reader can
	// compare them with the model.
	TablesObserved      int `json:"tablesObserved"`
	ColumnsObserved     int `json:"columnsObserved"`
	ConstraintsObserved int `json:"constraintsObserved"`
	IndexesObserved     int `json:"indexesObserved"`
	// Gaps names every observed object that did not reach the candidate model.
	Gaps []Gap `json:"gaps,omitempty"`
	// ColumnTypes is one entry per observed column, in table then column name
	// order, so a reader can find the column whose type the model got wrong.
	ColumnTypes []ColumnTypeMapping `json:"columnTypes,omitempty"`
	// RoundTripFailures counts ColumnTypes entries whose RoundTrips is false.
	RoundTripFailures int `json:"roundTripFailures"`
	// NotCarried states the questions this report does not answer. It is
	// written rather than implied: a complete coverage means the structure was
	// accounted for, not that the model is accepted meaning.
	NotCarried []string `json:"notCarried"`
}

// CoverageOptions selects the provider whose realization policy the round-trip
// check uses. An empty provider skips the round-trip check, which is then
// reported as not carried.
type CoverageOptions struct {
	Provider environment.DatabaseProvider
}

// AssessCoverage reports how much of one observed snapshot the projection
// accounted for, and whether the mapped storage types would rebuild the
// observed columns for the given provider.
//
// It reads the same snapshot Project reads; it does not mutate it and does not
// read the candidate namespace, so a regression in the projection cannot make
// the coverage report agree with it.
func AssessCoverage(snapshot physical.SchemaSnapshot, opts CoverageOptions) CoverageReport {
	normalized := snapshot.Normalize()
	report := CoverageReport{
		Database: string(normalized.Database),
		Status:   CoverageComplete,
		NotCarried: []string{
			"whether a table is a Data and a column is an Attribute of accepted meaning: this reads storage structure, not domain meaning",
			"whether a physical key is the business key: the candidate key stays a structural candidate",
			"the values stored in the columns: this reads metadata only",
			"constraint and index names as authored meaning: they are database-owned identifiers",
			"any provider whose realization policy is not selected for the round-trip check",
		},
	}

	policy, policyErr := coveragePolicy(opts.Provider)
	if policyErr != nil {
		report.NotCarried = append(report.NotCarried, "the round-trip check: "+policyErr.Error())
	}

	for _, table := range normalized.Tables {
		report.TablesObserved++
		report.ColumnsObserved += len(table.Columns)
		report.ConstraintsObserved += len(table.UniqueConstraints) + len(table.ForeignKeys)
		if len(table.PrimaryKey) > 0 {
			report.ConstraintsObserved++
		}
		report.IndexesObserved += len(table.Indexes)

		if len(table.Columns) == 0 {
			report.Gaps = append(report.Gaps, Gap{
				Kind:   ObjectTable,
				Object: table.QualifiedName(),
				Reason: "the table declares no observable column, so the candidate model has no attribute to carry",
			})
		}

		for _, column := range table.Columns {
			mapping := ColumnTypeMapping{
				Table:        table.QualifiedName(),
				Column:       column.Name,
				PhysicalType: column.PhysicalType,
			}
			if policy == nil {
				mapping.Reason = "no realization policy was selected, so the physical type was not checked against a storage type"
			} else if storage, ok := storageForPhysicalType(column.PhysicalType); !ok {
				mapping.Reason = "the observed physical type " + column.PhysicalType + " has no declared storage type, so the candidate model cannot say what it would need to rebuild the column"
				report.Gaps = append(report.Gaps, Gap{
					Kind:   ObjectColumn,
					Object: table.QualifiedName() + "." + column.Name,
					Reason: mapping.Reason,
				})
			} else {
				mapping.Storage = storage
				precision, scale, hasWidth := decimalWidth(column.PhysicalType)
				if hasWidth {
					mapping.Precision, mapping.Scale = &precision, &scale
				}
				realized, err := policy.PhysicalType(storage)
				if err != nil {
					mapping.Reason = "the provider's realization policy refused storage type " + string(storage) + ": " + err.Error()
				} else if hasWidth && storage == persistence.StorageDecimal {
					// A declared width is part of the column, not a decoration:
					// numeric(12,3) and numeric are different columns. The
					// round-trip check therefore renders the width too, so a
					// model that dropped it is reported instead of passing.
					withWidth, widthErr := policy.DecimalType(precision, scale)
					if widthErr != nil {
						mapping.Reason = "the observed decimal width (" + columnsWidth(precision, scale) + ") has no provider rendering: " + widthErr.Error()
					} else {
						realized = withWidth
						mapping.RealizedPhysicalType = realized
						mapping.RoundTrips = samePhysicalType(realized, column.PhysicalType)
						if !mapping.RoundTrips {
							mapping.Reason = "the provider would rebuild the column as " + realized + ", not " + column.PhysicalType
						}
					}
				} else {
					if length, ok := varcharLength(column.PhysicalType); ok {
						if withLength, lengthErr := policy.VarcharType(length); lengthErr == nil {
							mapping.MaxLength, realized = &length, withLength
						}
					}
					mapping.RealizedPhysicalType = realized
					mapping.RoundTrips = samePhysicalType(realized, column.PhysicalType)
					if !mapping.RoundTrips {
						mapping.Reason = "the provider would rebuild the column as " + realized + ", not " + column.PhysicalType
					}
				}
			}
			if !mapping.RoundTrips {
				report.RoundTripFailures++
			}
			report.ColumnTypes = append(report.ColumnTypes, mapping)
		}

		// Name the observed objects the candidate model does not carry as
		// first-class declarations. The projection does carry foreign keys as
		// Relations, so only the gaps that actually lose information are
		// listed; indexes are recorded because the candidate model has no
		// index declaration at all.
		for _, index := range table.Indexes {
			report.Gaps = append(report.Gaps, Gap{
				Kind:   ObjectIndex,
				Object: table.QualifiedName() + "." + index.Name,
				Reason: "the candidate model has no declared index, so the observed index is not carried; index state is provider-owned",
			})
		}
	}

	if report.TablesObserved == 0 {
		report.Status = CoverageEmpty
	} else if len(report.Gaps) > 0 || report.RoundTripFailures > 0 {
		report.Status = CoveragePartial
	}
	sort.SliceStable(report.Gaps, func(i, j int) bool {
		if report.Gaps[i].Kind != report.Gaps[j].Kind {
			return report.Gaps[i].Kind < report.Gaps[j].Kind
		}
		return report.Gaps[i].Object < report.Gaps[j].Object
	})
	return report
}

// coveragePolicy resolves the realization policy for one provider.
func coveragePolicy(provider environment.DatabaseProvider) (persistence.PhysicalRealizationPolicy, error) {
	switch provider {
	case "":
		return nil, nil
	case environment.ProviderPostgres:
		return postgres.RealizationPolicy{}, nil
	default:
		return nil, fmt.Errorf("reverse-engineering coverage does not implement provider %q", provider)
	}
}

// storageForPhysicalType reads the persistence storage type of an observed
// physical type.
//
// A PostgreSQL catalog reports types qualified with their namespace
// ("pg_catalog.int8"), while a Desired Physical type written by hand is often
// the bare name. Both spellings are read here, because a reverse engineering
// that only understood one of them would report every real database column as
// unmapped.
func storageForPhysicalType(physicalType string) (persistence.StorageType, bool) {
	normalized := normalizePhysicalTypeName(physicalType)
	if width := strings.IndexByte(normalized, '('); width >= 0 {
		normalized = strings.TrimSpace(normalized[:width])
	}
	switch normalized {
	case "int2", "int4", "int8", "smallint", "integer", "int", "bigint", "serial", "bigserial", "smallserial":
		return persistence.StorageInt64, true
	case "varchar", "character varying", "char", "character", "bpchar":
		return persistence.StorageVarchar, true
	case "text":
		return persistence.StorageText, true
	case "timestamptz", "timestamp with time zone":
		// Only a type that carries a zone describes a moment. A `timestamp`
		// holds a wall clock without a zone, so it is not adopted as one and the
		// product does not guess the zone (#8981).
		return persistence.StorageDateTimeTZ, true
	case "date":
		return persistence.StorageDate, true
	case "numeric", "decimal", "money":
		return persistence.StorageDecimal, true
	case "jsonb", "json":
		return persistence.StorageJSON, true
	default:
		return "", false
	}
}

// normalizePhysicalTypeName lowercases a physical type and drops a leading
// provider namespace ("pg_catalog."), which introspection adds and a
// hand-written Desired Schema usually does not.
func normalizePhysicalTypeName(physicalType string) string {
	normalized := strings.ToLower(strings.TrimSpace(physicalType))
	for _, prefix := range []string{"pg_catalog.", "\"pg_catalog\"."} {
		if strings.HasPrefix(normalized, prefix) {
			return strings.TrimPrefix(normalized, prefix)
		}
	}
	return normalized
}

// decimalWidth reads a declared decimal width from a physical type such as
// "pg_catalog.numeric(12,3)". A bare decimal has no width, so hasWidth is
// false and the caller must not invent one.
func decimalWidth(physicalType string) (precision, scale int, hasWidth bool) {
	normalized := normalizePhysicalTypeName(physicalType)
	open := strings.IndexByte(normalized, '(')
	close := strings.LastIndexByte(normalized, ')')
	if open < 0 || close < open {
		return 0, 0, false
	}
	body := normalized[open+1 : close]
	parts := strings.Split(body, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	precisionValue, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, false
	}
	scaleValue, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, false
	}
	if precisionValue < 1 || scaleValue < 0 || scaleValue > precisionValue {
		return 0, 0, false
	}
	return precisionValue, scaleValue, true
}

// varcharLength reads a declared length from a physical type such as
// "pg_catalog.varchar(40)". A char(n) is not a varchar and answers false.
func varcharLength(physicalType string) (int, bool) {
	body, ok := strings.CutPrefix(normalizePhysicalTypeName(physicalType), "varchar(")
	if !ok {
		return 0, false
	}
	length, err := strconv.Atoi(strings.TrimSuffix(body, ")"))
	return length, err == nil
}

// columnsWidth renders a decimal width for a reason string.
func columnsWidth(precision, scale int) string {
	return strconv.Itoa(precision) + "," + strconv.Itoa(scale)
}

// samePhysicalType compares two physical type names after dropping the
// namespace, so a round trip is not reported as failed only because one side
// writes "pg_catalog.int8" and the other "int8".
func samePhysicalType(a, b string) bool {
	return normalizePhysicalTypeName(a) == normalizePhysicalTypeName(b)
}
