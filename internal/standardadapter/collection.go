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
	"strconv"
	"strings"
	"tei/internal/database/sqlgen"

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
	parentData := declaration.Effect.Data
	// The detail Data, the FK attribute, and the relation ID that names the
	// detail-set input are resolved fail-closed from declarations. The input
	// map's keys (what the caller actually sent) may disambiguate when the
	// parent declares several many relations to the same detail Data; the
	// contract names the detail-set field by the relation ID.
	inputKeys := make(map[string]bool, len(values))
	for name := range values {
		inputKeys[name] = true
	}
	detailData, detailFK, detailRelation, err := c.resolveDetail(parentData, declaration, inputKeys)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	// The replacement set arrives under the key the contract names: the
	// detail-set field's attribute identity IS the relation the contract
	// derives the field from (school.course.enrollments). The digest arrives
	// under the name the contract derives from the guard (detail_digest), the
	// same literal both sides state.
	set, ok := values[string(detailRelation)].([]any)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"collection adapter needs the replacement detail set as an array under %q; got %T", detailRelation, values[string(detailRelation)])
	}
	rows := set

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
	if err := validateDetailRows(detailMapping, detailFK, parentKey, rows); err != nil {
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

	// Serialize the digest compare and replacement on the parent row. Without
	// this, two writers stating the same digest can both read the same old set
	// under READ COMMITTED and both answer saved, because the DELETE/INSERT
	// only locks the detail rows after the comparison (#8362). The lock is
	// provider-specific: a dialect that can lock the row supplies the statement;
	// one that cannot is named in the type assertion rather than assumed.
	if err := c.lockParentRow(ctx, tx, parentMapping, parentKey); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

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

// resolveDetail resolves, fail-closed, the detail Data, the detail-side FK
// attribute, and the relation ID that names the detail set. Every step reads a
// declaration; a step that cannot be established is an error, never a guess.
//
//  1. The detail Data is what the capability's input carries: a save_collection
//     states `input enrollment school.enrollment`, and that input's type is the
//     Data whose rows the caller replaces. A candidate input type counts only
//     when the parent declares a `many` relation to it, so unrelated scalar
//     inputs do not become candidates. Exactly one candidate must survive.
//  2. The detail relation is a `many` relation from the parent Data to that
//     detail Data. Several such relations are ambiguous; Invoke may
//     disambiguate through the input map (the contract names the detail-set
//     field by the relation ID), StoredDigest has no input map and refuses.
//  3. The FK attribute the detail rows store comes from a declared key
//     correspondence: the detail relation's own keys (source = the parent's
//     primary key attribute, target = the detail attribute), or, when the
//     relation keeps its parent key relation-owned, the inverse relation on
//     the detail Data (target = the parent's primary key attribute, source =
//     the detail attribute) - the shape the reference fixture declares. A
//     correspondence whose parent side is not the parent's primary key is
//     refused. Composite keys are refused rather than partially supported.
//  4. No declared correspondence anywhere is an error: a name coincidence
//     between the parent's key attribute and a detail column is not a
//     declaration and is not accepted.
func (c *CollectionAdapter) resolveDetail(parentData core.CanonicalID, declaration semantic.Capability, inputKeys map[string]bool) (detailData, detailFK, relationID core.CanonicalID, err error) {
	// Step 1: the detail Data from the capability's inputs.
	var candidates []core.CanonicalID
	for _, parameter := range declaration.Inputs {
		if parameter.Type == "" || parameter.Type == core.CanonicalID(parentData) {
			continue
		}
		if c.hasManyRelation(parentData, parameter.Type) {
			candidates = append(candidates, parameter.Type)
		}
	}
	switch len(candidates) {
	case 1:
		detailData = candidates[0]
	case 0:
		return "", "", "", fmt.Errorf(
			"capability %s declares no input whose type the parent %s carries as a many relation; the detail set cannot be identified from declarations",
			declaration.ID, parentData)
	default:
		return "", "", "", fmt.Errorf(
			"capability %s declares %d inputs the parent %s carries as a many relation (%s); the detail set is ambiguous",
			declaration.ID, len(candidates), parentData, joinIDs(candidates))
	}

	// Step 2: the detail relation, `many` from the parent to the detail Data.
	var relations []semantic.Relation
	for _, namespace := range c.World.Semantics {
		for _, data := range namespace.Data {
			if data.ID != parentData {
				continue
			}
			for _, relation := range data.Relations {
				if relation.Target == detailData && relation.Cardinality == semantic.CardinalityMany {
					relations = append(relations, relation)
				}
			}
		}
	}
	switch len(relations) {
	case 1:
		relationID = relations[0].ID
	case 0:
		return "", "", "", fmt.Errorf(
			"the parent %s declares no many relation to the detail Data %s; the detail set has no declared relation",
			parentData, detailData)
	default:
		if inputKeys == nil {
			return "", "", "", fmt.Errorf(
				"the parent %s declares %d many relations to the detail Data %s; the detail set is ambiguous without an input that names one",
				parentData, len(relations), detailData)
		}
		var named []semantic.Relation
		for _, relation := range relations {
			if inputKeys[string(relation.ID)] {
				named = append(named, relation)
			}
		}
		if len(named) != 1 {
			return "", "", "", fmt.Errorf(
				"the parent %s declares %d many relations to the detail Data %s and the caller's inputs name %d of them; the detail set is ambiguous",
				parentData, len(relations), detailData, len(named))
		}
		relationID = named[0].ID
		relations = named
	}
	relation := relations[0]

	// Step 3: the parent's primary key. One attribute: composite keys are
	// refused rather than partially supported.
	parentPK, err := c.parentPrimaryKey(parentData)
	if err != nil {
		return "", "", "", err
	}

	// Step 4: the FK attribute from a declared correspondence.
	detailAttributes := c.attributeIDs(detailData)
	if len(relation.Keys) == 1 {
		key := relation.Keys[0]
		if key.SourceAttribute != parentPK {
			return "", "", "", fmt.Errorf(
				"the relation %s declares its key correspondence from %s, which is not the parent's primary key %s; a correspondence off the primary key is not accepted",
				relation.ID, key.SourceAttribute, parentPK)
		}
		if !detailAttributes[key.TargetAttribute] {
			return "", "", "", fmt.Errorf(
				"the relation %s declares its key correspondence to %s, which is not an attribute of the detail Data %s",
				relation.ID, key.TargetAttribute, detailData)
		}
		return detailData, key.TargetAttribute, relation.ID, nil
	}
	if len(relation.Keys) > 1 {
		return "", "", "", fmt.Errorf(
			"the relation %s declares a %d-attribute key correspondence; a composite correspondence is not supported by this adapter and is refused rather than partially applied",
			relation.ID, len(relation.Keys))
	}

	// The parent-side relation keeps its parent key relation-owned (no keys).
	// The inverse relation on the detail Data names the correspondence.
	var inverses []semantic.Relation
	for _, namespace := range c.World.Semantics {
		for _, data := range namespace.Data {
			if data.ID != detailData {
				continue
			}
			for _, inverse := range data.Relations {
				if inverse.Target == parentData && len(inverse.Keys) > 0 {
					inverses = append(inverses, inverse)
				}
			}
		}
	}
	switch len(inverses) {
	case 1:
		inverse := inverses[0]
		if len(inverse.Keys) != 1 {
			return "", "", "", fmt.Errorf(
				"the inverse relation %s declares a %d-attribute key correspondence; a composite correspondence is not supported by this adapter and is refused rather than partially applied",
				inverse.ID, len(inverse.Keys))
		}
		key := inverse.Keys[0]
		if key.TargetAttribute != parentPK {
			return "", "", "", fmt.Errorf(
				"the inverse relation %s declares its key correspondence to %s, which is not the parent's primary key %s; a correspondence off the primary key is not accepted",
				inverse.ID, key.TargetAttribute, parentPK)
		}
		if !detailAttributes[key.SourceAttribute] {
			return "", "", "", fmt.Errorf(
				"the inverse relation %s declares its key correspondence from %s, which is not an attribute of the detail Data %s",
				inverse.ID, key.SourceAttribute, detailData)
		}
		return detailData, key.SourceAttribute, relation.ID, nil
	case 0:
		return "", "", "", fmt.Errorf(
			"no declared key correspondence ties the detail rows to the parent %s: the relation %s declares none and the detail Data %s declares no inverse correspondence; a column-name coincidence is not a declaration",
			parentData, relation.ID, detailData)
	default:
		return "", "", "", fmt.Errorf(
			"the detail Data %s declares %d inverse relations with key correspondences to the parent %s; the correspondence is ambiguous",
			detailData, len(inverses), parentData)
	}
}

// hasManyRelation reports whether the parent Data declares a `many` relation to
// the target Data, so an input type can count as a detail-set candidate.
func (c *CollectionAdapter) hasManyRelation(parentData, target core.CanonicalID) bool {
	for _, namespace := range c.World.Semantics {
		for _, data := range namespace.Data {
			if data.ID != parentData {
				continue
			}
			for _, relation := range data.Relations {
				if relation.Target == target && relation.Cardinality == semantic.CardinalityMany {
					return true
				}
			}
		}
	}
	return false
}

// parentPrimaryKey returns the parent mapping's primary key attribute, refusing
// a composite key rather than silently using its first attribute.
func (c *CollectionAdapter) parentPrimaryKey(parentData core.CanonicalID) (core.CanonicalID, error) {
	var pk []core.CanonicalID
	for _, mapping := range c.World.Persistence {
		if mapping.SemanticData != parentData {
			continue
		}
		if c.Database != "" && mapping.Database != c.Database {
			continue
		}
		pk = mapping.PrimaryKey
		break
	}
	switch len(pk) {
	case 0:
		return "", fmt.Errorf("the parent mapping of %s declares no primary key; the parent row cannot be identified", parentData)
	case 1:
		return pk[0], nil
	default:
		return "", fmt.Errorf("the parent mapping of %s declares a %d-attribute primary key; a composite parent key is not supported by this adapter and is refused rather than partially applied", parentData, len(pk))
	}
}

// attributeIDs collects the attributes a Data declares into a set.
func (c *CollectionAdapter) attributeIDs(dataID core.CanonicalID) map[core.CanonicalID]bool {
	set := map[core.CanonicalID]bool{}
	for _, namespace := range c.World.Semantics {
		for _, data := range namespace.Data {
			if data.ID != dataID {
				continue
			}
			for _, attribute := range data.Attributes {
				set[attribute.ID] = true
			}
		}
	}
	return set
}

// joinIDs renders identity list for an error message.
func joinIDs(ids []core.CanonicalID) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = string(id)
	}
	return strings.Join(parts, ", ")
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
	detailData, detailFK, _, err := c.resolveDetail(declaration.Effect.Data, declaration, nil)
	if err != nil {
		return "", err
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
	if len(mapping.PrimaryKey) > 1 {
		return nil, fmt.Errorf("persistence mapping %s declares a %d-attribute primary key; a composite parent key is not supported by this adapter and is refused rather than partially applied", mapping.ID, len(mapping.PrimaryKey))
	}
	attribute := mapping.PrimaryKey[0]
	value, ok := values[string(attribute)]
	if !ok {
		return nil, fmt.Errorf("the caller must carry the parent key %s", attribute)
	}
	return value, nil
}

// rowLockingDialect is the optional dialect capability the collection adapter
// uses to lock a parent row: a SELECT that takes the row lock and a statement
// that is valid for that provider's placeholder style. A dialect without this
// capability (SQLite has no row lock) is not silently treated as serialized.
type rowLockingDialect interface {
	ParentRowLockStatement(table, column string, placeholder int) (string, bool)
}

func (c *CollectionAdapter) lockParentRow(ctx context.Context, tx *sql.Tx, parent persistence.Mapping, parentKey any) error {
	if len(parent.PrimaryKey) != 1 {
		return fmt.Errorf("persistence mapping %s declares %d primary-key attributes; the parent row lock needs exactly one", parent.ID, len(parent.PrimaryKey))
	}
	if _, ok := c.Dialect.(rowLockingDialect); !ok {
		// SQLite has no row lock. Its writers are serialized by the database's
		// write lock at the first write; the digest compare is not made atomic
		// by this adapter there, so that limitation is named in the design
		// record rather than hidden behind a false claim of serialization.
		return nil
	}
	locker := c.Dialect.(rowLockingDialect)
	column, ok := columnForAttribute(parent, parent.PrimaryKey[0])
	if !ok {
		return fmt.Errorf("the parent mapping %s has no column for its primary key %s", parent.ID, parent.PrimaryKey[0])
	}
	statement, ok := locker.ParentRowLockStatement(parent.Table, column, 1)
	if !ok {
		return nil
	}
	if _, err := tx.ExecContext(ctx, statement, parentKey); err != nil {
		return fmt.Errorf("lock the parent row %s: %w", parent.PrimaryKey[0], err)
	}
	return nil
}

// storedDigest computes the SHA-256 over the stored detail rows' canonical
// JSON, in a stable order, inside the caller's transaction.
func (c *CollectionAdapter) storedDigest(ctx context.Context, tx *sql.Tx, detail persistence.Mapping, detailFK core.CanonicalID, parentKey any) (string, error) {
	detailColumn, ok := columnForAttribute(detail, detailFK)
	if !ok {
		return "", fmt.Errorf("the detail mapping %s has no column for the parent key %s", detail.ID, detailFK)
	}
	// The digest must be the same bytes for the same stored set, regardless of
	// the physical row order a driver returns. A table's storage order is not a
	// declared order, and the WHERE column (the parent key) is the same for
	// every row in this set, so ORDER BY it guarantees nothing. The declared
	// detail primary key is a total order over the set; without it the adapter
	// refuses rather than hashing an arbitrary order (#8361).
	if len(detail.PrimaryKey) == 0 {
		return "", fmt.Errorf("the detail mapping %s declares no primary key; the detail digest cannot order the stored set deterministically", detail.ID)
	}
	orderBy := make([]string, 0, len(detail.PrimaryKey))
	for _, attribute := range detail.PrimaryKey {
		column, ok := columnForAttribute(detail, attribute)
		if !ok {
			return "", fmt.Errorf("the detail mapping %s has no column for its primary key attribute %s", detail.ID, attribute)
		}
		orderBy = append(orderBy, column)
	}
	// Hash exactly the mapped columns, in the mapping's declared order, not
	// whatever physical columns SELECT * happens to return (#8361).
	if len(detail.Columns) == 0 {
		return "", fmt.Errorf("the detail mapping %s declares no columns; the detail digest has nothing to hash", detail.ID)
	}
	columns := make([]string, 0, len(detail.Columns))
	for _, mapping := range detail.Columns {
		columns = append(columns, mapping.Column)
	}
	placeholder, err := placeholderAt(c.Dialect, 1)
	if err != nil {
		return "", err
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = %s ORDER BY %s`,
		strings.Join(columns, ", "), detail.Table, detailColumn, placeholder, strings.Join(orderBy, ", "))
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

// validateDetailRows refuses the replacement before any write. The caller's
// map is a transport form, not an unchecked bag: an undeclared attribute is
// refused rather than ignored, a parent foreign key that disagrees with the
// parent this save was addressed to is refused rather than silently overwritten,
// a missing required value is named, and a non-null value must fit the storage
// the mapping declares (#8363). A declared Optional attribute may be absent or
// null.
func validateDetailRows(detail persistence.Mapping, detailFK core.CanonicalID, parentKey any, rows []any) error {
	declared := make(map[string]persistence.ColumnMapping, len(detail.Columns))
	for _, column := range detail.Columns {
		declared[string(column.Attribute)] = column
	}
	for index, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("detail row %d is not an object; got %T", index, raw)
		}
		for attribute, value := range row {
			column, ok := declared[attribute]
			if !ok {
				return fmt.Errorf("detail row %d carries attribute %q, which the detail mapping %s does not declare", index, attribute, detail.ID)
			}
			if attribute == string(detailFK) && value != nil && !sameKeyValue(value, parentKey) {
				return fmt.Errorf("detail row %d states the parent key %s=%v, but this save addresses parent %v; a mismatched key is not overwritten", index, detailFK, value, parentKey)
			}
			if value == nil {
				if column.Nullability == persistence.Required {
					return fmt.Errorf("detail row %d gives a null %s, which the mapping declares required", index, attribute)
				}
				continue
			}
			if err := valueFitsStorage(attribute, value, column.Storage); err != nil {
				return fmt.Errorf("detail row %d: %w", index, err)
			}
		}
		for attribute, column := range declared {
			if column.Nullability != persistence.Required || attribute == string(detailFK) {
				continue
			}
			if _, present := row[attribute]; !present {
				return fmt.Errorf("detail row %d lacks required attribute %s, which the mapping declares required", index, attribute)
			}
		}
	}
	return nil
}

func sameKeyValue(left, right any) bool {
	if left == right {
		return true
	}
	switch typed := left.(type) {
	case int64:
		switch other := right.(type) {
		case int:
			return other == int(typed)
		}
	case int:
		switch other := right.(type) {
		case int64:
			return int64(typed) == other
		}
	}
	return false
}

func valueFitsStorage(attribute string, value any, storage persistence.StorageType) error {
	accepts := func(ok bool) error {
		if ok {
			return nil
		}
		return fmt.Errorf("attribute %s carries a %T value, which the mapping declares as storage %s", attribute, value, storage)
	}
	switch storage {
	case persistence.StorageInt64:
		switch typed := value.(type) {
		case int64, int:
			return nil
		case float64:
			if typed == float64(int64(typed)) {
				return nil
			}
		}
		return accepts(false)
	case persistence.StorageVarchar:
		_, ok := value.(string)
		return accepts(ok)
	case persistence.StorageBoolean:
		_, ok := value.(bool)
		return accepts(ok)
	case persistence.StorageDate, persistence.StorageDateTimeTZ, persistence.StorageDecimal:
		switch value.(type) {
		case string, int64, int:
			return nil
		}
		return accepts(false)
	default:
		return fmt.Errorf("attribute %s uses storage %q, which this adapter does not know how to validate", attribute, storage)
	}
}

// replaceDetailSet deletes the stored detail rows and inserts the caller's
// replacement, inside the caller's transaction.
func (c *CollectionAdapter) replaceDetailSet(ctx context.Context, tx *sql.Tx, detail persistence.Mapping, detailFK core.CanonicalID, parentKey any, rows []any) error {
	parentAttribute := detailFK
	detailColumn, ok := columnForAttribute(detail, parentAttribute)
	if !ok {
		return fmt.Errorf("the detail mapping %s has no column for the parent key", detail.ID)
	}
	placeholder, err := placeholderAt(c.Dialect, 1)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = %s`, detail.Table, detailColumn, placeholder), parentKey); err != nil {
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
			placeholder, phErr := placeholderAt(c.Dialect, len(placeholders)+1)
			if phErr != nil {
				return fmt.Errorf("bind the detail insert: %w", phErr)
			}
			placeholders = append(placeholders, placeholder)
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

// placeholderAt renders the n-th runtime parameter placeholder in the style the
// dialect binds: PostgreSQL wants $1, SQLite and MySQL want ?. A statement in
// the wrong style fails at execution, not at composition, so an unknown style
// is refused here rather than silently lowered to a default.
func placeholderAt(dialect Dialect, position int) (string, error) {
	switch dialect.PlaceholderStyle() {
	case sqlgen.PlaceholderPositionalDollar:
		return "$" + strconv.Itoa(position), nil
	case sqlgen.PlaceholderPositionalQuestion:
		return "?", nil
	default:
		return "", fmt.Errorf("the dialect binds parameters as %q; this adapter composes positional SQL and supports only %q and %q",
			dialect.PlaceholderStyle(), sqlgen.PlaceholderPositionalDollar, sqlgen.PlaceholderPositionalQuestion)
	}
}
