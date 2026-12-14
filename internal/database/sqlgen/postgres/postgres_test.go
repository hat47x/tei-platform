package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	sqlgen "tei/internal/database/sqlgen"
)

func TestPostgresPhysicalType(t *testing.T) {
	dialect := NewDialect()
	tests := []struct {
		storage sqlgen.StorageType
		want    string
	}{
		{sqlgen.StorageInt64, "bigint"},
		{sqlgen.StorageVarchar, "varchar(255)"},
		{sqlgen.StorageText, "text"},
		{sqlgen.StorageDateTimeTZ, "timestamptz"},
		{sqlgen.StorageDate, "date"},
		{sqlgen.StorageDecimal, "numeric(18,2)"},
		{sqlgen.StorageJSON, "jsonb"},
	}

	for _, tt := range tests {
		got, err := dialect.PhysicalType(tt.storage)
		if err != nil {
			t.Errorf("PhysicalType(%v) error = %v", tt.storage, err)
			continue
		}
		if got != tt.want {
			t.Errorf("PhysicalType(%v) = %v, want %v", tt.storage, got, tt.want)
		}
	}
}

func TestPostgresCanStore(t *testing.T) {
	dialect := NewDialect()
	if !dialect.CanStore(sqlgen.StorageInt64) {
		t.Error("CanStore(StorageInt64) = false, want true")
	}
	if dialect.CanStore("unknown") {
		t.Error("CanStore(unknown) = true, want false")
	}
}

func TestPostgresPlaceholderStyle(t *testing.T) {
	dialect := NewDialect()
	if dialect.PlaceholderStyle() != sqlgen.PlaceholderPositionalDollar {
		t.Errorf("PlaceholderStyle() = %v, want positional-dollar", dialect.PlaceholderStyle())
	}
}

func TestPostgresSelect(t *testing.T) {
	dialect := NewDialect()
	ctx := context.Background()

	t.Run("basic select", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:   "orders",
			Columns: []string{"id", "amount"},
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.Contains(sql.Statement, "SELECT id, amount FROM orders") {
			t.Errorf("Select statement = %v, want to contain SELECT id, amount FROM orders", sql.Statement)
		}
	})

	t.Run("select with where and order by", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:   "orders",
			Columns: []string{"id", "amount"},
			Where: []sqlgen.Condition{
				{Column: "status", Operator: "=", Value: "active"},
				{LogicalOp: "AND", Column: "amount", Operator: ">", Value: 100},
			},
			OrderBy: []sqlgen.OrderClause{
				{Column: "amount", Desc: true},
			},
			Limit: intPtr(10),
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.Contains(sql.Statement, "WHERE status = $1 AND amount > $2") {
			t.Errorf("Select statement = %v, want WHERE with placeholders", sql.Statement)
		}
		if !strings.Contains(sql.Statement, "ORDER BY amount DESC") {
			t.Errorf("Select statement = %v, want ORDER BY", sql.Statement)
		}
		if !strings.Contains(sql.Statement, "LIMIT 10") {
			t.Errorf("Select statement = %v, want LIMIT", sql.Statement)
		}
	})

	t.Run("select with join", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:   "orders",
			Columns: []string{"orders.id", "customers.name"},
			Joins: []sqlgen.JoinClause{
				{Kind: "INNER", Table: "customers", On: []sqlgen.Condition{{Column: "orders.customer_id", Operator: "=", Value: "customers.id"}}},
			},
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.Contains(sql.Statement, "INNER JOIN customers ON orders.customer_id = $1") {
			t.Errorf("Select statement = %v, want JOIN", sql.Statement)
		}
	})

	t.Run("select with group by and having", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:   "orders",
			Columns: []string{"customer_id", "COUNT(*) as cnt"},
			GroupBy: []string{"customer_id"},
			Having:  []sqlgen.Condition{{Column: "COUNT(*)", Operator: ">", Value: 5}},
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.Contains(sql.Statement, "GROUP BY customer_id") {
			t.Errorf("Select statement = %v, want GROUP BY", sql.Statement)
		}
		if !strings.Contains(sql.Statement, "HAVING COUNT(*) > $1") {
			t.Errorf("Select statement = %v, want HAVING", sql.Statement)
		}
	})

	t.Run("select with CTE", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:   "orders",
			Columns: []string{"id", "amount"},
			CTE:     "recent AS (SELECT * FROM orders WHERE amount > 0)",
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.HasPrefix(sql.Statement, "WITH recent AS (SELECT * FROM orders WHERE amount > 0)") {
			t.Errorf("Select statement = %v, want WITH prefix", sql.Statement)
		}
		if !strings.Contains(sql.Statement, "SELECT id, amount FROM orders") {
			t.Errorf("Select statement = %v, want the select body after the CTE", sql.Statement)
		}
	})

	t.Run("select with named window", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:   "orders",
			Columns: []string{"id", "SUM(amount) OVER w AS running"},
			GroupBy: []string{"id"},
			Window:  "w AS (PARTITION BY customer_id ORDER BY created_at)",
			OrderBy: []sqlgen.OrderClause{{Column: "id"}},
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.Contains(sql.Statement, "WINDOW w AS (PARTITION BY customer_id ORDER BY created_at)") {
			t.Errorf("Select statement = %v, want WINDOW clause", sql.Statement)
		}
		// PostgreSQL reads WINDOW after GROUP BY / HAVING and before ORDER BY.
		if strings.Index(sql.Statement, "WINDOW") < strings.Index(sql.Statement, "GROUP BY") {
			t.Errorf("Select statement = %v, want WINDOW after GROUP BY", sql.Statement)
		}
		if strings.Index(sql.Statement, "WINDOW") > strings.Index(sql.Statement, "ORDER BY") {
			t.Errorf("Select statement = %v, want WINDOW before ORDER BY", sql.Statement)
		}
	})

	t.Run("select with set operation", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:        "orders",
			Columns:      []string{"id", "amount"},
			SetOperation: sqlgen.SetUnion,
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.HasSuffix(sql.Statement, "UNION") {
			t.Errorf("Select statement = %v, want UNION suffix", sql.Statement)
		}
	})

	t.Run("select with set operation keeping duplicates", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:        "orders",
			Columns:      []string{"id", "amount"},
			SetOperation: sqlgen.SetExcept,
			All:          true,
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.HasSuffix(sql.Statement, "EXCEPT ALL") {
			t.Errorf("Select statement = %v, want EXCEPT ALL suffix", sql.Statement)
		}
	})

	t.Run("select with locking and set operation keeps the order", func(t *testing.T) {
		opts := sqlgen.SelectOptions{
			Table:        "orders",
			Columns:      []string{"id"},
			ForUpdate:    true,
			SetOperation: sqlgen.SetIntersect,
		}
		sql, err := dialect.Select(ctx, opts)
		if err != nil {
			t.Fatalf("Select error = %v", err)
		}
		if !strings.HasSuffix(sql.Statement, "FOR UPDATE INTERSECT") {
			t.Errorf("Select statement = %v, want FOR UPDATE before INTERSECT", sql.Statement)
		}
	})
}

func TestPostgresInsert(t *testing.T) {
	dialect := NewDialect()
	ctx := context.Background()

	opts := sqlgen.InsertOptions{
		Table:   "orders",
		Columns: []string{"id", "amount"},
		Values:  map[string]any{"id": 1, "amount": 100.5},
	}
	sql, err := dialect.Insert(ctx, opts)
	if err != nil {
		t.Fatalf("Insert error = %v", err)
	}
	if !strings.Contains(sql.Statement, "INSERT INTO orders (id, amount) VALUES ($1, $2)") {
		t.Errorf("Insert statement = %v, want INSERT with placeholders", sql.Statement)
	}
	if len(sql.Args) != 2 {
		t.Errorf("Insert args = %v, want 2 args", sql.Args)
	}
}

func TestPostgresUpdate(t *testing.T) {
	dialect := NewDialect()
	ctx := context.Background()

	opts := sqlgen.UpdateOptions{
		Table:       "orders",
		Assignments: map[string]any{"amount": 200.5, "status": "shipped"},
		Where:       []sqlgen.Condition{{Column: "id", Operator: "=", Value: 1}},
	}
	sql, err := dialect.Update(ctx, opts)
	if err != nil {
		t.Fatalf("Update error = %v", err)
	}
	// Map iteration order is non-deterministic, so check for both orderings.
	expected1 := "UPDATE orders SET amount = $1, status = $2 WHERE id = $3"
	expected2 := "UPDATE orders SET status = $1, amount = $2 WHERE id = $3"
	if sql.Statement != expected1 && sql.Statement != expected2 {
		t.Errorf("Update statement = %v, want one of %q or %q", sql.Statement, expected1, expected2)
	}
}

func TestPostgresDelete(t *testing.T) {
	dialect := NewDialect()
	ctx := context.Background()

	opts := sqlgen.DeleteOptions{
		Table: "orders",
		Where: []sqlgen.Condition{{Column: "id", Operator: "=", Value: 1}},
	}
	sql, err := dialect.Delete(ctx, opts)
	if err != nil {
		t.Fatalf("Delete error = %v", err)
	}
	if !strings.Contains(sql.Statement, "DELETE FROM orders WHERE id = $1") {
		t.Errorf("Delete statement = %v, want DELETE with placeholder", sql.Statement)
	}
}

func TestPostgresConstraintDetection(t *testing.T) {
	dialect := NewDialect()

	t.Run("unique violation", func(t *testing.T) {
		err := errors.New("pq: duplicate key value violates unique constraint \"orders_id_key\"")
		if !dialect.IsUniqueViolation(err) {
			t.Error("IsUniqueViolation = false, want true")
		}
	})

	t.Run("foreign key violation", func(t *testing.T) {
		err := errors.New("pq: insert or update on table \"orders\" violates foreign key constraint \"orders_customer_id_fkey\"")
		if !dialect.IsForeignKeyViolation(err) {
			t.Error("IsForeignKeyViolation = false, want true")
		}
	})

	t.Run("not null violation", func(t *testing.T) {
		err := errors.New("pq: null value in column \"amount\" violates not-null constraint")
		if !dialect.IsNullViolation(err) {
			t.Error("IsNullViolation = false, want true")
		}
	})
}

func TestPostgresBeginTransaction(t *testing.T) {
	dialect := NewDialect()
	ctx := context.Background()

	// This test requires a real database connection, so we just verify the method signature
	// exists and returns an error when db is nil
	_, err := dialect.BeginTransaction(ctx, nil)
	if err == nil {
		t.Error("BeginTransaction with nil db should return error")
	}
}

func intPtr(i int) *int {
	return &i
}

// Ensure Dialect implements the common Dialect interface.
var _ sqlgen.Dialect = (*Dialect)(nil)

// TestUniqueViolationIsRecognisedBySQLSTATE fixes the defect a real PostgreSQL
// server exposed: a localized instance (17.12, Japanese locale) reported a
// duplicate as
//
//	重複したキー値は一意性制約"adapter_students_pkey"違反となります (SQLSTATE 23505)
//
// which contains none of the English phrases the message match looks for. The
// adapter then reported a declared `duplicate` business outcome as an execution
// failure. The SQLSTATE is 23505 in every locale, so the classification must be
// by code.
func TestUniqueViolationIsRecognisedBySQLSTATE(t *testing.T) {
	dialect := NewDialect()

	// A coded carrier, as FailureOf builds it from pgconn.PgError.
	coded := &pgCodedError{state: "23505", err: errors.New(`ERROR: 重複したキー値は一意性制約"x_pkey"違反となります (SQLSTATE 23505)`)}
	if !dialect.IsUniqueViolation(coded) {
		t.Fatal("a 23505 carrier in a non-English message must be recognised")
	}

	// A carrier wrapped by the caller's own context message must still be
	// recognised: errors.As walks the chain.
	wrapped := fmt.Errorf("execute write on public.orders: %w", coded)
	if !dialect.IsUniqueViolation(wrapped) {
		t.Fatal("a wrapped 23505 must be recognised")
	}

	// A different SQLSTATE is not a duplicate, even with a misleading message.
	other := &pgCodedError{state: "23502", err: errors.New("not-null constraint violation")}
	if dialect.IsUniqueViolation(other) {
		t.Fatal("a non-23505 code must not be classified as a duplicate")
	}

	// The message fallback still works for an error carrying no code, so a
	// driver that does not expose SQLSTATE is not silently abandoned.
	if !dialect.IsUniqueViolation(errors.New("pq: duplicate key value violates unique constraint \"x_pkey\"")) {
		t.Fatal("the message fallback must still recognise an English duplicate")
	}

	if dialect.IsUniqueViolation(nil) {
		t.Fatal("nil is not a violation")
	}
}

// TestLockedDetailSetStatementLocksTheParentAndReadsTheDetails states the
// shape the collection adapter depends on (#1129): the parent row is locked in
// a CTE, the detail rows are outer-joined to that locked row (so an existing
// parent with no details still yields one row), and the marker column tells an
// absent parent apart from an empty set.
func TestLockedDetailSetStatementLocksTheParentAndReadsTheDetails(t *testing.T) {
	d := &Dialect{}
	statement, ok := d.LockedDetailSetStatement(
		"school_courses", "course_id", "school_enrollments", "course_id",
		[]string{"enrollment_id", "student_id", "course_id"},
		[]string{"enrollment_id"},
		1,
	)
	if !ok || statement == "" {
		t.Fatal("the postgres dialect declared no locked detail-set statement")
	}
	for _, want := range []string{
		"WITH locked AS (SELECT course_id FROM school_courses WHERE course_id = $1 FOR UPDATE)",
		"(SELECT count(*) FROM locked) AS tei_locked_parent",
		"d.enrollment_id", "d.student_id", "d.course_id",
		"FROM locked l LEFT JOIN school_enrollments d ON d.course_id = l.course_id",
		"ORDER BY d.enrollment_id",
	} {
		if !strings.Contains(statement, want) {
			t.Fatalf("the statement does not contain %q:\n%s", want, statement)
		}
	}
	if strings.Contains(statement, "SELECT *") {
		t.Fatalf("the statement reads undeclared columns:\n%s", statement)
	}
}

// TestParentRowLockStatementMatchesTheDialectPlaceholderStyle keeps the lock
// statement on the positional $1 style the same dialect declares, because a
// '?' placeholder is not valid PostgreSQL.
func TestParentRowLockStatementMatchesTheDialectPlaceholderStyle(t *testing.T) {
	d := &Dialect{}
	statement, ok := d.ParentRowLockStatement("school_courses", "course_id", 1)
	if !ok {
		t.Fatal("the postgres dialect declared no parent row lock")
	}
	if !strings.Contains(statement, "$1") || strings.Contains(statement, "?") {
		t.Fatalf("the lock statement is not positional: %s", statement)
	}
	if !strings.HasSuffix(statement, "FOR UPDATE") {
		t.Fatalf("the lock statement does not take the row lock: %s", statement)
	}
}
