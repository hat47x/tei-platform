package mdpverify

import (
	"context"
	"database/sql"
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/sqlgen"
	postgresdialect "tei/internal/database/sqlgen/postgres"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic/capabilityinvoke"
)

// This file is the reference host-side adapter for the standard-route cases.
// It is NOT a product runtime: it stands in for the `custom go` adapter that a
// composition supplies for `realize <capability> with custom go`.
//
// The statements it runs are derived from the authored Persistence Mapping
// (table, column names, primary key) through the provider's SQL-builder dialect.
// That is what makes create and update "generated from the standard definition":
// no statement text is authored here, so the same mapping renders statements
// another dialect can run.
//
// The typed request structs below are the harness's reading of the operation
// contract: `school.student.register` and `school.student.save` each declare
// `input student school.student` (the write intent) plus the typed scalars the
// command envelope carries. Values are Go-typed, never positional strings.

// registerRequest is the typed envelope of the standard create operation.
type registerRequest struct {
	StudentID int64
	ClassID   int64
	FullName  string
	Score     string
	Status    string
}

// saveRequest is the typed envelope of the standard expected-state update. The
// expected status is exactly what the caller read; the update applies only
// while the stored status still equals it.
type saveRequest struct {
	StudentID      int64
	ExpectedStatus string
	NewStatus      string
}

// notifyRequest is the typed envelope of the handwritten notify capability.
type notifyRequest struct {
	StudentID    int64
	Notification string
	Channel      string
}

var postgresSQL = postgresdialect.NewDialect()

// standardAdapter holds what a deployment supplies: the loaded World (for
// generated SQL) and its own write connection.
type standardAdapter struct {
	world  ir.World
	writer *sql.DB
	// Isolation is the transaction isolation the adapter asks for. The zero
	// value means "provider default", which is what case 4 measured first. A
	// non-default level is how case 10 measures what a lower or higher level
	// changes about the same operation contract.
	Isolation sql.IsolationLevel
}

func newStandardAdapter(world ir.World, writer *sql.DB) *standardAdapter {
	return &standardAdapter{world: world, writer: writer}
}

// mapForData resolves the unique Persistence Mapping of one semantic Data inside
// the fixture database. Ambiguity is an error, never a guess.
func (a *standardAdapter) mapForData(data core.CanonicalID) (persistence.Mapping, error) {
	var found *persistence.Mapping
	for i := range a.world.Persistence {
		mapping := a.world.Persistence[i]
		if mapping.SemanticData != data || mapping.Database != "school_core" {
			continue
		}
		if found != nil {
			return persistence.Mapping{}, fmt.Errorf("semantic data %s has more than one persistence mapping in school_core", data)
		}
		duplicate := mapping
		found = &duplicate
	}
	if found == nil {
		return persistence.Mapping{}, fmt.Errorf("semantic data %s has no persistence mapping in school_core", data)
	}
	return *found, nil
}

// columnFor returns the physical column of one semantic attribute, so a caller
// keyed by the operation contract's attribute IDs never has to know column names.
func columnFor(mapping persistence.Mapping, attribute core.CanonicalID) (string, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attribute {
			return column.Column, true
		}
	}
	return "", false
}

// registerValues maps the typed create request onto the columns the Persistence
// Mapping actually declares. A field the mapping does not store cannot reach
// the database: the adapter refuses instead of writing an extra value.
func registerValues(mapping persistence.Mapping, request registerRequest) (map[string]any, error) {
	out := map[string]any{}
	for attribute, value := range map[core.CanonicalID]any{
		"school.student.student_id": request.StudentID,
		"school.student.class_id":   request.ClassID,
		"school.student.full_name":  request.FullName,
		"school.student.score":      request.Score,
		"school.student.status":     request.Status,
	} {
		column, ok := columnFor(mapping, attribute)
		if !ok {
			return nil, fmt.Errorf("input %s is not stored by persistence mapping %s", attribute, mapping.ID)
		}
		out[column] = value
	}
	return out, nil
}

// readStudent implements the derived `read` operation with a SELECT generated
// from the Persistence Mapping and the business key from the operation contract.
func (a *standardAdapter) readStudent(ctx context.Context, studentID int64) (studentRow, error) {
	mapping, err := a.mapForData("school.student")
	if err != nil {
		return studentRow{}, err
	}
	columns := make([]string, 0, len(mapping.Columns))
	for _, column := range mapping.Columns {
		columns = append(columns, column.Column)
	}
	keyCondition, err := primaryKeyCondition(mapping, studentID)
	if err != nil {
		return studentRow{}, err
	}
	statement, err := postgresSQL.Select(ctx, sqlgen.SelectOptions{
		Table:   mapping.Table,
		Columns: columns,
		Where:   []sqlgen.Condition{keyCondition},
	})
	if err != nil {
		return studentRow{}, err
	}
	var row studentRow
	if err := a.writer.QueryRowContext(ctx, statement.Statement, statement.Args...).Scan(
		&row.StudentID, &row.ClassID, &row.FullName, &row.Score, &row.Status,
	); err != nil {
		return studentRow{}, err
	}
	return row, nil
}

// keyColumnFor returns the physical column of the mapping's single primary-key
// attribute, for callers that order or filter by the business key.
func keyColumnFor(mapping persistence.Mapping) (string, error) {
	if len(mapping.PrimaryKey) != 1 {
		return "", fmt.Errorf("persistence mapping %s must declare exactly one primary-key attribute", mapping.ID)
	}
	column, ok := columnFor(mapping, mapping.PrimaryKey[0])
	if !ok {
		return "", fmt.Errorf("primary key attribute %s has no column in %s", mapping.PrimaryKey[0], mapping.ID)
	}
	return column, nil
}

// primaryKeyCondition turns the typed business key into the mapping's primary-key
// predicate.
func primaryKeyCondition(mapping persistence.Mapping, key any) (sqlgen.Condition, error) {
	if len(mapping.PrimaryKey) != 1 {
		return sqlgen.Condition{}, fmt.Errorf("persistence mapping %s must declare exactly one primary-key attribute", mapping.ID)
	}
	column, ok := columnFor(mapping, mapping.PrimaryKey[0])
	if !ok {
		return sqlgen.Condition{}, fmt.Errorf("primary key attribute %s has no column in %s", mapping.PrimaryKey[0], mapping.ID)
	}
	return sqlgen.Condition{Column: column, Operator: "=", Value: key}, nil
}

// insertStudent implements school.student.register with SQL generated from the
// mapping. The declared outcome vocabulary decides the answer: a unique
// violation is the business outcome "duplicate", not an execution error.
func (a *standardAdapter) insertStudent(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	request, ok := input.(registerRequest)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("school.student.register needs the typed registerRequest envelope")
	}
	mapping, err := a.mapForData("school.student")
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	values, err := registerValues(mapping, request)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	ordered := make([]string, 0, len(mapping.Columns))
	for _, column := range mapping.Columns {
		if _, ok := values[column.Column]; ok {
			ordered = append(ordered, column.Column)
		}
	}
	statement, err := postgresSQL.Insert(ctx, sqlgen.InsertOptions{Table: mapping.Table, Columns: ordered, Values: values})
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	tx, err := a.writer.BeginTx(ctx, a.txOptions())
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, statement.Statement, statement.Args...); err != nil {
		if postgresSQL.IsUniqueViolation(err) {
			// The declared outcome vocabulary carries the refusal; a claim
			// collision is business meaning, not an execution fault.
			return capabilityinvoke.BusinessResult{
				Capability: capability,
				Mode:       capabilityinvoke.ResultOutcome,
				Outcome:    "duplicate",
				Payload:    map[string]any{"studentId": request.StudentID},
			}, nil
		}
		return capabilityinvoke.BusinessResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	return capabilityinvoke.BusinessResult{
		Capability: capability,
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "created",
		Payload:    map[string]any{"studentId": request.StudentID},
	}, nil
}

// updateStudentStatus implements school.student.save as an expected-state
// compare-and-swap. Which columns an update may change is NOT derivable from the
// operation surface; the adapter's declared scope is the contract's
// `write school.student.status`, and that gap is recorded in the case report
// instead of being hidden inside the generated statement.
func (a *standardAdapter) updateStudentStatus(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	request, ok := input.(saveRequest)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("school.student.save needs the typed saveRequest envelope")
	}
	mapping, err := a.mapForData("school.student")
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	keyCondition, err := primaryKeyCondition(mapping, request.StudentID)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	statusColumn, ok := columnFor(mapping, "school.student.status")
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("school.student.status has no column in %s", mapping.ID)
	}
	where := []sqlgen.Condition{
		keyCondition,
		{Column: statusColumn, Operator: "=", Value: request.ExpectedStatus},
	}
	statement, err := postgresSQL.Update(ctx, sqlgen.UpdateOptions{
		Table:       mapping.Table,
		Assignments: map[string]any{statusColumn: request.NewStatus},
		Where:       where,
	})
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	tx, err := a.writer.BeginTx(ctx, nil)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	defer tx.Rollback()
	affected, err := tx.ExecContext(ctx, statement.Statement, statement.Args...)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	rows, err := affected.RowsAffected()
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if rows == 0 {
		// A consumed or stale expected state is a business conflict: the caller
		// learns nothing changed here, and no row was overwritten.
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "conflict",
			Payload:    map[string]any{"studentId": request.StudentID, "expectedStatus": request.ExpectedStatus},
		}, nil
	}
	if rows != 1 {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("expected-state update touched %d rows, not one", rows)
	}
	if err := tx.Commit(); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	return capabilityinvoke.BusinessResult{
		Capability: capability,
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "saved",
		Payload:    map[string]any{"studentId": request.StudentID, "status": request.NewStatus},
	}, nil
}

// studentRow is the typed result of the generated list/read: the operation
// contract's attribute names, not physical column names.
type studentRow struct {
	StudentID int64
	ClassID   int64
	FullName  string
	Score     string
	Status    string
}

// listStudents implements the derived `list` operation with a SELECT generated
// from the Persistence Mapping: columns come from the mapping's authored order,
// and the order is the business key, matching the surface's derivation basis.
func (a *standardAdapter) listStudents(ctx context.Context) ([]studentRow, error) {
	mapping, err := a.mapForData("school.student")
	if err != nil {
		return nil, err
	}
	columns := make([]string, 0, len(mapping.Columns))
	for _, column := range mapping.Columns {
		columns = append(columns, column.Column)
	}
	keyColumn, err := keyColumnFor(mapping)
	if err != nil {
		return nil, err
	}
	statement, err := postgresSQL.Select(ctx, sqlgen.SelectOptions{
		Table:   mapping.Table,
		Columns: columns,
		OrderBy: []sqlgen.OrderClause{{Column: keyColumn}},
	})
	if err != nil {
		return nil, err
	}
	rows, err := a.writer.QueryContext(ctx, statement.Statement, statement.Args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []studentRow
	for rows.Next() {
		var row studentRow
		if err := rows.Scan(&row.StudentID, &row.ClassID, &row.FullName, &row.Score, &row.Status); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// fulfil dispatches the two standard capabilities this harness implements.
func (a *standardAdapter) fulfil(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	switch capability {
	case "school.student.register":
		return a.insertStudent(ctx, capability, input)
	case "school.student.save":
		return a.updateStudentStatus(ctx, capability, input)
	default:
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("standard adapter does not implement capability %s", capability)
	}
}

// standardBindings resolves only the bindings this harness implements and reports
// any other binding as unsupported rather than silently picking something else.
type standardBindings struct{ adapter *standardAdapter }

func (s standardBindings) ResolveAdapter(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	if binding.Identity() != "roster/school.student.register" && binding.Identity() != "roster/school.student.save" {
		return nil, fmt.Errorf("standard adapter does not cover binding %s", binding.Identity())
	}
	return adapterFunc(func(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
		return s.adapter.fulfil(ctx, capability, input)
	}), nil
}

// adapterFunc adapts a function to capabilityinvoke.Adapter.
type adapterFunc func(context.Context, core.CanonicalID, any) (capabilityinvoke.BusinessResult, error)

func (f adapterFunc) Invoke(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	return f(ctx, capability, input)
}

// txOptions turns the adapter's declared isolation into sql.TxOptions. The
// zero value leaves the provider default, which is what the first concurrency
// measurement used.
func (a *standardAdapter) txOptions() *sql.TxOptions {
	if a.Isolation == 0 {
		return nil
	}
	return &sql.TxOptions{Isolation: a.Isolation}
}
