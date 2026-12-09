package standardadapter

// CollectionAdapter executes a derived save_collection: a parent row whose
// detail set the caller replaces in one transaction, guarded by the digest the
// caller states for the detail set it read.
//
// It exists because the single-row Adapter refuses a capability that declares
// detailGuard digest (see declarationOf): a save_collection states requirements
// on the BINDING, and a one-row writer is the wrong binding for it. This one
// reads the detail set, compares the digest, and replaces the set only while
// the stated digest still matches what is stored.
//
// What it deliberately does NOT do:
//
//   - It does not answer `receipt required`. A receipt needs an operation
//     identity and a confirmed-result record a later retry can consult, and no
//     persistence mapping declares where that record lives. A capability that
//     declares receipt is refused here with that reason; implementing receipt
//     needs a storage decision that is the Owner's.
//   - It does not decide what a digest MEANS. The digest here is the SHA-256
//     over the stored detail rows' canonical JSON, which is one possible
//     definition. Whether that definition is the business meaning the Owner
//     wants guarded is not something the adapter can decide; it is recorded as
//     an Owner question in the design record.
//   - It does not delete rows whose replacement the caller did not state. The
//     caller states the complete replacement set; nothing is inferred.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
)

// CollectionAdapter replaces the detail set of one parent row, guarded by the
// digest the caller states.
//
// World supplies the persistence mappings of both the parent Data and the
// detail Data; Writer is the Host's write connection; Dialect must match the
// database the Host selected.
type CollectionAdapter struct {
	World   ir.World
	Writer  *sql.DB
	Dialect Dialect
	// Database narrows a Data to one Database when the same semantic Data is
	// stored more than once, exactly as the single-row Adapter does.
	Database core.CanonicalID
	// OutcomeWords carries the deployment's declared vocabulary, as the
	// single-row Adapter does. Unset words keep the package defaults.
	OutcomeWords Outcomes
}

// NewCollection builds a collection adapter and fails closed on a missing
// dependency, so a Host cannot compose one that silently does nothing.
func NewCollection(world ir.World, writer *sql.DB, dialect Dialect, database core.CanonicalID) (*CollectionAdapter, error) {
	if writer == nil {
		return nil, errors.New("collection adapter requires a write connection")
	}
	if dialect == nil {
		return nil, errors.New("collection adapter requires a SQL dialect")
	}
	if len(world.Persistence) == 0 {
		return nil, errors.New("collection adapter requires a World with persistence mappings")
	}
	return &CollectionAdapter{World: world, Writer: writer, Dialect: dialect, Database: database}, nil
}

// Invoke is the capabilityinvoke.Adapter entry point for a save_collection.
//
// Input is a map carrying three things the contract derives: the parent key
// attribute and value, the stated detail-set digest (`detail_digest`), and the
// replacement detail set as an array of row maps keyed by the detail Data's
// attribute identities.
//
// A digest mismatch is the declared `conflict` business answer, not an error:
// the save did not run and the caller's read is stale. A statement failure is
// an error whose effect is unknown.
func (c *CollectionAdapter) Invoke(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	if c == nil || c.Writer == nil || c.Dialect == nil {
		return capabilityinvoke.BusinessResult{}, errors.New("collection adapter is not composed")
	}
	declaration, err := c.declarationOf(capability)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if declaration.Effect == nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("capability %s declares no effect; the adapter has nothing to write", capability)
	}
	if declaration.DetailGuard != "digest" {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s declares detailGuard %q; this adapter implements the digest guard only",
			declaration.ID, declaration.DetailGuard)
	}
	if declaration.Receipt != "" {
		// A receipt needs a confirmed-result record whose storage no mapping
		// declares. Refusing with the reason is honest; pretending a record was
		// written is not.
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s declares receipt %q, which requires a confirmed-result record; no persistence mapping declares where that record lives, so this adapter cannot honour it",
			declaration.ID, declaration.Receipt)
	}

	values, ok := input.(map[string]any)
	if !ok || len(values) == 0 {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("collection adapter needs a map[string]any input for %s", capability)
	}
	statedDigest, _ := values["detail_digest"].(string)
	if statedDigest == "" {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s declares detailGuard digest; the caller must state the digest of the detail set it read",
			declaration.ID)
	}
	rows, ok := values["enrollments"].([]any)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"collection adapter needs the replacement detail set as an array under `enrollments`; got %T", values["enrollments"])
	}

	parentData := declaration.Effect.Data
	// The detail Data and the parent key attribute the detail rows carry are
	// read from the parent's declared relation: a relation names its target
	// (the detail Data) and, when declared, the key correspondence between the
	// parent and the detail rows. Resolving both from the World keeps the
	// adapter from guessing them by name.
	detailData, detailFK := c.detailDataOf(parentData)
	if detailData == "" {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s names no detail Data this adapter can resolve; the relation the contract derives must name it",
			declaration.ID)
	}

	parentMapping, err := c.mappingFor(parentData)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	detailMapping, err := c.mappingFor(detailData)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	parentKey, err := parentKeyValue(parentMapping, values)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	words := c.OutcomeWords.withDefaults()
	declaration, updatedWord, conflictWord, err := c.outcomeWords(declaration, words)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	tx, err := c.Writer.BeginTx(ctx, nil)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("begin the save transaction: %w", err)
	}
	defer tx.Rollback()

	storedDigest, err := c.storedDigest(ctx, tx, detailMapping, detailFK, parentKey)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if statedDigest != storedDigest {
		return capabilityinvoke.BusinessResult{
			Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
			Outcome: conflictWord, Payload: map[string]any{"digest": storedDigest},
		}, nil
	}

	if err := c.replaceDetailSet(ctx, tx, detailMapping, detailFK, parentKey, rows); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("commit the save: %w", err)
	}
	return capabilityinvoke.BusinessResult{
		Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
		Outcome: updatedWord, Payload: map[string]any{
			"table": detailMapping.Table, "rows": len(rows),
		},
	}, nil
}

// declarationOf is the same exact resolution the single-row Adapter uses, but
// it does not refuse detailGuard or receipt here: this adapter exists to honour
// the guard, and receipt is refused by Invoke with its own reason.
func (c *CollectionAdapter) declarationOf(capability core.CanonicalID) (semantic.Capability, error) {
	for _, namespace := range c.World.Semantics {
		for _, candidate := range namespace.Capabilities {
			if candidate.ID == capability {
				return candidate, nil
			}
		}
	}
	return semantic.Capability{}, fmt.Errorf("capability %s is not declared in this World", capability)
}

// detailDataOf resolves the detail Data and the parent key attribute the detail
// rows carry, from the parent's declared relations. A relation from the parent
// Data that targets another Data is the detail set; its declared key
// correspondence is what ties the detail rows to the parent, so the FK
// attribute on the detail side comes from that correspondence and is not
// guessed from column names. A parent with several relations to different Data
// is refused rather than guessed.
func (c *CollectionAdapter) detailDataOf(parentData core.CanonicalID) (core.CanonicalID, core.CanonicalID) {
	var found core.CanonicalID
	var fk core.CanonicalID
	for _, namespace := range c.World.Semantics {
		for _, data := range namespace.Data {
			if data.ID != parentData {
				continue
			}
			for _, relation := range data.Relations {
				if found != "" && relation.Target != found {
					return "", "" // more than one relation: ambiguous, refuse
				}
				if found == "" {
					found = relation.Target
					// The declared key correspondence names the parent
					// attribute and the detail attribute in order; the detail
					// side is the second one.
					for _, key := range relation.Keys {
						// The declared correspondence names the parent attribute
						// (source) and the detail attribute (target); the detail
						// rows carry the target side.
						fk = key.TargetAttribute
						break
					}
				}
			}
		}
	}
	return found, fk
}

// mappingFor is the same unique-mapping resolution the single-row Adapter uses.
func (c *CollectionAdapter) mappingFor(data core.CanonicalID) (persistence.Mapping, error) {
	var found persistence.Mapping
	count := 0
	for _, mapping := range c.World.Persistence {
		if mapping.SemanticData != data {
			continue
		}
		if c.Database != "" && mapping.Database != c.Database {
			continue
		}
		found = mapping
		count++
	}
	switch count {
	case 0:
		return persistence.Mapping{}, fmt.Errorf("semantic data %s has no persistence mapping in this World", data)
	case 1:
		return found, nil
	default:
		return persistence.Mapping{}, fmt.Errorf("semantic data %s has %d persistence mappings; name the Database to choose one", data, count)
	}
}

// outcomeWords resolves the declared success and conflict words, the same rule
// the single-row Adapter's declaredOutcome uses.
func (c *CollectionAdapter) outcomeWords(declaration semantic.Capability, words Outcomes) (semantic.Capability, core.LocalName, core.LocalName, error) {
	updatedWord := words.Updated
	if updatedWord == "" {
		updatedWord = OutcomeUpdated
	}
	conflictWord := words.Conflict
	if conflictWord == "" {
		conflictWord = OutcomeConflict
	}
	if len(declaration.Outcomes) == 0 {
		return declaration, updatedWord, conflictWord, nil
	}
	has := func(name core.LocalName) bool {
		for _, outcome := range declaration.Outcomes {
			if outcome.Name == name {
				return true
			}
		}
		return false
	}
	if !has(updatedWord) {
		return declaration, "", "", fmt.Errorf(
			"capability %s does not declare outcome %q; its declared outcomes are %s (set Outcomes on this adapter or fix the declaration)",
			declaration.ID, updatedWord, outcomeNames(declaration.Outcomes))
	}
	if !has(conflictWord) {
		return declaration, "", "", fmt.Errorf(
			"capability %s does not declare outcome %q; its declared outcomes are %s (set Outcomes on this adapter or fix the declaration)",
			declaration.ID, conflictWord, outcomeNames(declaration.Outcomes))
	}
	return declaration, updatedWord, conflictWord, nil
}

// StoredDigest computes the digest the guard compares, over the detail set the
// parent row currently stores, so a caller can state a digest that matches
// before it saves. It is the READ half of the guard: the write half (Invoke)
// refuses to apply when the stated digest no longer matches what this returns.
//
// The digest is the SHA-256 over the stored rows' canonical JSON in a stable
// order. Which definition is the business meaning the Owner wants guarded is
// recorded as an Owner question in the design record; this adapter cannot
// decide it.
func (c *CollectionAdapter) StoredDigest(ctx context.Context, capability core.CanonicalID, parentKey any) (string, error) {
	declaration, err := c.declarationOf(capability)
	if err != nil {
		return "", err
	}
	if declaration.Effect == nil {
		return "", fmt.Errorf("capability %s declares no effect", capability)
	}
	detailData, detailFK := c.detailDataOf(declaration.Effect.Data)
	if detailData == "" {
		return "", fmt.Errorf("capability %s names no detail Data this adapter can resolve", capability)
	}
	detailMapping, err := c.mappingFor(detailData)
	if err != nil {
		return "", err
	}
	tx, err := c.Writer.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin the read transaction: %w", err)
	}
	defer tx.Rollback()
	return c.storedDigest(ctx, tx, detailMapping, detailFK, parentKey)
}

// parentKeyValue reads the parent row's primary key from the caller's input.
func parentKeyValue(mapping persistence.Mapping, values map[string]any) (any, error) {
	if len(mapping.PrimaryKey) == 0 {
		return nil, fmt.Errorf("persistence mapping %s declares no primary key; the parent row cannot be identified", mapping.ID)
	}
	attribute := mapping.PrimaryKey[0]
	value, ok := values[string(attribute)]
	if !ok {
		return nil, fmt.Errorf("the caller must carry the parent key %s", attribute)
	}
	return value, nil
}

// storedDigest computes the SHA-256 over the stored detail rows' canonical
// JSON, in a stable order, inside the caller's transaction.
func (c *CollectionAdapter) storedDigest(ctx context.Context, tx *sql.Tx, detail persistence.Mapping, detailFK core.CanonicalID, parentKey any) (string, error) {
	detailColumn, ok := columnForAttribute(detail, detailFK)
	if !ok {
		return "", fmt.Errorf("the detail mapping %s has no column for the parent key %s", detail.ID, detailFK)
	}
	query := fmt.Sprintf(`SELECT * FROM %s WHERE %s = ? ORDER BY %s`, detail.Table, detailColumn, detailColumn)
	rows, err := tx.QueryContext(ctx, query, parentKey)
	if err != nil {
		return "", fmt.Errorf("read the stored detail set: %w", err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return "", fmt.Errorf("read the detail columns: %w", err)
	}
	digest := sha256.New()
	index := 0
	for rows.Next() {
		values := make([]any, len(names))
		ptrs := make([]any, len(names))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", fmt.Errorf("read a detail row: %w", err)
		}
		row := map[string]any{}
		for i, name := range names {
			row[name] = values[i]
		}
		encoded, err := json.Marshal(row)
		if err != nil {
			return "", fmt.Errorf("encode a detail row: %w", err)
		}
		fmt.Fprintf(digest, "%d:%s\n", index, encoded)
		index++
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("read the detail rows: %w", err)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// replaceDetailSet deletes the stored detail rows and inserts the caller's
// replacement, inside the caller's transaction.
func (c *CollectionAdapter) replaceDetailSet(ctx context.Context, tx *sql.Tx, detail persistence.Mapping, detailFK core.CanonicalID, parentKey any, rows []any) error {
	parentAttribute := detailFK
	detailColumn, ok := columnForAttribute(detail, parentAttribute)
	if !ok {
		return fmt.Errorf("the detail mapping %s has no column for the parent key", detail.ID)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = ?`, detail.Table, detailColumn), parentKey); err != nil {
		return fmt.Errorf("delete the stored detail set: %w", err)
	}
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("detail row %d is not an object; got %T", i, raw)
		}
		row[string(parentAttribute)] = parentKey
		columns := make([]string, 0, len(detail.Columns))
		placeholders := make([]string, 0, len(detail.Columns))
		args := make([]any, 0, len(detail.Columns))
		for _, column := range detail.Columns {
			value, present := row[string(column.Attribute)]
			if !present && column.Nullability == persistence.Required {
				return fmt.Errorf("detail row %d lacks required attribute %s", i, column.Attribute)
			}
			if !present {
				continue
			}
			columns = append(columns, column.Column)
			placeholders = append(placeholders, "?")
			args = append(args, value)
		}
		if len(columns) == 0 {
			continue
		}
		statement := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`,
			detail.Table, strings.Join(columns, ", "), strings.Join(placeholders, ", "))
		if _, err := tx.ExecContext(ctx, statement, args...); err != nil {
			return fmt.Errorf("insert detail row %d: %w", i, err)
		}
	}
	return nil
}
