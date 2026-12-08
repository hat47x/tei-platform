// Package inspectoradapter binds an already-selected authoring Inspector
// to an actual Host-owned typed implementation. It is deliberately not a
// Provider resolver, publisher/conformance authority, or application runtime.
package inspectoradapter

import (
	"errors"
	"fmt"

	"tei/internal/composition"
	"tei/internal/operations"
	"tei/internal/sourceindex"
)

// Registration is supplied by a trusted Host from its actual build and
// implementation inventory, never by a renderer or an Inspector request.
// These identifiers alone do NOT attest the bytes of a linked binary.
type Registration struct {
	ProviderID     string
	ArtifactDigest string
	Inspect        func(sourceindex.Subject) (operations.SubjectInspection, error)
	// CanonicalMessages declares that Inspect forwards the canonical Operation's
	// own errors without adding or rewriting text. A transport may then show the
	// message verbatim, the way it does for the in-process builtin. It is false
	// for an implementation the Host did not verify to do that, so its text stays
	// hidden.
	CanonicalMessages bool
	// CurrentSourceInspect is set only by a trusted Host that verified the
	// linked Inspector function reads the current authoritative Workspace.
	// A Provider ID, matching response or cached snapshot is insufficient.
	// This field is the only qualification for a current-Source read in this
	// package; RuleDependencyRegistration carries the same Host declaration.
	CurrentSourceInspect bool
	// PlanRequiredCell is the selected member's one-cell Source change plan,
	// bound by the Host to the same trusted root as Inspect. Nil means the
	// selected Provider does not support the change.
	PlanRequiredCell func(dataID, attributeID, expectedSnapshot string, required bool) (operations.RequiredCellPreview, error)
}

// Selected is the typed authoring-side Inspector invoked after existing
// Composition has selected an exact contract and Provider. It preserves a
// Host guard and rejects stale selection before entering implementation code.
type Selected struct {
	core         selectedCore
	registration Registration
}

// selectedCore is the part every selected authoring operation of this package
// shares: the selection/registration agreement checked at Bind, and the lease
// whose actual binding is re-compared with the registration before each call.
// Which function is invoked, what it is given and how its answer is checked
// stay with each operation, because their signatures and projections differ.
type selectedCore struct {
	coordinator    *composition.Coordinator
	providerID     string
	artifactDigest string
	label          string
}

// bindSelectedCore checks that the existing Composition selected exactly the
// accepted contract in the authoring scope and that the Host registration
// names that selection's Provider and binding artifact. It does not judge what
// the registered function reads; that remains the Host's declaration.
func bindSelectedCore(
	label string,
	registry *composition.Registry,
	selection composition.Selection,
	binding composition.Binding,
	acceptedContract composition.Contract,
	providerID, artifactDigest string,
	implemented bool,
	currentHostGuard func(composition.Binding) error,
) (selectedCore, error) {
	if selection.Scope != "authoring-tool" ||
		selection.Contract != acceptedContract ||
		acceptedContract.ID == "" || acceptedContract.Version == "" || acceptedContract.Shape == "" {
		return selectedCore{}, fmt.Errorf("%s selection or contract mismatch", label)
	}
	if providerID == "" ||
		providerID != selection.ProviderID ||
		providerID != binding.ProviderID ||
		artifactDigest != binding.ArtifactDigest ||
		!implemented {
		return selectedCore{}, fmt.Errorf("%s selected and registered implementation differ", label)
	}
	coordinator, err := composition.NewSelectedCoordinator(
		registry, selection, binding, composition.NewScope(), currentHostGuard,
	)
	if err != nil {
		return selectedCore{}, fmt.Errorf("%s selected binding rejected: %w", label, err)
	}
	return selectedCore{coordinator: coordinator, providerID: providerID, artifactDigest: artifactDigest, label: label}, nil
}

func (c *selectedCore) available() bool { return c != nil && c.coordinator != nil }

// acquire applies the current Registry selection and Host guard, then refuses
// a lease whose actual binding is no longer the registered implementation.
// On success the caller owns the returned lease and must release it.
func (c *selectedCore) acquire() (*composition.Lease, error) {
	lease, err := c.coordinator.Acquire()
	if err != nil {
		return nil, err
	}
	if lease.Binding.ProviderID != c.providerID ||
		lease.Binding.ArtifactDigest != c.artifactDigest {
		lease.Release()
		return nil, fmt.Errorf("%s actual binding differs from registration", c.label)
	}
	return lease, nil
}

// Bind checks the declaration selection against the trusted implementation
// supplied by the Host. Accepted contract provenance, actual artifact bytes,
// Required Source closure and Disclosure remain separate qualifications.
// No legacy application-runtime Service Carrier is used.
func Bind(
	registry *composition.Registry,
	selection composition.Selection,
	binding composition.Binding,
	acceptedContract composition.Contract,
	registration Registration,
	currentHostGuard func(composition.Binding) error,
) (*Selected, error) {
	shared, err := bindSelectedCore("inspector", registry, selection, binding, acceptedContract,
		registration.ProviderID, registration.ArtifactDigest, registration.Inspect != nil, currentHostGuard)
	if err != nil {
		return nil, err
	}
	return &Selected{core: shared, registration: registration}, nil
}

// Inspect satisfies the same typed Port used by CLI and Studio. A current
// Registry/Host denial rejects invocation instead of silently using a builtin.
// The runtime invocation of this function is observable, but this read-only
// adapter does not provide independently verified executable provenance.
// CanonicalInspectionMessages reports whether this selection forwards the canonical
// Operation's error text unchanged. The CLI uses it to decide whether a failure
// message may be shown verbatim or must be replaced (#3420).
func (s *Selected) CanonicalInspectionMessages() bool {
	if s == nil {
		return false
	}
	return s.registration.CanonicalMessages
}

func (s *Selected) Inspect(subject sourceindex.Subject) (operations.SubjectInspection, error) {
	if s == nil || !s.core.available() {
		return operations.SubjectInspection{}, errors.New("inspector selected service unavailable")
	}
	lease, err := s.core.acquire()
	if err != nil {
		return operations.SubjectInspection{}, err
	}
	defer lease.Release()
	value, err := s.registration.Inspect(subject)
	if err != nil {
		return operations.SubjectInspection{}, err
	}
	if err := operations.ValidateInspectionProjection(subject, value); err != nil {
		return operations.SubjectInspection{}, err
	}
	return value, nil
}

// InspectAtSnapshot is available only when the composing Host verified a
// linked Inspector that resolves the current Source on each invocation.
// This is a read-only precondition, never a Source Writer qualification.
func (s *Selected) InspectAtSnapshot(subject sourceindex.Subject, expectedSnapshot string) (operations.SubjectInspection, error) {
	if s == nil || !s.core.available() {
		return operations.SubjectInspection{}, errors.New("inspector selected service unavailable")
	}
	if !s.registration.CurrentSourceInspect {
		return operations.SubjectInspection{}, &operations.InspectionError{
			Code:    operations.InspectionSnapshotUnsupported,
			Message: "selected Inspector does not support current Source snapshot inspection",
		}
	}
	// Inspect retains selection, binding, Host guard, workspace origin and
	// projection checks. For this explicitly pinned reader it loads Source anew.
	value, err := s.Inspect(subject)
	if err != nil {
		return operations.SubjectInspection{}, err
	}
	if err := operations.CheckInspectionSnapshot(value.WorldFingerprint, value.SourceIndexFingerprint, expectedSnapshot); err != nil {
		return operations.SubjectInspection{}, err
	}
	return value, nil
}

// ErrRequiredCellUnsupported is returned when the selected Provider offers no
// one-cell Source change plan, or cannot read the current Source.
var ErrRequiredCellUnsupported error = requiredCellUnsupported{}

type requiredCellUnsupported struct{}

func (requiredCellUnsupported) Error() string {
	return "selected Inspector does not support required-cell planning"
}

// RequiredCellUnsupported lets a Host classify the refusal without importing
// this package.
func (requiredCellUnsupported) RequiredCellUnsupported() bool { return true }

// ProviderIdentity names the selection this service was bound to. It is the
// Host's registration, not an attestation of executable bytes.
func (s *Selected) ProviderIdentity() (providerID, artifactDigest string) {
	if s == nil {
		return "", ""
	}
	return s.core.providerID, s.core.artifactDigest
}

// PlanRequiredCellAtSnapshot asks the selected Provider, under the same lease
// and Host guard as Inspect, for a one-cell plan at the caller's snapshot.
// A Provider that cannot read the current Source, or offers no plan, is
// refused with ErrRequiredCellUnsupported; no other Reader is substituted.
// The plan is still not a Review, an Accept, or a Writer Grant.
func (s *Selected) PlanRequiredCellAtSnapshot(dataID, attributeID, expectedSnapshot string, required bool) (operations.RequiredCellPreview, error) {
	if s == nil || !s.core.available() {
		return operations.RequiredCellPreview{}, errors.New("inspector selected service unavailable")
	}
	if !s.registration.CurrentSourceInspect || s.registration.PlanRequiredCell == nil {
		return operations.RequiredCellPreview{}, ErrRequiredCellUnsupported
	}
	lease, err := s.core.acquire()
	if err != nil {
		return operations.RequiredCellPreview{}, err
	}
	defer lease.Release()
	return s.registration.PlanRequiredCell(dataID, attributeID, expectedSnapshot, required)
}
