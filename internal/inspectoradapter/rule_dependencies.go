package inspectoradapter

import (
	"errors"

	"tei/internal/composition"
	"tei/internal/core"
	"tei/internal/operations"
)

// RuleDependencyContract is the internal candidate contract for the typed
// declared-direct operation. It is not the legacy inspect/v0 response shape
// or a published Plugin conformance contract.
func RuleDependencyContract() composition.Contract {
	return composition.Contract{ID: "tei.operations.inspect.rule-dependencies", Version: "0", Shape: "declared-direct-reference-v0"}
}

// RuleDependencyRegistration binds an additional operation explicitly. A Host
// must supply this from its linked inventory, not from a consumer request.
type RuleDependencyRegistration struct {
	ProviderID     string
	ArtifactDigest string
	Entry          string
	Read           func(string, core.CanonicalID, operations.InspectOptions) (operations.RuleDependencyInspection, error)
	// CurrentSourceInspect has the meaning of Registration.CurrentSourceInspect.
	// The adapter does not derive it from Entry; only the composing Host sets it.
	CurrentSourceInspect bool
}

// SelectedRuleDependencies is an internal typed consumer of an existing
// composition selection. It neither selects a Provider nor creates a registry.
type SelectedRuleDependencies struct {
	core             selectedCore
	registration     RuleDependencyRegistration
	trustedRoot      string
	parentProviderID string
	observer         func(Invocation)
}

// BindRuleDependencies requires a selection of the actual additional contract.
// Selecting ordinary inspect/v0 is not sufficient to enter this operation.
func BindRuleDependencies(
	registry *composition.Registry,
	selection composition.Selection,
	binding composition.Binding,
	registration RuleDependencyRegistration,
	trustedRoot string,
	currentHostGuard func(composition.Binding) error,
) (*SelectedRuleDependencies, error) {
	// The Entry check compares the declared symbol with the function value
	// to be called; it is an observation, not a current-Source qualification.
	implemented := trustedRoot != "" && registration.Read != nil && registration.Entry != "" &&
		observedEntry(registration.Read) == registration.Entry
	shared, err := bindSelectedCore("rule dependency", registry, selection, binding, RuleDependencyContract(),
		registration.ProviderID, registration.ArtifactDigest, implemented, currentHostGuard)
	if err != nil {
		return nil, err
	}
	return &SelectedRuleDependencies{core: shared, registration: registration, trustedRoot: trustedRoot}, nil
}

// Read validates one response while holding the selected binding lease.
// A nonempty expected snapshot additionally requires the Host's
// CurrentSourceInspect declaration on the registration.
// The Host compares the returned fingerprints independently of the Provider.
// Manifest equality is not proof of all Source bytes or disclosure authority.
func (s *SelectedRuleDependencies) Read(ruleID core.CanonicalID, expectedSnapshot string) (result operations.RuleDependencyInspection, err error) {
	if s == nil || !s.core.available() {
		return operations.RuleDependencyInspection{}, errors.New("selected rule dependency service unavailable")
	}
	seen := Invocation{
		Contract:             RuleDependencyContract(),
		ObservationStage:     InvocationFinalResponse,
		SelectedProviderID:   s.registration.ProviderID,
		RegisteredProviderID: s.parentProviderID,
		RegisteredOfferID:    s.registration.ProviderID,
		RegisteredEntry:      s.registration.Entry,
		HostRoot:             s.trustedRoot,
	}
	// Observation is Host-internal, never the consumer response. Run the
	// callback after releasing any acquired lease.
	if s.observer != nil {
		defer func() {
			seen.Err = err
			s.observer(seen)
		}()
	}
	lease, err := s.core.acquire()
	if err != nil {
		return operations.RuleDependencyInspection{}, err
	}
	defer lease.Release()
	if expectedSnapshot != "" && !s.registration.CurrentSourceInspect {
		return operations.RuleDependencyInspection{}, &operations.InspectionError{
			Code:    operations.InspectionSnapshotUnsupported,
			Message: "selected rule dependency service does not support current Source inspection",
		}
	}
	// The Provider does not receive the caller's expected fingerprint.
	seen.ObservedEntry = observedEntry(s.registration.Read)
	seen.Invoked = true
	value, err := s.registration.Read(s.trustedRoot, ruleID, operations.InspectOptions{})
	if err != nil {
		return operations.RuleDependencyInspection{}, err
	}
	if value.Inspection.Workspace != nil {
		claim := *value.Inspection.Workspace
		seen.ReturnedWorkspace = &claim
	}
	seen.HostManifest, seen.OriginVerified = observeWorkspaceOrigin(s.trustedRoot, value.Inspection.Workspace)
	if !seen.OriginVerified {
		return operations.RuleDependencyInspection{}, ErrWorkspaceOriginUnverified
	}
	if err := operations.ValidateRuleDependencyProjection(ruleID, value); err != nil {
		return operations.RuleDependencyInspection{}, err
	}
	if err := operations.CheckInspectionSnapshot(value.Inspection.WorldFingerprint, value.Inspection.SourceIndexFingerprint, expectedSnapshot); err != nil {
		return operations.RuleDependencyInspection{}, err
	}
	seen.Accepted = true
	return value, nil
}
