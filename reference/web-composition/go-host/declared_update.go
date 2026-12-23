//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/saveunit"
)

// DeclaredUpdateAnswer is the typed result of a declared update. Status says
// what is known: applied, rejected (nothing was written) or unknown (the effect
// may have landed; read the row, do not resend). Code is the machine-readable
// reason from the core; Conflict says which comparison failed.
type DeclaredUpdateAnswer struct {
	Status   string `json:"status"`
	Code     string `json:"code,omitempty"`
	Conflict string `json:"conflict,omitempty"`
	Message  string `json:"message,omitempty"`
}

// Conflict kinds a declared update can report.
const (
	ConflictWorkspaceRevision = "workspace-revision"
	ConflictRowVersion        = "row-version"
	ConflictExpectedState     = "expected-state"
	ConflictMissing           = "missing"
)

// DeclaredUpdateHandler runs the declared one-row update of an application
// through the existing command.Invoker. It is the Action NewHost invokes after
// session, CSRF and authorization have passed; it reads no principal from the
// body, which has none.
//
// The body is the derived request (key and changeable inputs) plus the three
// fields a declared update states: expected (the value read for each changed
// input), expectedVersion (when the mapping declares a row version) and
// workspaceRevision (the Workspace revision the caller was generated from). They
// reach the Invoker through the existing reserved input names expected:<attribute>
// and expected_version.
type DeclaredUpdateHandler struct {
	Update operations.DeclaredUpdate
	// Invoker must carry the durable executor and the current Authorizer.
	Invoker command.Invoker
	// Revision is the Workspace revision this Host executes.
	Revision string
	// GuardExpected is set by the Host after evaluating Transition.Requires
	// against the stored row through the existing validationread/evaluator. It
	// maps each stored attribute the guards read to the value that was read;
	// a nil value is SQL NULL. A nil map with a non-empty Requires means the
	// Host has not evaluated the guards, and the handler refuses the write.
	GuardExpected map[string]*string
	// StaleVersion is set by the Host when the stored row version already
	// differs from expectedVersion, so the guards were not decided.
	StaleVersion bool
}

// ErrTargetPermissionUnavailable is what a Command authorizer wraps when it
// could not determine the permission, as opposed to a denial.
var ErrTargetPermissionUnavailable = errors.New("the target permission could not be determined")

func (h DeclaredUpdateHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u := h.Update
	reply := func(status int, a DeclaredUpdateAnswer) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(a)
	}
	invalid := func(code, message string) {
		reply(http.StatusUnprocessableEntity, DeclaredUpdateAnswer{Status: "rejected", Code: code, Message: message})
	}
	var body map[string]json.RawMessage
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	if err := decoder.Decode(&body); err != nil {
		reply(http.StatusBadRequest, DeclaredUpdateAnswer{Status: "rejected", Code: "INVALID_REQUEST", Message: err.Error()})
		return
	}
	allowed := map[string]bool{
		operations.DeclaredUpdateExpectedField:          true,
		operations.DeclaredUpdateWorkspaceRevisionField: true,
	}
	if u.Versioned {
		allowed[operations.DeclaredUpdateExpectedVersionField] = true
	}
	for _, name := range u.Key {
		allowed[name] = true
	}
	for name := range u.Mutable {
		allowed[name] = true
	}
	for _, fixed := range u.FixedInputs {
		// The wire may carry the declared fixed value (the generated route
		// injects it); it is validated below and never becomes a client choice.
		allowed[string(fixed.Name)] = true
	}
	for name := range body {
		if !allowed[name] {
			reply(http.StatusBadRequest, DeclaredUpdateAnswer{Status: "rejected", Code: "INVALID_REQUEST", Message: "field " + name + " is not part of this operation"})
			return
		}
	}
	// A named transition is bound from FixedInputs, not discovered among the
	// client-mutable inputs. The stored source is checked from the declaration
	// through the Store's existing expected-state comparison, the target is
	// fixed by the declaration, and a rule this boundary cannot evaluate
	// refuses the write before the Command runs.
	if u.Transition != nil {
		if u.Transition.Attribute == "" || u.Transition.From == "" || u.Transition.To == "" {
			invalid("TRANSITION_UNRESOLVED", "the named action declares no complete source/target transition")
			return
		}
		if len(u.Transition.Requires) != 0 && h.GuardExpected == nil {
			invalid("TRANSITION_GUARD_UNRESOLVED", "the declared transition requires validations that have not been evaluated against the stored row")
			return
		}
		if len(u.Transition.Requires) == 0 && len(h.GuardExpected) != 0 {
			invalid("TRANSITION_GUARD_UNRESOLVED", "stored guard expectations are supplied for a transition with no declared guard")
			return
		}
		if len(u.FixedInputs) != 1 {
			invalid("TRANSITION_UNRESOLVED", "the transition declares no single server-fixed input")
			return
		}
		fixed := u.FixedInputs[0]
		if fixed.Name == "" || fixed.Attribute == "" || fixed.Value == "" ||
			string(fixed.Attribute) != string(u.Transition.Attribute) || fixed.Value != u.Transition.To {
			invalid("TRANSITION_UNRESOLVED", "the server-fixed input does not match the declared transition")
			return
		}
	} else if len(u.FixedInputs) != 0 {
		invalid("TRANSITION_UNRESOLVED", "server-fixed inputs are declared without a transition")
		return
	}
	text := func(name string) (string, bool) {
		var value string
		raw, ok := body[name]
		// JSON null decodes into a string as "" without an error. A present
		// null is not an empty string and is not treated as an omitted field.
		if !ok || strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &value) != nil {
			return "", false
		}
		return value, true
	}
	if u.Transition != nil {
		fixed := u.FixedInputs[0]
		if _, exists := body[string(fixed.Name)]; exists {
			value, ok := text(string(fixed.Name))
			if !ok || value != fixed.Value {
				invalid("TRANSITION_TARGET_FIXED", "the transition target is fixed to "+fixed.Value)
				return
			}
		}
	}
	var revision string
	if value, ok := text(operations.DeclaredUpdateWorkspaceRevisionField); !ok || value == "" {
		invalid("WORKSPACE_REVISION_REQUIRED", "the caller must state the Workspace revision it was generated from")
		return
	} else {
		revision = value
	}
	if revision != h.Revision {
		reply(http.StatusConflict, DeclaredUpdateAnswer{Status: "rejected", Code: "STALE_WORKSPACE_REVISION", Conflict: ConflictWorkspaceRevision})
		return
	}
	inputs := map[string]string{}
	for _, name := range u.Key {
		value, ok := text(name)
		if !ok || value == "" {
			invalid("KEY_INCOMPLETE", "the request must carry the whole key: "+strings.Join(u.Key, ", "))
			return
		}
		inputs[name] = value
	}
	var expected map[string]string
	if raw, ok := body[operations.DeclaredUpdateExpectedField]; ok {
		var values map[string]json.RawMessage
		if strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &values) != nil {
			invalid("PRECONDITION_REQUIRED", "expected must be an object mapping each changed input to the value it was read with")
			return
		}
		expected = make(map[string]string, len(values))
		for name, rawValue := range values {
			var value string
			if strings.TrimSpace(string(rawValue)) == "null" || json.Unmarshal(rawValue, &value) != nil {
				invalid("PRECONDITION_REQUIRED", "expected."+name+" must be a string; null and non-string values are not accepted")
				return
			}
			expected[name] = value
		}
	}
	changed := 0
	usedExpected := 0
	for name, attribute := range u.Mutable {
		value, present := text(name)
		if _, sent := body[name]; sent && !present {
			invalid("INVALID_REQUEST", name+" must be a string")
			return
		}
		if !present {
			continue
		}
		changed++
		read, ok := expected[name]
		if !ok {
			invalid("PRECONDITION_REQUIRED", "no expected value for "+name)
			return
		}
		inputs[name] = value
		inputs["expected:"+attribute] = read
		usedExpected++
	}
	if u.Transition != nil {
		fixed := u.FixedInputs[0]
		if _, supplied := expected[string(fixed.Name)]; supplied {
			invalid("TRANSITION_SOURCE_MISMATCH", "the expected state for "+string(fixed.Name)+" is not a client input")
			return
		}
		changed++
		inputs[string(fixed.Name)] = fixed.Value
		inputs["expected:"+string(fixed.Attribute)] = u.Transition.From
	}
	if changed == 0 || len(expected) != usedExpected {
		invalid("PRECONDITION_REQUIRED", "name at least one changed input, each with exactly its expected value")
		return
	}
	if u.Versioned {
		version, ok := text(operations.DeclaredUpdateExpectedVersionField)
		if !ok || version == "" {
			invalid("PRECONDITION_REQUIRED", "this operation is versioned: state the row version that was read")
			return
		}
		inputs["expected_version"] = version
	}
	if h.StaleVersion {
		reply(http.StatusConflict, DeclaredUpdateAnswer{Status: "rejected", Code: "SAVE_EXPECTED_STATE_CONFLICT", Conflict: ConflictRowVersion, Message: "the row version the caller read is no longer the stored one"})
		return
	}
	// Every stored attribute the guards read joins the same UPDATE condition.
	// The value is typed: nil is SQL NULL, "" is an empty string. When the
	// caller already stated an expectation for the same attribute through its
	// changed input, an equal value is one condition; a different value is
	// refused instead of dropping either statement.
	var guardExpected map[string]*string
	if u.Transition != nil && len(u.Transition.Requires) != 0 {
		guardExpected = map[string]*string{}
		for _, attribute := range u.TransitionGuardReads {
			value, provided := h.GuardExpected[string(attribute)]
			if !provided {
				invalid("TRANSITION_GUARD_UNRESOLVED", "the Host did not state the stored value the guard reads for "+string(attribute))
				return
			}
			if prior, supplied := inputs["expected:"+string(attribute)]; supplied {
				if value == nil || prior != *value {
					invalid("TRANSITION_GUARD_EXPECTATION_CONFLICT", "the caller's expected value for "+string(attribute)+" differs from the stored value the guard was evaluated on")
					return
				}
				continue
			}
			guardExpected[string(attribute)] = value
		}
		if len(guardExpected) == 0 {
			guardExpected = nil
		}
	}
	_, err := h.Invoker.Invoke(r.Context(), command.Request{
		Application:   core.CanonicalID(u.Application),
		Pattern:       core.CanonicalID(u.Pattern),
		Capability:    core.CanonicalID(u.Capability),
		Inputs:        inputs,
		ExpectedState: guardExpected,
	})
	var conflict *saveunit.ExpectedStateConflict
	switch {
	case err == nil:
		reply(http.StatusOK, DeclaredUpdateAnswer{Status: "applied"})
	case command.EffectMayBeUnknown(err):
		reply(http.StatusBadGateway, DeclaredUpdateAnswer{Status: "unknown", Code: "COMMAND_EFFECT_UNKNOWN", Message: "the change may have been applied; read the row before deciding, do not resend"})
	case errors.As(err, &conflict):
		reply(http.StatusConflict, DeclaredUpdateAnswer{Status: "rejected", Code: conflict.FailureCode(), Conflict: conflictKind(conflict)})
	default:
		code, message, _ := command.ReportedFailure(err)
		status := http.StatusBadRequest
		if code == "COMMAND_UNAUTHORIZED" {
			// The authorizer's reason names the rule's action and resource, so
			// it is not repeated to the caller.
			status, message = http.StatusForbidden, "the subject is not authorized for this target"
			if errors.Is(err, ErrTargetPermissionUnavailable) {
				status, code, message = http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "the target permission could not be determined"
			}
		}
		if code == "" {
			code, message, status = "COMMAND_FAILED", err.Error(), http.StatusInternalServerError
		}
		reply(status, DeclaredUpdateAnswer{Status: "rejected", Code: code, Message: message})
	}
}

// RowVersionStale compares two row versions as the UPDATE does, so "01" is 1. A
// spelling the UPDATE refuses is an input error and not a stale version.
func RowVersionStale(expected, stored string) bool {
	want, wantErr := strconv.ParseInt(expected, 10, 64)
	have, haveErr := strconv.ParseInt(stored, 10, 64)
	return wantErr == nil && haveErr == nil && want != have
}

// conflictKind tells a stale row version from a stale expected value.
func conflictKind(conflict *saveunit.ExpectedStateConflict) string {
	if conflict.Missing {
		return ConflictMissing
	}
	if conflict.VersionAttribute != "" && conflict.ExpectedVersion != nil {
		if stored, ok := conflict.Stored[string(conflict.VersionAttribute)]; ok && stored != nil && RowVersionStale(*conflict.ExpectedVersion, *stored) {
			return ConflictRowVersion
		}
	}
	return ConflictExpectedState
}
