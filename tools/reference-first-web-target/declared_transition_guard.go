//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// guardRefusal is the Host's answer when a transition guard is not satisfied
// or cannot be decided against the stored row. It is produced before the
// Command runs, so no write starts on this path.
type guardRefusal struct {
	// stale defers to the handler, which answers 409 once it has judged the request.
	stale    bool
	status   int
	code     string
	conflict string
	message  string
}

// evaluateDeclaredTransitionGuards reads every attribute the declared guard
// reads from the one stored target row and decides each Requires validation
// through the existing validationread/validationeval path and the operator
// implementation the Workspace selected.
//
// The returned map is the typed stored-state condition: the same values that
// were evaluated are handed to DeclaredUpdateHandler, which places them in
// command.Request.ExpectedState (nil is SQL NULL). The SaveUnit then compares
// them in the same UPDATE as the version and the source state, so a guard
// change between this read and the write makes the write conflict instead of
// silently passing an old decision.
//
// authorizeTarget, when not nil, judges the key-only request before the key is
// derived and the row is read, so a refused caller causes no read and learns
// nothing from the guard. nil means the caller has already checked the scope of
// the target (order keys). Its answer is not a permission for the write.
func evaluateDeclaredTransitionGuards(
	r *http.Request,
	update operations.DeclaredUpdate,
	revision string,
	loaded workspace.Result,
	store *saveunit.PostgresStore,
	operators validationeval.Operators,
	authorizeTarget func(command.Request) *guardRefusal,
	afterGuardRead func(),
) (map[string]*string, *guardRefusal) {
	if update.Transition == nil || len(update.Transition.Requires) == 0 {
		return nil, nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
	if err != nil {
		return nil, guardUnresolved("the transition guard could not read the request body")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if len(raw) > 1<<16 {
		return nil, guardUnresolved("the update request is too large")
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, &guardRefusal{status: http.StatusBadRequest, code: "INVALID_REQUEST", message: err.Error()}
	}
	keyInputs := map[string]string{}
	for _, name := range update.Key {
		var value string
		if err := json.Unmarshal(body[name], &value); err != nil || value == "" {
			return nil, guardUnresolved("the transition guard request has no complete key")
		}
		keyInputs[name] = value
	}
	target, err := capabilityEffectData(loaded.World, core.CanonicalID(update.Capability))
	if err != nil {
		return nil, guardUnresolved(err.Error())
	}
	request := command.Request{
		Application: core.CanonicalID(update.Application),
		Pattern:     core.CanonicalID(update.Pattern),
		Capability:  core.CanonicalID(update.Capability),
		Inputs:      keyInputs,
	}
	if authorizeTarget != nil {
		if refusal := authorizeTarget(request); refusal != nil {
			return nil, refusal
		}
	}
	// Judge the request itself after authorization and before reading the
	// stored row or deciding a guard. The same function validates the body in
	// the Handler, so an unknown field or an unreadable version is the input
	// error it is, not a business condition that the row does not satisfy.
	input, status, refusal := webcomposition.ValidateDeclaredUpdateRequest(update, revision, body)
	if refusal != nil {
		return nil, &guardRefusal{
			status: status, code: refusal.Code, conflict: refusal.Conflict, message: refusal.Message,
		}
	}
	key, err := command.PostgresEffectKey(loaded.World, request, &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: target})
	if err != nil {
		return nil, guardUnresolved("the stored target key cannot be read: " + err.Error())
	}
	snapshot, err := store.ReadSnapshot([]saveunit.EntityKey{{Data: target, Key: key}})
	if err != nil {
		return nil, &guardRefusal{status: http.StatusServiceUnavailable, code: "TRANSITION_GUARD_UNAVAILABLE", message: "the stored row for the guard could not be read"}
	}
	row := snapshot[saveunit.EntityKey{Data: target, Key: key}]
	// A stale request is a conflict before it is a business rejection: the
	// caller read a row that is no longer the stored one, so the guard must
	// not be decided against a row the caller never saw. The Invoker repeats
	// both comparisons inside the UPDATE; this only orders the answers.
	if update.Versioned {
		for _, mapping := range loaded.World.Persistence {
			if mapping.SemanticData != target || mapping.VersionAttribute == "" {
				continue
			}
			if stored, ok := row[string(mapping.VersionAttribute)]; ok && stored != nil && webcomposition.RowVersionStale(input.ExpectedVersion, *stored) {
				return map[string]*string{}, &guardRefusal{stale: true}
			}
		}
	}

	data, ok := semanticData(loaded.World, target)
	if !ok {
		return nil, guardUnresolved("the transition target data is not declared")
	}
	attributes := map[core.CanonicalID]any{}
	for _, attribute := range update.TransitionGuardReads {
		value, present := row[string(attribute)]
		if !present {
			// The row did not hold the attribute. The reader states that as
			// "not fetched", not as SQL NULL.
			continue
		}
		if value == nil {
			attributes[attribute] = nil
		} else {
			attributes[attribute] = *value
		}
	}
	relation := semantic.Relation{
		ID: core.CanonicalID(string(target) + ".transition_guard_row"), Symbol: "transitionGuardRow",
		Target: target, Cardinality: semantic.CardinalityOne,
	}
	detail, err := validationread.NewDetail(
		loaded.World.Semantics, relation, data,
		[]driver.ContractQueryRow{{Attributes: attributes}}, validationeval.CoverageComplete,
	)
	if err != nil {
		return nil, guardUnresolved("the stored row could not be read as the guard's values: " + err.Error())
	}
	validations := validationsByID(loaded.World)
	for _, ruleID := range update.Transition.Requires {
		rule, declared := validations[ruleID]
		if !declared {
			return nil, guardUnresolved("the transition requires validation " + string(ruleID) + ", which is not declared")
		}
		decisions, err := detail.Decide(rule, operators)
		if err != nil {
			return nil, guardUndecided("the transition guard could not be decided: " + err.Error())
		}
		if decisions.Relation != nil || len(decisions.Rows) != 1 {
			return nil, guardUndecided("the transition guard is not a single-row rule")
		}
		decision := decisions.Rows[0]
		if decision.Undecided != nil {
			return nil, guardUndecided("the transition guard is undecided: " + decision.Undecided.String())
		}
		if decision.Result != validationeval.ResultSatisfied {
			return nil, &guardRefusal{
				status: http.StatusUnprocessableEntity, code: "TRANSITION_GUARD_NOT_SATISFIED",
				message: "the stored row does not satisfy the declared transition guard " + string(ruleID),
			}
		}
	}
	for _, attribute := range update.TransitionGuardReads {
		if _, present := row[string(attribute)]; !present {
			return nil, guardUndecided("the transition guard read " + string(attribute) + " was not fetched from the stored row")
		}
	}
	expected := make(map[string]*string, len(update.TransitionGuardReads))
	for _, attribute := range update.TransitionGuardReads {
		expected[string(attribute)] = row[string(attribute)]
	}
	if afterGuardRead != nil {
		afterGuardRead()
	}
	return expected, nil
}

func guardUnresolved(message string) *guardRefusal {
	return &guardRefusal{status: http.StatusUnprocessableEntity, code: "TRANSITION_GUARD_UNRESOLVED", message: message}
}

func guardUndecided(message string) *guardRefusal {
	return &guardRefusal{status: http.StatusUnprocessableEntity, code: "TRANSITION_GUARD_UNDECIDED", message: message}
}

func capabilityEffectData(world ir.World, capabilityID core.CanonicalID) (core.CanonicalID, error) {
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if capability.ID != capabilityID {
				continue
			}
			if capability.Effect == nil || capability.Effect.Data == "" {
				return "", fmt.Errorf("capability %s declares no update target", capabilityID)
			}
			return capability.Effect.Data, nil
		}
	}
	return "", fmt.Errorf("capability %s is not declared", capabilityID)
}

func semanticData(world ir.World, target core.CanonicalID) (semantic.Data, bool) {
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID == target {
				return data, true
			}
		}
	}
	return semantic.Data{}, false
}

func validationsByID(world ir.World) map[core.CanonicalID]semantic.Validation {
	out := map[core.CanonicalID]semantic.Validation{}
	for _, namespace := range world.Semantics {
		for _, validation := range namespace.Validations {
			out[validation.ID] = validation
		}
	}
	return out
}

// writeGuardRefusal answers the HTTP request with the typed rejection before
// the declared update handler (and the Command) runs.
func writeGuardRefusal(w http.ResponseWriter, refusal *guardRefusal) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(refusal.status)
	_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{
		Status: "rejected", Code: refusal.code, Conflict: refusal.conflict, Message: refusal.message,
	})
}
