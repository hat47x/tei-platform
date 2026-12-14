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
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"tei/internal/database/sqlgen"

	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
	"tei/internal/ir"
	"tei/internal/receiptjournal"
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
	// Receipts is the confirmed-result table the deployment configured at
	// startup (#8096). Unset means a capability that declares `receipt required`
	// cannot be honoured, and Invoke refuses it BEFORE any write.
	Receipts receiptjournal.Table
	// Application is the Application the resolved binding names. It is part of
	// the confirmed request identity: the same operation identity used under a
	// different Application is a different request, not a replay.
	Application core.CanonicalID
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
	// `receipt required` is honoured in the SAME transaction as the effect
	// (#8096). The deployment names the table at startup; without one the
	// capability is refused before any write, because a receipt that cannot be
	// recorded is not a receipt.
	receiptRequired := declaration.Receipt != ""
	if receiptRequired && c.Receipts == "" {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s declares receipt %q, which requires a confirmed-result record; no receipt table was configured in this deployment's startup settings, so the save did not run",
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
	// The replacement rows are validated against the DECLARATION before
	// anything is written (#8363, review B4): an attribute the detail Data does
	// not declare, a required attribute that is missing or null, a parent key
	// that contradicts the caller's own parent, and a value whose declared
	// storage type has no canonical form are all refused with their reason -
	// not silently overwritten, ignored, or handed to SQL.
	if err := validateDetailRows(detailMapping, detailFK, parentKey, rows); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	words := c.OutcomeWords.withDefaults()
	declaration, updatedWord, conflictWord, err := c.outcomeWords(declaration, words)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	// The operation identity and the request digest make a retry identifiable.
	// They are computed BEFORE the write transaction opens: a request that
	// cannot be stated (no operation_id, or rows that cannot be serialized)
	// is refused before any effect, so no unconfirmed result can be recorded
	// (#8096 A5c).
	operationID := ""
	requestDigest := ""
	if receiptRequired {
		operationID, _ = values["operation_id"].(string)
		if operationID == "" {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf(
				"capability %s declares receipt %q and needs an operation_id; a result cannot be confirmed without an identity", declaration.ID, declaration.Receipt)
		}
		requestDigest, err = c.requestDigest(collectionRequest{
			Application:  c.Application,
			Capability:   declaration.ID,
			Relation:     detailRelation,
			ParentKey:    collectionParentKey{Attribute: parentMapping.PrimaryKey[0], Value: parentKey},
			StatedDigest: statedDigest,
			Rows:         rows,
		})
		if err != nil {
			return capabilityinvoke.BusinessResult{}, err
		}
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
	//
	// Where the provider can express it, the lock and the stored-set read are
	// ONE statement (#1129), so the comparison below runs under the same lock
	// the row was taken with and the transaction pays one round trip instead of
	// two. Every other provider keeps the two-step path.
	lockedDigest, lockedStored, lockErr := c.lockedStoredDetailSet(ctx, tx, parentMapping, detailMapping, detailFK, parentKey)
	if lockErr != nil && !errors.Is(lockErr, errNoLockedDetailSet) {
		if errors.Is(lockErr, errParentRowAbsent) {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("the parent row %v does not exist in %s, so the detail set has no parent to belong to", parentKey, parentMapping.Table)
		}
		return capabilityinvoke.BusinessResult{}, lockErr
	}
	if errors.Is(lockErr, errNoLockedDetailSet) {
		if err := c.lockParentRow(ctx, tx, parentMapping, parentKey); err != nil {
			return capabilityinvoke.BusinessResult{}, err
		}
	}

	// The operation identity and the request digest make a retry identifiable:
	// the record written in this same transaction carries both, so a replay
	// with the same request answers the stored result instead of applying the
	// effect twice, and the same identity with a different request is refused
	// instead of overwriting the first result.
	if receiptRequired {
		stored, found, err := c.Receipts.Find(ctx, tx, operationID)
		if err != nil {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("read the confirmed result: %w", err)
		}
		if found {
			if stored.RequestDigest != requestDigest {
				return capabilityinvoke.BusinessResult{
					Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
					Outcome: conflictWord, Payload: map[string]any{
						"operation_id": operationID,
						"reason":       "the operation identity already holds a confirmed result for a different request, so the stored result is kept",
					},
				}, nil
			}
			// The same request was already confirmed: answer it instead of
			// applying the effect again.
			return capabilityinvoke.BusinessResult{
				Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
				Outcome: core.LocalName(stored.Outcome), Payload: map[string]any{
					"operation_id": operationID,
					"replayed":     true,
				},
			}, nil
		}
	}

	storedDigest, storedRows := lockedDigest, lockedStored
	if errors.Is(lockErr, errNoLockedDetailSet) {
		var readErr error
		storedDigest, storedRows, readErr = c.storedDigest(ctx, tx, detailMapping, detailFK, parentKey)
		if readErr != nil {
			return capabilityinvoke.BusinessResult{}, readErr
		}
	}
	if statedDigest != storedDigest {
		return capabilityinvoke.BusinessResult{
			Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
			Outcome: conflictWord, Payload: map[string]any{"digest": storedDigest},
		}, nil
	}

	if err := c.replaceDetailSet(ctx, tx, detailMapping, detailFK, parentKey, rows, storedRows); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if receiptRequired {
		// Same transaction: a record that fails takes the effect with it, so the
		// state "rows confirmed, record missing" cannot be created here.
		if err := c.Receipts.Record(ctx, tx, receiptjournal.Receipt{
			OperationID:   operationID,
			RequestDigest: requestDigest,
			Outcome:       string(updatedWord),
		}); err != nil {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("record the confirmed result in the save transaction: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("commit the save: %w", err)
	}
	payload := map[string]any{"table": detailMapping.Table, "rows": len(rows)}
	if receiptRequired {
		payload["operation_id"] = operationID
	}
	return capabilityinvoke.BusinessResult{
		Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
		Outcome: updatedWord, Payload: payload,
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
	digest, _, err := c.storedDigest(ctx, tx, detailMapping, detailFK, parentKey)
	return digest, err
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

// errNoLockedDetailSet says the dialect cannot read the stored detail set
// together with the parent row lock, so the caller uses the two-step path.
var errNoLockedDetailSet = errors.New("the dialect cannot lock the parent row and read the detail set in one statement")

// errParentRowAbsent says the parent row the detail set belongs to does not
// exist. It is the same refusal the two-step lock path answers.
var errParentRowAbsent = errors.New("the parent row is absent")

// rowLockingDialect is the optional dialect capability the collection adapter
// uses to lock a parent row: a SELECT that takes the row lock and a statement
// that is valid for that provider's placeholder style. A dialect without this
// capability (SQLite has no row lock) is not silently treated as serialized.
type rowLockingDialect interface {
	ParentRowLockStatement(table, column string, placeholder int) (string, bool)
}

// lockedDetailSetDialect is the optional dialect capability that reads the
// stored detail set TOGETHER with the parent row lock, in one statement. An
// outer join over the locked parent row can express it: the lock, the
// existence of the parent, and the detail rows arrive in one round trip
// (#1129). A dialect without it keeps the two-step path (lock, then read), so
// nothing is assumed about providers that cannot lock.
type lockedDetailSetDialect interface {
	LockedDetailSetStatement(parentTable, parentColumn, detailTable, detailParentColumn string, detailSelects []string, orderColumns []string, placeholder int) (string, bool)
}

func (c *CollectionAdapter) lockParentRow(ctx context.Context, tx *sql.Tx, parent persistence.Mapping, parentKey any) error {
	if len(parent.PrimaryKey) != 1 {
		return fmt.Errorf("persistence mapping %s declares %d primary-key attributes; the parent row lock needs exactly one", parent.ID, len(parent.PrimaryKey))
	}
	column, ok := columnForAttribute(parent, parent.PrimaryKey[0])
	if !ok {
		return fmt.Errorf("the parent mapping %s has no column for its primary key %s", parent.ID, parent.PrimaryKey[0])
	}
	// A digest does not represent an absent parent: the parent must exist
	// (#8359 decision 5, #8362). Where the provider can lock the row, the same
	// read takes the lock so two concurrent saves of one parent serialise;
	// where it cannot (SQLite), the existence is still required and the
	// provider's own write locking is the only serialisation - a limit the
	// design record names, not one this adapter hides.
	statement := ""
	if locker, isLocking := c.Dialect.(rowLockingDialect); isLocking {
		statement, _ = locker.ParentRowLockStatement(parent.Table, column, 1)
	}
	if statement == "" {
		placeholder, err := placeholderAt(c.Dialect, 1)
		if err != nil {
			return err
		}
		statement = fmt.Sprintf(`SELECT 1 FROM %s WHERE %s = %s`, parent.Table, column, placeholder)
	}
	var probe any
	err := tx.QueryRowContext(ctx, statement, parentKey).Scan(&probe)
	if err == sql.ErrNoRows {
		return fmt.Errorf("the parent row %v does not exist in %s, so the detail set has no parent to belong to", parentKey, parent.Table)
	}
	if err != nil {
		return fmt.Errorf("lock the parent row %s: %w", parent.PrimaryKey[0], err)
	}
	return nil
}

// lockedStoredDetailSet reads the stored detail set of one parent while locking
// that parent row, in ONE statement. It answers the same three things the
// two-step path answers: the canonical digest of the stored set, the stored
// rows the diff compares with, and whether the parent is absent (a digest does
// not represent an absent parent, #8359 decision 5).
//
// Only dialects that supply LockedDetailSetStatement take this path; every
// other dialect keeps lockParentRow plus storedDigest.
func (c *CollectionAdapter) lockedStoredDetailSet(ctx context.Context, tx *sql.Tx, parent persistence.Mapping, detail persistence.Mapping, detailFK core.CanonicalID, parentKey any) (string, map[string]storedDetailRow, error) {
	locker, ok := c.Dialect.(lockedDetailSetDialect)
	if !ok {
		return "", nil, errNoLockedDetailSet
	}
	if len(parent.PrimaryKey) != 1 {
		return "", nil, fmt.Errorf("persistence mapping %s declares %d primary-key attributes; the parent row lock needs exactly one", parent.ID, len(parent.PrimaryKey))
	}
	parentColumn, ok := columnForAttribute(parent, parent.PrimaryKey[0])
	if !ok {
		return "", nil, fmt.Errorf("the parent mapping %s has no column for its primary key %s", parent.ID, parent.PrimaryKey[0])
	}
	detailColumn, ok := columnForAttribute(detail, detailFK)
	if !ok {
		return "", nil, fmt.Errorf("the detail mapping %s has no column for the parent key %s", detail.ID, detailFK)
	}

	columns := make([]detaildigest.Column, 0, len(detail.Columns))
	selects := make([]string, 0, len(detail.Columns))
	for _, column := range detail.Columns {
		columns = append(columns, detaildigest.Column{
			Attribute: string(column.Attribute),
			Storage:   column.Storage,
			Precision: column.Precision,
			Scale:     column.Scale,
		})
		if column.Storage == persistence.StorageDecimal {
			selects = append(selects, column.Column+"::text")
			continue
		}
		selects = append(selects, column.Column)
	}
	order := make([]string, 0, len(detail.PrimaryKey))
	for _, attribute := range detail.PrimaryKey {
		column, ok := columnForAttribute(detail, attribute)
		if !ok {
			return "", nil, fmt.Errorf("the detail mapping %s has no column for its primary key attribute %s, so the rows have no declared order", detail.ID, attribute)
		}
		order = append(order, column)
	}
	if len(order) == 0 {
		return "", nil, fmt.Errorf("the detail mapping %s declares no primary key, so the rows have no declared order", detail.ID)
	}
	statement, locked := locker.LockedDetailSetStatement(parent.Table, parentColumn, detail.Table, detailColumn, selects, order, 1)
	if !locked || statement == "" {
		return "", nil, errNoLockedDetailSet
	}
	dbRows, err := tx.QueryContext(ctx, statement, parentKey)
	if err != nil {
		return "", nil, fmt.Errorf("lock the parent row and read the detail set: %w", err)
	}
	defer dbRows.Close()

	keyAttribute := detail.PrimaryKey[0]
	keyIndex := -1
	for i, column := range columns {
		if core.CanonicalID(column.Attribute) == keyAttribute {
			keyIndex = i
			break
		}
	}
	if keyIndex < 0 {
		return "", nil, fmt.Errorf("the detail mapping %s declares key %s but no column carries it", detail.ID, keyAttribute)
	}
	stored := map[string]storedDetailRow{}
	var digestRows []detaildigest.Row
	sawParent := false
	for dbRows.Next() {
		// The statement's first column is the locked-parent marker. A row with
		// it and a NULL identifier key means the parent exists and has no
		// details; a result with no rows at all means the parent is absent.
		var lockedCount int64
		raw := make([]any, len(columns))
		pointers := make([]any, 0, len(columns)+1)
		pointers = append(pointers, &lockedCount)
		for i := range raw {
			pointers = append(pointers, &raw[i])
		}
		if err := dbRows.Scan(pointers...); err != nil {
			return "", nil, fmt.Errorf("read a locked detail row: %w", err)
		}
		if lockedCount == 1 {
			sawParent = true
		}
		row := make(detaildigest.Row, len(columns))
		absent := false
		for i, column := range columns {
			if raw[i] == nil {
				absent = true
				continue
			}
			canonical, err := detaildigest.CanonicalValue(column, raw[i])
			if err != nil {
				return "", nil, err
			}
			row[i] = canonical
		}
		if absent {
			continue
		}
		digestRows = append(digestRows, row)
		keyCanonical := row[keyIndex]
		if keyCanonical == nil {
			continue
		}
		values := make(map[core.CanonicalID]*string, len(columns))
		for i, column := range columns {
			values[core.CanonicalID(column.Attribute)] = row[i]
		}
		stored[*keyCanonical] = storedDetailRow{values: values}
	}
	if err := dbRows.Err(); err != nil {
		return "", nil, fmt.Errorf("read the locked detail rows: %w", err)
	}
	if !sawParent {
		return "", nil, errParentRowAbsent
	}
	digest, err := detaildigest.Of(columns, digestRows)
	if err != nil {
		return "", nil, err
	}
	return digest, stored, nil
}

// storedDigest computes the SHA-256 over the stored detail rows' canonical
// JSON, in a stable order, inside the caller's transaction.
func (c *CollectionAdapter) storedDigest(ctx context.Context, tx *sql.Tx, detail persistence.Mapping, detailFK core.CanonicalID, parentKey any) (string, map[string]storedDetailRow, error) {
	detailColumn, ok := columnForAttribute(detail, detailFK)
	if !ok {
		return "", nil, fmt.Errorf("the detail mapping %s has no column for the parent key %s", detail.ID, detailFK)
	}
	placeholder, err := placeholderAt(c.Dialect, 1)
	if err != nil {
		return "", nil, err
	}
	// The canonical digest is one definition shared with the generic save unit
	// (#8359): declared attributes only (never SELECT * and never the database's
	// row text), explicit expressions (a decimal is read as its exact text so
	// the provider cannot round it), and the declared identifier key for the
	// order.
	columns := make([]detaildigest.Column, 0, len(detail.Columns))
	selects := make([]string, 0, len(detail.Columns))
	for _, column := range detail.Columns {
		columns = append(columns, detaildigest.Column{
			Attribute: string(column.Attribute),
			Storage:   column.Storage,
			Precision: column.Precision,
			Scale:     column.Scale,
		})
		if column.Storage == persistence.StorageDecimal {
			selects = append(selects, column.Column+"::text")
			continue
		}
		selects = append(selects, column.Column)
	}
	order := make([]string, 0, len(detail.PrimaryKey))
	for _, attribute := range detail.PrimaryKey {
		column, ok := columnForAttribute(detail, attribute)
		if !ok {
			return "", nil, fmt.Errorf("the detail mapping %s has no column for its primary key attribute %s, so the rows have no declared order", detail.ID, attribute)
		}
		order = append(order, column)
	}
	if len(order) == 0 {
		return "", nil, fmt.Errorf("the detail mapping %s declares no primary key, so the rows have no declared order", detail.ID)
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = %s ORDER BY %s`,
		strings.Join(selects, ", "), detail.Table, detailColumn, placeholder, strings.Join(order, ", "))
	rows, err := tx.QueryContext(ctx, query, parentKey)
	if err != nil {
		return "", nil, fmt.Errorf("read the stored detail set: %w", err)
	}
	defer rows.Close()

	// The identifier key's canonical value identifies each stored row in the
	// diff; the mapping's declared single primary key is the index (#8095
	// decision 3). Without it the rows could not be matched at all.
	keyAttribute := detail.PrimaryKey[0]
	keyIndex := -1
	for i, column := range columns {
		if core.CanonicalID(column.Attribute) == keyAttribute {
			keyIndex = i
			break
		}
	}
	if keyIndex < 0 {
		return "", nil, fmt.Errorf("the detail mapping %s declares key %s but no column carries it", detail.ID, keyAttribute)
	}
	stored := map[string]storedDetailRow{}
	var digestRows []detaildigest.Row
	for rows.Next() {
		raw := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range raw {
			pointers[i] = &raw[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return "", nil, fmt.Errorf("read a detail row: %w", err)
		}
		row := make(detaildigest.Row, len(columns))
		for i, column := range columns {
			canonical, err := detaildigest.CanonicalValue(column, raw[i])
			if err != nil {
				return "", nil, err
			}
			row[i] = canonical
		}
		digestRows = append(digestRows, row)
		// The same canonical values are the diff's stored set: keyed by the
		// declared identifier key, with every mapping attribute's canonical
		// value. Reading them here means the replacement does not issue a
		// second SELECT of the same rows in the same transaction (#1129).
		keyCanonical := row[keyIndex]
		if keyCanonical == nil {
			continue
		}
		values := make(map[core.CanonicalID]*string, len(columns))
		for i, column := range columns {
			values[core.CanonicalID(column.Attribute)] = row[i]
		}
		stored[*keyCanonical] = storedDetailRow{values: values}
	}
	if err := rows.Err(); err != nil {
		return "", nil, fmt.Errorf("read the detail rows: %w", err)
	}
	digest, err := detaildigest.Of(columns, digestRows)
	if err != nil {
		return "", nil, err
	}
	return digest, stored, nil
}

// replaceDetailSet replaces the stored detail set with the caller's
// replacement, matching each row by the detail mapping's single primary key
// (#8095 decision 3, #1129 2026-12-13): a new key is INSERTed, a key that is
// gone is DELETEd, a key whose values changed is UPDATEd, and a key whose
// values are equal is not written at all. The rows are never all deleted and
// reinserted, so the identity, the creation time, the grandchildren and the
// triggers of rows that are kept are not disturbed.
//
// An UPDATE states every non-key column because the adapter cannot prove that
// an omitted column would end with the same value as an INSERT (the database's
// default is not in the declaration), so an omitted optional column is refused
// rather than silently written as NULL or the old value (owner decision,
// #8363). A DELETE that a RESTRICT refuses fails the whole transaction: the
// caller's defer rolls it back, so nothing is applied.
func (c *CollectionAdapter) replaceDetailSet(ctx context.Context, tx *sql.Tx, detail persistence.Mapping, detailFK core.CanonicalID, parentKey any, rows []any, stored map[string]storedDetailRow) error {
	var parentColumn persistence.ColumnMapping
	parentDeclared := false
	for _, column := range detail.Columns {
		if column.Attribute == detailFK {
			parentColumn, parentDeclared = column, true
			break
		}
	}
	if !parentDeclared {
		return fmt.Errorf("the detail mapping %s has no column for the parent key", detail.ID)
	}
	parentValue, err := bindDeclaredValue(parentColumn, parentKey)
	if err != nil {
		return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: "the parent key: " + err.Error()}
	}
	parentCanonical, err := detaildigest.CanonicalValue(digestColumnOf(parentColumn), parentKey)
	if err != nil || parentCanonical == nil {
		return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: "the parent key has no canonical form for " + string(parentColumn.Storage)}
	}

	keyColumn, ok := columnMappingForAttribute(detail, detail.PrimaryKey[0])
	if !ok {
		return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_NOT_DECLARED",
			Message: "the detail mapping " + string(detail.ID) + " has no column for its primary key " + string(detail.PrimaryKey[0])}
	}

	seen := map[string]bool{}
	var newRows []newRowInsert
	for i, raw := range rows {
		row := raw.(map[string]any)
		keyRaw := row[string(detail.PrimaryKey[0])]
		keyCanonical, keyErr := detaildigest.CanonicalValue(digestColumnOf(keyColumn), keyRaw)
		if keyErr != nil || keyCanonical == nil {
			return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_NULL", Message: fmt.Sprintf("detail row %d has no canonical key", i+1)}
		}
		seen[*keyCanonical] = true

		if old, exists := stored[*keyCanonical]; exists {
			// The row is being kept: every non-key, non-parent column must be
			// stated so the UPDATE means the same final value as an INSERT.
			for _, column := range detail.Columns {
				if column.Attribute == detailFK || column.Attribute == detail.PrimaryKey[0] {
					continue
				}
				if _, present := row[string(column.Attribute)]; !present {
					return &CollectionInputError{Code: "COLLECTION_INPUT_UPDATE_OMITS_COLUMN",
						Message: fmt.Sprintf("detail row %d keeps the key %s but omits column %s; an UPDATE is not silently NULL or the stored value", i+1, detail.PrimaryKey[0], column.Attribute)}
				}
			}
			changed := false
			for _, column := range detail.Columns {
				expected := old.values[column.Attribute]
				var actual *string
				if column.Attribute == detailFK {
					actual = parentCanonical
				} else if column.Attribute == detail.PrimaryKey[0] {
					actual = keyCanonical
				} else {
					actual, err = detaildigest.CanonicalValue(digestColumnOf(column), row[string(column.Attribute)])
					if err != nil {
						return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: fmt.Sprintf("detail row %d attribute %s: %v", i+1, column.Attribute, err)}
					}
				}
				if !equalCanonical(expected, actual) {
					changed = true
					break
				}
			}
			if !changed {
				continue
			}
			// UPDATE the whole row: every mapping column except the key (the
			// key stays equal by construction). The parent column is bound from
			// the adapter's resolved parent, never from the caller.
			assignments := make([]string, 0, len(detail.Columns)-1)
			args := make([]any, 0, len(detail.Columns)+2)
			position := 0
			for _, column := range detail.Columns {
				if column.Attribute == detail.PrimaryKey[0] {
					continue
				}
				position++
				updatePlaceholder, phErr := placeholderAt(c.Dialect, position)
				if phErr != nil {
					return fmt.Errorf("bind the detail update: %w", phErr)
				}
				assignments = append(assignments, column.Column+" = "+updatePlaceholder)
				if column.Attribute == detailFK {
					args = append(args, parentValue)
					continue
				}
				bound, bindErr := bindDeclaredValue(column, row[string(column.Attribute)])
				if bindErr != nil {
					return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: fmt.Sprintf("detail row %d attribute %s: %v", i+1, column.Attribute, bindErr)}
				}
				args = append(args, bound)
			}
			position++
			whereKey, keyPhErr := placeholderAt(c.Dialect, position)
			if keyPhErr != nil {
				return fmt.Errorf("bind the detail update: %w", keyPhErr)
			}
			position++
			whereParent, parentPhErr := placeholderAt(c.Dialect, position)
			if parentPhErr != nil {
				return fmt.Errorf("bind the detail update: %w", parentPhErr)
			}
			boundKey, bindErr := bindDeclaredValue(keyColumn, keyRaw)
			if bindErr != nil {
				return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: fmt.Sprintf("detail row %d key: %v", i+1, bindErr)}
			}
			args = append(args, boundKey, parentValue)
			statement := fmt.Sprintf(`UPDATE %s SET %s WHERE %s = %s AND %s = %s`,
				detail.Table, strings.Join(assignments, ", "), keyColumn.Column, whereKey, parentColumn.Column, whereParent)
			if _, err := tx.ExecContext(ctx, statement, args...); err != nil {
				return fmt.Errorf("update detail row %d: %w", i+1, err)
			}
			continue
		}

		// A new key: INSERT the columns the row states, and the parent key from
		// the adapter. Omitted optional columns keep the database's default, as
		// the INSERT always did.
		columns := make([]string, 0, len(detail.Columns))
		placeholders := make([]string, 0, len(detail.Columns))
		args := make([]any, 0, len(detail.Columns))
		for _, column := range detail.Columns {
			if column.Attribute == detailFK {
				columns = append(columns, column.Column)
				placeholder, phErr := placeholderAt(c.Dialect, len(placeholders)+1)
				if phErr != nil {
					return fmt.Errorf("bind the detail insert: %w", phErr)
				}
				placeholders = append(placeholders, placeholder)
				args = append(args, parentValue)
				continue
			}
			value, present := row[string(column.Attribute)]
			if !present {
				continue
			}
			bound, bindErr := bindDeclaredValue(column, value)
			if bindErr != nil {
				return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: fmt.Sprintf("detail row %d attribute %s: %v", i+1, column.Attribute, bindErr)}
			}
			columns = append(columns, column.Column)
			placeholder, phErr := placeholderAt(c.Dialect, len(placeholders)+1)
			if phErr != nil {
				return fmt.Errorf("bind the detail insert: %w", phErr)
			}
			placeholders = append(placeholders, placeholder)
			args = append(args, bound)
		}
		// One INSERT per new row is the fallback; the common case (every new
		// row states the same columns) is batched below into a single multi-row
		// VALUES statement (#1129 native SQL), so a large replacement does not
		// pay one round trip per new key.
		newRows = append(newRows, newRowInsert{
			columns:      strings.Join(columns, ", "),
			placeholders: strings.Join(placeholders, ", "),
			args:         args,
			index:        i,
		})
	}

	// A multi-row INSERT is emitted only when every queued row states the SAME
	// column list: VALUES rows must agree on their columns, and the caller may
	// legitimately omit an optional column on one new row and state it on
	// another. Grouping by the rendered column list keeps every row's own
	// column set, so the batched form means exactly what the per-row form meant.
	if len(newRows) != 0 {
		grouped := map[string][]newRowInsert{}
		order := make([]string, 0, len(newRows))
		for _, row := range newRows {
			if _, seenGroup := grouped[row.columns]; !seenGroup {
				order = append(order, row.columns)
			}
			grouped[row.columns] = append(grouped[row.columns], row)
		}
		for _, columns := range order {
			group := grouped[columns]
			if len(group) == 1 {
				if _, err := tx.ExecContext(ctx,
					fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, detail.Table, columns, group[0].placeholders),
					group[0].args...); err != nil {
					return fmt.Errorf("insert detail row %d: %w", group[0].index+1, err)
				}
				continue
			}
			valueRows := make([]string, 0, len(group))
			bound := make([]any, 0, len(group)*len(group[0].args))
			position := 0
			for _, row := range group {
				placeholders := make([]string, 0, len(row.args))
				for range row.args {
					position++
					placeholder, phErr := placeholderAt(c.Dialect, position)
					if phErr != nil {
						return fmt.Errorf("bind the batched detail insert: %w", phErr)
					}
					placeholders = append(placeholders, placeholder)
				}
				valueRows = append(valueRows, "("+strings.Join(placeholders, ", ")+")")
				bound = append(bound, row.args...)
			}
			if _, err := tx.ExecContext(ctx,
				fmt.Sprintf(`INSERT INTO %s (%s) VALUES %s`, detail.Table, columns, strings.Join(valueRows, ", ")),
				bound...); err != nil {
				return fmt.Errorf("insert %d detail rows: %w", len(group), err)
			}
		}
	}

	// The keys the caller no longer states are DELETEd. A RESTRICT by another
	// row fails this statement; the whole transaction is rolled back by the
	// caller, so no A-D row changes (owner decision 5, #6058).
	//
	// The removals are bound as ONE statement (#1129 / native SQL): the key
	// list is part of the statement, so a replacement that drops many rows
	// costs one round trip instead of one per row. The statement names the
	// parent column as well, so a key that belongs to another parent cannot be
	// deleted by a caller that resolved this parent. Every key is still bound
	// as a declared value, never as text spliced into SQL.
	var absent []string
	for key := range stored {
		if seen[key] {
			continue
		}
		absent = append(absent, key)
	}
	if len(absent) != 0 {
		bound := make([]any, 0, len(absent)+1)
		bound = append(bound, parentValue)
		for _, key := range absent {
			boundKey, bindErr := bindDeclaredValue(keyColumn, key)
			if bindErr != nil {
				return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: "the stored key " + key + ": " + bindErr.Error()}
			}
			bound = append(bound, boundKey)
		}
		parentPlaceholder, parentPhErr := placeholderAt(c.Dialect, 1)
		if parentPhErr != nil {
			return fmt.Errorf("bind the detail delete: %w", parentPhErr)
		}
		keyPlaceholders := make([]string, 0, len(absent))
		for i := range absent {
			placeholder, phErr := placeholderAt(c.Dialect, i+2)
			if phErr != nil {
				return fmt.Errorf("bind the detail delete: %w", phErr)
			}
			keyPlaceholders = append(keyPlaceholders, placeholder)
		}
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf(`DELETE FROM %s WHERE %s = %s AND %s IN (%s)`,
				detail.Table, parentColumn.Column, parentPlaceholder, keyColumn.Column, strings.Join(keyPlaceholders, ", ")),
			bound...); err != nil {
			return fmt.Errorf("delete %d detail row(s) of %s: %w", len(absent), parentColumn.Column, err)
		}
	}
	return nil
}

// storedDetailRow is one stored detail row: its canonical value per mapping
// column, with nil meaning SQL NULL.
type storedDetailRow struct {
	values map[core.CanonicalID]*string
}

// newRowInsert is one new detail row waiting to be written: the column list it
// states, the placeholders that list was rendered with, the bound arguments,
// and the caller's row index for errors.
type newRowInsert struct {
	columns      string
	placeholders string
	args         []any
	index        int
}

// equalCanonical compares two canonical values, where nil means NULL.
func equalCanonical(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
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

// WithReceipts returns a copy of this adapter that records confirmed results in
// the named table. The name comes from the deployment's startup settings
// (#8096); the composition states it rather than this adapter discovering one.
func (c *CollectionAdapter) WithReceipts(table string) (*CollectionAdapter, error) {
	parsed, err := receiptjournal.New(table)
	if err != nil {
		return nil, err
	}
	copied := *c
	copied.Receipts = parsed
	return &copied, nil
}

// collectionRequest is the fixed structure a confirmed request is identified
// by. It holds the operation's owner (Application), the Capability, the detail
// Relation, the typed parent key, the digest the caller stated, and the verified
// detail set (#8096 A5). A retry of the SAME request has the same structure; the
// same operation identity with a different structure is a different request.
//
// The structure is serialized with encoding/json (the effectcommit style), not
// by joining strings: a field added here changes the identity, and a value that
// cannot be serialized is an error, never "{}".
type collectionRequest struct {
	Application  core.CanonicalID    `json:"application,omitempty"`
	Capability   core.CanonicalID    `json:"capability"`
	Relation     core.CanonicalID    `json:"relation"`
	ParentKey    collectionParentKey `json:"parentKey"`
	StatedDigest string              `json:"statedDigest"`
	Rows         []any               `json:"rows"`
}

// collectionParentKey names the parent key attribute and its typed value. Two
// parent rows that differ only in the value (including 9101 vs "9101") are
// different targets of the confirmed result.
type collectionParentKey struct {
	Attribute core.CanonicalID `json:"attribute"`
	Value     any              `json:"value"`
}

// requestDigest identifies one confirmed request. It is not the guard's digest
// (that compares the stored set); it is what tells a retry of the same request
// from a different request that reuses the operation identity.
func (c *CollectionAdapter) requestDigest(request collectionRequest) (string, error) {
	encoded, err := json.Marshal(request)
	if err != nil {
		// A request this package cannot state cannot be confirmed: refuse it
		// BEFORE the effect, rather than recording a result under a digest that
		// does not describe the request (#8096 A5c).
		return "", fmt.Errorf("the confirmed request cannot be serialized (%v); it is refused before the save runs", err)
	}
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// LookupReceipt answers the READ half of the confirmed result: found says whether
// a record exists. A missing record is `unknown`, not "not applied" - the effect
// may have been confirmed and the record lost by an operation outside this
// package - so a caller must not read false as permission to resend.
func (c *CollectionAdapter) LookupReceipt(ctx context.Context, operationID string) (receiptjournal.Receipt, bool, error) {
	if c.Receipts == "" {
		return receiptjournal.Receipt{}, false, fmt.Errorf("no receipt table was configured in this deployment's startup settings")
	}
	db := c.Writer
	var receipt receiptjournal.Receipt
	var storedOperationID, digest, outcome string
	err := db.QueryRowContext(ctx,
		"SELECT operation_id, request_digest, outcome FROM "+string(c.Receipts)+" WHERE operation_id = $1",
		operationID).Scan(&storedOperationID, &digest, &outcome)
	if err == sql.ErrNoRows {
		return receiptjournal.Receipt{}, false, nil
	}
	if err != nil {
		return receiptjournal.Receipt{}, false, err
	}
	receipt.OperationID = storedOperationID
	receipt.RequestDigest = digest
	receipt.Outcome = outcome
	return receipt, true, nil
}

// CollectionInputError is a refusal about the caller's detail-row input rather
// than about the database. The Code names the rule that failed, so a caller can
// tell "this attribute is not declared" from "this value has the wrong type".
type CollectionInputError struct {
	Code    string
	Message string
}

func (e *CollectionInputError) Error() string { return e.Code + ": " + e.Message }

// digestColumnOf is the canonical-view of one declared column.
func digestColumnOf(column persistence.ColumnMapping) detaildigest.Column {
	return detaildigest.Column{
		Attribute: string(column.Attribute),
		Storage:   column.Storage,
		Precision: column.Precision,
		Scale:     column.Scale,
	}
}

// bindDeclaredValue converts a caller's value into the value the statement
// binds, by way of the declaration's canonical form. A value that has no
// canonical form for the declared storage type is refused: the caller's JSON
// number for a decimal is exactly this case (its exact text would be lost).
func bindDeclaredValue(column persistence.ColumnMapping, raw any) (any, error) {
	canonical, err := detaildigest.CanonicalValue(digestColumnOf(column), raw)
	if err != nil {
		return nil, err
	}
	if canonical == nil {
		return nil, nil
	}
	switch column.Storage {
	case persistence.StorageInt64:
		parsed, parseErr := strconv.ParseInt(*canonical, 10, 64)
		if parseErr != nil {
			return nil, parseErr
		}
		return parsed, nil
	case persistence.StorageBoolean:
		return *canonical == "true", nil
	default:
		return *canonical, nil
	}
}

// validateDetailRows checks the replacement set against the detail Data's
// declaration. It is a pure check: it runs before the DELETE, so a refusal
// leaves the stored set untouched. It does not fill the parent key - it only
// refuses a row that NAMES a different parent (review B4: the silent overwrite
// is gone).
func validateDetailRows(detail persistence.Mapping, detailFK core.CanonicalID, parentKey any, rows []any) error {
	declared := make(map[string]persistence.ColumnMapping, len(detail.Columns))
	for _, column := range detail.Columns {
		declared[string(column.Attribute)] = column
	}
	fkColumn, ok := declared[string(detailFK)]
	if !ok {
		return fmt.Errorf("the detail mapping %s has no column for the parent key %s", detail.ID, detailFK)
	}
	// The detail mapping's PrimaryKey identifies which stored row a replacement
	// row is. It must be one declared attribute, every row must carry a non-null
	// canonical value for it, and two rows must not share it: row order or equal
	// values never infer identity (#8095 decision 4, #1129 2026-12-13).
	if len(detail.PrimaryKey) == 0 {
		return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_NOT_DECLARED",
			Message: "the detail mapping " + string(detail.ID) + " declares no primary key, so two replacement rows cannot be matched to stored rows"}
	}
	if len(detail.PrimaryKey) > 1 {
		return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_COMPOSITE",
			Message: "the detail mapping " + string(detail.ID) + " declares a composite primary key; this adapter identifies one key attribute and refuses a composite key rather than partially applying it"}
	}
	keyAttribute := detail.PrimaryKey[0]
	keyColumn, keyDeclared := declared[string(keyAttribute)]
	if !keyDeclared {
		return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_NOT_DECLARED",
			Message: "the detail mapping " + string(detail.ID) + " has no column for its primary key " + string(keyAttribute)}
	}
	seenKeys := map[string]bool{}
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			continue // the row-shape refusal below names the first such row
		}
		value, present := row[string(keyAttribute)]
		if !present {
			return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_MISSING",
				Message: fmt.Sprintf("detail row %d does not state the key %s; the row cannot be matched to a stored row", i+1, keyAttribute)}
		}
		canonical, keyErr := detaildigest.CanonicalValue(digestColumnOf(keyColumn), value)
		if keyErr != nil {
			return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: fmt.Sprintf("detail row %d key: %v", i+1, keyErr)}
		}
		if canonical == nil {
			return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_NULL",
				Message: fmt.Sprintf("detail row %d states a null key %s; a null key identifies no stored row", i+1, keyAttribute)}
		}
		if seenKeys[*canonical] {
			return &CollectionInputError{Code: "COLLECTION_INPUT_KEY_DUPLICATE",
				Message: fmt.Sprintf("detail row %d repeats the key %s=%s; two rows cannot replace the same stored row", i+1, keyAttribute, *canonical)}
		}
		seenKeys[*canonical] = true
	}

	parentCanonical, err := detaildigest.CanonicalValue(digestColumnOf(fkColumn), parentKey)
	if err != nil || parentCanonical == nil {
		return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: "the parent key has no canonical form for " + string(fkColumn.Storage)}
	}
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return &CollectionInputError{Code: "COLLECTION_INPUT_ROW_SHAPE", Message: fmt.Sprintf("detail row %d is not an object; got %T", i+1, raw)}
		}
		for name := range row {
			if _, declaredAttribute := declared[name]; !declaredAttribute {
				return &CollectionInputError{Code: "COLLECTION_INPUT_UNKNOWN_ATTRIBUTE",
					Message: fmt.Sprintf("detail row %d names %s, which %s does not declare", i+1, name, detail.SemanticData)}
			}
		}
		if value, present := row[string(detailFK)]; present {
			canonical, fkErr := detaildigest.CanonicalValue(digestColumnOf(fkColumn), value)
			if fkErr != nil {
				return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE", Message: fmt.Sprintf("detail row %d parent key: %v", i+1, fkErr)}
			}
			if canonical == nil || *canonical != *parentCanonical {
				return &CollectionInputError{Code: "COLLECTION_INPUT_FK_MISMATCH",
					Message: fmt.Sprintf("detail row %d names %s = %v, but this save belongs to %v", i+1, detailFK, value, *parentCanonical)}
			}
		}
		for _, column := range detail.Columns {
			if column.Attribute == detailFK {
				continue
			}
			value, present := row[string(column.Attribute)]
			if !present {
				if column.Nullability == persistence.Required {
					return &CollectionInputError{Code: "COLLECTION_INPUT_REQUIRED_MISSING",
						Message: fmt.Sprintf("detail row %d lacks required attribute %s", i+1, column.Attribute)}
				}
				continue
			}
			if value == nil {
				if column.Nullability == persistence.Required {
					return &CollectionInputError{Code: "COLLECTION_INPUT_NULL_REQUIRED",
						Message: fmt.Sprintf("detail row %d states null for required attribute %s", i+1, column.Attribute)}
				}
				continue
			}
			if _, valueErr := detaildigest.CanonicalValue(digestColumnOf(column), value); valueErr != nil {
				return &CollectionInputError{Code: "COLLECTION_INPUT_VALUE_TYPE",
					Message: fmt.Sprintf("detail row %d attribute %s: %v", i+1, column.Attribute, valueErr)}
			}
		}
	}
	return nil
}
