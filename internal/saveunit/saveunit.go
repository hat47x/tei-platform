package saveunit

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/sqlgen"
	"tei/internal/failure"
	"tei/internal/semantic"
)

// SemanticWorld is the minimal semantic context needed for save ordering.
type SemanticWorld interface {
	Semantics() []semantic.Namespace
}

// ChangeKind names the business intent for one entity in a save unit.
type ChangeKind string

const (
	ChangeKindCreate ChangeKind = "create"
	ChangeKindUpdate ChangeKind = "update"
	ChangeKindDelete ChangeKind = "delete"
)

// FieldChange distinguishes four meanings for one field in a partial update.
type FieldChange struct {
	Value     *string // present value; nil means no meaning assigned
	Delete    bool    // explicit delete marker, distinct from missing or NULL
	SetNull   bool    // explicit NULL assignment
	Unchanged bool    // field is included but must not be changed
}

// PatchSet is the explicit field-level change set for one entity.
// A nil or empty map means the caller did not specify any field changes.
// A key with FieldChange{} means the field was intentionally left as-is.
type PatchSet map[string]FieldChange

// EntityChange is one node in a hierarchical save unit.
type EntityChange struct {
	Data      core.CanonicalID
	Kind      ChangeKind
	Key       string
	Fields    PatchSet
	Relations []RelationChange
	Children  []EntityChange
	// ExpectedState is the stored value the caller read before this change, for
	// the attributes it names. A store that can compare inside the same
	// transaction must refuse the change when the stored value differs, so a
	// concurrent change is a business conflict rather than a silent overwrite.
	// An empty map means the caller stated no expectation; the store must not
	// read that as "match anything is fine" and must not invent a comparison.
	// A server-bound scope may also name a relation source attribute that the
	// mapping resolves to one declared relation-storage support column; that
	// value is compared in the same UPDATE by its physical column.
	ExpectedState map[core.CanonicalID]string
	// ExpectedNullState names attributes the caller read as SQL NULL. The
	// distinction matters for a precondition such as "the payment instruction
	// is still absent": an empty string is a value and must not match NULL.
	ExpectedNullState map[core.CanonicalID]bool
	// ExpectedVersion is the business version the caller read before this
	// update. A persistence mapping that declares a version column must receive
	// it, compare it in the same UPDATE condition, and advance the column in the
	// same statement. Nil means the caller stated no version; that is not "any
	// version matches" for a Data that declares one.
	// A delete of such a Data must state it too, and is compared in the same
	// DELETE condition.
	ExpectedVersion *string
}

// RelationChange describes an edge that must be applied with the parent.
type RelationChange struct {
	Relation core.CanonicalID
	Target   core.CanonicalID
	Kind     ChangeKind
	Key      string
	Fields   PatchSet
	Children []EntityChange
	// ExpectedDetailDigest is the detail-set digest the caller read before this
	// change. A store that can compare it inside the same transaction refuses the
	// change when the stored set differs, so a concurrent change to the detail
	// set is a business conflict rather than a silent replacement.
	// An empty string means the caller stated no expectation; a declared
	// detailGuard digest must then be refused by the caller side, not satisfied
	// by assuming the empty digest matches anything.
	ExpectedDetailDigest string
}

// SaveUnit is the root of a model-driven save request.
type SaveUnit struct {
	Application core.CanonicalID
	Pattern     core.CanonicalID
	World       SemanticWorld
	Owner       string
	Generation  int
	Changes     []EntityChange
	Hooks       HookPlan
	// OperationID is the operation identity this save carries. A capability that
	// declares `receipt required` needs one: a caller that retries the same
	// operation must be recognisable, and a confirmed-result record must say
	// which operation it confirms.
	// An empty value means the unit carries no identity; a store that could
	// record a receipt but is asked for none must not invent one.
	OperationID string
}

// SaveReceipt is the confirmed-result record of one committed save unit: the
// operation identity plus what was applied. It is written after Commit
// succeeded, so a record that exists means the commit happened.
type SaveReceipt struct {
	OperationID string
	Owner       string
	Generation  int
	Application core.CanonicalID
	Pattern     core.CanonicalID
	Applied     []AppliedChange
}

// ReceiptRecorder is the optional capability a store needs in order to honour a
// declared `receipt required`. The Saver asks for it BEFORE applying the unit, so
// a store that cannot record a receipt refuses with no effect; a record that
// fails after Commit is reported as an unknown effect, because the rows are
// already stored and only the record is missing.
type ReceiptRecorder interface {
	RecordReceipt(ctx context.Context, receipt SaveReceipt) error
}

// HookPlan declares pre/post/validation hooks around a save unit.
type HookPlan struct {
	BeforeSave []Hook
	AfterSave  []Hook
	OnFailure  []Hook
	Validation []Hook
	RowScoped  bool
	Reads      []core.CanonicalID
}

// Hook is a pluggable save boundary hook.
type Hook interface {
	ID() string
	Run(ctx context.Context, input HookInput) HookResult
}

// HookInput is the read-only context given to hooks.
type HookInput struct {
	Application core.CanonicalID
	Pattern     core.CanonicalID
	World       SemanticWorld
	Unit        *SaveUnit
	Snapshot    StoreSnapshot
}

// HookResult can allow, deny, or warn the save unit.
type HookResult struct {
	Allow    bool
	Warnings []string
	Message  string
}

// HookFailure is returned when a hook denies the save unit.
type HookFailure struct {
	Code    string
	Message string
	Cause   error
}

func (e *HookFailure) Error() string {
	if e.Cause != nil {
		return e.Code + ": " + e.Message + " (" + e.Cause.Error() + ")"
	}
	return e.Code + ": " + e.Message
}

// Store is the provider-neutral persistence boundary for a save unit.
type Store interface {
	ReadSnapshot(keys []EntityKey) (StoreSnapshot, error)
	ApplyChanges(ctx context.Context, unit *SaveUnit, tx Transaction) (StoreSnapshot, []AppliedChange, error)
	Release()
}

// DetailSetRef names one detail set: the relation, the child Data it targets,
// and the parent row whose children the set holds.
type DetailSetRef struct {
	Relation  core.CanonicalID
	Target    core.CanonicalID
	Parent    core.CanonicalID
	ParentKey string
}

// DetailDigestReader is the optional capability a store needs in order to honour
// a declared detailGuard digest. It reads the current digest of one detail set
// inside the caller's transaction, so the comparison and the write happen in
// one transaction. Which concurrent writers that keeps out is the store's to say
// (PostgresStore.DetailDigest: those that lock the parent row).
//
// A store that does not implement this capability cannot honour the guard. The
// Saver refuses a change that states an expected digest rather than applying it
// unguarded: a declared guard that is silently dropped is worse than a refusal.
type DetailDigestReader interface {
	DetailDigest(ctx context.Context, ref DetailSetRef, tx Transaction) (string, error)
}

// Transaction is a provider-neutral transaction boundary.
type Transaction interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// UnitOfWorkTx adapts command.UnitOfWork to saveunit.Transaction.
type UnitOfWorkTx struct {
	Start func(ctx context.Context) (Transaction, error)
}

// Begin starts a transaction from the underlying command unit of work.
func (u UnitOfWorkTx) Begin(ctx context.Context) (Transaction, error) {
	if u.Start == nil {
		return nil, errors.New("saveunit: unit of work begin is nil")
	}
	return u.Start(ctx)
}

// EntityKey identifies one stored entity.
type EntityKey struct {
	Data core.CanonicalID
	Key  string
}

// StoreSnapshot is a point-in-time copy of the affected rows.
type StoreSnapshot map[EntityKey]map[string]*string

// AppliedChange records one successful persistence effect.
type AppliedChange struct {
	Data core.CanonicalID
	Key  string
	Kind ChangeKind
}

// SaveResult reports the outcome of one save attempt.
type SaveResult struct {
	Committed     bool
	Applied       []AppliedChange
	Warnings      []string
	Persistence   PersistenceState
	TransactionID string
}

// PersistenceState is reused from command but redeclared here to keep the save
// boundary independent of CLI/Command implementations.
type PersistenceState string

const (
	PersistenceNotApplicable    PersistenceState = "not-applicable"
	PersistenceNotObserved      PersistenceState = "not-observed"
	PersistenceReceiptObserved  PersistenceState = "receipt-observed"
	PersistenceResourceObserved PersistenceState = "resource-observed"
)

// Planner builds an ordered execution plan from semantic relations.
type Planner struct {
	World SemanticWorld
}

// PlanResult contains the ordered operations and any detected semantic problems.
type PlanResult struct {
	Order       []*EntityChange
	Unreachable []*EntityChange
	Cycles      []string
}

// Plan returns a save order derived from declared relations and detects cycles.
func (p Planner) Plan(unit *SaveUnit) (*PlanResult, error) {
	if p.World == nil {
		return nil, errors.New("saveunit: planner world is nil")
	}
	flat := map[string]*EntityChange{}
	var all []*EntityChange
	collect(unit.Changes, flat, &all)

	graph := map[string][]string{}
	indegree := map[string]int{}
	for _, c := range all {
		if _, ok := indegree[c.Key]; !ok {
			indegree[c.Key] = 0
		}
		for _, rel := range entityRelations(p.World, *c) {
			// Every child of a relation is ordered after its parent. Taking only
			// the first child left the rest with no incoming edge, so a second
			// detail row could be emitted before the header it belongs to. The
			// reference store applied children in declaration order anyway, which
			// hid this; a database with a foreign key refuses the row instead.
			for _, childKey := range childKeysFor(rel) {
				graph[c.Key] = append(graph[c.Key], childKey)
				indegree[childKey]++
			}
		}
	}

	var order []*EntityChange
	queue := make([]*EntityChange, 0, len(all))
	for _, c := range all {
		if indegree[c.Key] == 0 {
			queue = append(queue, c)
		}
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		order = append(order, current)
		for _, parent := range graph[current.Key] {
			indegree[parent]--
			if indegree[parent] == 0 {
				queue = append(queue, flat[parent])
			}
		}
	}

	result := &PlanResult{Order: order}
	if len(order) != len(all) {
		remain := make([]string, 0, len(all)-len(order))
		for _, c := range all {
			found := false
			for _, o := range order {
				if o.Key == c.Key {
					found = true
					break
				}
			}
			if !found {
				remain = append(remain, c.Key)
			}
		}
		sort.Strings(remain)
		result.Cycles = remain
		result.Unreachable = make([]*EntityChange, 0, len(remain))
		for _, c := range all {
			for _, k := range remain {
				if c.Key == k {
					result.Unreachable = append(result.Unreachable, c)
				}
			}
		}
	}
	return result, nil
}

func collect(changes []EntityChange, flat map[string]*EntityChange, all *[]*EntityChange) {
	for i := range changes {
		c := &changes[i]
		if _, exists := flat[c.Key]; exists {
			continue
		}
		flat[c.Key] = c
		*all = append(*all, c)
		collectRelations(c.Relations, flat, all)
		collect(c.Children, flat, all)
	}
}

func collectRelations(rels []RelationChange, flat map[string]*EntityChange, all *[]*EntityChange) {
	for i := range rels {
		r := &rels[i]
		// Every child of a relation is applied, so every child has to be planned
		// too. Taking only the first one left the rest outside plan.Order: the
		// cycle check and the ordering did not cover them, while the store applied
		// them anyway. A relation that carries several children is how X-TEA's
		// header-detail confirmation arrived, with every detail row in one unit.
		for j := range r.Children {
			child := &r.Children[j]
			if _, exists := flat[child.Key]; exists {
				continue
			}
			flat[child.Key] = child
			*all = append(*all, child)
			collect(child.Children, flat, all)
		}
	}
}

func entityRelations(world SemanticWorld, change EntityChange) []RelationChange {
	var out []RelationChange
	for _, ns := range world.Semantics() {
		for _, d := range ns.Data {
			if d.ID != change.Data {
				continue
			}
			for _, r := range d.Relations {
				for _, rel := range change.Relations {
					if rel.Relation != r.ID {
						continue
					}
					out = append(out, rel)
				}
			}
		}
	}
	return out
}

func relationsFromChange(rels []RelationChange) []RelationChange {
	var out []RelationChange
	for _, r := range rels {
		out = append(out, r)
	}
	return out
}

func entityRelationsFromChildren(children []EntityChange) []RelationChange {
	var out []RelationChange
	for _, child := range children {
		out = append(out, relationsFromChange(child.Relations)...)
		out = append(out, entityRelationsFromChildren(child.Children)...)
	}
	return out
}

func childKeyFor(rel RelationChange) string {
	if len(rel.Children) == 0 {
		return ""
	}
	return rel.Children[0].Key
}

// childKeysFor returns the key of every child of a relation. A relation carries
// all of its detail rows, and each one has to be ordered after the parent.
func childKeysFor(rel RelationChange) []string {
	out := make([]string, 0, len(rel.Children))
	for _, child := range rel.Children {
		if child.Key == "" {
			continue
		}
		out = append(out, child.Key)
	}
	return out
}

// Saver executes a planned save unit with hooks, transaction, rollback, and
// optional retry on transient failures.
type Saver struct {
	world        SemanticWorld
	Store        Store
	UnitOfWork   UnitOfWorkTx
	MaxAttempts  int
	BeforeHooks  []Hook
	AfterHooks   []Hook
	FailureHooks []Hook
	Validation   []Hook
	Observer     PersistenceObserver
	Durable      bool
}

// PersistenceObserver performs an independent read after a successful save.
type PersistenceObserver interface {
	Observe(ctx context.Context, unit *SaveUnit, result SaveResult) (PersistenceObservation, error)
}

// PersistenceObservation says which persistence fact was observed.
type PersistenceObservation struct {
	Method string
}

// SaveResultBuilder builds a SaveResult.
type SaveResultBuilder struct {
	result SaveResult
}

// NewSaveResultBuilder starts a fresh builder.
func NewSaveResultBuilder() *SaveResultBuilder {
	return &SaveResultBuilder{result: SaveResult{Persistence: PersistenceNotObserved}}
}

// WithCommitted marks the save as committed.
func (b *SaveResultBuilder) WithCommitted() *SaveResultBuilder {
	b.result.Committed = true
	return b
}

// WithApplied adds applied changes.
func (b *SaveResultBuilder) WithApplied(changes []AppliedChange) *SaveResultBuilder {
	b.result.Applied = append(b.result.Applied, changes...)
	return b
}

// WithWarnings adds non-fatal warnings.
func (b *SaveResultBuilder) WithWarnings(warnings ...string) *SaveResultBuilder {
	b.result.Warnings = append(b.result.Warnings, warnings...)
	return b
}

// WithPersistence sets persistence state.
func (b *SaveResultBuilder) WithPersistence(state PersistenceState) *SaveResultBuilder {
	b.result.Persistence = state
	return b
}

// WithTransactionID sets the transaction id.
func (b *SaveResultBuilder) WithTransactionID(id string) *SaveResultBuilder {
	b.result.TransactionID = id
	return b
}

// Build returns the result.
func (b *SaveResultBuilder) Build() SaveResult {
	return b.result
}

// BuildPtr returns a pointer to the result for convenience.
func (b *SaveResultBuilder) BuildPtr() *SaveResult {
	return &b.result
}

// Save executes the save unit.
func (s *Saver) Save(ctx context.Context, unit *SaveUnit) (*SaveResult, error) {
	if s.Store == nil {
		return nil, &SaveError{Code: "SAVE_STORE_UNAVAILABLE", Message: "no save store is configured"}
	}
	if unit == nil || len(unit.Changes) == 0 {
		return nil, &SaveError{Code: "SAVE_UNIT_EMPTY", Message: "save unit has no changes"}
	}

	world := s.world
	if world == nil {
		world = unit.World
	}
	if world == nil {
		return nil, errors.New("saveunit: saver world is nil")
	}

	plan, err := Planner{World: world}.Plan(unit)
	if err != nil {
		return nil, err
	}
	if len(plan.Cycles) > 0 {
		return nil, &SaveError{Code: "SAVE_CYCLE", Message: fmt.Sprintf("save changes contain a dependency cycle: %s", strings.Join(plan.Cycles, ", "))}
	}

	validation := s.Validation
	if len(validation) == 0 {
		validation = unit.Hooks.Validation
	}
	if err := runHooks(ctx, validation, HookInput{Application: unit.Application, Pattern: unit.Pattern, World: world, Unit: unit}); err != nil {
		return nil, err
	}

	if err := ValidateEmptySets(unit, world); err != nil {
		return nil, err
	}
	// One key written twice in one unit cannot be ordered: the store applies each
	// occurrence in declaration order, so a delete followed by an update revives a
	// partly filled row. Refusing the unit is the fail-closed choice; silently
	// applying the last write would hide the contradiction.
	if duplicates := DuplicateKeys(unit); len(duplicates) > 0 {
		return nil, &SaveError{
			Code:    "SAVE_DUPLICATE_KEY",
			Message: fmt.Sprintf("one save unit contains the same key more than once: %s", strings.Join(duplicates, ", ")),
		}
	}

	if s.MaxAttempts <= 0 {
		s.MaxAttempts = 1
	}

	var last *SaveResult
	var lastErr error
	for attempt := 0; attempt < s.MaxAttempts; attempt++ {
		last, lastErr = s.attemptSave(ctx, unit, plan, world)
		if lastErr == nil {
			return last, nil
		}
		if !isTransientSaveError(lastErr) {
			return last, lastErr
		}
		failure := s.FailureHooks
		if len(failure) == 0 {
			failure = unit.Hooks.OnFailure
		}
		if attempt+1 < s.MaxAttempts {
			_ = runHooks(ctx, failure, HookInput{Application: unit.Application, Pattern: unit.Pattern, World: world, Unit: unit})
		}
	}
	return last, lastErr
}

// checkDetailDigests compares every stated detail-set digest with the stored one
// inside the caller's transaction. A mismatch is a business conflict with no
// effect; a store without the capability is a refusal, because a declared guard
// that cannot be honoured must not be dropped.
func (s *Saver) checkDetailDigests(ctx context.Context, unit *SaveUnit, tx Transaction) error {
	var reader DetailDigestReader
	for _, change := range unit.Changes {
		for _, relation := range change.Relations {
			if relation.ExpectedDetailDigest == "" {
				continue
			}
			if reader == nil {
				detailed, ok := s.Store.(DetailDigestReader)
				if !ok {
					return &SaveError{
						Code:    "SAVE_DETAIL_DIGEST_UNSUPPORTED",
						Message: fmt.Sprintf("the change states a detail-set digest for relation %s, but the store cannot read one; the declared guard is not dropped silently", relation.Relation),
					}
				}
				reader = detailed
			}
			current, err := reader.DetailDigest(ctx, DetailSetRef{
				Relation:  relation.Relation,
				Target:    relation.Target,
				Parent:    change.Data,
				ParentKey: change.Key,
			}, tx)
			var refused *SaveError
			if errors.As(err, &refused) {
				return refused // a missing header is not a failed read
			}
			if err != nil {
				return &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: err}
			}
			if current != relation.ExpectedDetailDigest {
				return &SaveError{
					Code: "SAVE_DETAIL_DIGEST_CONFLICT",
					Message: fmt.Sprintf("the detail set %s of %s %s changed after the caller read it; re-read the set and retry",
						relation.Relation, change.Data, change.Key),
				}
			}
		}
	}
	return nil
}

func (s *Saver) attemptSave(ctx context.Context, unit *SaveUnit, plan *PlanResult, world SemanticWorld) (*SaveResult, error) {
	snapshot, err := snapshotKeys(plan.Order, s.Store)
	if err != nil {
		return nil, err
	}

	tx, err := s.UnitOfWork.Begin(ctx)
	if err != nil {
		return nil, &SaveError{Code: "SAVE_TRANSACTION_BEGIN_FAILED", Message: err.Error(), Cause: err}
	}

	before := s.BeforeHooks
	if len(before) == 0 {
		before = unit.Hooks.BeforeSave
	}
	if err := runHooks(ctx, before, HookInput{Application: unit.Application, Pattern: unit.Pattern, World: world, Unit: unit, Snapshot: snapshot}); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}

	// A unit that carries an operation identity needs a recorder. The check sits
	// before any write: a store that cannot record the confirmed result must
	// refuse while the refusal still has no effect, not after the rows are stored.
	var recorder ReceiptRecorder
	if unit.OperationID != "" {
		detailed, ok := s.Store.(ReceiptRecorder)
		if !ok {
			_ = tx.Rollback(ctx)
			return nil, &SaveError{
				Code:    "SAVE_RECEIPT_UNSUPPORTED",
				Message: "the save carries an operation identity, but the store cannot record a confirmed result; the declared receipt is not dropped silently",
			}
		}
		recorder = detailed
	}

	// A change that states the detail-set digest it read is compared here, inside
	// the same transaction that applies the change. A store that cannot read the
	// digest refuses instead of applying the change unguarded.
	if err := s.checkDetailDigests(ctx, unit, tx); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}

	snapshotOut, applied, applyErr := s.Store.ApplyChanges(ctx, unit, tx)
	if applyErr != nil {
		_ = tx.Rollback(ctx)
		failure := s.FailureHooks
		if len(failure) == 0 {
			failure = unit.Hooks.OnFailure
		}
		_ = runHooks(ctx, failure, HookInput{Application: unit.Application, Pattern: unit.Pattern, World: world, Unit: unit, Snapshot: snapshot})
		var hookErr *HookFailure
		if errors.As(applyErr, &hookErr) {
			return NewSaveResultBuilder().BuildPtr(), applyErr
		}
		var saveErr *SaveError
		if errors.As(applyErr, &saveErr) {
			return NewSaveResultBuilder().BuildPtr(), saveErr
		}
		return NewSaveResultBuilder().BuildPtr(), &SaveError{Code: "SAVE_APPLY_FAILED", Message: applyErr.Error(), Cause: applyErr}
	}
	if snapshotOut != nil {
		snapshot = snapshotOut
	}

	if err := tx.Commit(ctx); err != nil {
		_ = tx.Rollback(ctx)
		// Only the database's own answer proves the rollback. A transaction that
		// says its effect is unknown keeps that, whatever error it wraps.
		if sqlgen.RefusedAtCommit(err) && !failure.EffectMayBeUnknown(err) {
			return NewSaveResultBuilder().BuildPtr(), classifyPostgresRefusal(err)
		}
		return NewSaveResultBuilder().BuildPtr(), &SaveError{Code: "SAVE_TRANSACTION_COMMIT_FAILED", Message: err.Error(), Cause: err, EffectUnknown: true}
	}

	// The rows are committed at this point. If the confirmed-result record
	// cannot be written, the effect is unknown rather than absent: a caller must
	// look the operation up instead of retrying it blind.
	if recorder != nil {
		if err := recorder.RecordReceipt(ctx, SaveReceipt{
			OperationID: unit.OperationID,
			Owner:       unit.Owner,
			Generation:  unit.Generation,
			Application: unit.Application,
			Pattern:     unit.Pattern,
			Applied:     applied,
		}); err != nil {
			// Report what was applied, so a caller can see the rows are stored
			// even though the record is missing.
			return NewSaveResultBuilder().WithApplied(applied).WithCommitted().BuildPtr(),
				&SaveError{Code: "SAVE_RECEIPT_FAILED", Message: err.Error(), Cause: err, EffectUnknown: true}
		}
	}

	after := s.AfterHooks
	if len(after) == 0 {
		after = unit.Hooks.AfterSave
	}
	_ = runHooks(ctx, after, HookInput{Application: unit.Application, Pattern: unit.Pattern, World: world, Unit: unit, Snapshot: snapshot})

	observation := PersistenceNotObserved
	if s.Durable && s.Observer != nil {
		obs, err := s.Observer.Observe(ctx, unit, NewSaveResultBuilder().WithApplied(applied).WithCommitted().Build())
		if err == nil && obs.Method != "" {
			observation = toPersistenceState(obs.Method)
		}
	}

	return NewSaveResultBuilder().WithApplied(applied).WithCommitted().WithPersistence(observation).BuildPtr(), nil
}

func snapshotKeys(ops []*EntityChange, store Store) (StoreSnapshot, error) {
	keys := make([]EntityKey, 0, len(ops))
	for _, op := range ops {
		keys = append(keys, EntityKey{Data: op.Data, Key: op.Key})
		for _, rel := range op.Relations {
			if len(rel.Children) > 0 {
				keys = append(keys, EntityKey{Data: rel.Target, Key: rel.Children[0].Key})
				keys = append(keys, collectChildKeys(rel.Children)...)
			}
		}
		keys = append(keys, collectChildKeys(op.Children)...)
	}
	snap, err := store.ReadSnapshot(keys)
	if err != nil {
		return nil, err
	}
	if snap == nil {
		snap = StoreSnapshot{}
	}
	return snap, nil
}

func collectChildKeys(children []EntityChange) []EntityKey {
	var out []EntityKey
	for i := range children {
		c := &children[i]
		out = append(out, EntityKey{Data: c.Data, Key: c.Key})
		out = append(out, collectChildKeys(c.Children)...)
		for _, rel := range c.Relations {
			if len(rel.Children) > 0 {
				out = append(out, EntityKey{Data: rel.Target, Key: rel.Children[0].Key})
				out = append(out, collectChildKeys(rel.Children)...)
			}
		}
	}
	return out
}

func runHooks(ctx context.Context, hooks []Hook, input HookInput) error {
	for _, h := range hooks {
		res := h.Run(ctx, input)
		if !res.Allow {
			return &HookFailure{Code: hookCode(h.ID()), Message: res.Message}
		}
	}
	return nil
}

func hookCode(id string) string {
	if id == "" {
		return "SAVE_HOOK_DENIED"
	}
	upper := strings.ToUpper(strings.ReplaceAll(id, "-", "_"))
	if !strings.HasPrefix(upper, "SAVE_HOOK_") {
		upper = "SAVE_HOOK_" + upper
	}
	return upper
}

// A save whose outcome is unknown is not transient: saving again may write twice.
func isTransientSaveError(err error) bool {
	var saveErr *SaveError
	return errors.As(err, &saveErr) && saveErr.Retryable() == failure.Retryable
}

func toPersistenceState(method string) PersistenceState {
	switch strings.ToLower(method) {
	case "receipt":
		return PersistenceReceiptObserved
	case "resource":
		return PersistenceResourceObserved
	default:
		return PersistenceNotObserved
	}
}

// SaveError is a structured save boundary failure.
type SaveError struct {
	Code          string
	Message       string
	Cause         error
	EffectUnknown bool
}

func (e *SaveError) Error() string {
	if e.Cause != nil {
		return e.Code + ": " + e.Message + " (" + e.Cause.Error() + ")"
	}
	return e.Code + ": " + e.Message
}

func (e *SaveError) Unwrap() error { return e.Cause }

// RequiredFieldMissing records a required field that was not supplied in an
// update, distinguishing that from an explicit NULL assignment.
type RequiredFieldMissing struct {
	Data  core.CanonicalID
	Field core.CanonicalID
	Key   string
}

func (e *RequiredFieldMissing) Error() string {
	return fmt.Sprintf("saveunit: required field missing for %s key=%s field=%s", e.Data, e.Key, e.Field)
}

// ConstraintViolation records a model-derived constraint failure.
type ConstraintViolation struct {
	Data       core.CanonicalID
	Constraint string
	Key        string
	Cause      error
}

func (e *ConstraintViolation) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("saveunit: constraint violated for %s key=%s constraint=%s (%s)", e.Data, e.Key, e.Constraint, e.Cause.Error())
	}
	return fmt.Sprintf("saveunit: constraint violated for %s key=%s constraint=%s", e.Data, e.Key, e.Constraint)
}

// UnchangedField records an attempt to change an immutable field.
type UnchangedField struct {
	Data  core.CanonicalID
	Field core.CanonicalID
	Key   string
}

func (e *UnchangedField) Error() string {
	return fmt.Sprintf("saveunit: immutable field changed for %s key=%s field=%s", e.Data, e.Key, e.Field)
}

// A change of an immutable field is a business rejection: the requested change
// does not hold against the stored state, and sending it again answers the same
// way. It carries no effect, because the change was not applied.
func (e *UnchangedField) FailureCode() string { return "IMMUTABLE_FIELD_CHANGED" }
func (e *UnchangedField) FailureMessage() string {
	return fmt.Sprintf("immutable attribute %s cannot change", e.Field)
}
func (e *UnchangedField) FailureCause() error            { return nil }
func (e *UnchangedField) Kind() failure.Kind             { return failure.BusinessRejection }
func (e *UnchangedField) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (e *UnchangedField) HasEffectUnknown() bool         { return false }

var _ failure.Failure = (*UnchangedField)(nil)

// EmptySetReplacement records replacement of a populated relation with an empty
// set, when the relation did not declare an empty policy that allows it.
type EmptySetReplacement struct {
	Data        core.CanonicalID
	Relation    core.CanonicalID
	Key         string
	EmptyPolicy string
}

func (e *EmptySetReplacement) Error() string {
	return fmt.Sprintf("saveunit: empty set replacement not allowed for %s key=%s relation=%s emptyPolicy=%s", e.Data, e.Key, e.Relation, e.EmptyPolicy)
}

// MergePatchSet applies a sparse patch onto current values, preserving
// unchanged fields and distinguishing explicit deletes, NULLs, missing, and
// unchanged sentinels.
func MergePatchSet(current map[string]*string, patch PatchSet) map[string]*string {
	out := make(map[string]*string, len(current))
	for k, v := range current {
		out[k] = copyPtr(v)
	}
	if patch == nil {
		return out
	}
	for field, change := range patch {
		if change.Unchanged {
			continue
		}
		if change.Delete {
			delete(out, field)
			continue
		}
		if change.SetNull {
			out[field] = nil
			continue
		}
		if change.Value == nil {
			delete(out, field)
			continue
		}
		out[field] = copyPtr(change.Value)
	}
	return out
}

func copyPtr(v *string) *string {
	if v == nil {
		return nil
	}
	clone := *v
	return &clone
}

// DiffPatchSet returns true when the patch set contains a meaningful change
// against current values. Missing fields, unchanged sentinels, and identical
// values are not meaningful changes.
func DiffPatchSet(current map[string]*string, patch PatchSet) bool {
	if len(patch) == 0 {
		return false
	}
	for field, change := range patch {
		if change.Unchanged {
			continue
		}
		if change.Delete {
			if _, ok := current[field]; ok {
				return true
			}
			continue
		}
		if change.SetNull {
			if _, ok := current[field]; ok {
				return true
			}
			continue
		}
		if change.Value == nil {
			continue
		}
		if existing, ok := current[field]; !ok || existing == nil || *existing != *change.Value {
			return true
		}
	}
	return false
}

// DuplicateKeys returns the keys that appear more than once in one save unit.
//
// The store applies each occurrence in declaration order, so two occurrences of one
// key are two writes to one row: an update after a delete reads the delete as "no
// current value" and the row comes back partly filled. Planning cannot order
// something that is written twice, so the unit is refused rather than half-applied.
//
// The check walks the top level, the entity children and the relation children, the
// same places the store applies.
func DuplicateKeys(unit *SaveUnit) []string {
	seen := map[string]int{}
	for _, key := range walkKeys(unit.Changes) {
		seen[key]++
	}
	duplicates := make([]string, 0, len(seen))
	for key, count := range seen {
		if count > 1 {
			duplicates = append(duplicates, key)
		}
	}
	sort.Strings(duplicates)
	return duplicates
}

func walkKeys(changes []EntityChange) []string {
	out := make([]string, 0, len(changes))
	for _, change := range changes {
		out = append(out, change.Key)
		out = append(out, walkKeys(change.Children)...)
		for _, relation := range change.Relations {
			out = append(out, walkKeys(relation.Children)...)
		}
	}
	return out
}

// ValidateEmptySets rejects replacement of a relation with an empty set when
// the relation is effectively required.
func ValidateEmptySets(unit *SaveUnit, world SemanticWorld) error {
	if world == nil {
		return nil
	}
	return validateEmpty(unit.Changes, world)
}

func validateEmpty(changes []EntityChange, world SemanticWorld) error {
	for _, change := range changes {
		for _, rel := range change.Relations {
			if rel.Kind != ChangeKindDelete && len(rel.Children) == 0 {
				data := lookupData(world, change.Data)
				relation := lookupRelation(data, rel.Relation)
				if relation == nil {
					continue
				}
				if relation.Cardinality == semantic.CardinalityOne && rel.Kind != ChangeKindDelete {
					return &EmptySetReplacement{Data: change.Data, Relation: rel.Relation, Key: change.Key, EmptyPolicy: string(semantic.EmptyPolicyDeny)}
				}
			}
			if err := validateEmpty(rel.Children, world); err != nil {
				return err
			}
		}
		if err := validateEmpty(change.Children, world); err != nil {
			return err
		}
	}
	return nil
}

func lookupData(world SemanticWorld, id core.CanonicalID) semantic.Data {
	for _, ns := range world.Semantics() {
		for _, d := range ns.Data {
			if d.ID == id {
				return d
			}
		}
	}
	return semantic.Data{}
}

func lookupRelation(data semantic.Data, id core.CanonicalID) *semantic.Relation {
	for i := range data.Relations {
		if data.Relations[i].ID == id {
			return &data.Relations[i]
		}
	}
	return nil
}

// StableOperationID returns a deterministic operation id for idempotency.
func StableOperationID(change *EntityChange) string {
	parts := []string{string(change.Kind), string(change.Data), change.Key}
	for _, rel := range change.Relations {
		parts = append(parts, stableRelationID(rel)...)
	}
	parts = append(parts, stableChildIDs(change.Children)...)
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

func stableRelationID(rel RelationChange) []string {
	parts := []string{string(rel.Kind), string(rel.Relation), rel.Key}
	if len(rel.Children) > 0 {
		parts = append(parts, stableChildIDs(rel.Children)...)
	}
	sort.Strings(parts)
	return parts
}

func stableChildIDs(children []EntityChange) []string {
	var out []string
	for i := range children {
		out = append(out, StableOperationID(&children[i]))
	}
	sort.Strings(out)
	return out
}

// HookInputBuilder builds a HookInput for tests and adapters.
type HookInputBuilder struct {
	Application core.CanonicalID
	Pattern     core.CanonicalID
	World       SemanticWorld
	Unit        *SaveUnit
	Snapshot    StoreSnapshot
}

// NewHookInputBuilder creates a builder.
func NewHookInputBuilder() *HookInputBuilder {
	return &HookInputBuilder{}
}

// WithApplication sets application.
func (b *HookInputBuilder) WithApplication(app core.CanonicalID) *HookInputBuilder {
	b.Application = app
	return b
}

// WithPattern sets pattern.
func (b *HookInputBuilder) WithPattern(pattern core.CanonicalID) *HookInputBuilder {
	b.Pattern = pattern
	return b
}

// WithWorld sets world.
func (b *HookInputBuilder) WithWorld(world SemanticWorld) *HookInputBuilder {
	b.World = world
	return b
}

// WithUnit sets save unit.
func (b *HookInputBuilder) WithUnit(unit *SaveUnit) *HookInputBuilder {
	b.Unit = unit
	return b
}

// WithSnapshot sets snapshot.
func (b *HookInputBuilder) WithSnapshot(snapshot StoreSnapshot) *HookInputBuilder {
	b.Snapshot = snapshot
	return b
}

// Build returns HookInput.
func (b *HookInputBuilder) Build() HookInput {
	return HookInput{Application: b.Application, Pattern: b.Pattern, World: b.World, Unit: b.Unit, Snapshot: b.Snapshot}
}

// SaverOption customizes a Saver.
type SaverOption func(*Saver)

// WithStore sets the save store.
func WithStore(store Store) SaverOption {
	return func(s *Saver) { s.Store = store }
}

// WithUnitOfWork sets the transaction factory.
func WithUnitOfWork(uow UnitOfWorkTx) SaverOption {
	return func(s *Saver) { s.UnitOfWork = uow }
}

// WithMaxAttempts sets how often a transient failure is tried. A save whose
// outcome is unknown is never repeated.
func WithMaxAttempts(n int) SaverOption {
	return func(s *Saver) { s.MaxAttempts = n }
}

// WithBeforeHooks sets before-save hooks.
func WithBeforeHooks(hooks []Hook) SaverOption {
	return func(s *Saver) { s.BeforeHooks = hooks }
}

// WithAfterHooks sets after-save hooks.
func WithAfterHooks(hooks []Hook) SaverOption {
	return func(s *Saver) { s.AfterHooks = hooks }
}

// WithFailureHooks sets on-failure hooks.
func WithFailureHooks(hooks []Hook) SaverOption {
	return func(s *Saver) { s.FailureHooks = hooks }
}

// WithValidationHooks sets validation hooks.
func WithValidationHooks(hooks ...Hook) SaverOption {
	return func(s *Saver) { s.Validation = hooks }
}

// WithObserver sets the persistence observer.
func WithObserver(observer PersistenceObserver) SaverOption {
	return func(s *Saver) { s.Observer = observer }
}

// WithDurable sets durable observation.
func WithDurable(durable bool) SaverOption {
	return func(s *Saver) { s.Durable = durable }
}

// WithWorld sets the semantic world for ordering.
func WithWorld(world SemanticWorld) SaverOption {
	return func(s *Saver) { s.world = world }
}

// NewSaver creates a Saver from options.
func NewSaver(opts ...SaverOption) *Saver {
	s := &Saver{}
	for _, opt := range opts {
		opt(s)
	}
	return s
}
