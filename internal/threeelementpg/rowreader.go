// Package threeelementpg reads rows for the Data elements a three-element model maps to
// database tables.
//
// The model states the mapping or it does not. This reader uses only the declared tables
// and columns: a model that declares no table is refused rather than having a name derived
// from its identities, and a column is never read unless the model declares its attribute
// on that element. A SELECT * would read columns the model never declared, which is the
// same fault in the other direction.
package threeelementpg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"tei/internal/database/blankpadded"
	"tei/internal/threeelement"
)

// Row set schema version for rows read from a database, distinct from the generator's.
//
// It matters that it differs: threeelement.CheckRows marks a row verdict vacuous when the
// document carries the generator's version, because the generator made the keys distinct.
// Rows read from a database were not made distinct by anything, so their verdict is
// evidence about that data.
const rowSetSchemaVersion = "tei.three-element.row-set/postgres/v0"

// ErrNoPersistenceMapping is returned when the model declares no table, so there is
// nothing to read and deriving one would invent a declaration the model never made.
var ErrNoPersistenceMapping = errors.New("the model declares no persistence mapping")

// ErrTableReadFailed wraps a failed read of one mapped table.
var ErrTableReadFailed = errors.New("table read failed")

// ReadOptions bounds the read.
type ReadOptions struct {
	// RowsPerElement is the most rows read from each mapped table. Zero means no LIMIT, so
	// the whole table is read; the answer states which of the two applied, because a bound
	// the caller cannot see is a bound they cannot account for.
	//
	// A negative value is refused: it has no meaning, and treating it as "unbounded" would
	// make a typo read an entire table.
	RowsPerElement int
}

// What the read does not establish. Values, not prose.
const (
	// NotCoveredValueMeaning: the columns hold what the schema holds.
	NotCoveredValueMeaning = "the-columns-hold-what-the-schema-holds-not-what-the-business-means"
	// NotCoveredUndeclaredColumns: only declared columns are read.
	NotCoveredUndeclaredColumns = "columns-the-model-does-not-declare-are-not-read"
	// NotCoveredCoverage: the read is bounded, so it is a sample.
	NotCoveredCoverage = "the-read-is-bounded-so-it-is-a-sample-not-the-whole-table"
	// NotCoveredNoLimit: no LIMIT was applied, so what the table holds beyond the
	// query is not established by this read.
	NotCoveredNoLimit = "no-limit-was-applied-what-the-table-contains-beyond-the-query-is-not-established"
)

// NotCoveredValues returns the closed list of what a read does not establish.
func NotCoveredValues() []string {
	return []string{NotCoveredValueMeaning, NotCoveredUndeclaredColumns, NotCoveredCoverage, NotCoveredNoLimit}
}

// ReadRows reads up to options.RowsPerElement rows from each table the model declares, and
// returns them in the shape the row check judges.
//
// It returns the mapping it used, so a caller can see which elements it read and which it
// did not. An element the model declares no table for contributes no rows and is named in
// the mapping's UnmappedData; it is not an error, because the model simply states nothing
// about it.
func ReadRows(ctx context.Context, db *sql.DB, model threeelement.ThreeElementModel,
	options ReadOptions) (threeelement.GeneratedDataset, threeelement.PersistenceMapping, error) {

	mapping := threeelement.DerivePersistenceMapping(model)
	if options.RowsPerElement < 0 {
		return threeelement.GeneratedDataset{}, mapping, fmt.Errorf(
			"the row bound must be 0 (unbounded) or positive, got %d", options.RowsPerElement)
	}
	if !mapping.Mapped {
		// The model states nothing about where its rows live. Deriving a table name from
		// the identity would be this reader inventing that declaration.
		return threeelement.GeneratedDataset{}, mapping, fmt.Errorf("%w: %d Data element(s) declare no table",
			ErrNoPersistenceMapping, len(mapping.UnmappedData))
	}

	limits := []string{
		"the-rows-were-read-from-a-database-not-generated-so-their-key-verdict-is-evidence-about-that-data",
		"the-read-follows-the-declared-mapping-and-nothing-else",
	}

	dataset := threeelement.GeneratedDataset{
		SchemaVersion:    rowSetSchemaVersion,
		ModelID:          model.ModelID,
		ModelFingerprint: threeelement.ModelFingerprint(model),
		Rows:             []threeelement.GeneratedRow{},
		NotCovered:       NotCoveredValues(),
		AuthorityLimits:  limits,
	}

	// One snapshot for every table and every count. Read apart, a commit in
	// between gives a set of rows that never existed together, and the checks on
	// it then report a fault the database does not have.
	source, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return threeelement.GeneratedDataset{}, mapping, fmt.Errorf("%w: %w", ErrTableReadFailed, err)
	}
	defer func() { _ = source.Rollback() }()

	// A bounded read asks for one row past the bound and drops it, so it can say
	// whether the bound cut the table. It does not say it saw every row: what this
	// session is shown can be only a part of the table (#6093).
	ask := options.RowsPerElement
	// The largest bound has no row past it, and adding one would wrap to "no LIMIT".
	if ask > 0 && ask < math.MaxInt {
		ask++
	}
	var reach []string
	bounded := func(name string, read int) int {
		bound := options.RowsPerElement
		if bound == 0 {
			return read
		}
		if read > bound {
			reach = append(reach, fmt.Sprintf("%s: more rows exist beyond the bound of %d", name, bound))
			return bound
		}
		reach = append(reach, fmt.Sprintf("%s: no row beyond the bound of %d was returned (%d read)", name, bound, read))
		return read
	}

	for _, table := range mapping.Tables {
		rows, err := readTable(ctx, source, model, table, ask)
		if err != nil {
			return threeelement.GeneratedDataset{}, mapping, fmt.Errorf("%w: %s (%s): %w",
				ErrTableReadFailed, table.DataID, table.Table, err)
		}
		dataset.Rows = append(dataset.Rows, rows[:bounded("table "+table.Table, len(rows))]...)
	}

	// The relations whose storage the model declares. Each is read from its own table, so
	// the row check can judge the pairs a relation records. A relation with no declared
	// storage is not read: that is the same rule the Data elements follow.
	for _, table := range mapping.RelationStorages {
		relationRows, readErr := readRelationStorage(ctx, source, model, table, ask)
		if readErr != nil {
			return threeelement.GeneratedDataset{}, mapping, fmt.Errorf("%w: relation %s (%s): %w",
				ErrTableReadFailed, table.RelationID, table.Table, readErr)
		}
		dataset.RelationRows = append(dataset.RelationRows,
			relationRows[:bounded("relation table "+table.Table, len(relationRows))]...)
	}

	// With no bound, the read can say whether it returned every row the table has: the
	// rows read are compared with the table's own count. A bounded read says it is a
	// sample; an unbounded read that fell short says exactly how far, which is a fact a
	// caller can act on.
	if options.RowsPerElement == 0 {
		note := []string{NotCoveredValueMeaning, NotCoveredUndeclaredColumns, NotCoveredNoLimit}
		for _, table := range mapping.Tables {
			actual, countErr := tableRowCount(ctx, source, table.Table)
			if countErr != nil {
				note = append(note, fmt.Sprintf(
					"table %s: the row count could not be read, so whether every row was returned is not established (%v)",
					table.Table, countErr))
				continue
			}
			read := 0
			for _, row := range dataset.Rows {
				if row.DataID == table.DataID {
					read++
				}
			}
			// The count is taken by the same session, so it agrees with the read
			// even when the database shows this session only part of the table.
			covers, coversErr := countCoversTable(ctx, source, table.Table)
			if read == actual && covers {
				note = append(note, fmt.Sprintf(
					"table %s: every row the table has was read (%d)", table.Table, actual))
			} else if read == actual {
				why := "it is a view or a foreign table, or row level security applies to this session"
				if coversErr != nil {
					why = fmt.Sprintf("that could not be checked (%v)", coversErr)
				}
				note = append(note, fmt.Sprintf(
					"table %s: %d row(s) were read; whether they are every row is not established, because %s",
					table.Table, read, why))
			} else {
				note = append(note, fmt.Sprintf(
					"table %s: %d of %d row(s) were read", table.Table, read, actual))
			}
		}
		dataset.NotCovered = note
	}

	dataset.RowsPerData = options.RowsPerElement
	// A bounded read is a sample, and says so with the bound it applied. An unbounded read
	// was already measured against each table's own count above, so it carries that instead.
	if options.RowsPerElement > 0 {
		dataset.NotCovered = []string{
			NotCoveredValueMeaning,
			NotCoveredUndeclaredColumns,
			fmt.Sprintf("%s (at most %d row(s) per element)", NotCoveredCoverage, options.RowsPerElement),
		}
		dataset.NotCovered = append(dataset.NotCovered, reach...)
	}
	return dataset, mapping, nil
}

// readTable reads the declared columns of one table. The column list is built from the
// model's declarations, so a column the model does not name is never selected.
func readTable(ctx context.Context, db querier, model threeelement.ThreeElementModel,
	table threeelement.PersistenceTable, limit int) ([]threeelement.GeneratedRow, error) {

	if len(table.Columns) == 0 {
		// An element with no attributes has no declared column, so there is nothing to
		// select and inventing one is adding a declaration the model does not make.
		return nil, nil
	}

	// Identifiers come from the model, not from a caller's string, but they still go
	// through a quoting step so a name that needs quoting is read and a name that is
	// plainly unsafe is refused rather than interpolated.
	columnList := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		quoted, err := quoteIdentifier(column.Column)
		if err != nil {
			return nil, fmt.Errorf("column %q: %w", column.Column, err)
		}
		columnList = append(columnList, quoted)
	}
	quotedTable, err := quoteQualifiedIdentifier(table.Table)
	if err != nil {
		return nil, fmt.Errorf("table %q: %w", table.Table, err)
	}

	// Zero means no LIMIT, so the clause is omitted rather than written as `LIMIT 0`,
	// which would return no rows at all and read as "the table is empty".
	query := fmt.Sprintf("SELECT %s FROM %s", strings.Join(columnList, ", "), quotedTable)
	if limit > 0 {
		query = fmt.Sprintf("%s LIMIT %d", query, limit)
	}
	readRows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = readRows.Close() }()

	// The declared type of each column, so a rendered value carries it and the row check
	// can compare against what the model states. Looked up from the model, never guessed.
	types := declaredTypesOf(model, table.DataID)

	out := []threeelement.GeneratedRow{}
	index := 0
	padded, err := blankpadded.Columns(readRows)
	if err != nil {
		return nil, err
	}
	for readRows.Next() {
		cells := make([]any, len(table.Columns))
		destinations := make([]any, len(table.Columns))
		for i := range cells {
			destinations[i] = &cells[i]
		}
		if err := readRows.Scan(destinations...); err != nil {
			return nil, err
		}
		blankpadded.Values(cells, padded)
		values := make([]threeelement.GeneratedValue, 0, len(table.Columns))
		for i, column := range table.Columns {
			values = append(values, threeelement.GeneratedValue{
				Attribute: column.Attribute,
				Type:      types[column.Attribute],
				Value:     renderCell(cells[i]),
			})
		}
		out = append(out, threeelement.GeneratedRow{
			DataID: table.DataID,
			Index:  index,
			Values: values,
		})
		index++
	}
	if err := readRows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// declaredTypesOf returns the declared type of each attribute of one Data element.
//
// A value read from a database still has to be judged against the type the model states,
// so this is a lookup of the model's own declarations, not a guess.
func declaredTypesOf(model threeelement.ThreeElementModel, dataID string) map[string]string {
	types := map[string]string{}
	for _, element := range model.DataElements {
		if element.ID != dataID {
			continue
		}
		for _, attribute := range element.Attributes {
			types[attribute.ID] = attribute.Type
		}
	}
	return types
}

// renderCell turns one scanned value into the string the row check compares against the
// declared type.
//
// A nil becomes the empty string, which the row check reads as absence rather than as a
// value, so a null in a non-nullable column is reported as exactly that.
func renderCell(cell any) string {
	switch typed := cell.(type) {
	case nil:
		return ""
	case []byte:
		return string(typed)
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case time.Time:
		// RFC3339 is unambiguous and the declared type check accepts it for a date.
		return typed.UTC().Format(time.RFC3339)
	case float64:
		// A float with no fractional part renders without one, so a number column holding
		// 3 renders "3" rather than "3.000000".
		if typed == float64(int64(typed)) {
			return fmt.Sprintf("%d", int64(typed))
		}
		return fmt.Sprintf("%v", typed)
	default:
		return fmt.Sprintf("%v", typed)
	}
}

// quoteQualifiedIdentifier quotes a possibly schema-qualified table name.
//
// A table declared as `public.xtea_orders` is two identifiers, not one: quoting the whole
// string produced `"public.xtea_orders"`, a relation whose name contains a dot, so the
// relation was never found. Each part is quoted separately.
//
// More than two parts (database.schema.table) is refused rather than guessed at, because
// the reader is a PostgreSQL reader and this is not a name shape it declares support for.
func quoteQualifiedIdentifier(name string) (string, error) {
	parts := strings.Split(name, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("a table name has at most 2 parts (schema.table), got %d in %q",
			len(parts), name)
	}
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		one, err := quoteIdentifier(part)
		if err != nil {
			return "", err
		}
		quoted = append(quoted, one)
	}
	return strings.Join(quoted, "."), nil
}

// quoteIdentifier quotes a SQL identifier, refusing one that cannot be quoted safely.
//
// The names come from the model, not from a caller's free text, but a model is a document
// a developer writes, so a name containing a quote or a NUL is refused rather than
// interpolated.
func quoteIdentifier(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("empty identifier")
	}
	if strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("identifier contains a NUL")
	}
	if strings.ContainsAny(name, "\"") {
		// A quote inside the name would need doubling; refuse instead of guessing whether
		// the caller meant it.
		return "", fmt.Errorf("identifier contains a quote")
	}
	return "\"" + name + "\"", nil
}

// readRelationStorage reads one relation's declared storage table.
//
// The columns are the ones the declaration names for the relation's source attributes, so a
// column the model does not declare for the relation is never selected.
func readRelationStorage(ctx context.Context, db querier, model threeelement.ThreeElementModel,
	table threeelement.RelationStorageDeclaration, limit int) ([]threeelement.RelationRow, error) {

	if len(table.Columns) == 0 {
		return nil, nil
	}

	columns := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		quoted, err := quoteIdentifier(column.Column)
		if err != nil {
			return nil, fmt.Errorf("column %q: %w", column.Column, err)
		}
		columns = append(columns, quoted)
	}
	quotedTable, err := quoteQualifiedIdentifier(table.Table)
	if err != nil {
		return nil, fmt.Errorf("table %q: %w", table.Table, err)
	}

	query := fmt.Sprintf("SELECT %s FROM %s", strings.Join(columns, ", "), quotedTable)
	if limit > 0 {
		query = fmt.Sprintf("%s LIMIT %d", query, limit)
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	types := declaredTypesOf(model, table.DataID)
	out := []threeelement.RelationRow{}
	index := 0
	padded, err := blankpadded.Columns(rows)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		cells := make([]any, len(table.Columns))
		destinations := make([]any, len(table.Columns))
		for i := range cells {
			destinations[i] = &cells[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		blankpadded.Values(cells, padded)
		values := make([]threeelement.GeneratedValue, 0, len(table.Columns))
		for i, column := range table.Columns {
			values = append(values, threeelement.GeneratedValue{
				Attribute: column.SourceAttribute,
				Type:      types[column.SourceAttribute],
				Value:     renderCell(cells[i]),
			})
		}
		out = append(out, threeelement.RelationRow{
			DataID:     table.DataID,
			RelationID: table.RelationID,
			Index:      index,
			Values:     values,
		})
		index++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// querier is what the reads need: the database, or one transaction on it.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// countCoversTable says whether a count by this session counts the whole table.
// A view or a foreign table may filter, and so does row level security.
func countCoversTable(ctx context.Context, db querier, table string) (bool, error) {
	quoted, err := quoteQualifiedIdentifier(table)
	if err != nil {
		return false, err
	}
	var covers bool
	err = db.QueryRowContext(ctx, `SELECT c.relkind IN ('r','p','m') AND NOT row_security_active(c.oid)
		FROM pg_class c WHERE c.oid = to_regclass($1)`, quoted).Scan(&covers)
	return covers, err
}

// tableRowCount reads how many rows a table holds, so an unbounded read can say whether it
// returned all of them.
func tableRowCount(ctx context.Context, db querier, table string) (int, error) {
	quoted, err := quoteQualifiedIdentifier(table)
	if err != nil {
		return 0, err
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+quoted).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}
