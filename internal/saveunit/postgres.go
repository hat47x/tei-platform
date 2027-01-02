package saveunit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/core"
	"tei/internal/database/blankpadded"
	"tei/internal/database/persistence"
	sqlgenpostgres "tei/internal/database/sqlgen/postgres"
	"tei/internal/detaildigest"
	"tei/internal/failure"
	"tei/internal/semantic"
)

// This file is the PostgreSQL Store of the generic save mechanism. It turns the
// provider-neutral SaveUnit (what the business means) into the SQL a real
// PostgreSQL database applies, inside one database transaction.
//
// What the model already holds, and what this adapter therefore does not invent:
//
//   - table and column names come from the database-owned persistence mapping,
//     not from names derived out of semantic IDs;
//   - the attributes that form the business key come from the same mapping, and
//     the key string of an EntityChange is parsed against an explicitly declared
//     label-to-attribute binding (KeyPart). The key string stays opaque to the
//     planner, so the binding is a declaration here rather than a guess;
//   - a partial update writes only the columns the change names; a column the
//     change leaves out keeps its stored value. That is the reason FieldChange
//     distinguishes missing / SetNull / Delete;
//   - a child row of a declared relation gets the parent side of the relation
//     key filled in, so an application does not repeat foreign key columns that
//     the model already declares;
//   - constraints (NOT NULL, unique, check, foreign key) are enforced by the
//     database. The adapter does not pre-check them and does not soften their
//     failures: a unique violation is the business refusal RECORD_EXISTS, and an
//     update or delete that matched no row is RECORD_MISSING. Every other
//     database refusal is a technical failure and rolls the unit back.
//
// Scope: one whole-number database instance. Rows of one unit are applied in the
// order the Planner derives from the semantic relations (parents before
// children), and any failure rolls back every row of the unit. The store does not
// claim atomicity across two database instances; a unit that spans them must be
// refused by whatever composes the Providers, not reported as atomic here.

// KeyPart binds one attribute of an EntityChange.Key (see EncodeKey) to the
// business name messages use for it. The attribute is what the persistence
// mapping turns into a column.
type KeyPart struct {
	Label     string
	Attribute core.CanonicalID
}

// PostgresStoreMapping is one Data as the PostgreSQL store realizes it: the
// database-owned persistence mapping plus the key binding for its key string.
type PostgresStoreMapping struct {
	Mapping persistence.Mapping
	Key     []KeyPart
}

// PostgresStore applies save units to a real PostgreSQL database through *sql.DB.
type PostgresStore struct {
	attempt  *transactionReceipt
	db       *sql.DB
	mappings map[core.CanonicalID]PostgresStoreMapping
	order    []core.CanonicalID
	world    SemanticWorld
}

// ConfigError names a misconfigured store: a Data with no mapping, a key part
// whose attribute has no column, or an identifier the adapter refuses to put in
// SQL. It is a configuration fault, not a data condition.
type ConfigError struct {
	Code    string
	Message string
}

func (e *ConfigError) Error() string { return e.Code + ": " + e.Message }

// NewPostgresStore builds the store from the declared persistence mappings and
// the world that declares their relations.
func NewPostgresStore(db *sql.DB, world SemanticWorld, mappings []PostgresStoreMapping) (*PostgresStore, error) {
	if db == nil {
		return nil, &ConfigError{Code: "SAVE_PG_NO_DATABASE", Message: "no *sql.DB was given"}
	}
	if world == nil {
		return nil, &ConfigError{Code: "SAVE_PG_NO_WORLD", Message: "no semantic world was given"}
	}
	store := &PostgresStore{db: db, world: world, mappings: map[core.CanonicalID]PostgresStoreMapping{}}
	for _, entry := range mappings {
		if err := validatePostgresMapping(entry); err != nil {
			return nil, err
		}
		if _, duplicate := store.mappings[entry.Mapping.SemanticData]; duplicate {
			return nil, &ConfigError{
				Code:    "SAVE_PG_DUPLICATE_MAPPING",
				Message: fmt.Sprintf("%s is mapped more than once", entry.Mapping.SemanticData),
			}
		}
		store.mappings[entry.Mapping.SemanticData] = entry
		store.order = append(store.order, entry.Mapping.SemanticData)
	}
	if len(store.mappings) == 0 {
		return nil, &ConfigError{Code: "SAVE_PG_NO_MAPPING", Message: "no persistence mapping was given"}
	}
	sort.Slice(store.order, func(i, j int) bool { return store.order[i] < store.order[j] })
	return store, nil
}

// Release closes nothing: the *sql.DB belongs to the caller, the same way the
// reader pools of the product own their connection strings.
func (s *PostgresStore) Release() {}

var postgresIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// quotePostgresIdentifier quotes one SQL identifier. The mapping is model-owned,
// but a mapping is still text; refusing an unexpected identifier in SQL is
// cheaper than trusting every future source of a mapping.
func quotePostgresIdentifier(identifier string) (string, error) {
	if !postgresIdentifier.MatchString(identifier) {
		return "", &ConfigError{
			Code:    "SAVE_PG_UNSAFE_IDENTIFIER",
			Message: fmt.Sprintf("%q is not a plain SQL identifier", identifier),
		}
	}
	return `"` + identifier + `"`, nil
}

// quotePostgresTable quotes a table name, either "table" or "schema.table".
func quotePostgresTable(table string) (string, error) {
	parts := strings.Split(table, ".")
	if len(parts) > 2 {
		return "", &ConfigError{
			Code:    "SAVE_PG_UNSAFE_IDENTIFIER",
			Message: fmt.Sprintf("%q is not a table or schema.table name", table),
		}
	}
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		next, err := quotePostgresIdentifier(part)
		if err != nil {
			return "", err
		}
		quoted = append(quoted, next)
	}
	return strings.Join(quoted, "."), nil
}

func validatePostgresMapping(entry PostgresStoreMapping) error {
	if entry.Mapping.SemanticData == "" {
		return &ConfigError{Code: "SAVE_PG_NO_DATA", Message: "a persistence mapping names no semantic data"}
	}
	if _, err := quotePostgresTable(entry.Mapping.Table); err != nil {
		return err
	}
	if len(entry.Mapping.Columns) == 0 {
		return &ConfigError{
			Code:    "SAVE_PG_NO_COLUMNS",
			Message: fmt.Sprintf("%s maps no column", entry.Mapping.SemanticData),
		}
	}
	for _, column := range entry.Mapping.Columns {
		if _, err := quotePostgresIdentifier(column.Column); err != nil {
			return err
		}
		if err := column.ValidateDecimalWidth(); err != nil {
			return &ConfigError{
				Code:    "SAVE_PG_DECIMAL_WIDTH",
				Message: fmt.Sprintf("%s column %s: %s", entry.Mapping.SemanticData, column.Column, err),
			}
		}
	}
	if entry.Mapping.VersionAttribute != "" {
		mapped, ok := columnForAttribute(entry.Mapping, entry.Mapping.VersionAttribute)
		if !ok {
			return &ConfigError{
				Code: "SAVE_PG_VERSION_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s declares version attribute %s, which its persistence mapping does not store",
					entry.Mapping.SemanticData, entry.Mapping.VersionAttribute),
			}
		}
		if mapped.Storage != persistence.StorageInt64 || mapped.Nullability != persistence.Required {
			return &ConfigError{
				Code: "SAVE_PG_VERSION_UNSUPPORTED",
				Message: fmt.Sprintf("%s version column %s is %s/%s; this store can compare and advance only a required int64 counter",
					entry.Mapping.SemanticData, mapped.Column, mapped.Storage, mapped.Nullability),
			}
		}
		for _, key := range entry.Mapping.PrimaryKey {
			if key == entry.Mapping.VersionAttribute {
				return &ConfigError{
					Code: "SAVE_PG_VERSION_KEY_ATTRIBUTE",
					Message: fmt.Sprintf("%s declares version attribute %s as part of its primary key",
						entry.Mapping.SemanticData, entry.Mapping.VersionAttribute),
				}
			}
		}
	}
	seenLabels := map[string]bool{}
	for _, part := range entry.Key {
		if part.Label == "" {
			return &ConfigError{
				Code:    "SAVE_PG_KEY_LABEL_EMPTY",
				Message: fmt.Sprintf("%s declares a key part without a label", entry.Mapping.SemanticData),
			}
		}
		if seenLabels[part.Label] {
			return &ConfigError{
				Code:    "SAVE_PG_KEY_LABEL_DUPLICATE",
				Message: fmt.Sprintf("%s declares the key label %q twice", entry.Mapping.SemanticData, part.Label),
			}
		}
		seenLabels[part.Label] = true
		if _, ok := columnForAttribute(entry.Mapping, part.Attribute); !ok {
			return &ConfigError{
				Code: "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s binds key label %q to %s, which its persistence mapping does not store",
					entry.Mapping.SemanticData, part.Label, part.Attribute),
			}
		}
	}
	return nil
}

func columnForAttribute(mapping persistence.Mapping, attribute core.CanonicalID) (persistence.ColumnMapping, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attribute {
			return column, true
		}
	}
	return persistence.ColumnMapping{}, false
}

// columnForExpectedAttribute resolves an expectation to exactly one mapped
// semantic attribute or one relation-owned support column. The latter is named
// by its relation source attribute, as a relation-storage declaration names it,
// and is compared against the same physical column by the UPDATE. If both a
// normal column and a relation storage component name the same attribute, or
// more than one support column does, it is not chosen by position.
func columnForExpectedAttribute(mapping persistence.Mapping, attribute core.CanonicalID) (persistence.ColumnMapping, bool) {
	normal, hasNormal := columnForAttribute(mapping, attribute)
	var relation persistence.ColumnMapping
	hasRelation := false
	for _, storage := range mapping.RelationStorage {
		for _, component := range storage.Components {
			if component.SourceAttribute != attribute {
				continue
			}
			if hasRelation {
				return persistence.ColumnMapping{}, false
			}
			hasRelation = true
			relation = persistence.ColumnMapping{
				Attribute: attribute, Column: component.Column,
				Storage: component.Storage, Nullability: component.Nullability,
			}
		}
	}
	if hasNormal && hasRelation {
		return persistence.ColumnMapping{}, false
	}
	if hasNormal {
		return normal, true
	}
	if !hasRelation {
		return persistence.ColumnMapping{}, false
	}
	return relation, true
}

// keyColumn is one resolved key part: its label and the mapped column.
type keyColumn struct {
	label  string
	mapped persistence.ColumnMapping
}

func (s *PostgresStore) mappingFor(data core.CanonicalID) (PostgresStoreMapping, error) {
	entry, ok := s.mappings[data]
	if !ok {
		return PostgresStoreMapping{}, &ConfigError{
			Code:    "SAVE_PG_NO_MAPPING_FOR_DATA",
			Message: fmt.Sprintf("%s has no PostgreSQL mapping", data),
		}
	}
	return entry, nil
}

func (s *PostgresStore) keyColumns(data core.CanonicalID) ([]keyColumn, error) {
	entry, err := s.mappingFor(data)
	if err != nil {
		return nil, err
	}
	out := make([]keyColumn, 0, len(entry.Key))
	for _, part := range entry.Key {
		mapped, ok := columnForAttribute(entry.Mapping, part.Attribute)
		if !ok {
			return nil, &ConfigError{
				Code:    "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s key part %q does not resolve to a column", data, part.Label),
			}
		}
		out = append(out, keyColumn{label: part.Label, mapped: mapped})
	}
	return out, nil
}

// parseKeyString reads an EncodeKey key into a label-to-value map. An unknown or
// missing attribute is refused: applying a change against a key the mapping
// cannot resolve would either write the wrong row or silently match none.
func parseKeyString(data core.CanonicalID, key string, columns []keyColumn) (map[string]string, error) {
	values := map[string]string{}
	if key == "" {
		if len(columns) == 0 {
			return values, nil
		}
		return nil, &SaveError{
			Code:    "SAVE_PG_KEY_EMPTY",
			Message: fmt.Sprintf("%s is saved with an empty key, but its mapping declares %d key part(s)", data, len(columns)),
		}
	}
	parts, ok := decodeKey(key)
	if !ok {
		return nil, &SaveError{
			Code:    "SAVE_PG_KEY_MALFORMED",
			Message: fmt.Sprintf("%s key %q is not a list of attribute and value pairs", data, key),
		}
	}
	labels := map[core.CanonicalID]string{}
	for _, column := range columns {
		labels[column.mapped.Attribute] = column.label
	}
	for _, part := range parts {
		label, known := labels[part.Attribute]
		if !known {
			return nil, &SaveError{
				Code: "SAVE_PG_KEY_MISMATCH",
				Message: fmt.Sprintf("%s key %q carries %s, which the mapping does not declare as a key part",
					data, KeyText(key), part.Attribute),
			}
		}
		if _, exists := values[label]; exists {
			return nil, &SaveError{
				Code:    "SAVE_PG_KEY_MALFORMED",
				Message: fmt.Sprintf("%s key %q names %q twice", data, KeyText(key), label),
			}
		}
		values[label] = part.Value
	}
	for _, column := range columns {
		if _, ok := values[column.label]; !ok {
			return nil, &SaveError{
				Code: "SAVE_PG_KEY_MISMATCH",
				Message: fmt.Sprintf("%s key %q does not carry the declared key part %q",
					data, KeyText(key), column.label),
			}
		}
	}
	return values, nil
}

// resolvedField is one PatchSet entry resolved against the mapping.
type resolvedField struct {
	change FieldChange
	mapped persistence.ColumnMapping
}

// fieldColumns resolves a PatchSet into mapped columns. A field may be named by
// its canonical attribute ID or by its local name, because both spellings appear
// in hand-written save units; an ambiguous local name is refused instead of
// guessed.
func (s *PostgresStore) fieldColumns(data core.CanonicalID, patch PatchSet) ([]resolvedField, error) {
	entry, err := s.mappingFor(data)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(patch))
	for name := range patch {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]resolvedField, 0, len(names))
	seen := map[core.CanonicalID]bool{}
	for _, name := range names {
		mapped, attribute, err := resolveFieldColumn(entry.Mapping, name)
		if err != nil {
			return nil, err
		}
		if seen[attribute] {
			return nil, &SaveError{
				Code:    "SAVE_PG_FIELD_AMBIGUOUS",
				Message: fmt.Sprintf("%s names the same stored column twice (%s)", data, mapped.Column),
			}
		}
		seen[attribute] = true
		out = append(out, resolvedField{change: patch[name], mapped: mapped})
	}
	return out, nil
}

func resolveFieldColumn(mapping persistence.Mapping, name string) (persistence.ColumnMapping, core.CanonicalID, error) {
	for _, column := range mapping.Columns {
		if string(column.Attribute) == name {
			return column, column.Attribute, nil
		}
	}
	local := localName(name)
	var matches []persistence.ColumnMapping
	for _, column := range mapping.Columns {
		if localName(string(column.Attribute)) == local {
			matches = append(matches, column)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], matches[0].Attribute, nil
	case 0:
		return persistence.ColumnMapping{}, "", &SaveError{
			Code: "SAVE_PG_UNKNOWN_FIELD",
			Message: fmt.Sprintf("field %q is not stored by the persistence mapping of %s",
				name, mapping.SemanticData),
		}
	default:
		return persistence.ColumnMapping{}, "", &SaveError{
			Code: "SAVE_PG_FIELD_AMBIGUOUS",
			Message: fmt.Sprintf("field %q matches %d stored columns of %s; name the canonical attribute",
				name, len(matches), mapping.SemanticData),
		}
	}
}

func localName(canonical string) string {
	if dot := strings.LastIndex(canonical, "."); dot >= 0 {
		return canonical[dot+1:]
	}
	return canonical
}

// postgresValue converts one declared value into the argument the driver binds.
// The mapping decides the type; a value the declared type cannot carry is refused
// instead of being sent to the database to fail there.
func postgresValue(column persistence.ColumnMapping, value string) (any, error) {
	switch column.Storage {
	case persistence.StorageInt64:
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, &SaveError{
				Code:    "SAVE_PG_VALUE_TYPE",
				Message: fmt.Sprintf("column %s stores int64 but the value %q is not one", column.Column, value),
			}
		}
		return number, nil
	case persistence.StorageVarchar, persistence.StorageText,
		persistence.StorageDate, persistence.StorageDecimal, persistence.StorageJSON:
		return value, nil
	case persistence.StorageBoolean:
		// A truth is bound as a Go bool, not as the caller's text: PostgreSQL's
		// boolean column takes a bool, and the driver would otherwise be handed a
		// string. The canonical form already settles t/true/1 and f/false/0 onto
		// one value, so the same reachable spellings are accepted here and the
		// settled value is what is bound.
		canonical, err := detaildigest.CanonicalValue(
			detaildigest.Column{Attribute: string(column.Attribute), Storage: column.Storage}, value)
		if err != nil {
			return nil, &SaveError{Code: "SAVE_PG_VALUE_TYPE", Message: fmt.Sprintf("column %s: %v", column.Column, err), Cause: err}
		}
		if canonical == nil {
			return nil, nil
		}
		return *canonical == "true", nil
	case persistence.StorageDateTimeTZ:
		// A moment is bound as its canonical text, not as the caller's spelling:
		// a text without a zone would be read by PostgreSQL in the SESSION's
		// TimeZone, so the same input would become a different instant depending
		// on the connection. The one canonical form refuses that text instead.
		canonical, err := detaildigest.CanonicalValue(
			detaildigest.Column{Attribute: string(column.Attribute), Storage: column.Storage}, value)
		if err != nil {
			return nil, &SaveError{Code: "SAVE_PG_VALUE_TYPE", Message: fmt.Sprintf("column %s: %v", column.Column, err), Cause: err}
		}
		if canonical == nil {
			// A NULL bind is the caller's nil, not the text of one.
			return nil, nil
		}
		return *canonical, nil
	default:
		return nil, &SaveError{
			Code:    "SAVE_PG_VALUE_TYPE",
			Message: fmt.Sprintf("column %s has an unknown storage type %q", column.Column, column.Storage),
		}
	}
}

// PostgresTransaction is one database transaction of a save unit.
type PostgresTransaction struct {
	tx     *sql.Tx
	closed bool
}

// Commit commits the transaction.
func (t *PostgresTransaction) Commit(_ context.Context) error {
	if t == nil || t.tx == nil || t.closed {
		return errors.New("saveunit: postgres transaction is already finished")
	}
	t.closed = true
	return t.tx.Commit()
}

// Rollback discards the transaction.
func (t *PostgresTransaction) Rollback(_ context.Context) error {
	if t == nil || t.tx == nil || t.closed {
		return nil
	}
	t.closed = true
	return t.tx.Rollback()
}

// UnitOfWork returns the transaction factory a Saver uses with this store. Each
// check runs first in every transaction it starts, and an error rolls back before
// anything is written.
func (s *PostgresStore) UnitOfWork(checks ...func(context.Context, *sql.Tx) error) UnitOfWorkTx {
	return UnitOfWorkTx{Start: func(ctx context.Context) (Transaction, error) {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		for _, check := range checks {
			if err := check(ctx, tx); err != nil {
				_ = tx.Rollback()
				return nil, err
			}
		}
		return &PostgresTransaction{tx: tx}, nil
	}}
}

// ErrIsolationPrerequisite means the connection's default isolation level is not
// the one a guarded save was designed for.
var ErrIsolationPrerequisite = errors.New("ENVIRONMENT_PREREQUISITE_MISMATCH: default_transaction_isolation")

// CheckDefaultIsolation refuses a database, role or connection whose default
// isolation level is not read committed. A Host calls it before it serves a
// guarded save, so a raised default is found at startup and not per request.
func (s *PostgresStore) CheckDefaultIsolation(ctx context.Context) error {
	return checkDefaultIsolation(s.db.QueryRowContext(ctx, "SHOW default_transaction_isolation"))
}

func checkDefaultIsolation(row rowScanner) error {
	var level string
	if err := row.Scan(&level); err != nil {
		return err
	}
	if level != "read committed" {
		return fmt.Errorf("%w is %q, but a save that compares a detail set needs \"read committed\"; writers outside this application may depend on the raised level, so set it for this application's role explicitly", ErrIsolationPrerequisite, level)
	}
	return nil
}

// ReadCommittedUnitOfWork begins every transaction at READ COMMITTED explicitly.
// A guarded save locks the header and then reads the details in a new statement;
// at a higher level that statement would still see the rows from before the lock.
// The connection's default is checked again because the pool can reconnect with
// another one.
func (s *PostgresStore) ReadCommittedUnitOfWork(checks ...func(context.Context, *sql.Tx) error) UnitOfWorkTx {
	return UnitOfWorkTx{Start: func(ctx context.Context) (Transaction, error) {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return nil, err
		}
		if err := checkDefaultIsolation(tx.QueryRowContext(ctx, "SHOW default_transaction_isolation")); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		for _, check := range checks {
			if err := check(ctx, tx); err != nil {
				_ = tx.Rollback()
				return nil, err
			}
		}
		return &PostgresTransaction{tx: tx}, nil
	}}
}

// rowScanner reads one row through either the pool or a transaction.
type rowScanner interface {
	Scan(dest ...any) error
}

// storedRow reads the single row of a query as sql.Row does, and removes the
// padding of a char(n) column. sql.Row does not say what type a column has.
type storedRow struct {
	rows *sql.Rows
	err  error
	// padded, when set, receives which result columns are char(n), for a caller
	// that compares its own value with the one read.
	padded *[]bool
}

func (r storedRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	defer r.rows.Close()
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	padded, err := blankpadded.Columns(r.rows)
	if err != nil {
		return err
	}
	if r.padded != nil {
		*r.padded = padded
	}
	if err := r.rows.Scan(dest...); err != nil {
		return err
	}
	for i := range dest {
		if text, ok := dest[i].(*snapshotText); ok && padded[i] && text.Valid {
			text.String = blankpadded.Text(text.String)
		}
	}
	return r.rows.Close()
}

// ReadSnapshot reads the current stored values of the requested entities through
// the pool, so a before-hook of a save sees the stored state and not a value the
// CheckImmutableChange refuses an update that changes a column whose semantic
// attribute is declared immutable.
//
// The comparison is against the stored row, read before the save unit is
// applied. That is what makes the refusal business-meaningful: it answers "does
// this value differ from what the table holds", not "does it differ from what an
// earlier caller remembered".
//
// A column the patch does not address is not compared. A row that is not stored
// yet has nothing to change, and a value the table holds as NULL is not a
// declared value, so neither is refused — the reference executor treats
// "not carried" the same way.
func (s *PostgresStore) CheckImmutableChange(change EntityChange) error {
	if change.Kind != ChangeKindUpdate || len(change.Fields) == 0 {
		return nil
	}
	immutable := s.immutableAttributes(change.Data)
	if len(immutable) == 0 {
		return nil
	}
	entry, err := s.mappingFor(change.Data)
	if err != nil {
		return nil // a mapping that does not exist is reported by the save itself
	}
	var padded []bool
	snapshot, err := s.readSnapshot([]EntityKey{{Data: change.Data, Key: change.Key}}, func(query string, args []any) rowScanner {
		rows, err := s.db.Query(query, args...)
		return storedRow{rows: rows, err: err, padded: &padded}
	})
	if err != nil {
		return err
	}
	stored, ok := snapshot[EntityKey{Data: change.Data, Key: change.Key}]
	if !ok {
		return nil
	}
	for attribute := range immutable {
		patch, named := change.Fields[string(attribute)]
		if !named || patch.Unchanged || patch.Delete || patch.Value == nil && !patch.SetNull {
			continue
		}
		// The snapshot is keyed by attribute, not by column: the store projects
		// one value per mapped attribute.
		old, held := stored[string(attribute)]
		if !held || old == nil {
			continue
		}
		same := false
		for i, column := range entry.Mapping.Columns {
			if column.Attribute != attribute || patch.SetNull {
				continue
			}
			value := *patch.Value
			if padded[i] {
				// The blanks the caller sends are no change to a char(n) column.
				value = blankpadded.Text(value)
			}
			same = sameStoredValue(column, *old, value)
		}
		if !same {
			return &UnchangedField{Data: change.Data, Field: attribute, Key: KeyText(change.Key)}
		}
	}
	return nil
}

// sameStoredValue reports whether sent is the value a column holds. One day,
// moment or number has several spellings, and database/sql hands a day or a
// moment over as RFC3339 text in the Host's zone.
func sameStoredValue(column persistence.ColumnMapping, stored, sent string) bool {
	if stored == sent {
		return true
	}
	var held any = stored
	if column.Storage == persistence.StorageDate || column.Storage == persistence.StorageDateTimeTZ {
		at, err := time.Parse(time.RFC3339Nano, stored)
		if err != nil {
			return false
		}
		held = at
	}
	form := detaildigest.Column{Attribute: string(column.Attribute), Storage: column.Storage}
	old, oldErr := detaildigest.CanonicalValue(form, held)
	now, nowErr := detaildigest.CanonicalValue(form, sent)
	return oldErr == nil && nowErr == nil && old != nil && now != nil && *old == *now
}

// immutableAttributes collects the attributes of one Data that the meaning
// declares immutable.
func (s *PostgresStore) immutableAttributes(data core.CanonicalID) map[core.CanonicalID]bool {
	out := map[core.CanonicalID]bool{}
	for _, namespace := range s.world.Semantics() {
		for _, d := range namespace.Data {
			if d.ID != data {
				continue
			}
			for _, attribute := range d.Attributes {
				if attribute.Immutable {
					out[attribute.ID] = true
				}
			}
		}
	}
	return out
}

// unit is about to write.
func (s *PostgresStore) ReadSnapshot(keys []EntityKey) (StoreSnapshot, error) {
	return s.readSnapshot(keys, func(query string, args []any) rowScanner {
		rows, err := s.db.Query(query, args...)
		return storedRow{rows: rows, err: err}
	})
}

// DetailDigest reads the current digest of one detail set inside the caller's
// transaction.
//
// The value is defined by internal/detaildigest, and the statement by
// DetailDigestQueryFor; both come from the declarations, so no application-side
// SQL is involved. It is a guard over the read-to-save window, not a row version
// (a set restored to its original rows reproduces the digest).
//
// The parent row is locked before the set is read, in a statement of its own: a
// writer that also locks the parent is waited for, and its rows are then seen.
// FOR UPDATE and not FOR NO KEY UPDATE, because a foreign key check takes FOR
// KEY SHARE on the parent and only FOR UPDATE makes such an insert wait.
// Detail rows are not locked, so a writer that ignores the parent can still
// change them after the comparison.
func (s *PostgresStore) DetailDigest(ctx context.Context, ref DetailSetRef, tx Transaction) (string, error) {
	return s.detailDigest(ctx, ref, tx, " FOR UPDATE")
}

func (s *PostgresStore) detailDigest(ctx context.Context, ref DetailSetRef, tx Transaction, lock string) (string, error) {
	pgTx, ok := tx.(*PostgresTransaction)
	if !ok || pgTx == nil || pgTx.tx == nil {
		return "", &SaveError{
			Code:    "SAVE_PG_TRANSACTION",
			Message: "the detail digest must be read inside the transaction the Saver began from the same store",
		}
	}
	entry, err := s.mappingFor(ref.Target)
	if err != nil {
		return "", err
	}
	query, err := DetailDigestQueryFor(s.world, ref, entry.Mapping)
	if err != nil {
		return "", err
	}
	parentKeys, err := s.keyColumns(ref.Parent)
	if err != nil {
		return "", err
	}
	parentValues, err := parseKeyString(ref.Parent, ref.ParentKey, parentKeys)
	if err != nil {
		return "", err
	}

	// A digest does not represent a parent that is absent: the save is refused
	// before it can ask for one (#8362).
	parentMapping, err := s.mappingFor(ref.Parent)
	if err != nil {
		return "", err
	}
	parentWhere := make([]string, 0, len(query.ParentKeys))
	args := make([]any, 0, len(query.ParentKeys))
	for _, attribute := range query.ParentKeys {
		column, ok := columnForAttribute(parentMapping.Mapping, attribute)
		if !ok {
			return "", &ConfigError{
				Code:    "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s parent key %s does not resolve to a column", ref.Parent, attribute),
			}
		}
		value, ok := parentValueForAttribute(parentKeys, parentValues, attribute, s, ref.Parent)
		if !ok {
			return "", &SaveError{
				Code:    "SAVE_PG_KEY_MISMATCH",
				Message: fmt.Sprintf("%s parent key %s does not resolve to a value in %q", ref.Parent, attribute, KeyText(ref.ParentKey)),
			}
		}
		parentWhere = append(parentWhere, fmt.Sprintf("p.%s = $%d", column.Column, len(args)+1))
		args = append(args, value)
	}
	var parentPresent int
	if err := pgTx.tx.QueryRowContext(ctx, fmt.Sprintf(
		"SELECT 1 FROM %s p WHERE %s%s", parentMapping.Mapping.Table, strings.Join(parentWhere, " AND "), lock),
		args...).Scan(&parentPresent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", &SaveError{
				Code:    "SAVE_PG_PARENT_MISSING",
				Message: fmt.Sprintf("%s has no row for %q, so the detail set has no parent to belong to", ref.Parent, KeyText(ref.ParentKey)),
			}
		}
		return "", &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: refusalOf(err)}
	}

	columns := query.Columns
	sqlRows, err := pgTx.tx.QueryContext(ctx, query.SQL, args...)
	if err != nil {
		return "", &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: refusalOf(err)}
	}
	defer sqlRows.Close()
	padded, err := blankpadded.Columns(sqlRows)
	if err != nil {
		return "", &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: err}
	}

	var digestRows []detaildigest.Row
	for sqlRows.Next() {
		raw := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range raw {
			pointers[i] = &raw[i]
		}
		if err := sqlRows.Scan(pointers...); err != nil {
			return "", &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: refusalOf(err)}
		}
		blankpadded.Values(raw, padded)
		row := make(detaildigest.Row, len(columns))
		for i, column := range columns {
			canonical, err := detaildigest.CanonicalValue(column, raw[i])
			if err != nil {
				return "", &SaveError{Code: "SAVE_PG_DIGEST_VALUE", Message: err.Error(), Cause: err}
			}
			row[i] = canonical
		}
		digestRows = append(digestRows, row)
	}
	if err := sqlRows.Err(); err != nil {
		return "", &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: refusalOf(err)}
	}
	digest, err := detaildigest.Of(columns, digestRows)
	if err != nil {
		return "", &SaveError{Code: "SAVE_PG_DIGEST_VALUE", Message: err.Error(), Cause: err}
	}
	return digest, nil
}

// ReadDetailDigest reads the digest in its own read-only transaction. A caller
// uses it to read the set before deciding to save; the value it returns is the
// one the Saver compares inside the save transaction.
func (s *PostgresStore) ReadDetailDigest(ctx context.Context, ref DetailSetRef) (string, error) {
	tx, err := s.UnitOfWork().Begin(ctx)
	if err != nil {
		return "", err
	}
	digest, digestErr := s.detailDigest(ctx, ref, tx, "")
	if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && digestErr == nil {
		return "", rollbackErr
	}
	return digest, digestErr
}

// parentValueForAttribute finds the value of one parent key attribute in the
// parsed parent key string.
func parentValueForAttribute(columns []keyColumn, values map[string]string, attribute core.CanonicalID, s *PostgresStore, parent core.CanonicalID) (string, bool) {
	for _, column := range columns {
		mapped, ok := columnForAttribute(s.mappings[parent].Mapping, attribute)
		if !ok || mapped.Attribute != column.mapped.Attribute {
			continue
		}
		if value, present := values[column.label]; present {
			return value, true
		}
	}
	return "", false
}

func (s *PostgresStore) readSnapshot(keys []EntityKey, row func(string, []any) rowScanner) (StoreSnapshot, error) {
	out := StoreSnapshot{}
	for _, key := range keys {
		entry, err := s.mappingFor(key.Data)
		if err != nil {
			return nil, err
		}
		columns, err := s.keyColumns(key.Data)
		if err != nil {
			return nil, err
		}
		values, err := parseKeyString(key.Data, key.Key, columns)
		if err != nil {
			return nil, err
		}
		table, err := quotePostgresTable(entry.Mapping.Table)
		if err != nil {
			return nil, err
		}
		projected := make([]string, 0, len(entry.Mapping.Columns))
		for _, column := range entry.Mapping.Columns {
			quoted, err := quotePostgresIdentifier(column.Column)
			if err != nil {
				return nil, err
			}
			projected = append(projected, quoted)
		}
		condition, args, err := keyCondition(columns, values, 1)
		if err != nil {
			return nil, err
		}
		query := "select " + strings.Join(projected, ", ") + " from " + table + " where " + condition
		targets := make([]snapshotText, len(entry.Mapping.Columns))
		destinations := make([]any, len(entry.Mapping.Columns))
		for i := range targets {
			destinations[i] = &targets[i]
		}
		if err := row(query, args).Scan(destinations...); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: refusalOf(err)}
		}
		valuesByAttribute := map[string]*string{}
		for i, column := range entry.Mapping.Columns {
			if !targets[i].Valid {
				valuesByAttribute[string(column.Attribute)] = nil
				continue
			}
			value := targets[i].String
			valuesByAttribute[string(column.Attribute)] = &value
		}
		out[key] = valuesByAttribute
	}
	return out, nil
}

// snapshotText is one stored value as text. database/sql would write a moment as
// RFC3339 in the Host's zone, which loses the instant where that zone's year has
// five digits (the end of 9999 UTC, read in Japan) or its offset has seconds
// (local mean time, before 1888 in Japan). Those moments are written in UTC.
type snapshotText struct{ sql.NullString }

func (s *snapshotText) Scan(raw any) error {
	if at, ok := raw.(time.Time); ok {
		if _, offset := at.Zone(); offset%60 != 0 || at.Year() < 1 || at.Year() > 9999 {
			at = at.UTC()
		}
		raw = at.Format(time.RFC3339Nano)
	}
	return s.NullString.Scan(raw)
}

// keyCondition builds "col = $1 and col = $2 ..." for the declared key parts.
func keyCondition(columns []keyColumn, values map[string]string, firstPlaceholder int) (string, []any, error) {
	parts := make([]string, 0, len(columns))
	args := make([]any, 0, len(columns))
	for i, column := range columns {
		quoted, err := quotePostgresIdentifier(column.mapped.Column)
		if err != nil {
			return "", nil, err
		}
		value, err := postgresValue(column.mapped, values[column.label])
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, fmt.Sprintf("%s = $%d", quoted, firstPlaceholder+i))
		args = append(args, value)
	}
	if len(parts) == 0 {
		return "", nil, &SaveError{
			Code:    "SAVE_PG_KEY_EMPTY",
			Message: "a change needs a declared key to address its row",
		}
	}
	return strings.Join(parts, " and "), args, nil
}

// ApplyChanges applies the unit in the order the Planner derives, inside the
// transaction the Saver began, and returns the post-change snapshot read through
// that same transaction.
func (s *PostgresStore) ApplyChanges(ctx context.Context, unit *SaveUnit, tx Transaction) (StoreSnapshot, []AppliedChange, error) {
	if unit == nil {
		return StoreSnapshot{}, nil, &SaveError{Code: "SAVE_UNIT_EMPTY", Message: "no save unit was given"}
	}
	pgTx, ok := tx.(*PostgresTransaction)
	if !ok || pgTx == nil || pgTx.tx == nil {
		return StoreSnapshot{}, nil, &SaveError{
			Code:    "SAVE_PG_TRANSACTION",
			Message: "the PostgreSQL store needs the transaction the Saver began from the same store",
		}
	}
	world := unit.World
	if world == nil {
		world = s.world
	}
	plan, err := Planner{World: world}.Plan(unit)
	if err != nil {
		return StoreSnapshot{}, nil, err
	}
	if len(plan.Cycles) > 0 {
		return StoreSnapshot{}, nil, &SaveError{
			Code:    "SAVE_CYCLE",
			Message: "the changes of one unit depend on each other: " + strings.Join(plan.Cycles, ", "),
		}
	}

	applied := make([]AppliedChange, 0, len(plan.Order))
	// parentValues carries the source side of a declared relation key to the
	// child changes so the relation columns are filled without the application
	// repeating them. It is keyed by the child change, which is how the planner
	// identifies one.
	parentValues := map[EntityKey]map[core.CanonicalID]string{}
	for _, change := range plan.Order {
		keyValues, err := s.keyValuesFor(*change, parentValues)
		if err != nil {
			return StoreSnapshot{}, nil, err
		}
		if err := s.applyChange(ctx, pgTx.tx, *change, keyValues); err != nil {
			return StoreSnapshot{}, nil, err
		}
		applied = append(applied, AppliedChange{Data: change.Data, Key: change.Key, Kind: change.Kind})
		s.recordChildParentValues(world, *change, keyValues, parentValues)
	}

	snapshot, err := s.readSnapshot(entityKeysFromApplied(applied), func(query string, args []any) rowScanner {
		rows, err := pgTx.tx.Query(query, args...)
		return storedRow{rows: rows, err: err}
	})
	if err != nil {
		return StoreSnapshot{}, nil, err
	}
	if s.attempt != nil {
		if err := s.attempt.record(ctx, pgTx.tx, unit, applied); err != nil {
			return StoreSnapshot{}, nil, err
		}
	}
	return snapshot, applied, nil
}

// keyValuesFor returns the values of the declared key attributes for one change,
// plus the inherited parent side of a declared relation key.
func (s *PostgresStore) keyValuesFor(change EntityChange, parentValues map[EntityKey]map[core.CanonicalID]string) (map[core.CanonicalID]string, error) {
	columns, err := s.keyColumns(change.Data)
	if err != nil {
		return nil, err
	}
	parsed, err := parseKeyString(change.Data, change.Key, columns)
	if err != nil {
		return nil, err
	}
	out := map[core.CanonicalID]string{}
	for _, column := range columns {
		out[column.mapped.Attribute] = parsed[column.label]
	}
	if inherited, ok := parentValues[EntityKey{Data: change.Data, Key: change.Key}]; ok {
		for attribute, value := range inherited {
			if _, present := out[attribute]; !present {
				out[attribute] = value
			}
		}
	}
	return out, nil
}

// recordChildParentValues passes the values of the source attributes of each
// declared relation to the child changes of that relation.
func (s *PostgresStore) recordChildParentValues(world SemanticWorld, change EntityChange, keyValues map[core.CanonicalID]string, parentValues map[EntityKey]map[core.CanonicalID]string) {
	for _, relation := range change.Relations {
		keys := declaredRelationKeys(world, change.Data, relation.Relation)
		if len(keys) == 0 {
			continue
		}
		for _, child := range relation.Children {
			inherited := map[core.CanonicalID]string{}
			for _, key := range keys {
				if value, ok := keyValues[key.SourceAttribute]; ok {
					inherited[key.TargetAttribute] = value
				}
			}
			if len(inherited) == 0 {
				continue
			}
			key := EntityKey{Data: child.Data, Key: child.Key}
			if existing, ok := parentValues[key]; ok {
				for attribute, value := range inherited {
					existing[attribute] = value
				}
				continue
			}
			parentValues[key] = inherited
		}
	}
}

type relationKey struct {
	SourceAttribute core.CanonicalID
	TargetAttribute core.CanonicalID
}

// declaredRelationKeys reads the declared key correspondence between a parent
// Data and its child for one relation. The adapter does not guess one: with no
// declaration it contributes no inherited column.
//
// The correspondence may be written on either side. A parent-side declaration
// ("course.enrollments key course.course_id -> enrollment.course_id") names both
// ends directly. A child-side declaration ("enrollment.course key
// enrollment.course_id -> course.course_id") states the same fact from the other
// direction, so its pair is read backwards. Reading only the parent side left the
// foreign key column unfilled and the database refused the row.
func declaredRelationKeys(world SemanticWorld, source, relation core.CanonicalID) []relationKey {
	parent, ok := findData(world, source)
	if !ok {
		return nil
	}
	var declared *semantic.Relation
	for i := range parent.Relations {
		if parent.Relations[i].ID == relation {
			declared = &parent.Relations[i]
			break
		}
	}
	if declared == nil {
		return nil
	}
	if keys := relationKeysOf(*declared); len(keys) > 0 {
		return keys
	}
	// The parent side declares the relation without keys. The same relation is
	// then expected on the child as the inverse edge, and that is where the key
	// correspondence lives.
	child, ok := findData(world, declared.Target)
	if !ok {
		return nil
	}
	for _, inverse := range child.Relations {
		if inverse.Target != source {
			continue
		}
		if keys := reversedRelationKeys(inverse); len(keys) > 0 {
			return keys
		}
	}
	return nil
}

func relationKeysOf(relation semantic.Relation) []relationKey {
	out := make([]relationKey, 0, len(relation.Keys))
	for _, key := range relation.Keys {
		out = append(out, relationKey{SourceAttribute: key.SourceAttribute, TargetAttribute: key.TargetAttribute})
	}
	return out
}

// reversedRelationKeys reads a child-side declaration as parent -> child.
func reversedRelationKeys(relation semantic.Relation) []relationKey {
	out := make([]relationKey, 0, len(relation.Keys))
	for _, key := range relation.Keys {
		out = append(out, relationKey{SourceAttribute: key.TargetAttribute, TargetAttribute: key.SourceAttribute})
	}
	return out
}

// refuseUnrestorableBlank refuses a closed-domain value that ends in U+0020 and
// goes to a char(n) column (#9324): the column drops the blank, so the value read
// back is not the declared one. The column's type is asked of the database only
// when such a value is written.
func (s *PostgresStore) refuseUnrestorableBlank(ctx context.Context, tx *sql.Tx, entry PostgresStoreMapping, change EntityChange, keyValues map[core.CanonicalID]string) error {
	// The writes resolve a field by its full ID or its local name, so the check
	// resolves them the same way.
	fields, err := s.fieldColumns(change.Data, change.Fields)
	if err != nil {
		return err
	}
	sent := map[core.CanonicalID]string{}
	if change.Kind == ChangeKindCreate {
		for attribute, value := range keyValues {
			sent[attribute] = value
		}
	}
	for _, field := range fields {
		if !field.change.Unchanged && field.change.Value != nil {
			sent[field.mapped.Attribute] = *field.change.Value
		}
	}
	for _, column := range entry.Mapping.Columns {
		value := sent[column.Attribute]
		if !strings.HasSuffix(value, " ") || !hasClosedDomain(s.world, change.Data, column.Attribute) {
			continue
		}
		table, err := quotePostgresTable(entry.Mapping.Table)
		if err != nil {
			return err
		}
		name, err := quotePostgresIdentifier(column.Column)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "SELECT "+name+" FROM "+table+" LIMIT 0")
		if err != nil {
			return &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: err}
		}
		padded, err := blankpadded.Columns(rows)
		rows.Close()
		if err != nil {
			return &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: err}
		}
		if padded[0] {
			return &SaveError{
				Code: "SAVE_PG_TRAILING_BLANK_ON_CHAR",
				Message: fmt.Sprintf("%s.%s is a char(n) column, which does not keep the trailing blank of this closed-domain value",
					change.Data, column.Column),
			}
		}
	}
	return nil
}

// hasClosedDomain reports whether the attribute's type, or a type it aliases,
// lists its values.
func hasClosedDomain(world SemanticWorld, data, attribute core.CanonicalID) bool {
	declared, ok := findData(world, data)
	if !ok {
		return false
	}
	types := map[core.CanonicalID]semantic.Type{}
	for _, namespace := range world.Semantics() {
		for _, typ := range namespace.Types {
			types[typ.ID] = typ
		}
	}
	for _, a := range declared.Attributes {
		if a.ID == attribute {
			_, closed := semantic.EffectiveTypeValues(types, a.TypeRef)
			return closed
		}
	}
	return false
}

// findData returns one Data of the world by canonical ID.
func findData(world SemanticWorld, id core.CanonicalID) (semantic.Data, bool) {
	for _, namespace := range world.Semantics() {
		for _, data := range namespace.Data {
			if data.ID == id {
				return data, true
			}
		}
	}
	return semantic.Data{}, false
}

func (s *PostgresStore) applyChange(ctx context.Context, tx *sql.Tx, change EntityChange, keyValues map[core.CanonicalID]string) error {
	entry, err := s.mappingFor(change.Data)
	if err != nil {
		return err
	}
	if change.Kind == ChangeKindCreate || change.Kind == ChangeKindUpdate {
		if err := s.refuseUnrestorableBlank(ctx, tx, entry, change, keyValues); err != nil {
			return err
		}
	}
	if err := s.lockGuardedHeaders(ctx, tx, entry.Mapping, change, keyValues); err != nil {
		return err
	}
	switch change.Kind {
	case ChangeKindCreate:
		return s.insertChange(ctx, tx, entry, change, keyValues)
	case ChangeKindUpdate:
		return s.updateChange(ctx, tx, entry, change, keyValues)
	case ChangeKindDelete:
		return s.deleteChange(ctx, tx, entry, change)
	default:
		return &SaveError{Code: "SAVE_UNKNOWN_KIND", Message: fmt.Sprintf("unsupported change kind: %s", change.Kind)}
	}
}

// lockGuardedHeaders locks the headers of one detail row before it is written.
func (s *PostgresStore) lockGuardedHeaders(ctx context.Context, tx *sql.Tx, mapping persistence.Mapping, change EntityChange, keyValues map[core.CanonicalID]string) error {
	if len(guardedHeadersOf(s.world, change.Data)) == 0 {
		return nil
	}
	write := DetailRowWrite{
		World: s.world, Mapping: mapping, Written: map[string]any{},
		MappingFor: func(data core.CanonicalID) (persistence.Mapping, error) {
			entry, err := s.mappingFor(data)
			return entry.Mapping, err
		},
		Placeholder: func(n int) (string, error) { return fmt.Sprintf("$%d", n), nil },
	}
	if change.Kind == ChangeKindCreate {
		for _, column := range mapping.Columns {
			if value, ok := keyValues[column.Attribute]; ok {
				bound, err := postgresValue(column, value)
				if err != nil {
					return err
				}
				write.Written[column.Column] = bound
			}
		}
	} else {
		columns, err := s.keyColumns(change.Data)
		if err != nil {
			return err
		}
		for _, column := range columns {
			bound, err := postgresValue(column.mapped, keyValues[column.mapped.Attribute])
			if err != nil {
				return err
			}
			write.Key = append(write.Key, ColumnValue{column.mapped.Column, bound})
		}
	}
	fields, err := s.fieldColumns(change.Data, change.Fields)
	if err != nil {
		return err
	}
	for _, field := range fields {
		if field.change.Value == nil {
			continue
		}
		bound, err := postgresValue(field.mapped, *field.change.Value)
		if err != nil {
			return err
		}
		write.Written[field.mapped.Column] = bound
	}
	if err := LockGuardedHeaders(ctx, tx, write); err != nil {
		var config *ConfigError
		if errors.As(err, &config) {
			return err
		}
		return classifyPostgresWriteError(err, change)
	}
	return nil
}

func (s *PostgresStore) insertChange(ctx context.Context, tx *sql.Tx, entry PostgresStoreMapping, change EntityChange, keyValues map[core.CanonicalID]string) error {
	fields, err := s.fieldColumns(change.Data, change.Fields)
	if err != nil {
		return err
	}
	table, err := quotePostgresTable(entry.Mapping.Table)
	if err != nil {
		return err
	}
	values := map[string]any{}
	for _, column := range entry.Mapping.Columns {
		value, ok := keyValues[column.Attribute]
		if !ok {
			continue
		}
		bound, err := postgresValue(column, value)
		if err != nil {
			return err
		}
		values[column.Column] = bound
	}
	for _, field := range fields {
		if field.change.Unchanged {
			continue
		}
		if current, isKey := values[field.mapped.Column]; isKey {
			// A create that also names a key column must mean the same value.
			if field.change.Value != nil {
				declared, err := postgresValue(field.mapped, *field.change.Value)
				if err != nil {
					return err
				}
				if fmt.Sprint(declared) != fmt.Sprint(current) {
					return &SaveError{
						Code: "SAVE_PG_KEY_CONFLICT",
						Message: fmt.Sprintf("%s create names key column %s twice with different values",
							change.Data, field.mapped.Column),
					}
				}
			}
			continue
		}
		switch {
		case field.change.SetNull:
			if field.mapped.Nullability == persistence.Required {
				return &SaveError{
					Code: "SAVE_PG_NULL_ON_REQUIRED",
					Message: fmt.Sprintf("%s.%s is declared required but the create sets it to NULL",
						change.Data, field.mapped.Column),
				}
			}
			values[field.mapped.Column] = nil
		case field.change.Delete:
			return &SaveError{
				Code: "SAVE_PG_DELETE_ON_CREATE",
				Message: fmt.Sprintf("%s create deletes column %s, which a create cannot do",
					change.Data, field.mapped.Column),
			}
		case field.change.Value != nil:
			bound, err := postgresValue(field.mapped, *field.change.Value)
			if err != nil {
				return err
			}
			values[field.mapped.Column] = bound
		}
	}
	if entry.Mapping.VersionAttribute != "" {
		versionColumn, ok := columnForAttribute(entry.Mapping, entry.Mapping.VersionAttribute)
		if !ok {
			return &ConfigError{
				Code: "SAVE_PG_VERSION_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s declares version attribute %s, which its persistence mapping does not store",
					entry.Mapping.SemanticData, entry.Mapping.VersionAttribute),
			}
		}
		for _, field := range fields {
			if field.mapped.Attribute == entry.Mapping.VersionAttribute {
				return &SaveError{
					Code: "SAVE_PG_VERSION_CHANGE_FIELD",
					Message: fmt.Sprintf("%s create names its version column %s as a change field; the store sets the initial version",
						change.Data, versionColumn.Column),
				}
			}
		}
		// The first version is the store's value, not an input. A create that
		// otherwise satisfies its required columns starts this counter at 1.
		if _, present := values[versionColumn.Column]; !present {
			values[versionColumn.Column] = int64(1)
		}
	}
	for _, column := range entry.Mapping.Columns {
		if column.Nullability != persistence.Required {
			continue
		}
		if _, present := values[column.Column]; present {
			continue
		}
		return &SaveError{
			Code: "SAVE_PG_MISSING_REQUIRED",
			Message: fmt.Sprintf("%s create does not name required column %s",
				change.Data, column.Column),
		}
	}
	if len(values) == 0 {
		// Nothing to insert: no key part and no field. Refuse before any
		// statement reaches the database; `insert into t () values ()` is not
		// valid SQL, and a store that sent it would report a write failure for
		// a change that was empty from the start.
		return &SaveError{Code: "SAVE_PG_EMPTY_INSERT", Message: fmt.Sprintf("%s create names no column", change.Data)}
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	// A create that names no column at all has nothing to insert. Saying so
	// directly is clearer than letting an empty INSERT reach the database, whose
	// error would name the syntax rather than the caller's missing input.
	if len(names) == 0 {
		return &SaveError{
			Code:    "SAVE_PG_EMPTY_INSERT",
			Message: fmt.Sprintf("%s create names no column", change.Data),
		}
	}
	sort.Strings(names)
	quoted := make([]string, 0, len(names))
	placeholders := make([]string, 0, len(names))
	args := make([]any, 0, len(names))
	for i, name := range names {
		quotedName, err := quotePostgresIdentifier(name)
		if err != nil {
			return err
		}
		quoted = append(quoted, quotedName)
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
		args = append(args, values[name])
	}
	statement := "insert into " + table + " (" + strings.Join(quoted, ", ") + ") values (" + strings.Join(placeholders, ", ") + ")"
	if _, err := tx.ExecContext(ctx, statement, args...); err != nil {
		return classifyPostgresWriteError(err, change)
	}
	return nil
}

func (s *PostgresStore) updateChange(ctx context.Context, tx *sql.Tx, entry PostgresStoreMapping, change EntityChange, keyValues map[core.CanonicalID]string) error {
	fields, err := s.fieldColumns(change.Data, change.Fields)
	if err != nil {
		return err
	}
	table, err := quotePostgresTable(entry.Mapping.Table)
	if err != nil {
		return err
	}
	versionColumn, hasVersion := persistence.ColumnMapping{}, false
	if entry.Mapping.VersionAttribute != "" {
		versionColumn, hasVersion = columnForAttribute(entry.Mapping, entry.Mapping.VersionAttribute)
		if !hasVersion {
			return &ConfigError{
				Code: "SAVE_PG_VERSION_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s declares version attribute %s, which its persistence mapping does not store",
					entry.Mapping.SemanticData, entry.Mapping.VersionAttribute),
			}
		}
		if change.ExpectedVersion == nil {
			return &SaveError{
				Code: "SAVE_PG_VERSION_REQUIRED",
				Message: fmt.Sprintf("%s update does not state the business version it read from column %s",
					change.Data, versionColumn.Column),
			}
		}
		for _, field := range fields {
			if field.mapped.Attribute != entry.Mapping.VersionAttribute {
				continue
			}
			return &SaveError{
				Code: "SAVE_PG_VERSION_CHANGE_FIELD",
				Message: fmt.Sprintf("%s update names its version column %s as a change field; the store advances the version, the caller states only the value it read",
					change.Data, versionColumn.Column),
			}
		}
		if _, named := change.ExpectedState[entry.Mapping.VersionAttribute]; named {
			return &SaveError{
				Code: "SAVE_PG_VERSION_AS_EXPECTED_STATE",
				Message: fmt.Sprintf("%s names version attribute %s in expected state; state it through the business version",
					change.Data, entry.Mapping.VersionAttribute),
			}
		}
		if change.ExpectedNullState[entry.Mapping.VersionAttribute] {
			return &SaveError{
				Code: "SAVE_PG_VERSION_AS_EXPECTED_STATE",
				Message: fmt.Sprintf("%s expects version attribute %s to be NULL; this store compares a stated required counter",
					change.Data, entry.Mapping.VersionAttribute),
			}
		}
	}
	assignments := make([]string, 0, len(fields)+1)
	args := make([]any, 0, len(fields)+len(keyValues)+1)
	// What the assignments write, for the comparison with the stored row.
	var names []string
	var columns []persistence.ColumnMapping
	var sent []any
	for _, field := range fields {
		switch {
		case field.change.Unchanged:
			continue
		case field.change.Delete:
			// The reference store models Delete as "the field is no longer
			// carried". A relational column cannot disappear, and dropping it
			// would be a schema change, so a delete of a column is refused
			// rather than silently treated as NULL or as "leave it".
			return &SaveError{
				Code: "SAVE_PG_DELETE_UNSUPPORTED",
				Message: fmt.Sprintf("%s update deletes column %s; a relational column cannot be removed per row",
					change.Data, field.mapped.Column),
			}
		case field.change.SetNull:
			if field.mapped.Nullability == persistence.Required {
				return &SaveError{
					Code: "SAVE_PG_NULL_ON_REQUIRED",
					Message: fmt.Sprintf("%s.%s is declared required but the update sets it to NULL",
						change.Data, field.mapped.Column),
				}
			}
			quoted, err := quotePostgresIdentifier(field.mapped.Column)
			if err != nil {
				return err
			}
			args = append(args, nil)
			assignments = append(assignments, fmt.Sprintf("%s = $%d", quoted, len(args)))
			names, columns, sent = append(names, quoted), append(columns, field.mapped), append(sent, nil)
		case field.change.Value != nil:
			if _, isKey := keyValues[field.mapped.Attribute]; isKey {
				return &SaveError{
					Code: "SAVE_PG_KEY_UPDATE_UNSUPPORTED",
					Message: fmt.Sprintf("%s update changes key column %s; changing a business key is a delete plus a create",
						change.Data, field.mapped.Column),
				}
			}
			bound, err := postgresValue(field.mapped, *field.change.Value)
			if err != nil {
				return err
			}
			quoted, err := quotePostgresIdentifier(field.mapped.Column)
			if err != nil {
				return err
			}
			args = append(args, bound)
			assignments = append(assignments, fmt.Sprintf("%s = $%d", quoted, len(args)))
			names, columns, sent = append(names, quoted), append(columns, field.mapped), append(sent, *field.change.Value)
		}
	}
	if len(assignments) == 0 {
		return &SaveError{
			Code:    "SAVE_PG_EMPTY_UPDATE",
			Message: fmt.Sprintf("%s update names no column to change", change.Data),
		}
	}
	if hasVersion {
		quotedVersion, err := quotePostgresIdentifier(versionColumn.Column)
		if err != nil {
			return err
		}
		// The next value is derived from the stored value inside the same
		// statement that compares the old one. A caller cannot supply 7 + 1 as
		// an ordinary field and make the version disagree with this write.
		assignments = append(assignments, quotedVersion+" = "+quotedVersion+" + 1")
	}
	// The key, the expected state and the version are one condition: the row as the
	// caller read it.
	where, whereArgs, guarded, err := s.readRowCondition(change, versionColumn, hasVersion, len(args)+1)
	if err != nil {
		return err
	}
	if hasVersion {
		// An update that changes nothing is not written, so the version stays and
		// nobody else's read becomes stale. The lock is the one the update would
		// take: the row the caller read stays as it is until this unit commits.
		held, err := s.rowHolds(ctx, tx, table, change, versionColumn, names, columns, sent)
		if err != nil {
			return err
		}
		if held {
			return s.requireSingleRow(ctx, tx, change, 1)
		}
	}
	args = append(args, whereArgs...)

	statement := "update " + table + " set " + strings.Join(assignments, ", ") + " where " + where
	result, err := tx.ExecContext(ctx, statement, args...)
	if err != nil {
		return classifyPostgresWriteError(err, change)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return &SaveError{Code: "SAVE_PG_ROWS_AFFECTED", Message: err.Error(), Cause: err}
	}
	return s.updateMatchedRow(ctx, tx, change, guarded, affected)
}

// readRowCondition is the condition that names the row as the caller read it: its
// key, the expected state and the version, with placeholders from first. guarded
// reports whether it carries more than the key.
func (s *PostgresStore) readRowCondition(change EntityChange, versionColumn persistence.ColumnMapping, hasVersion bool, first int) (string, []any, bool, error) {
	where, args, err := s.keyConditionFromKey(change.Data, change.Key, first)
	if err != nil {
		return "", nil, false, err
	}

	// The expected-state guard is part of the same WHERE clause, so the comparison
	// and the write are one statement inside one transaction. A caller that read
	// the row, then another writer changed it, gets zero affected rows: a business
	// conflict, not a silent overwrite. Doing the comparison in a second statement
	// would leave a window between the read and the write.
	guard, guardArgs, err := s.expectedStateCondition(change, first+len(args))
	if err != nil {
		return "", nil, false, err
	}
	if guard != "" {
		where += " and " + guard
		args = append(args, guardArgs...)
	}
	guarded := guard != ""
	if hasVersion {
		expected, err := postgresValue(versionColumn, *change.ExpectedVersion)
		if err != nil {
			return "", nil, false, &SaveError{
				Code:    "SAVE_PG_VERSION_TYPE",
				Message: fmt.Sprintf("%s version column %s cannot carry the value %q the caller read", change.Data, versionColumn.Column, *change.ExpectedVersion),
				Cause:   err,
			}
		}
		quotedVersion, err := quotePostgresIdentifier(versionColumn.Column)
		if err != nil {
			return "", nil, false, err
		}
		// Compare the exact stored counter and write the next one under the same
		// WHERE. A second writer that read the same old counter matches zero rows.
		where += fmt.Sprintf(" and %s = $%d", quotedVersion, first+len(args))
		args = append(args, expected)
		guarded = true
	}
	return where, args, guarded, nil
}

// rowHolds locks the row as the caller read it and reports whether it already
// stores every value of the update.
func (s *PostgresStore) rowHolds(ctx context.Context, tx *sql.Tx, table string, change EntityChange, versionColumn persistence.ColumnMapping, names []string, columns []persistence.ColumnMapping, sent []any) (bool, error) {
	where, args, _, err := s.readRowCondition(change, versionColumn, true, 1)
	if err != nil {
		return false, err
	}
	forms := make([]detaildigest.Column, len(columns))
	for i, column := range columns {
		forms[i] = detaildigest.Column{Attribute: string(column.Attribute), Storage: column.Storage, Precision: column.Precision, Scale: column.Scale}
	}
	held, err := detaildigest.RowHolds(ctx, tx, table+" where "+where+" for no key update", names, forms, sent, args...)
	if err != nil {
		return false, classifyPostgresWriteError(err, change)
	}
	return held, nil
}

// updateMatchedRow turns how many rows an update changed into the save result.
// Drivers report the count separately from the statement's success, so a driver
// that cannot answer is its own fault (SAVE_PG_ROWS_AFFECTED), and a statement
// that matched nothing is a missing row.
//
// guarded reports whether this update carried an expected-state or
// expected-version condition. With one, zero rows means either the row is gone
// or its stored value moved; both are the caller's stale state, and the answer
// names which one the store can prove by re-reading under the same transaction.
func (s *PostgresStore) updateMatchedRow(ctx context.Context, tx *sql.Tx, change EntityChange, guarded bool, affected int64) error {
	if affected == 0 {
		if guarded {
			return s.expectedStateConflict(ctx, tx, change)
		}
		return &SaveError{
			Code:    "SAVE_APPLY_FAILED",
			Cause:   &ReferenceFailure{Code: ReferenceRecordMissing, Message: fmt.Sprintf("%s %s is not stored", change.Data, KeyText(change.Key))},
			Message: fmt.Sprintf("update of %s %s matched no row", change.Data, KeyText(change.Key)),
		}
	}
	return s.requireSingleRow(ctx, tx, change, affected)
}

// requireSingleRow refuses a write by key when the key names more than one
// stored row. The caller named one record, so the stored rows do not keep the
// declared key unique. The error makes the unit's transaction roll back, so none
// of the rows stays changed. Sending the same request again cannot help until
// the stored rows are corrected.
//
// A stated precondition sits in the same WHERE as the key and can narrow two
// rows to one, so the affected count alone does not prove the key: with a
// precondition the rows are counted again by key alone, in the same transaction.
// This finds duplicates already stored; only a unique constraint stops a
// concurrent writer from adding one.
func (s *PostgresStore) requireSingleRow(ctx context.Context, tx *sql.Tx, change EntityChange, affected int64) error {
	matched := affected
	if affected == 1 && (len(change.ExpectedState) > 0 || len(change.ExpectedNullState) > 0 || change.ExpectedVersion != nil) {
		entry, err := s.mappingFor(change.Data)
		if err != nil {
			return err
		}
		table, err := quotePostgresTable(entry.Mapping.Table)
		if err != nil {
			return err
		}
		where, args, err := s.keyConditionFromKey(change.Data, change.Key, 1)
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "select count(*) from "+table+" where "+where, args...).Scan(&matched); err != nil {
			return &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: refusalOf(err)}
		}
		if change.Kind == ChangeKindDelete {
			// The deleted row is no longer counted.
			matched += affected
		}
	}
	if matched <= 1 {
		return nil
	}
	return &SaveError{
		Code:    "SAVE_PG_KEY_NOT_UNIQUE",
		Message: fmt.Sprintf("%s of %s %s matched %d rows; the declared key must name one stored row", change.Kind, change.Data, KeyText(change.Key), matched),
	}
}

// ExpectedStateConflict is the business refusal a guarded save returns when the
// stored value is not the one the caller read. It is a business rejection: the
// same request sent again answers the same way until the caller re-reads.
type ExpectedStateConflict struct {
	Data              core.CanonicalID
	Key               string
	Missing           bool
	Expected          map[core.CanonicalID]string
	ExpectedNullState map[core.CanonicalID]bool
	VersionAttribute  core.CanonicalID
	ExpectedVersion   *string
	Stored            map[string]*string
}

func (e *ExpectedStateConflict) Error() string {
	if e.Missing {
		return fmt.Sprintf("%s %s is no longer stored", e.Data, e.Key)
	}
	return fmt.Sprintf("%s %s changed since it was read", e.Data, e.Key)
}

// FailureCode returns the machine-readable failure code.
func (e *ExpectedStateConflict) FailureCode() string { return "SAVE_EXPECTED_STATE_CONFLICT" }

// FailureMessage returns the human-readable failure message.
func (e *ExpectedStateConflict) FailureMessage() string { return e.Error() }

// FailureCause returns nil: the conflict is the store's own answer.
func (e *ExpectedStateConflict) FailureCause() error { return nil }

// Kind classifies the conflict as a business rejection.
func (e *ExpectedStateConflict) Kind() failure.Kind { return failure.BusinessRejection }

// Retryable reports that the same request must not be resent unchanged.
func (e *ExpectedStateConflict) Retryable() failure.RetryPolicy { return failure.NotRetryable }

// HasEffectUnknown reports that nothing was written.
func (e *ExpectedStateConflict) HasEffectUnknown() bool { return false }

var _ failure.Failure = (*ExpectedStateConflict)(nil)

// expectedStateCondition builds "col = $n and ..." for the attributes the caller
// stated an expectation for. An empty expectation yields no condition, which is
// the honest cursor: the store does not invent a comparison the caller did not ask
// for, and the save's result therefore does not claim one happened.
func (s *PostgresStore) expectedStateCondition(change EntityChange, firstPlaceholder int) (string, []any, error) {
	if len(change.ExpectedState) == 0 && len(change.ExpectedNullState) == 0 {
		return "", nil, nil
	}
	entry, err := s.mappingFor(change.Data)
	if err != nil {
		return "", nil, err
	}
	attributes := make([]core.CanonicalID, 0, len(change.ExpectedState)+len(change.ExpectedNullState))
	for attribute := range change.ExpectedState {
		attributes = append(attributes, attribute)
	}
	for attribute, null := range change.ExpectedNullState {
		if !null {
			continue
		}
		attributes = append(attributes, attribute)
	}
	sort.Slice(attributes, func(i, j int) bool { return attributes[i] < attributes[j] })

	parts := make([]string, 0, len(attributes))
	args := make([]any, 0, len(attributes))
	seen := map[core.CanonicalID]bool{}
	for _, attribute := range attributes {
		if seen[attribute] {
			return "", nil, &SaveError{
				Code:    "SAVE_PG_EXPECTED_STATE_AMBIGUOUS",
				Message: fmt.Sprintf("%s expects %s to be both a value and NULL", change.Data, attribute),
			}
		}
		seen[attribute] = true
		mapped, ok := columnForExpectedAttribute(entry.Mapping, attribute)
		if !ok {
			return "", nil, &SaveError{
				Code: "SAVE_PG_UNKNOWN_FIELD",
				Message: fmt.Sprintf("%s states an expected value for %s, which its mapping does not store as one unambiguous column",
					change.Data, attribute),
			}
		}
		quoted, err := quotePostgresIdentifier(mapped.Column)
		if err != nil {
			return "", nil, err
		}
		if change.ExpectedNullState[attribute] {
			parts = append(parts, quoted+" is null")
			continue
		}
		bound, err := postgresValue(mapped, change.ExpectedState[attribute])
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, fmt.Sprintf("%s = $%d", quoted, firstPlaceholder+len(args)))
		args = append(args, bound)
	}
	return strings.Join(parts, " and "), args, nil
}

// expectedStateConflict tells "the row is gone" from "the row changed" by
// re-reading under the same transaction, so the caller learns which stale fact it
// holds. A read failure is reported as a read failure rather than guessed.
func (s *PostgresStore) expectedStateConflict(ctx context.Context, tx *sql.Tx, change EntityChange) error {
	snapshot, err := s.readSnapshot([]EntityKey{{Data: change.Data, Key: change.Key}}, func(query string, args []any) rowScanner {
		rows, err := tx.Query(query, args...)
		return storedRow{rows: rows, err: err}
	})
	if err != nil {
		return err
	}
	row, stored := snapshot[EntityKey{Data: change.Data, Key: change.Key}]
	conflict := &ExpectedStateConflict{
		Data:              change.Data,
		Key:               KeyText(change.Key),
		Expected:          change.ExpectedState,
		ExpectedNullState: change.ExpectedNullState,
		ExpectedVersion:   change.ExpectedVersion,
		Stored:            map[string]*string{},
	}
	if entry, err := s.mappingFor(change.Data); err == nil && entry.Mapping.VersionAttribute != "" {
		conflict.VersionAttribute = entry.Mapping.VersionAttribute
	}
	if !stored {
		conflict.Missing = true
	}
	for attribute, value := range row {
		conflict.Stored[attribute] = value
	}
	return conflict
}

// CandidateKeyConflict refuses a create whose fully-named candidate key already
// appears on a stored row.
//
// The reference executor refuses this. A route that skipped it would accept a
// different set of business changes for the same accepted Application, which
// the parity principle forbids
// (plan/design/CROSS_ROUTE_FUNCTIONAL_PARITY_AND_TEST_DERIVATION.md §1).
//
// A semantic candidate key is not a physical unique constraint: `desired-schema`
// derives constraints only from the persistence Mapping, so the declared
// candidate key never reaches the database. The check therefore reads the table
// itself. A candidate key that is not fully named says nothing about uniqueness
// and is skipped.
func (s *PostgresStore) CandidateKeyConflict(data core.CanonicalID, values map[core.CanonicalID]*string, candidates [][]core.CanonicalID) error {
	if len(candidates) == 0 || s.db == nil {
		return nil
	}
	entry, err := s.mappingFor(data)
	if err != nil {
		return nil // a mapping that does not exist is reported by the save itself
	}
	table, err := quotePostgresTable(entry.Mapping.Table)
	if err != nil {
		return err
	}
	for _, candidate := range candidates {
		// The physical primary key is enforced by the database, which reports it
		// as RECORD_EXISTS. Every other candidate key is read here; a create has
		// no row of its own to exclude, even when that key is its identity.
		if len(candidate) == 0 || sameAttributeSet(candidate, entry.Mapping.PrimaryKey) {
			continue
		}
		conditions := make([]string, 0, len(candidate))
		args := make([]any, 0, len(candidate))
		complete := true
		for _, attribute := range candidate {
			value, named := values[attribute]
			if !named || value == nil {
				complete = false
				break
			}
			column, found := columnForAttribute(entry.Mapping, attribute)
			if !found {
				complete = false
				break
			}
			quoted, err := quotePostgresIdentifier(column.Column)
			if err != nil {
				return err
			}
			args = append(args, *value)
			conditions = append(conditions, fmt.Sprintf("%s = $%d", quoted, len(args)))
		}
		if !complete {
			continue
		}
		query := "select 1 from " + table + " where " + strings.Join(conditions, " and ") + " limit 1"
		var probe int
		err = s.db.QueryRow(query, args...).Scan(&probe)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: refusalOf(err)}
		}
		return &SaveError{
			Code: "SAVE_APPLY_FAILED",
			Cause: &ReferenceFailure{
				Code:    ReferenceCandidateKeyDuplicated,
				Message: fmt.Sprintf("%s candidate key is already stored", data),
			},
			Message: fmt.Sprintf("%s candidate key is already stored", data),
		}
	}
	return nil
}

func (s *PostgresStore) deleteChange(ctx context.Context, tx *sql.Tx, entry PostgresStoreMapping, change EntityChange) error {
	table, err := quotePostgresTable(entry.Mapping.Table)
	if err != nil {
		return err
	}
	where, args, err := s.keyConditionFromKey(change.Data, change.Key, 1)
	if err != nil {
		return err
	}
	// The preconditions the caller stated go into the same WHERE as the key, as
	// they do for an update, so no other writer fits between the comparison and
	// the delete. Only a mapping without a version column accepts the key alone.
	guard, guardArgs, err := s.deletePrecondition(entry, change, len(args)+1)
	if err != nil {
		return err
	}
	if guard != "" {
		where += " and " + guard
		args = append(args, guardArgs...)
	}
	result, err := tx.ExecContext(ctx, "delete from "+table+" where "+where, args...)
	if err != nil {
		return classifyPostgresWriteError(err, change)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return &SaveError{Code: "SAVE_PG_ROWS_AFFECTED", Message: err.Error(), Cause: err}
	}
	if affected == 0 {
		if guard != "" {
			return s.expectedStateConflict(ctx, tx, change)
		}
		return &SaveError{
			Code:    "SAVE_APPLY_FAILED",
			Cause:   &ReferenceFailure{Code: ReferenceRecordMissing, Message: fmt.Sprintf("%s %s is not stored", change.Data, KeyText(change.Key))},
			Message: fmt.Sprintf("delete of %s %s matched no row", change.Data, KeyText(change.Key)),
		}
	}
	return s.requireSingleRow(ctx, tx, change, affected)
}

// deletePrecondition builds the condition for the state and the business version
// the caller read before this delete. A stated precondition that cannot be
// compared is refused: dropping it would delete a row the caller did not mean.
// A mapping that declares a version column requires the version, as for an update.
func (s *PostgresStore) deletePrecondition(entry PostgresStoreMapping, change EntityChange, firstPlaceholder int) (string, []any, error) {
	version := entry.Mapping.VersionAttribute
	_, versionAsState := change.ExpectedState[version]
	if version != "" && (versionAsState || change.ExpectedNullState[version]) {
		return "", nil, &SaveError{
			Code: "SAVE_PG_VERSION_AS_EXPECTED_STATE",
			Message: fmt.Sprintf("%s names version attribute %s in expected state; state it through the business version",
				change.Data, version),
		}
	}
	if version != "" && change.ExpectedVersion == nil {
		return "", nil, &SaveError{
			Code:    "SAVE_PG_VERSION_REQUIRED",
			Message: fmt.Sprintf("%s delete does not state the business version it read from %s", change.Data, version),
		}
	}
	condition, args, err := s.expectedStateCondition(change, firstPlaceholder)
	if err != nil || change.ExpectedVersion == nil {
		return condition, args, err
	}
	column, mapped := columnForAttribute(entry.Mapping, version)
	if !mapped {
		return "", nil, &SaveError{
			Code:    "SAVE_PG_VERSION_NOT_DECLARED",
			Message: fmt.Sprintf("%s delete states a business version, but its mapping stores no version column to compare", change.Data),
		}
	}
	expected, err := postgresValue(column, *change.ExpectedVersion)
	if err != nil {
		return "", nil, &SaveError{
			Code:    "SAVE_PG_VERSION_TYPE",
			Message: fmt.Sprintf("%s version column %s cannot carry the value %q the caller read", change.Data, column.Column, *change.ExpectedVersion),
			Cause:   err,
		}
	}
	quoted, err := quotePostgresIdentifier(column.Column)
	if err != nil {
		return "", nil, err
	}
	if condition != "" {
		condition += " and "
	}
	condition += fmt.Sprintf("%s = $%d", quoted, firstPlaceholder+len(args))
	return condition, append(args, expected), nil
}

func (s *PostgresStore) keyConditionFromKey(data core.CanonicalID, key string, firstPlaceholder int) (string, []any, error) {
	columns, err := s.keyColumns(data)
	if err != nil {
		return "", nil, err
	}
	values, err := parseKeyString(data, key, columns)
	if err != nil {
		return "", nil, err
	}
	return keyCondition(columns, values, firstPlaceholder)
}

// classifyPostgresWriteError turns a database refusal into the failure contract.
// A unique violation says the record exists; any other integrity constraint
// refuses the change for the stored state, and so does a value the column cannot
// hold. These are business refusals. Everything else (a lock, the connection) is
// a technical failure.
//
// The unique violation is recognised by its SQLSTATE (23505), not by the wording
// of the message. The server localises the message, so matching an English
// phrase classified a Japanese-language server's duplicate-key refusal as a
// technical failure: measured on PostgreSQL 17 with lc_messages=ja_JP.utf8,
// a duplicate key returned SAVE_PG_WRITE_FAILED instead of RECORD_EXISTS. The
// message text is still accepted as a fallback for drivers that surface no
// SQLSTATE.
func classifyPostgresWriteError(err error, change EntityChange) error {
	if isPostgresUniqueViolation(err) {
		return &SaveError{
			Code: "SAVE_APPLY_FAILED",
			// The driver's error stays in the chain: it names the constraint.
			Cause:   fmt.Errorf("%w: %w", &ReferenceFailure{Code: ReferenceRecordExists, Message: fmt.Sprintf("%s %s already exists", change.Data, KeyText(change.Key))}, err),
			Message: err.Error(),
		}
	}
	return classifyPostgresRefusal(err)
}

func classifyPostgresRefusal(err error) error {
	return &SaveError{Code: "SAVE_PG_WRITE_FAILED", Message: err.Error(), Cause: refusalOf(err)}
}

// refusalOf returns the refusal PostgreSQL's code states, or err itself when it
// states none. Another integrity constraint (class 23: a restricted delete, a
// missing parent, a check) refuses for the stored state, and a value the column
// cannot hold refuses for the request. Neither is a fault.
//
// A code the table does not name is read from the message, which may answer
// "unknown"; the statement failed, so that stays a failure.
func refusalOf(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		refused, _ := failure.AsFailure(sqlgenpostgres.FailureOf(err))
		if refused.Kind() == failure.BusinessRejection && (strings.HasPrefix(pgErr.Code, "23") || strings.HasPrefix(refused.FailureCode(), "POSTGRES_VALUE_")) {
			return refused
		}
	}
	return err
}

// IsConcurrentAbort reports whether PostgreSQL ended the transaction because of
// another one that ran at the same time: a serialization failure or a deadlock.
// A lock that was not free in time (55P03) is not one: nothing says the row
// changed.
func IsConcurrentAbort(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01")
}

// isPostgresUniqueViolation reports whether err is SQLSTATE 23505.
//
// A message fallback keeps the previous behaviour for errors that carry no
// SQLSTATE, so a caller does not lose the classification when the driver wraps
// the error without the code.
func isPostgresUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") ||
		strings.Contains(message, "duplicate key") ||
		strings.Contains(message, "重複したキー値") ||
		strings.Contains(message, "一意性制約")
}

// sameAttributeSet compares keys as sets: a key's attribute order is not part of
// what it identifies.
func sameAttributeSet(a, b []core.CanonicalID) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
