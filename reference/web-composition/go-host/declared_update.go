//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/failure"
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

// DeclaredUpdateInput is the request the declared update handler passes to its
// Invoker after the static checks of the request have passed. The stores still
// check the input against the declared capability when they execute it.
type DeclaredUpdateInput struct {
	Inputs          map[string]string
	ExpectedVersion string
	// DetailDigest is the digest of the detail set the caller was shown. It is
	// set only for an operation whose Capability declares detailGuard digest.
	DetailDigest string
}

// ValidateDeclaredUpdateRequest performs the request checks that depend only
// on the declaration and the request body: admitted fields, transition shape,
// the Workspace revision, complete keys, changed inputs with their expected
// values, and a business version that the UPDATE can parse. It does not decide
// a stored guard, a stale row version or an authorization.
//
// The Handler calls this before it looks at its stored guard result. A Host that
// evaluates a guard before invoking the Handler calls the same function after
// authorization and before the guard read, so an invalid request is answered as
// the input error it is instead of as a guard refusal.
func ValidateDeclaredUpdateRequest(
	update operations.DeclaredUpdate, revision string, body map[string]json.RawMessage,
) (DeclaredUpdateInput, int, *DeclaredUpdateAnswer) {
	return validateDeclaredUpdateRequest(update, revision, body, nil)
}

// validateRequest is the Handler's form of the same validation. It also applies
// the Handler's existing checks that a required guard result is present before
// it inspects the rest of the request, preserving the Handler's answer order.
func (h DeclaredUpdateHandler) validateRequest(body map[string]json.RawMessage) (DeclaredUpdateInput, int, *DeclaredUpdateAnswer) {
	return validateDeclaredUpdateRequest(h.Update, h.Revision, body, &h.GuardExpected)
}

func validateDeclaredUpdateRequest(
	update operations.DeclaredUpdate, revision string, body map[string]json.RawMessage,
	guardExpected *map[string]*string,
) (DeclaredUpdateInput, int, *DeclaredUpdateAnswer) {
	refuse := func(status int, answer DeclaredUpdateAnswer) (DeclaredUpdateInput, int, *DeclaredUpdateAnswer) {
		answer.Status = "rejected"
		return DeclaredUpdateInput{}, status, &answer
	}
	invalid := func(code, message string) (DeclaredUpdateInput, int, *DeclaredUpdateAnswer) {
		return refuse(http.StatusUnprocessableEntity, DeclaredUpdateAnswer{Code: code, Message: message})
	}

	allowed := map[string]bool{
		operations.DeclaredUpdateExpectedField:          true,
		operations.DeclaredUpdateWorkspaceRevisionField: true,
	}
	if update.Versioned {
		allowed[operations.DeclaredUpdateExpectedVersionField] = true
	}
	if update.DetailRelation != "" {
		allowed[operations.DeclaredUpdateDetailDigestField] = true
	}
	for _, name := range update.Key {
		allowed[name] = true
	}
	for name := range update.Mutable {
		allowed[name] = true
	}
	for _, fixed := range update.FixedInputs {
		// The wire may carry the declared fixed value (the generated route
		// injects it); it is validated below and never becomes a client choice.
		allowed[string(fixed.Name)] = true
	}
	for name := range body {
		if !allowed[name] {
			return refuse(http.StatusBadRequest, DeclaredUpdateAnswer{
				Code: "INVALID_REQUEST", Message: "field " + name + " is not part of this operation",
			})
		}
	}
	// A named transition is bound from FixedInputs, not discovered among the
	// client-mutable inputs.
	if update.Transition != nil {
		if update.Transition.Attribute == "" || update.Transition.From == "" || update.Transition.To == "" {
			return invalid("TRANSITION_UNRESOLVED", "the named action declares no complete source/target transition")
		}
		if len(update.FixedInputs) != 1 {
			return invalid("TRANSITION_UNRESOLVED", "the transition declares no single server-fixed input")
		}
		fixed := update.FixedInputs[0]
		if fixed.Name == "" || fixed.Attribute == "" || fixed.Value == "" ||
			string(fixed.Attribute) != string(update.Transition.Attribute) || fixed.Value != update.Transition.To {
			return invalid("TRANSITION_UNRESOLVED", "the server-fixed input does not match the declared transition")
		}
	} else if len(update.FixedInputs) != 0 {
		return invalid("TRANSITION_UNRESOLVED", "server-fixed inputs are declared without a transition")
	}
	if guardExpected != nil && update.Transition != nil {
		if len(update.Transition.Requires) != 0 && *guardExpected == nil {
			return invalid("TRANSITION_GUARD_UNRESOLVED", "the declared transition requires validations that have not been evaluated against the stored row")
		}
		if len(update.Transition.Requires) == 0 && len(*guardExpected) != 0 {
			return invalid("TRANSITION_GUARD_UNRESOLVED", "stored guard expectations are supplied for a transition with no declared guard")
		}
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
	if update.Transition != nil {
		fixed := update.FixedInputs[0]
		if _, exists := body[string(fixed.Name)]; exists {
			value, ok := text(string(fixed.Name))
			if !ok || value != fixed.Value {
				return invalid("TRANSITION_TARGET_FIXED", "the transition target is fixed to "+fixed.Value)
			}
		}
	}
	var requestedRevision string
	if value, ok := text(operations.DeclaredUpdateWorkspaceRevisionField); !ok || value == "" {
		return invalid("WORKSPACE_REVISION_REQUIRED", "the caller must state the Workspace revision it was generated from")
	} else {
		requestedRevision = value
	}
	if requestedRevision != revision {
		return refuse(http.StatusConflict, DeclaredUpdateAnswer{
			Code: "STALE_WORKSPACE_REVISION", Conflict: ConflictWorkspaceRevision,
		})
	}
	inputs := map[string]string{}
	for _, name := range update.Key {
		value, ok := text(name)
		if !ok || value == "" {
			return invalid("KEY_INCOMPLETE", "the request must carry the whole key: "+strings.Join(update.Key, ", "))
		}
		inputs[name] = value
	}
	var expected map[string]string
	if raw, ok := body[operations.DeclaredUpdateExpectedField]; ok {
		var values map[string]json.RawMessage
		if strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &values) != nil {
			return invalid("PRECONDITION_REQUIRED", "expected must be an object mapping each changed input to the value it was read with")
		}
		expected = make(map[string]string, len(values))
		for name, rawValue := range values {
			var value string
			if strings.TrimSpace(string(rawValue)) == "null" || json.Unmarshal(rawValue, &value) != nil {
				return invalid("PRECONDITION_REQUIRED", "expected."+name+" must be a string; null and non-string values are not accepted")
			}
			expected[name] = value
		}
	}
	changed := 0
	usedExpected := 0
	for name, attribute := range update.Mutable {
		value, present := text(name)
		if _, sent := body[name]; sent && !present {
			return invalid("INVALID_REQUEST", name+" must be a string")
		}
		if !present {
			continue
		}
		changed++
		read, ok := expected[name]
		if !ok {
			return invalid("PRECONDITION_REQUIRED", "no expected value for "+name)
		}
		inputs[name] = value
		inputs["expected:"+attribute] = read
		usedExpected++
	}
	if update.Transition != nil {
		fixed := update.FixedInputs[0]
		if _, supplied := expected[string(fixed.Name)]; supplied {
			return invalid("TRANSITION_SOURCE_MISMATCH", "the expected state for "+string(fixed.Name)+" is not a client input")
		}
		changed++
		inputs[string(fixed.Name)] = fixed.Value
		inputs["expected:"+string(fixed.Attribute)] = update.Transition.From
	}
	if changed == 0 || len(expected) != usedExpected {
		return invalid("PRECONDITION_REQUIRED", "name at least one changed input, each with exactly its expected value")
	}
	var expectedVersion string
	if update.Versioned {
		version, ok := text(operations.DeclaredUpdateExpectedVersionField)
		if !ok || version == "" {
			return invalid("PRECONDITION_REQUIRED", "this operation is versioned: state the row version that was read")
		}
		if _, err := strconv.ParseInt(version, 10, 64); err != nil {
			return refuse(http.StatusBadRequest, DeclaredUpdateAnswer{
				Code: "INVALID_COMMAND_INPUT", Message: "business version " + strconv.Quote(version) + " is not an int64 counter",
			})
		}
		expectedVersion = version
		inputs["expected_version"] = version
	}
	var digest string
	if update.DetailRelation != "" {
		value, ok := text(operations.DeclaredUpdateDetailDigestField)
		if !ok || !detailDigestForm.MatchString(value) {
			return invalid("PRECONDITION_REQUIRED", "this operation compares the detail rows: state the detail_digest that was read together with them")
		}
		digest = value
	}
	return DeclaredUpdateInput{Inputs: inputs, ExpectedVersion: expectedVersion, DetailDigest: digest}, 0, nil
}

// detailDigestForm is the published form of a detail-set digest.
var detailDigestForm = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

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
	input, status, refusal := h.validateRequest(body)
	if refusal != nil {
		reply(status, *refusal)
		return
	}
	// The request alone is now valid. The stored guard result and the source
	// state are checked after this point; an invalid field or counter spelling
	// above must not be reported as a guard that the row failed.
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
			if prior, supplied := input.Inputs["expected:"+string(attribute)]; supplied {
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
		Inputs:        input.Inputs,
		ExpectedState: guardExpected,
		DetailDigest:  input.DetailDigest,
	})
	reply(invocationAnswer(err))
}

// invocationAnswer says what an Invoker result means to the caller.
func invocationAnswer(err error) (int, DeclaredUpdateAnswer) {
	code, message, _ := command.ReportedFailure(err)
	var conflict *saveunit.ExpectedStateConflict
	switch {
	case err == nil:
		return http.StatusOK, DeclaredUpdateAnswer{Status: "applied"}
	case command.EffectMayBeUnknown(err), code == "COMMAND_EFFECT_UNKNOWN":
		log.Printf("declared update effect unknown: %q", LogReason(err))
		return http.StatusBadGateway, DeclaredUpdateAnswer{Status: "unknown", Code: "COMMAND_EFFECT_UNKNOWN", Message: "the change may have been applied; read the row before deciding, do not resend"}
	// An Executor that wraps the save may have written before the conflict, and
	// the Invoker does not report that as a conflict.
	case code == "COMMAND_RESOURCE_CONFLICT" && errors.As(err, &conflict):
		return http.StatusConflict, DeclaredUpdateAnswer{Status: "rejected", Code: conflict.FailureCode(), Conflict: conflictKind(conflict)}
	case code == "COMMAND_RESOURCE_CONFLICT" && saveRefusedWith(err, "SAVE_DETAIL_DIGEST_CONFLICT"):
		return http.StatusConflict, DeclaredUpdateAnswer{Status: "rejected", Code: "SAVE_DETAIL_DIGEST_CONFLICT", Message: "the detail rows are no longer the ones the caller read"}
	case code == "COMMAND_RESOURCE_CONFLICT" && saveRefusedWith(err, "SAVE_PG_PARENT_MISSING"):
		return http.StatusConflict, DeclaredUpdateAnswer{Status: "rejected", Code: "SAVE_EXPECTED_STATE_CONFLICT", Conflict: ConflictMissing}
	case code == "COMMAND_TRANSACTION_BEGIN_FAILED" && errors.Is(err, saveunit.ErrIsolationPrerequisite):
		return http.StatusServiceUnavailable, DeclaredUpdateAnswer{Status: "rejected", Code: "ENVIRONMENT_PREREQUISITE_MISMATCH", Message: "default_transaction_isolation"}
	default:
		status := http.StatusBadRequest
		if code == "COMMAND_RESOURCE_CONFLICT" {
			// The database ended the save for another transaction.
			status = http.StatusConflict
		}
		if code == "COMMAND_UNAUTHORIZED" {
			// The authorizer's reason names the rule's action and resource, so
			// it is not repeated to the caller.
			status, message = http.StatusForbidden, "the subject is not authorized for this target"
		}
		// These two codes come only from before a write: an Executor's own are
		// reported as COMMAND_EXECUTION_FAILED.
		if (code == "COMMAND_UNAUTHORIZED" || code == "COMMAND_TRANSACTION_BEGIN_FAILED") && errors.Is(err, ErrTargetPermissionUnavailable) {
			status, code, message = http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "the target permission could not be determined"
		}
		if code == "" {
			code, status = "COMMAND_FAILED", http.StatusInternalServerError
		}
		// A technical failure and a save's own error carry the driver's text: the
		// connection, a constraint, a trigger's message. The caller is told
		// nothing of it, and the log gets the codes and names without the values.
		var save *saveunit.SaveError
		if code != "TARGET_PERMISSION_UNAVAILABLE" && (errors.As(err, &save) || !failure.IsBusinessRejection(err)) {
			log.Printf("declared update failed: %q", LogReason(err))
			message = "the request failed; the Host's log has the reason"
		}
		return status, DeclaredUpdateAnswer{Status: "rejected", Code: code, Message: message}
	}
}

// saveRefusedWith reports whether the save unit refused with code before it
// wrote. Save errors nest, so every one in the chain is looked at.
func saveRefusedWith(err error, code string) bool {
	for err != nil {
		var refused *saveunit.SaveError
		if !errors.As(err, &refused) {
			return false
		}
		if refused.Code == code {
			return true
		}
		err = refused.Unwrap()
	}
	return false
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
