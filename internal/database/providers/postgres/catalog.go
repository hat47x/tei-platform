package postgres

import "context"

type TableMeta struct {
	Schema string
	Name   string
	Kind   string
}

type ColumnMeta struct {
	Schema       string
	Table        string
	Name         string
	PhysicalType string
	Nullable     bool
	Default      string
	Ordinal      int
}

type PrimaryKeyMeta struct {
	Schema  string
	Table   string
	Columns []string
}

type UniqueConstraintMeta struct {
	Schema  string
	Table   string
	Name    string
	Columns []string
}

type ForeignKeyMeta struct {
	Schema            string
	Table             string
	Name              string
	Columns           []string
	ReferencedSchema  string
	ReferencedTable   string
	ReferencedColumns []string
	// OnDelete is the on-delete policy the constraint states, normalized into
	// the declared vocabulary: cascade, restrict, empty for the database
	// default (NO ACTION), and the raw lowercase value for policies the
	// declared vocabulary does not carry (SET NULL, SET DEFAULT). Carrying the
	// raw value keeps the observation honest: a hand-made constraint with such
	// a policy is observed as it is, and a declared foreign key that must
	// reach the database surfaces as a policy difference rather than
	// converging silently.
	OnDelete string
}

// normalizeOnDeleteAction maps the pg_constraint confdeltype code into the
// declared vocabulary the physical model carries: c is CASCADE, r is
// RESTRICT, a and n are the database's default (the declaration states the
// default by omitting the policy), and the remaining codes (s SET NULL, d SET
// DEFAULT) have no declared write path, so they are reported as the raw
// lowercase value.
func normalizeOnDeleteAction(code string) string {
	switch code {
	case "c":
		return "cascade"
	case "r":
		return "restrict"
	case "a", "n", "":
		return ""
	default:
		return code
	}
}

type IndexKeyMeta struct {
	Column        string
	Expression    string
	Collation     string
	OperatorClass string
	Order         string
	NullsOrder    string
}

type IndexMeta struct {
	Schema           string
	Table            string
	Name             string
	Keys             []IndexKeyMeta
	IncludedColumns  []string
	Predicate        string
	Unique           bool
	NullsNotDistinct bool
	Method           string
	Valid            bool
	Ready            bool
	Live             bool
}

// CatalogReader isolates PostgreSQL catalog access from TEI's provider model.
// A database/sql, pgx or test implementation can satisfy this interface.
type CatalogReader interface {
	Tables(context.Context) ([]TableMeta, error)
	Columns(context.Context) ([]ColumnMeta, error)
	PrimaryKeys(context.Context) ([]PrimaryKeyMeta, error)
	UniqueConstraints(context.Context) ([]UniqueConstraintMeta, error)
	ForeignKeys(context.Context) ([]ForeignKeyMeta, error)
	Indexes(context.Context) ([]IndexMeta, error)
}
