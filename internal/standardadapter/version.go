package standardadapter

import (
	"context"
	"database/sql"
	"fmt"
	"math"

	"tei/internal/database/persistence"
	"tei/internal/operations"
)

// firstVersion is the version of a row this package inserts, the same start the
// save unit uses.
const firstVersion = int64(1)

// versionColumnOf names the column of the version a mapping declares, or "" when
// it declares none. A declared version is owned by the writer
// (persistence.Mapping.VersionAttribute), and only a required int64 outside the
// key can be compared and advanced; the save unit accepts the same shape.
func versionColumnOf(mapping persistence.Mapping) (string, error) {
	if mapping.VersionAttribute == "" {
		return "", nil
	}
	column, ok := columnMappingForAttribute(mapping, mapping.VersionAttribute)
	if !ok {
		return "", fmt.Errorf("mapping %s declares version %s, which it does not store", mapping.ID, mapping.VersionAttribute)
	}
	if column.Storage != persistence.StorageInt64 || column.Nullability != persistence.Required || isPrimaryKey(mapping, column.Attribute) {
		return "", fmt.Errorf("mapping %s declares version %s, which is not a required int64 column outside the primary key", mapping.ID, mapping.VersionAttribute)
	}
	return column.Column, nil
}

// refuseUncomparedVersion refuses a stated version for a mapping that declares
// none: a version that nobody compares would look like a guard.
func refuseUncomparedVersion(mapping persistence.Mapping, values map[string]any) error {
	const name = operations.DeclaredUpdateExpectedVersionField
	if mapping.VersionAttribute != "" || values[name] == nil {
		return nil
	}
	return fmt.Errorf("update of %s states %s, but mapping %s declares no version to compare",
		mapping.SemanticData, name, mapping.ID)
}

func versionAsValueError(mapping persistence.Mapping) error {
	return fmt.Errorf("the input names %s, the version of %s, as a value to write; the adapter sets it",
		mapping.VersionAttribute, mapping.SemanticData)
}

// statedVersion reads the version the caller read before the update, under the
// name the operation contract publishes. Without it a stale caller could not be
// told from a current one, so the save is refused before it runs.
func statedVersion(mapping persistence.Mapping, values map[string]any) (int64, error) {
	const name = operations.DeclaredUpdateExpectedVersionField
	raw, ok := values[name]
	if !ok || raw == nil {
		return 0, fmt.Errorf("update of %s does not state %s; its mapping declares version %s",
			mapping.SemanticData, name, mapping.VersionAttribute)
	}
	column, _ := columnMappingForAttribute(mapping, mapping.VersionAttribute)
	bound, err := bindDeclaredValue(column, raw)
	if err != nil {
		return 0, fmt.Errorf("update of %s: %s: %w", mapping.SemanticData, name, err)
	}
	read := bound.(int64) // versionColumnOf admitted only int64
	if read == math.MaxInt64 {
		return 0, fmt.Errorf("update of %s: %s %d has no next version", mapping.SemanticData, name, read)
	}
	return read, nil
}

// storedParentVersion reads the version of the parent row the caller has already
// locked in this transaction.
func (c *CollectionAdapter) storedParentVersion(ctx context.Context, tx *sql.Tx, parent persistence.Mapping, version string, parentKey any) (int64, error) {
	key, _ := columnForAttribute(parent, parent.PrimaryKey[0]) // lockParentRow checked it
	placeholder, err := placeholderAt(c.Dialect, 1)
	if err != nil {
		return 0, err
	}
	var stored int64
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE %s = %s`, version, parent.Table, key, placeholder), parentKey).Scan(&stored); err != nil {
		return 0, fmt.Errorf("read the version of the parent row: %w", err)
	}
	return stored, nil
}

// advanceParentVersion adds one to the version of the parent row the caller has
// already locked in this transaction.
func (c *CollectionAdapter) advanceParentVersion(ctx context.Context, tx *sql.Tx, parent persistence.Mapping, version string, parentKey any) error {
	key, _ := columnForAttribute(parent, parent.PrimaryKey[0]) // lockParentRow checked it
	placeholder, err := placeholderAt(c.Dialect, 1)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx,
		fmt.Sprintf(`UPDATE %s SET %s = %s + 1 WHERE %s = %s`, parent.Table, version, version, key, placeholder), parentKey)
	if err != nil {
		return fmt.Errorf("advance the version of the parent row: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		return fmt.Errorf("advance the version of the parent row: %d rows changed, want 1 (%v)", affected, err)
	}
	return nil
}
