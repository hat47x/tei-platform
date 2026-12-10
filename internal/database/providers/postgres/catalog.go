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
	// OnDelete is the delete action the database reports for this key, in the
	// physical vocabulary (no-action, restrict, cascade, set-null, set-default).
	// Reading it is what lets a plan compare the declared policy with the
	// enforced one instead of assuming they agree.
	OnDelete string
	// OnUpdate is the action the database enforces when the referenced key
	// changes. TEI's declaration language states no update-time policy, so this
	// is observed so a non-default action is reported rather than absorbed.
	OnUpdate string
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
