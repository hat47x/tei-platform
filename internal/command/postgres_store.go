package command

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// PostgresDataExecutor は、宣言された効果を実 PostgreSQL へ適用する実行器である。
//
// 参照実装の ReferenceDataExecutor と同じ契約（Executor）を満たし、違うのは
// 保存先だけである。参照実装は Process 内のメモリへ書くので、プロセス終了と
// ともに消える。この実行器は汎用保存機構（internal/saveunit）を通して
// 実DBの取引で書くので、書込みは単位として確定し、失敗すれば全行が残らない。
//
// アプリ側が書かないもの: 表名、列名、SQL、キーの並び。.keyLabel は
// 属性の局所名（"course_id" など）であり、これは呼び出し側が入力として使う
// 名前そのものである。キーの属性の並びは候補キー（無ければ主キー）から
// 導出するので、アプリケーション側が入れるBusinessKeyの並びを使わなくてよい。
type PostgresDataExecutor struct {
	World ir.World
	// Store は実DBの Store。World の永続化マッピングから導出して組み立てる。
	Store *saveunit.PostgresStore
	// Saver は保存単位を実行する。nil なら Store から組み立てる。
	Saver *saveunit.Saver
	// FixedValues are attribute values the server binds, such as a declared
	// transition target. A Capability need not declare them as inputs. They are
	// deliberately not part of Request, so no caller can state them.
	FixedValues map[core.CanonicalID]string
	// ScopeValues are stored support-column values the server binds from the
	// verified business context. Their keys name relation source attributes
	// declared by the target's RelationStorage mapping; they are not writable
	// inputs and are compared in the same UPDATE as the row key, source state
	// and business version. A caller cannot state them.
	ScopeValues map[core.CanonicalID]string
	// ConfirmInTransaction runs first in the transaction that applies the save.
	// The server uses it to confirm that the granted permission is still current;
	// an error refuses the save with nothing written. Return an ExecutionError
	// with code COMMAND_UNAUTHORIZED only when the permission is not current; any
	// other error is reported as COMMAND_TRANSACTION_BEGIN_FAILED, a technical
	// failure that wrote nothing.
	// The transaction is READ COMMITTED when the save compares the shown detail
	// rows, and otherwise keeps the database's default isolation. So the check
	// must lock the permission rows it reads (FOR UPDATE) and must not commit. An
	// Executor that wraps this one may have written first, so the Invoker reports
	// either answer as a failed execution.
	ConfirmInTransaction func(context.Context, *sql.Tx, Request) error
}

// Execute は要求された宣言効果を一つの保存単位として実DBへ適用する。
func (e PostgresDataExecutor) Execute(ctx context.Context, request Request) (Result, error) {
	if e.Store == nil {
		return Result{}, fmt.Errorf("the PostgreSQL store is not configured")
	}
	capability := findCapability(e.World, request.Capability)
	if capability == nil {
		return Result{}, fmt.Errorf("capability %s is not defined", request.Capability)
	}
	if capability.Effect == nil {
		return Result{}, fmt.Errorf("capability %s declares no effect", request.Capability)
	}
	// A guard the call cannot satisfy is refused; saving would drop it silently.
	guarded := capability.DetailGuard != ""
	switch {
	case guarded && request.DetailDigest == "":
		return Result{}, invalidExpectedInput("capability %s declares detailGuard %q, which requires comparing a detail-set digest, but the request states none", request.Capability, capability.DetailGuard)
	case guarded && (capability.Effect.Kind != semantic.DataEffectUpdate || len(request.Rows) != 0):
		return Result{}, saveunit.DetailDigestUnsupported(fmt.Sprintf("capability %s declares detailGuard %q; the PostgreSQL executor compares it only for an update of the header alone", request.Capability, capability.DetailGuard))
	case guarded && e.Saver != nil:
		// The comparison needs this executor's own READ COMMITTED transaction.
		return Result{}, saveunit.DetailDigestUnsupported("detailGuard is not supported with a separately configured saveunit.Saver; use the executor's PostgreSQL store")
	case !guarded && request.DetailDigest != "":
		return Result{}, invalidExpectedInput("capability %s declares no detailGuard, so the stated detail-set digest would not be compared", request.Capability)
	}
	if (len(e.ScopeValues) != 0 || e.ConfirmInTransaction != nil) && e.Saver != nil {
		// Scope values are enforced by the executor's own PostgreSQL save path.
		// An explicitly configured Saver can hold another Store whose updates
		// do not compare ExpectedState, so accepting this wiring could silently
		// drop the verified business scope.
		return Result{}, fmt.Errorf("scope expectations are not supported with a separately configured saveunit.Saver; use the executor's PostgreSQL store")
	}
	if err := refuseUnboundTransition(e.World, request, e.FixedValues); err != nil {
		return Result{}, err
	}

	plan, err := applicationview.BuildCommandPlan(e.World, request.Application, request.Pattern, request.Capability, request.Inputs)
	if err != nil {
		return Result{}, err
	}

	// A value outside the closed domain its attribute's type declares is a
	// business refusal. The reference executor refuses it; a route that skipped
	// it would accept a different set of business values for the same accepted
	// Application, which the parity principle forbids
	// (plan/design/CROSS_ROUTE_FUNCTIONAL_PARITY_AND_TEST_DERIVATION.md §1).
	if err := checkValueDomains(e.World, plan); err != nil {
		return Result{}, err
	}
	values, err := postgresAttributeValues(e.World, plan, capability.Effect.Data)
	if err != nil {
		return Result{}, err
	}
	if err := mergeFixedValues(e.World, capability.Effect, values, e.FixedValues); err != nil {
		return Result{}, err
	}
	change, err := postgresEntityChange(e.World, capability.Effect, values)
	if err != nil {
		return Result{}, err
	}
	for _, input := range plan.Inputs {
		if input.Null {
			change.Fields[string(input.Attribute)] = saveunit.FieldChange{SetNull: true}
		}
	}
	if err := applyPostgresExpectations(e.World, capability.Effect, change, request, nil); err != nil {
		return Result{}, err
	}
	if err := applyPostgresScopeValues(e.World, capability.Effect, change, e.ScopeValues); err != nil {
		return Result{}, err
	}

	// The caller's rows are detail lines of the parent the effect names. They
	// join the same save unit, so a failure in any row leaves no row behind.
	// The detail Data is the relation target the pattern's header-detail
	// contract names; without one, rows have nowhere declared to go.
	if len(request.Rows) > 0 {
		rowsTarget, ok := headerDetailChildData(e.World, request.Application, request.Pattern, capability.Effect.Data)
		if !ok {
			return Result{}, fmt.Errorf("%s declares no header-detail relation to a detail Data, so rows have nowhere to be applied", capability.Effect.Data)
		}
		children, err := postgresRowsToChildren(e.World, capability.Effect.Data, rowsTarget, request.Rows)
		if err != nil {
			return Result{}, err
		}
		change.Children = append(change.Children, children...)
	}

	// An update must not change an attribute the meaning declares immutable.
	// The reference executor refuses this (checkImmutableInputs); a route that
	// skipped it would let the same accepted Application change a different set
	// of business values depending on which executor ran it, which the parity
	// principle forbids (plan/design/CROSS_ROUTE_FUNCTIONAL_PARITY_AND_TEST_DERIVATION.md §1).
	// The comparison is against the stored row, read before the save unit is
	// applied.
	if capability.Effect.Kind == semantic.DataEffectUpdate {
		if err := e.Store.CheckImmutableChange(*change); err != nil {
			return Result{}, err
		}
	}

	// A create whose candidate-key values already appear on another stored row
	// is refused here too. The reference executor refuses it; the declared
	// candidate key is not a physical unique constraint (`desired-schema`
	// derives constraints only from the persistence Mapping), so the table has
	// to be read rather than trusting the server to refuse the row.
	if capability.Effect.Kind == semantic.DataEffectCreate {
		if err := e.Store.CandidateKeyConflict(
			capability.Effect.Data,
			candidateKeyValues(values), candidateKeyAttributes(e.World, capability.Effect.Data),
		); err != nil {
			return Result{}, err
		}
	}

	begin := e.Store.UnitOfWork
	if guarded {
		relation, err := guardedDetailRelation(e.World, capability.Effect.Data)
		if err != nil {
			return Result{}, saveunit.DetailDigestUnsupported(err.Error())
		}
		change.Relations = append(change.Relations, saveunit.RelationChange{
			Relation: relation.ID, Target: relation.Target, Kind: saveunit.ChangeKindUpdate,
			ExpectedDetailDigest: request.DetailDigest,
		})
		begin = e.Store.ReadCommittedUnitOfWork
	}

	saver := e.Saver
	if saver == nil {
		unitOfWork := begin()
		if e.ConfirmInTransaction != nil {
			unitOfWork = begin(markRefusal(e.ConfirmInTransaction, request))
		}
		saver = saveunit.NewSaver(
			saveunit.WithStore(e.Store),
			saveunit.WithUnitOfWork(unitOfWork),
			saveunit.WithWorld(WorldSemantics{World: e.World}),
		)
	}
	unit := &saveunit.SaveUnit{
		Application: request.Application,
		Pattern:     request.Pattern,
		World:       WorldSemantics{World: e.World},
		Changes:     []saveunit.EntityChange{*change},
	}
	if _, err := saver.Save(ctx, unit); err != nil {
		return Result{}, err
	}

	applied := []AppliedOperation{{Kind: capability.Effect.Kind, Data: capability.Effect.Data, Key: saveunit.KeyText(change.Key)}}
	result := Result{Effect: capability.Effect, Applied: applied}
	switch len(capability.Outcomes) {
	case 0:
	case 1:
		outcome := capability.Outcomes[0]
		result.Outcome = &outcome
	default:
		result.OutcomeUndetermined = fmt.Sprintf(
			"capability %s declares %d outcomes and no declared rule selects one",
			capability.ID, len(capability.Outcomes),
		)
	}
	return result, nil
}

// findCapability は World の宣言から要求された能力を探す。
func findCapability(world ir.World, id core.CanonicalID) *semantic.Capability {
	for i := range world.Semantics {
		for j := range world.Semantics[i].Capabilities {
			if world.Semantics[i].Capabilities[j].ID == id {
				return &world.Semantics[i].Capabilities[j]
			}
		}
	}
	return nil
}

func guardedDetailRelation(world ir.World, header core.CanonicalID) (semantic.Relation, error) {
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID == header {
				return semantic.GuardedDetailRelation(data)
			}
		}
	}
	return semantic.Relation{}, fmt.Errorf("%s is not declared, so its detail set cannot be compared", header)
}

// candidateKeyValues turns the create's values into the map the candidate-key
// check reads. The identity key's values are included: they are not among the
// patch fields, and a candidate key is checked whether or not it is the identity.
func candidateKeyValues(values map[core.CanonicalID]string) map[core.CanonicalID]*string {
	out := make(map[core.CanonicalID]*string, len(values))
	for attribute, value := range values {
		out[attribute] = &value
	}
	return out
}

// candidateKeyAttributes collects the attribute lists of the candidate keys one
// Data declares. An empty result means the meaning declares no candidate key,
// so no uniqueness is claimed and nothing is checked.
func candidateKeyAttributes(world ir.World, data core.CanonicalID) [][]core.CanonicalID {
	var out [][]core.CanonicalID
	for _, namespace := range world.Semantics {
		for _, d := range namespace.Data {
			if d.ID != data {
				continue
			}
			for _, candidate := range d.CandidateKeys {
				out = append(out, candidate.Attributes)
			}
		}
	}
	return out
}

// refuseUnboundTransition refuses a Capability that a declared transition of
// any application runs, unless the call states the source state and the executor
// was bound to the target of exactly one transition of the request's application.
// An entry that binds nothing (tei view, a run-plan) also applies no source
// state and no guard, so it must not write a state the declaration would refuse.
//
// request.Application does not decide whether a transition governs the write:
// the caller of an entry chooses it. It only says whose transition is bound.
func refuseUnboundTransition(world ir.World, request Request, fixed map[core.CanonicalID]string) error {
	var governed []core.CanonicalID
	var matched []core.CanonicalID
	for _, app := range world.Applications {
		for _, pattern := range app.Patterns {
			if pattern.Transition == nil || pattern.Capability != request.Capability {
				continue
			}
			governed = append(governed, pattern.ID)
			transition := pattern.Transition
			from := request.ExpectedState[string(transition.Attribute)]
			if app.ID == request.Application && transition.Attribute != "" && transition.To != "" &&
				fixed[transition.Attribute] == transition.To && from != nil && *from == transition.From {
				matched = append(matched, pattern.ID)
			}
		}
	}
	switch {
	case len(governed) == 0:
		return nil
	case len(matched) == 1:
		return nil
	case len(matched) > 1:
		return invalidExpectedInput("capability %s runs %d declared transitions of application %s with the stated source and bound target; the binding does not identify one operation", request.Capability, len(matched), request.Application)
	default:
		return invalidExpectedInput("capability %s runs a declared transition; this entry does not bind its source state and fixed target and cannot apply its guards", request.Capability)
	}
}

// mergeFixedValues adds the server-bound values to the values the caller's
// inputs resolved to. A value that cannot be written as stated is refused.
func mergeFixedValues(world ir.World, effect *semantic.DataEffect, values, fixed map[core.CanonicalID]string) error {
	if len(fixed) == 0 {
		return nil
	}
	if effect.Kind != semantic.DataEffectUpdate {
		return fmt.Errorf("fixed values apply only to an update of %s, not to %s", effect.Data, effect.Kind)
	}
	mapping, ok := persistenceMappingFor(world, effect.Data)
	if !ok {
		return fmt.Errorf("%s has no persistence mapping, so the effect has nowhere to be applied", effect.Data)
	}
	mapped := map[core.CanonicalID]bool{}
	for _, column := range mapping.Columns {
		mapped[column.Attribute] = true
	}
	mapped[mapping.VersionAttribute] = false
	keyAttributes, err := keyAttributesFor(world, effect.Data, mapping)
	if err != nil {
		return err
	}
	for _, attribute := range keyAttributes {
		mapped[attribute] = false
	}
	attributes := dataAttributes(world, effect.Data)
	inputs := make([]applicationview.CommandPlanInput, 0, len(fixed))
	for attribute, value := range fixed {
		declared, ok := attributes[attribute]
		if !ok || !mapped[attribute] {
			return fmt.Errorf("%s cannot be a fixed value of %s: it must be a stored attribute other than the key and the row version", attribute, effect.Data)
		}
		if stated, ok := values[attribute]; ok && stated != value {
			return fmt.Errorf("%s is fixed to %q and cannot also be written as %q", attribute, value, stated)
		}
		values[attribute] = value
		inputs = append(inputs, applicationview.CommandPlanInput{
			Name: string(attribute), Type: declared.TypeRef, Attribute: attribute, Value: value, Provided: true,
		})
	}
	return checkValueDomains(world, applicationview.CommandPlan{Inputs: inputs})
}

// postgresAttributeValues は、解決済みの入力-plan を「属性→値」の形にする。
//
// command パターンの plan は入力の**名前**しか持たない（属性の解決は
// record などの view 側で行う）。実DBへ書くには、どの属性の値かわからなければ
// ならないので、ここでは名前から属性を決める。決め手は Pattern が宣言した
// 入力の結びつけ（CommandInputBinding）であり、それが無いときは Data の
// 属性の局所名と入力名が一致するものだけを当てる。
func postgresAttributeValues(world ir.World, plan applicationview.CommandPlan, data core.CanonicalID) (map[core.CanonicalID]string, error) {
	bindings := commandInputBindings(world, plan.Application, plan.Pattern, plan.Capability)
	attributes := dataAttributes(world, data)
	out := map[core.CanonicalID]string{}
	for _, input := range plan.Inputs {
		if !input.Provided || input.Null {
			continue
		}
		attribute, ok := bindings[input.Name]
		if !ok {
			attribute, ok = localNameMatch(attributes, input.Name)
		}
		if !ok {
			return nil, fmt.Errorf("input %s does not name an attribute of %s, so the effect has no column to write", input.Name, data)
		}
		out[attribute] = input.Value
	}
	return out, nil
}

// commandInputBindings は、Pattern が宣言した入力の結びつけを読む。
func commandInputBindings(world ir.World, applicationID, patternID, capabilityID core.CanonicalID) map[string]core.CanonicalID {
	out := map[string]core.CanonicalID{}
	for _, application := range world.Applications {
		if application.ID != applicationID {
			continue
		}
		for _, pattern := range application.Patterns {
			if pattern.ID != patternID || pattern.Interaction == nil {
				continue
			}
			for _, command := range pattern.Interaction.Commands {
				if command.Capability != capabilityID {
					continue
				}
				for _, binding := range command.Inputs {
					out[binding.Name] = binding.Attribute
				}
			}
		}
	}
	return out
}

// dataAttributes は Data の属性を ID で引く。
func dataAttributes(world ir.World, data core.CanonicalID) map[core.CanonicalID]semantic.Attribute {
	out := map[core.CanonicalID]semantic.Attribute{}
	for _, namespace := range world.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID != data {
				continue
			}
			for _, attribute := range candidate.Attributes {
				out[attribute.ID] = attribute
			}
		}
	}
	return out
}

// localNameMatch は、入力名と局所名が一致する属性を一つ見つける。
// 二つ以上あれば、どれか一つを選べないので拒否する。
func localNameMatch(attributes map[core.CanonicalID]semantic.Attribute, name string) (core.CanonicalID, bool) {
	var found core.CanonicalID
	count := 0
	for id := range attributes {
		if localAttributeName(id) != name {
			continue
		}
		found = id
		count++
	}
	if count != 1 {
		return "", false
	}
	return found, true
}

// postgresEntityChange は、宣言効果と入力値から保存機構の変更指示を作る。
//
// キーの属性は候補キー（無ければ主キー）から導出する。キーの値は入力が
// 持つ値を使い、足りなければ「どの行か特定できない」として拒否する。黙って
// 別の行へ書くより、その呼び出しを失敗にしたほうが安全である。
func postgresEntityChange(world ir.World, effect *semantic.DataEffect, values map[core.CanonicalID]string) (*saveunit.EntityChange, error) {
	if effect == nil {
		return nil, fmt.Errorf("the capability declares no effect")
	}
	mapping, ok := persistenceMappingFor(world, effect.Data)
	if !ok {
		return nil, fmt.Errorf("%s has no persistence mapping, so the effect has nowhere to be applied", effect.Data)
	}
	keyAttributes, err := keyAttributesFor(world, effect.Data, mapping)
	if err != nil {
		return nil, err
	}
	if len(keyAttributes) == 0 {
		return nil, fmt.Errorf("%s declares no candidate key and no primary key, so a row cannot be addressed", effect.Data)
	}
	parts := make([]saveunit.KeyValue, 0, len(keyAttributes))
	keyAttributeSet := map[core.CanonicalID]bool{}
	for _, attribute := range keyAttributes {
		value, provided := values[attribute]
		if !provided {
			return nil, fmt.Errorf("%s needs the key value of %s to address a row", effect.Data, attribute)
		}
		keyAttributeSet[attribute] = true
		parts = append(parts, saveunit.KeyValue{Attribute: attribute, Value: keySpelling(mapping, attribute, value)})
	}

	fields := saveunit.PatchSet{}
	for attribute, value := range values {
		if keyAttributeSet[attribute] {
			continue
		}
		bound := value
		fields[string(attribute)] = saveunit.FieldChange{Value: &bound}
	}

	kind := saveunit.ChangeKindUpdate
	switch effect.Kind {
	case semantic.DataEffectCreate:
		kind = saveunit.ChangeKindCreate
	case semantic.DataEffectUpdate:
		kind = saveunit.ChangeKindUpdate
	case semantic.DataEffectDelete:
		kind = saveunit.ChangeKindDelete
	default:
		return nil, fmt.Errorf("the effect kind %s cannot be applied by the generic save path", effect.Kind)
	}

	return &saveunit.EntityChange{
		Data:   effect.Data,
		Kind:   kind,
		Key:    saveunit.EncodeKey(parts...),
		Fields: fields,
	}, nil
}

// applyPostgresExpectations moves the caller's read-time preconditions onto the
// save change, apart from the fields that request a new value. The existing
// input namespace carries declarations as expected_version/expectedVersion and
// expected:<attribute>; a typed Request may also state values and SQL NULL
// where the pattern contract needs absence. Both sources are merged rather
// than one silently winning. An expectation on a create is refused, as is an
// undeclared attribute. An update or a delete of a Data whose mapping declares a
// version column must state the version it read; an update of any other Data must
// state the value it read for each attribute it writes.
//
// The mapping's declared version attribute is split out of expected state: its
// value becomes ExpectedVersion and is advanced by the Store in the same UPDATE,
// while ordinary expected values stay in ExpectedState and NULL expectations in
// ExpectedNullState.
func applyPostgresExpectations(world ir.World, effect *semantic.DataEffect, change *saveunit.EntityChange, request Request, declared map[core.CanonicalID]string) error {
	if effect == nil {
		return fmt.Errorf("the capability declares no effect")
	}
	hasExpectation := len(declared) > 0 || len(request.ExpectedState) > 0 || request.ExpectedVersion != nil
	if change.Kind != saveunit.ChangeKindUpdate && change.Kind != saveunit.ChangeKindDelete {
		if hasExpectation {
			return invalidExpectedInput("expected state or version applies only to an update or a delete, but the effect is %s", change.Kind)
		}
		return nil
	}
	mapping, ok := persistenceMappingFor(world, effect.Data)
	if !ok {
		return fmt.Errorf("%s has no persistence mapping, so the effect has nowhere to be applied", effect.Data)
	}
	expected, expectedNull, version, err := resolveExpectations(world, effect, mapping, request, declared)
	if err != nil {
		return err
	}
	if mapping.VersionAttribute != "" && version == nil {
		return invalidExpectedInput("%s declares the version column %s, so an update or a delete must state the version it read", effect.Data, mapping.VersionAttribute)
	}
	change.ExpectedVersion = version
	if change.Kind == saveunit.ChangeKindUpdate {
		written := make([]core.CanonicalID, 0, len(change.Fields))
		for attribute := range change.Fields {
			written = append(written, core.CanonicalID(attribute))
		}
		missing := operations.UnstatedReads(mapping, written, func(attribute core.CanonicalID) bool {
			// The Invoker added the period date from the new input; nobody read it.
			if attribute == request.periodDate {
				return false
			}
			_, stated := expected[attribute]
			return stated || expectedNull[attribute]
		})
		if len(missing) > 0 {
			return invalidExpectedInput("the update of %s does not state the value read for %s; name it as %s%s, or as %s%s if there was none", effect.Data, missing[0], ExpectedStateInputPrefix, missing[0], ExpectedNullInputPrefix, missing[0])
		}
	}
	if len(expected) > 0 {
		change.ExpectedState = expected
	}
	if len(expectedNull) > 0 {
		change.ExpectedNullState = expectedNull
	}
	return nil
}

// resolveExpectations reads the stated preconditions as canonical attributes of
// the effect's Data, with the version split out, and refuses statements that
// contradict each other. It needs only the declarations and the input, so a run
// plan asks it before its first step (CheckInputConflict). A missing version is
// a nil answer, for the caller to judge.
func resolveExpectations(world ir.World, effect *semantic.DataEffect, mapping persistence.Mapping, request Request, declared map[core.CanonicalID]string) (map[core.CanonicalID]string, map[core.CanonicalID]bool, *string, error) {
	attributes := dataAttributes(world, effect.Data)
	expected := map[core.CanonicalID]string{}
	expectedNull := map[core.CanonicalID]bool{}
	setValue := func(attribute core.CanonicalID, value string) error {
		if expectedNull[attribute] {
			return invalidExpectedInput("%s expects %s to be both a value and NULL", effect.Data, attribute)
		}
		if previous, duplicate := expected[attribute]; duplicate && previous != value {
			return invalidExpectedInput("expected state names %s more than once with different values", attribute)
		}
		expected[attribute] = value
		return nil
	}
	setNull := func(attribute core.CanonicalID) error {
		if _, named := expected[attribute]; named {
			return invalidExpectedInput("%s expects %s to be both a value and NULL", effect.Data, attribute)
		}
		expectedNull[attribute] = true
		return nil
	}
	for attribute, value := range declared {
		if _, ok := attributes[attribute]; !ok {
			return nil, nil, nil, invalidExpectedInput("expected state names %s, which is not an attribute of %s", attribute, effect.Data)
		}
		if _, mapped := mappedColumnForAttribute(mapping, attribute); !mapped {
			return nil, nil, nil, invalidExpectedInput("expected state names %s, which the persistence mapping of %s does not store", attribute, effect.Data)
		}
		if err := setValue(attribute, value); err != nil {
			return nil, nil, nil, err
		}
	}
	for name, value := range request.ExpectedState {
		attribute, ok := expectedAttribute(attributes, name)
		if !ok {
			return nil, nil, nil, invalidExpectedInput("expected state names %s, which is not an attribute of %s", name, effect.Data)
		}
		if _, mapped := mappedColumnForAttribute(mapping, attribute); !mapped {
			return nil, nil, nil, invalidExpectedInput("expected state names %s, which the persistence mapping of %s does not store", name, effect.Data)
		}
		if value == nil {
			if err := setNull(attribute); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		if err := setValue(attribute, *value); err != nil {
			return nil, nil, nil, err
		}
	}

	versionAttribute := mapping.VersionAttribute
	if versionAttribute == "" {
		if request.ExpectedVersion != nil {
			return nil, nil, nil, invalidExpectedInput("%s declares no version column, so the expected version cannot be compared", effect.Data)
		}
		return expected, expectedNull, nil, nil
	}
	if expectedNull[versionAttribute] {
		return nil, nil, nil, invalidExpectedInput("%s declares %s as its version column; that required counter cannot be expected NULL", effect.Data, versionAttribute)
	}
	version, hasVersion := expected[versionAttribute]
	if request.ExpectedVersion != nil {
		if hasVersion && version != *request.ExpectedVersion {
			return nil, nil, nil, invalidExpectedInput("%s has two different business versions", effect.Data)
		}
		version = *request.ExpectedVersion
		hasVersion = true
	}
	if !hasVersion {
		return expected, expectedNull, nil, nil
	}
	if column, mapped := mappedColumnForAttribute(mapping, versionAttribute); mapped && column.Storage == persistence.StorageInt64 {
		if _, err := strconv.ParseInt(version, 10, 64); err != nil {
			return nil, nil, nil, invalidExpectedInput("the business version is not an int64 counter for %s", effect.Data)
		}
	}
	delete(expected, versionAttribute)
	return expected, expectedNull, &version, nil
}

// applyPostgresScopeValues adds the server's business-context expectations to
// the same EntityChange. A relation source attribute is not a semantic attribute
// of the target and is therefore not a client expected-state name; it is
// resolved through the target mapping's RelationStorage when the UPDATE is
// built. Calling this after applyPostgresExpectations leaves that boundary's
// validation of caller-supplied attributes unchanged.
func applyPostgresScopeValues(world ir.World, effect *semantic.DataEffect, change *saveunit.EntityChange, scope map[core.CanonicalID]string) error {
	if len(scope) == 0 {
		return nil
	}
	if change.Kind != saveunit.ChangeKindUpdate {
		return invalidExpectedInput("scope expectations apply only to an update, but the effect is %s", change.Kind)
	}
	mapping, ok := persistenceMappingFor(world, effect.Data)
	if !ok {
		return invalidExpectedInput("%s has no persistence mapping for its scope expectations", effect.Data)
	}
	for attribute, value := range scope {
		if _, mapped := mappedColumnForAttribute(mapping, attribute); mapped {
			return invalidExpectedInput("%s maps scope attribute %s both as a normal column and as a relation storage component, so the UPDATE condition is ambiguous", effect.Data, attribute)
		}
		if change.ExpectedNullState[attribute] {
			return invalidExpectedInput("%s expects scope attribute %s to be NULL and also to equal the verified business scope", effect.Data, attribute)
		}
		matches := 0
		for _, storage := range mapping.RelationStorage {
			for _, component := range storage.Components {
				if component.SourceAttribute == attribute {
					matches++
				}
			}
		}
		switch matches {
		case 0:
			return invalidExpectedInput("%s has no relation storage column for scope attribute %s", effect.Data, attribute)
		case 1:
		default:
			return invalidExpectedInput("%s maps scope attribute %s to %d relation storage columns, so the condition is ambiguous", effect.Data, attribute, matches)
		}
		if change.ExpectedState == nil {
			change.ExpectedState = map[core.CanonicalID]string{}
		}
		if prior, present := change.ExpectedState[attribute]; present && prior != value {
			return invalidExpectedInput("%s expects scope attribute %s to have two different values", effect.Data, attribute)
		}
		change.ExpectedState[attribute] = value
	}
	return nil
}

func mappedColumnForAttribute(mapping persistence.Mapping, attribute core.CanonicalID) (persistence.ColumnMapping, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attribute {
			return column, true
		}
	}
	return persistence.ColumnMapping{}, false
}

// expectedAttribute resolves an expected-state key through either the complete
// canonical ID or a unique local name. Two local matches are refused rather
// than choosing one.
func expectedAttribute(attributes map[core.CanonicalID]semantic.Attribute, name string) (core.CanonicalID, bool) {
	if _, ok := attributes[core.CanonicalID(name)]; ok {
		return core.CanonicalID(name), true
	}
	return localNameMatch(attributes, name)
}

// persistence.MappingFor は Data の永続化マッピングを一つ選ぶ。
// 同じ Data が複数あれば、どの表へ書くかを一意に決められないので、
// 推測せずに拒否する。
func persistenceMappingFor(world ir.World, data core.CanonicalID) (persistence.Mapping, bool) {
	var found persistence.Mapping
	seen := false
	for _, mapping := range world.Persistence {
		if mapping.SemanticData != data {
			continue
		}
		if seen {
			return persistence.Mapping{}, false
		}
		found = mapping
		seen = true
	}
	return found, seen
}

// keyAttributesFor は Data の行を識別する属性の並びを返す。選び方は操作の
// 契約と同じ operations.RecordKey に任せ、ここでは選び直さない（#8563）。
func keyAttributesFor(world ir.World, data core.CanonicalID, mapping persistence.Mapping) ([]core.CanonicalID, error) {
	declared := semantic.Data{ID: data}
	for _, namespace := range world.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID == data {
				declared = candidate
			}
		}
	}
	return operations.RecordKey(declared, mapping)
}

// localAttributeName は属性の局所名を返す。呼び出し側が入力に使う名前
// （"course_id"）がこれである。
func localAttributeName(attribute core.CanonicalID) string {
	text := string(attribute)
	if dot := strings.LastIndex(text, "."); dot >= 0 {
		return text[dot+1:]
	}
	return text
}

// WorldSemantics adapts a World to the save mechanism's minimal view.
// It is exported so a caller can hand the loaded World to the store and the
// observer without a second adapter type.
type WorldSemantics struct {
	World ir.World
}

func (w WorldSemantics) Semantics() []semantic.Namespace { return w.World.Semantics }

// PostgresPersistenceObserver observes the stored resource after a committed
// write, so a response can say "persisted" only when a read saw it.
//
// The observation is a read of the stored resource's current value. It is not a
// receipt: nothing here records an operation identity, so the method is a
// resource observation and the response says so.
type PostgresPersistenceObserver struct {
	World ir.World
	Store *saveunit.PostgresStore
}

// Observe re-reads the affected row and reports whether it is there.
func (o PostgresPersistenceObserver) Observe(ctx context.Context, request Request, declared semantic.DataEffect) error {
	if o.Store == nil {
		return errors.New("the PostgreSQL store is not configured")
	}
	key, err := PostgresEffectKey(o.World, request, &declared)
	if err != nil {
		return err
	}
	snapshot, err := o.Store.ReadSnapshot([]saveunit.EntityKey{{Data: declared.Data, Key: key}})
	if err != nil {
		return err
	}
	if _, present := snapshot[saveunit.EntityKey{Data: declared.Data, Key: key}]; !present {
		return fmt.Errorf("%s %s is not in the store after the commit", declared.Data, saveunit.KeyText(key))
	}
	return nil
}

// PostgresEffectKey is the key string one effect addresses, derived from the
// declaration. It is the same value the executor writes, so an observer reads
// the row the write named.
func PostgresEffectKey(world ir.World, request Request, effect *semantic.DataEffect) (string, error) {
	if effect == nil {
		return "", fmt.Errorf("the capability declares no effect")
	}
	plan, err := applicationview.BuildCommandPlan(world, request.Application, request.Pattern, request.Capability, request.Inputs)
	if err != nil {
		return "", err
	}
	values, err := postgresAttributeValues(world, plan, effect.Data)
	if err != nil {
		return "", err
	}
	mapping, ok := persistenceMappingFor(world, effect.Data)
	if !ok {
		return "", fmt.Errorf("%s has no persistence mapping, so the effect has nowhere to be applied", effect.Data)
	}
	keyAttributes, err := keyAttributesFor(world, effect.Data, mapping)
	if err != nil {
		return "", err
	}
	if len(keyAttributes) == 0 {
		return "", fmt.Errorf("%s declares no candidate key and no primary key, so a row cannot be addressed", effect.Data)
	}
	parts := make([]saveunit.KeyValue, 0, len(keyAttributes))
	for _, attribute := range keyAttributes {
		value, provided := values[attribute]
		if !provided {
			return "", fmt.Errorf("%s needs the key value of %s to address a row", effect.Data, attribute)
		}
		parts = append(parts, saveunit.KeyValue{Attribute: attribute, Value: keySpelling(mapping, attribute, value)})
	}
	return saveunit.EncodeKey(parts...), nil
}

// PostgresMappingsFromWorld は、Workspace の宣言から Store のマッピング一覧を
// 導く。表名・列名は永続化マッピングから、キー属性の並びは候補キー（無ければ
// 主キー）から取る。アプリ側がこれを書かなくてよい理由がここにある。
func PostgresMappingsFromWorld(world ir.World) ([]saveunit.PostgresStoreMapping, error) {
	out := make([]saveunit.PostgresStoreMapping, 0, len(world.Persistence))
	for _, mapping := range world.Persistence {
		attributes, err := keyAttributesFor(world, mapping.SemanticData, mapping)
		if err != nil {
			// Left unmapped, so the store refuses this Data; other Data work on.
			continue
		}
		parts := make([]saveunit.KeyPart, 0, len(attributes))
		for _, attribute := range attributes {
			parts = append(parts, saveunit.KeyPart{Label: localAttributeName(attribute), Attribute: attribute})
		}
		out = append(out, saveunit.PostgresStoreMapping{Mapping: mapping, Key: parts})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Mapping.SemanticData < out[j].Mapping.SemanticData
	})
	return out, nil
}

// PostgresRowsToChanges converts the caller's detail rows into EntityChange
// values that can join a parent's save unit. The caller names the detail Data
// (rowsTarget), because which Data the rows belong to is business intent the
// model does not derive for it. It is the exported form of the executor's rows
// assembly, so a caller that builds its save unit directly shares the same row
// contract as the executor path.
func PostgresRowsToChanges(world ir.World, parentData, rowsTarget core.CanonicalID, rows []map[string]string) ([]saveunit.EntityChange, error) {
	return postgresRowsToChildren(world, parentData, rowsTarget, rows)
}

// PostgresRowKindReserved is the reserved key inside one row's map that names
// the row's operation. Every other key is an attribute's local name.
const PostgresRowKindReserved = "_kind"

// rowKindOf reads a row's operation. A row without the reserved key is an
// update when it carries key values that address an existing row, but the
// caller must state the operation explicitly: a guessed default hides whether
// the row was meant to exist.
func rowKindOf(row map[string]string) (string, bool, error) {
	kind, present := row[PostgresRowKindReserved]
	if !present {
		return "", false, fmt.Errorf("the reserved key %s, which names the row's operation (create, update or delete), is missing", PostgresRowKindReserved)
	}
	switch kind {
	case "create", "update", "delete":
		return kind, true, nil
	default:
		return "", false, fmt.Errorf("the row kind %q is not one of create, update, delete", kind)
	}
}

// keySpelling gives one stored key value one spelling. An int64 column holds
// "1", "01" and "+1" as the same row, so a key that kept the caller's spelling
// would let one save write that row twice and would name it by several
// authorization resources (#8563). Text keeps every character. A value the
// column cannot hold is left as it is; the Store refuses it.
func keySpelling(mapping persistence.Mapping, attribute core.CanonicalID, value string) string {
	column, mapped := mappedColumnForAttribute(mapping, attribute)
	if !mapped || column.Storage != persistence.StorageInt64 {
		return value
	}
	number, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return value
	}
	return strconv.FormatInt(number, 10)
}

// postgresRowsToChildren converts the caller's rows into EntityChange children
// of the parent change. rowsTarget names the detail Data; the persistence
// mapping and the key attributes come from that declaration.
func postgresRowsToChildren(world ir.World, parentData, rowsTarget core.CanonicalID, rows []map[string]string) ([]saveunit.EntityChange, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	_ = parentData
	childData := rowsTarget
	mapping, ok := persistenceMappingFor(world, childData)
	if !ok {
		return nil, fmt.Errorf("%s has no persistence mapping, so the rows have nowhere to be applied", childData)
	}
	keyAttributes, err := keyAttributesFor(world, childData, mapping)
	if err != nil {
		return nil, err
	}
	if len(keyAttributes) == 0 {
		return nil, fmt.Errorf("%s declares no candidate key and no primary key, so a row cannot be addressed", childData)
	}
	attributes := dataAttributes(world, childData)

	children := make([]saveunit.EntityChange, 0, len(rows))
	for i, row := range rows {
		change, err := postgresRowToChange(childData, mapping, attributes, keyAttributes, row)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i+1, err)
		}
		children = append(children, *change)
	}
	return children, nil
}

// postgresRowToChange converts one caller row into one EntityChange. Every
// field name must be a local name of the child Data's attributes; a name
// outside the meaning is refused, not silently dropped.
func postgresRowToChange(data core.CanonicalID, mapping persistence.Mapping, attributes map[core.CanonicalID]semantic.Attribute, keyAttributes []core.CanonicalID, row map[string]string) (*saveunit.EntityChange, error) {
	kindName, _, err := rowKindOf(row)
	if err != nil {
		return nil, err
	}
	resolve := func(values map[string]string) (map[core.CanonicalID]string, error) {
		out := make(map[core.CanonicalID]string, len(values))
		for name, value := range values {
			if name == PostgresRowKindReserved {
				continue
			}
			attribute, ok := localNameMatch(attributes, name)
			if !ok {
				return nil, fmt.Errorf("%s is not an attribute of %s", name, data)
			}
			out[attribute] = value
		}
		return out, nil
	}
	keyValues, err := resolve(row)
	if err != nil {
		return nil, err
	}
	parts := make([]saveunit.KeyValue, 0, len(keyAttributes))
	for _, attribute := range keyAttributes {
		value, provided := keyValues[attribute]
		if !provided {
			return nil, fmt.Errorf("%s needs the key value of %s to address a row", data, attribute)
		}
		parts = append(parts, saveunit.KeyValue{Attribute: attribute, Value: keySpelling(mapping, attribute, value)})
	}
	key := saveunit.EncodeKey(parts...)

	var kind saveunit.ChangeKind
	switch kindName {
	case "create":
		kind = saveunit.ChangeKindCreate
	case "update":
		kind = saveunit.ChangeKindUpdate
	case "delete":
		kind = saveunit.ChangeKindDelete
	}

	fields := saveunit.PatchSet{}
	if kind != saveunit.ChangeKindDelete {
		keySet := map[core.CanonicalID]bool{}
		for _, attribute := range keyAttributes {
			keySet[attribute] = true
		}
		for attribute, value := range keyValues {
			// The key values are already in the change's Key; putting them in
			// the fields too would read as changing the business key, which is
			// a delete plus a create, not an update.
			if keySet[attribute] && kind == saveunit.ChangeKindUpdate {
				continue
			}
			bound := value
			fields[string(attribute)] = saveunit.FieldChange{Value: &bound}
		}
	}
	return &saveunit.EntityChange{Data: data, Kind: kind, Key: key, Fields: fields}, nil
}

// headerDetailChildData returns the detail Data the application's pattern
// declares for the parent's relation. The pattern names the relation (for
// example "school.course.enrollments"); the semantic relation's target is the
// detail Data. A pattern without a relation is refused: which rows go where
// would be a guess.
func headerDetailChildData(world ir.World, applicationID, patternID, parentData core.CanonicalID) (core.CanonicalID, bool) {
	var relationID core.CanonicalID
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for i := range app.Patterns {
			if app.Patterns[i].ID == patternID {
				relationID = app.Patterns[i].Relation
				break
			}
		}
	}
	if relationID == "" {
		return "", false
	}
	for _, namespace := range world.Semantics {
		for _, entity := range namespace.Data {
			if entity.ID != parentData {
				continue
			}
			for _, relation := range entity.Relations {
				if relation.ID == relationID {
					return relation.Target, true
				}
			}
		}
	}
	return "", false
}

// confirmRefusal marks what ConfirmInTransaction answered, which is before the
// save wrote anything: a denial, or that it could not tell.
type confirmRefusal struct{ answer *ExecutionError }

func (r confirmRefusal) Error() string { return r.answer.Error() }
func (r confirmRefusal) Unwrap() error { return r.answer }

func markRefusal(confirm func(context.Context, *sql.Tx, Request) error, request Request) func(context.Context, *sql.Tx) error {
	return func(ctx context.Context, tx *sql.Tx) error {
		err := confirm(ctx, tx, request)
		if err == nil {
			return nil
		}
		var denied *ExecutionError
		if errors.As(err, &denied) && denied.Code == "COMMAND_UNAUTHORIZED" {
			return confirmRefusal{denied}
		}
		return confirmRefusal{&ExecutionError{Code: "COMMAND_TRANSACTION_BEGIN_FAILED", Message: err.Error(), Cause: err}}
	}
}
