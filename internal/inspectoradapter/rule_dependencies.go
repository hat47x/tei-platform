package inspectoradapter

import (
	"errors"

	"tei/internal/composition"
	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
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
}

// SelectedRuleDependencies is an internal typed consumer of an existing
// composition selection. It neither selects a Provider nor creates a registry.
type SelectedRuleDependencies struct {
	coordinator      *composition.Coordinator
	registration     RuleDependencyRegistration
	trustedRoot      string
	parentProviderID string
	observer         func(Invocation)
}

const canonicalRuleDependencyEntry = "tei/internal/operations.ReadWorkspaceRuleDependencies"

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
	if selection.Scope != "authoring-tool" || selection.Contract != RuleDependencyContract() {
		return nil, errors.New("rule dependency selection or contract mismatch")
	}
	if trustedRoot == "" || registration.ProviderID == "" ||
		registration.ProviderID != selection.ProviderID ||
		registration.ProviderID != binding.ProviderID ||
		registration.ArtifactDigest != binding.ArtifactDigest ||
		registration.Read == nil || registration.Entry == "" ||
		observedEntry(registration.Read) != registration.Entry {
		return nil, errors.New("rule dependency selected and registered implementation differ")
	}
	coordinator, err := composition.NewSelectedCoordinator(registry, selection, binding, composition.NewScope(), currentHostGuard)
	if err != nil {
		return nil, err
	}
	return &SelectedRuleDependencies{coordinator: coordinator, registration: registration, trustedRoot: trustedRoot}, nil
}

// Read validates one response while holding the selected binding lease.
// A nonempty expected snapshot additionally requires a current-Source reader;
// this first bounded adapter qualifies only the linked canonical operation.
// The Host compares the returned fingerprints independently of the Provider.
// Manifest equality is not proof of all Source bytes or disclosure authority.
func (s *SelectedRuleDependencies) Read(ruleID core.CanonicalID, expectedSnapshot string) (result operations.RuleDependencyInspection, err error) {
	if s == nil || s.coordinator == nil {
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
	lease, err := s.coordinator.Acquire()
	if err != nil {
		return operations.RuleDependencyInspection{}, err
	}
	defer lease.Release()
	if lease.Binding.ProviderID != s.registration.ProviderID ||
		lease.Binding.ArtifactDigest != s.registration.ArtifactDigest {
		return operations.RuleDependencyInspection{}, errors.New("rule dependency actual binding differs from registration")
	}
	if expectedSnapshot != "" && s.registration.Entry != canonicalRuleDependencyEntry {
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
	manifest, err := workspace.ObserveManifestIdentity(s.trustedRoot)
	seen.HostManifest = manifest
	seen.OriginVerified = err == nil && seen.ReturnedWorkspace != nil && seen.ReturnedWorkspace.Manifest == manifest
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
