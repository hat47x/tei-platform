package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"

	sqlgen "tei/internal/database/sqlgen"
)

// Dialect is the SQLite dialect adapter.
type Dialect struct{}

// NewDialect creates a new SQLite dialect adapter.
func NewDialect() *Dialect {
	return &Dialect{}
}

// PhysicalType maps canonical TEI storage types to SQLite physical types.
func (d *Dialect) PhysicalType(storage sqlgen.StorageType) (string, error) {
	switch storage {
	case sqlgen.StorageInt64:
		return "INTEGER", nil
	case sqlgen.StorageVarchar:
		return "TEXT", nil
	case sqlgen.StorageText:
		return "TEXT", nil
	case sqlgen.StorageDateTimeTZ:
		return "TEXT", nil
	case sqlgen.StorageDate:
		return "TEXT", nil
	case sqlgen.StorageDecimal:
		return "TEXT", nil
	case sqlgen.StorageJSON:
		return "TEXT", nil
	case sqlgen.StorageBoolean:
		// SQLite has no boolean type. A truth is stored as the integer 1 or 0,
		// which is SQLite's own way of holding one; the reader converts the
		// number, so nothing depends on a spelling.
		return "INTEGER", nil
	default:
		return "", fmt.Errorf("unsupported storage type %q for SQLite", storage)
	}
}

// CanStore reports whether SQLite can persist the canonical storage type.
func (d *Dialect) CanStore(storage sqlgen.StorageType) bool {
	switch storage {
	case sqlgen.StorageInt64, sqlgen.StorageVarchar, sqlgen.StorageText,
		sqlgen.StorageDateTimeTZ, sqlgen.StorageDate, sqlgen.StorageDecimal, sqlgen.StorageJSON,
		sqlgen.StorageBoolean:
		return true
	default:
		return false
	}
}

// CollectionBatchBindLimit is the variable limit of the bundled SQLite
// driver. A deployment with a lower connection limit can narrow this budget.
func (d *Dialect) CollectionBatchBindLimit() int { return 32766 }

// PlaceholderStyle returns the SQLite placeholder style (?).
func (d *Dialect) PlaceholderStyle() sqlgen.PlaceholderStyle {
	return sqlgen.PlaceholderPositionalQuestion
}

// Name returns the dialect identifier.
func (d *Dialect) Name() string {
	return "sqlite"
}

// BeginTransaction starts a transaction on the given *sql.DB.
func (d *Dialect) BeginTransaction(ctx context.Context, db *sql.DB) (*sql.Tx, error) {
	if db == nil {
		return nil, fmt.Errorf("cannot begin transaction with nil *sql.DB")
	}
	return db.BeginTx(ctx, nil)
}

// The SQLite extended result codes the constraint classifiers read.
//
// Measured on modernc.org/sqlite 3.46.0 (`:memory:`, foreign_keys=ON): each
// violation arrives as a *sqlite.Error whose Code() is the extended code, and
// whose message repeats the kind:
//
//	PRIMARY KEY 1555  "constraint failed: UNIQUE constraint failed: students.student_id (1555)"
//	UNIQUE      2067  "constraint failed: UNIQUE constraint failed: child.code (2067)"
//	FOREIGN KEY  787  "constraint failed: FOREIGN KEY constraint failed (787)"
//	NOT NULL    1299  "constraint failed: NOT NULL constraint failed: child.qty (1299)"
//	CHECK        275  "constraint failed: CHECK constraint failed: qty >= 0 (275)"
//
// A duplicate primary key and a duplicate unique index are different extended
// codes but the same business answer, so IsUniqueViolation accepts both. The
// primary code alone (19, SQLITE_CONSTRAINT) cannot tell the kinds apart; the
// extended code can, so the classifiers read it first.
const (
	sqliteExtendedPrimaryKey = 1555
	sqliteExtendedUnique     = 2067
	sqliteExtendedForeignKey = 787
	sqliteExtendedNotNull    = 1299
	sqliteExtendedCheck      = 275
	// sqliteConstraintPrimary is SQLITE_CONSTRAINT without a subtype.
	sqliteConstraintPrimary = 19
)

// IsUniqueViolation reports whether err is a unique constraint violation,
// whether the constraint is a primary key or a unique index.
//
// Before this change the classifier matched the words "unique" or the generic
// "constraint failed" — and so did the other three. Measured against the real
// driver, a FOREIGN KEY, NOT NULL or CHECK violation was reported as a unique
// violation too. The caller that reads this answer (internal/standardadapter)
// turns it into the business outcome "duplicate", so a broken reference or a
// missing value came back as a duplicate key: a wrong business result, not a
// wording problem. The extended code names exactly one violation kind, and the
// message fallback below accepts only that kind's own phrase.
func (d *Dialect) IsUniqueViolation(err error) bool {
	return sqliteViolation(err, "unique constraint failed", sqliteExtendedPrimaryKey, sqliteExtendedUnique)
}

// IsForeignKeyViolation reports whether err is a foreign key violation.
func (d *Dialect) IsForeignKeyViolation(err error) bool {
	return sqliteViolation(err, "foreign key constraint failed", sqliteExtendedForeignKey)
}

// IsNullViolation reports whether err is a NOT NULL violation.
func (d *Dialect) IsNullViolation(err error) bool {
	return sqliteViolation(err, "not null constraint failed", sqliteExtendedNotNull)
}

// IsCheckViolation reports whether err is a CHECK constraint violation.
func (d *Dialect) IsCheckViolation(err error) bool {
	return sqliteViolation(err, "check constraint failed", sqliteExtendedCheck)
}

// sqliteViolation reports whether err is one of the given constraint violations.
//
// The extended code decides when the error carries one: a *sqlite.Error — also
// when wrapped, because sqlgen's DatabaseFailure unwraps — says exactly which
// constraint failed. A bare primary SQLITE_CONSTRAINT (19) carries no subtype,
// so the classifier falls back to that kind's own phrase rather than to the
// generic "constraint failed" that every kind shares.
func sqliteViolation(err error, phrase string, extendedCodes ...int) bool {
	if err == nil {
		return false
	}
	var driverErr *sqlite.Error
	if errors.As(err, &driverErr) {
		if code := driverErr.Code(); code != 0 && code != sqliteConstraintPrimary {
			for _, want := range extendedCodes {
				if code == want {
					return true
				}
			}
			return false
		}
	}
	return strings.Contains(strings.ToLower(err.Error()), phrase)
}

// Select builds a SELECT statement with ? placeholders.
func (d *Dialect) Select(ctx context.Context, opts sqlgen.SelectOptions) (sqlgen.SQL, error) {
	var sb strings.Builder

	// A CTE is a WITH clause in front of the statement, so it has to be written
	// before the SELECT keyword rather than anywhere inside the body. SQLite
	// accepts WITH RECURSIVE here as well; the caller supplies the whole clause.
	if strings.TrimSpace(opts.CTE) != "" {
		sb.WriteString("WITH ")
		sb.WriteString(opts.CTE)
		sb.WriteString(" ")
	}

	sb.WriteString("SELECT ")

	if len(opts.Columns) == 0 {
		return sqlgen.SQL{}, fmt.Errorf("SELECT requires at least one column")
	}
	sb.WriteString(strings.Join(opts.Columns, ", "))

	sb.WriteString(" FROM ")
	sb.WriteString(opts.Table)

	for _, j := range opts.Joins {
		sb.WriteString(" ")
		sb.WriteString(j.Kind)
		sb.WriteString(" JOIN ")
		sb.WriteString(j.Table)
		if j.Alias != "" {
			sb.WriteString(" AS ")
			sb.WriteString(j.Alias)
		}
		if len(j.On) > 0 {
			sb.WriteString(" ON ")
			sb.WriteString(buildConditions(j.On, ""))
		}
	}

	if len(opts.Where) > 0 {
		sb.WriteString(" WHERE ")
		sb.WriteString(buildConditions(opts.Where, ""))
	}

	if len(opts.GroupBy) > 0 {
		sb.WriteString(" GROUP BY ")
		sb.WriteString(strings.Join(opts.GroupBy, ", "))
	}

	if len(opts.Having) > 0 {
		sb.WriteString(" HAVING ")
		sb.WriteString(buildConditions(opts.Having, ""))
	}

	// A named window definition belongs to the whole query rather than to one
	// select item, so it follows GROUP BY / HAVING and precedes ORDER BY. Putting
	// it right after the select list is a syntax error in SQLite too.
	if strings.TrimSpace(opts.Window) != "" {
		sb.WriteString(" WINDOW ")
		sb.WriteString(opts.Window)
	}

	if len(opts.OrderBy) > 0 {
		sb.WriteString(" ORDER BY ")
		for i, o := range opts.OrderBy {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(o.Column)
			if o.Desc {
				sb.WriteString(" DESC")
			}
			if strings.ToUpper(o.Nulls) == "FIRST" {
				sb.WriteString(" NULLS FIRST")
			} else if strings.ToUpper(o.Nulls) == "LAST" {
				sb.WriteString(" NULLS LAST")
			}
		}
	}

	if opts.Limit != nil {
		sb.WriteString(" LIMIT ")
		sb.WriteString(fmt.Sprintf("%d", *opts.Limit))
	}

	if opts.Offset != nil {
		sb.WriteString(" OFFSET ")
		sb.WriteString(fmt.Sprintf("%d", *opts.Offset))
	}

	// SQLite does not support FOR UPDATE / FOR SHARE.
	_ = opts.ForUpdate
	_ = opts.ForShare

	// A set operation combines this query with the next one, so it closes the
	// statement: everything a caller appends afterwards belongs to the other
	// side of the operation, not to this one. SQLite supports UNION, UNION ALL,
	// INTERSECT and EXCEPT.
	if opts.SetOperation != "" {
		sb.WriteString(" ")
		sb.WriteString(setOperationSuffix(opts.SetOperation, opts.All))
	}

	args := buildArgs(opts.Parameters, opts.Where, opts.Having)
	return sqlgen.SQL{Statement: sb.String(), Args: args}, nil
}

// setOperationSuffix renders the set operation keyword, adding ALL when the
// caller keeps duplicates.
func setOperationSuffix(operation sqlgen.SetOperation, all bool) string {
	suffix := string(operation)
	if all {
		suffix += " ALL"
	}
	return suffix
}

// Insert builds an INSERT statement with ? placeholders.
func (d *Dialect) Insert(ctx context.Context, opts sqlgen.InsertOptions) (sqlgen.SQL, error) {
	if len(opts.Columns) == 0 {
		return sqlgen.SQL{}, fmt.Errorf("INSERT requires at least one column")
	}
	if len(opts.Columns) != len(opts.Values) {
		return sqlgen.SQL{}, fmt.Errorf("INSERT columns and values count mismatch: %d != %d", len(opts.Columns), len(opts.Values))
	}

	cols := strings.Join(opts.Columns, ", ")
	placeholders := make([]string, len(opts.Columns))
	args := make([]any, 0, len(opts.Columns))
	for i := range opts.Columns {
		placeholders[i] = "?"
		args = append(args, opts.Values[opts.Columns[i]])
	}

	var sb strings.Builder
	sb.WriteString("INSERT INTO ")
	sb.WriteString(opts.Table)
	sb.WriteString(" (")
	sb.WriteString(cols)
	sb.WriteString(") VALUES (")
	sb.WriteString(strings.Join(placeholders, ", "))
	sb.WriteString(")")

	// SQLite does not support RETURNING in older versions.
	if len(opts.Returning) > 0 {
		sb.WriteString(" RETURNING ")
		sb.WriteString(strings.Join(opts.Returning, ", "))
	}

	return sqlgen.SQL{Statement: sb.String(), Args: args}, nil
}

// Update builds an UPDATE statement with ? placeholders.
func (d *Dialect) Update(ctx context.Context, opts sqlgen.UpdateOptions) (sqlgen.SQL, error) {
	if len(opts.Assignments) == 0 {
		return sqlgen.SQL{}, fmt.Errorf("UPDATE requires at least one assignment")
	}

	assignments := make([]string, 0, len(opts.Assignments))
	args := make([]any, 0, len(opts.Assignments))
	for col, val := range opts.Assignments {
		assignments = append(assignments, fmt.Sprintf("%s = ?", col))
		args = append(args, val)
	}

	var sb strings.Builder
	sb.WriteString("UPDATE ")
	sb.WriteString(opts.Table)
	sb.WriteString(" SET ")
	sb.WriteString(strings.Join(assignments, ", "))

	if len(opts.Where) > 0 {
		sb.WriteString(" WHERE ")
		sb.WriteString(buildConditions(opts.Where, ""))
	}

	if len(opts.Returning) > 0 {
		sb.WriteString(" RETURNING ")
		sb.WriteString(strings.Join(opts.Returning, ", "))
	}

	args = append(args, buildArgs(opts.Parameters, opts.Where, nil)...)
	return sqlgen.SQL{Statement: sb.String(), Args: args}, nil
}

// Delete builds a DELETE statement with ? placeholders.
func (d *Dialect) Delete(ctx context.Context, opts sqlgen.DeleteOptions) (sqlgen.SQL, error) {
	var sb strings.Builder
	sb.WriteString("DELETE FROM ")
	sb.WriteString(opts.Table)

	if len(opts.Where) > 0 {
		sb.WriteString(" WHERE ")
		sb.WriteString(buildConditions(opts.Where, ""))
	}

	if len(opts.Returning) > 0 {
		sb.WriteString(" RETURNING ")
		sb.WriteString(strings.Join(opts.Returning, ", "))
	}

	args := buildArgs(opts.Parameters, opts.Where, nil)
	return sqlgen.SQL{Statement: sb.String(), Args: args}, nil
}

func buildConditions(conditions []sqlgen.Condition, _ string) string {
	if len(conditions) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, c := range conditions {
		if strings.TrimSpace(c.Expression) != "" {
			if i > 0 {
				if strings.ToUpper(c.LogicalOp) == "OR" {
					sb.WriteString(" OR ")
				} else {
					sb.WriteString(" AND ")
				}
			}
			sb.WriteString(c.Expression)
			continue
		}
		if i > 0 {
			if strings.ToUpper(c.LogicalOp) == "OR" {
				sb.WriteString(" OR ")
			} else {
				sb.WriteString(" AND ")
			}
		}
		if c.Not {
			sb.WriteString("NOT ")
		}
		switch strings.ToUpper(c.Operator) {
		case "IS NULL":
			sb.WriteString(fmt.Sprintf("%s IS NULL", c.Column))
		case "IS NOT NULL":
			sb.WriteString(fmt.Sprintf("%s IS NOT NULL", c.Column))
		case "IN":
			sb.WriteString(fmt.Sprintf("%s IN (", c.Column))
			sb.WriteString(buildInList(c.Value))
			sb.WriteString(")")
		case "NOT IN":
			sb.WriteString(fmt.Sprintf("%s NOT IN (", c.Column))
			sb.WriteString(buildInList(c.Value))
			sb.WriteString(")")
		default:
			sb.WriteString(fmt.Sprintf("%s %s ?", c.Column, c.Operator))
		}
	}
	return sb.String()
}

func buildInList(value any) string {
	switch v := value.(type) {
	case []any:
		parts := make([]string, len(v))
		for i := range v {
			parts[i] = "?"
		}
		return strings.Join(parts, ", ")
	default:
		return "?"
	}
}

func buildArgs(parameters map[string]any, where []sqlgen.Condition, having []sqlgen.Condition) []any {
	args := make([]any, 0)
	for _, v := range parameters {
		args = append(args, v)
	}
	for _, c := range where {
		if strings.TrimSpace(c.Expression) != "" {
			continue
		}
		if isComparison(c.Operator) {
			args = append(args, c.Value)
		}
		if strings.ToUpper(c.Operator) == "IN" || strings.ToUpper(c.Operator) == "NOT IN" {
			switch v := c.Value.(type) {
			case []any:
				args = append(args, v...)
			default:
				args = append(args, c.Value)
			}
		}
	}
	for _, c := range having {
		if strings.TrimSpace(c.Expression) != "" {
			continue
		}
		if isComparison(c.Operator) {
			args = append(args, c.Value)
		}
	}
	return args
}

func isComparison(op string) bool {
	switch strings.ToUpper(op) {
	case "=", "!=", "<", ">", "<=", ">=", "LIKE", "NOT LIKE":
		return true
	default:
		return false
	}
}
