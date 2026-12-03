package studiohost

import (
	"errors"

	"tei/internal/operations"
)

// RequiredCellPlanningService is offered by a selected Inspector Provider that
// can plan Studio's one-cell required change from the current Source (#4583).
// It is optional: a Provider without it does not support the change, and the
// Host never substitutes another Reader.
type RequiredCellPlanningService interface {
	InspectionService
	ProviderIdentity() (providerID, artifactDigest string)
	PlanRequiredCellAtSnapshot(dataID, attributeID, expectedSnapshot string, required bool) (operations.RequiredCellPreview, error)
}

// RequiredCellPlan is one Provider plan bound to the Host-resolved Workspace.
// TrustedRoot never leaves the Go side: it is for the composing Host that
// reviews and accepts the plan, not for a renderer.
type RequiredCellPlan struct {
	WorkspaceID    string
	TrustedRoot    string `json:"-"`
	ProviderID     string
	ArtifactDigest string
	Preview        operations.RequiredCellPreview
}

// Failure codes of the required-cell plan entrance.
const (
	RequiredCellProviderAbsent      = "REQUIRED_CELL_PROVIDER_ABSENT"
	RequiredCellProviderUnsupported = "REQUIRED_CELL_PROVIDER_UNSUPPORTED"
	RequiredCellPlanRefused         = "REQUIRED_CELL_PLAN_REFUSED"
)

// PlanRequiredCell asks the Host-selected Provider of an allowlisted Workspace
// for a one-cell plan at the caller's previous snapshot. It writes nothing and
// is not a Review, an Accept, or a Writer Grant. The renderer supplies IDs
// only; the root is the one fixed at Host start-up and re-identified here.
func (h *ReadOnly) PlanRequiredCell(id, dataID, attributeID, expectedSnapshot string, required bool) (RequiredCellPlan, *Failure) {
	root, denied := h.workspace(id)
	if denied != nil {
		return RequiredCellPlan{}, denied
	}
	if h.services == nil {
		return RequiredCellPlan{}, businessRejection(RequiredCellProviderAbsent,
			"no Inspector Provider is selected by this Host, so the change cannot be planned")
	}
	services, err := h.services(root)
	if err != nil || services.Inspection == nil {
		return RequiredCellPlan{}, businessRejection(RequiredCellProviderAbsent,
			"the selected Inspector Provider is not available for this Workspace")
	}
	planner, ok := services.Inspection.(RequiredCellPlanningService)
	if !ok {
		return RequiredCellPlan{}, businessRejection(RequiredCellProviderUnsupported,
			"the selected Inspector Provider does not offer a required-cell plan")
	}
	providerID, digest := planner.ProviderIdentity()
	preview, err := planner.PlanRequiredCellAtSnapshot(dataID, attributeID, expectedSnapshot, required)
	if err != nil {
		var validation *operations.ValidationFailure
		var inspection *operations.InspectionError
		var unsupported interface{ RequiredCellUnsupported() bool }
		switch {
		case errors.As(err, &validation), errors.As(err, &inspection):
			return RequiredCellPlan{}, operationFailure(err)
		case errors.As(err, &unsupported) && unsupported.RequiredCellUnsupported():
			return RequiredCellPlan{}, businessRejection(RequiredCellProviderUnsupported, err.Error())
		}
		// The planner's own refusals name Data and attribute IDs, never paths.
		return RequiredCellPlan{}, businessRejection(RequiredCellPlanRefused, err.Error())
	}
	return RequiredCellPlan{
		WorkspaceID: id, TrustedRoot: root,
		ProviderID: providerID, ArtifactDigest: digest,
		Preview: preview,
	}, nil
}

// TrustedRoots lists the roots fixed at start-up, for the composing Host only
// (for example, to refuse a grant file stored inside a Workspace). It is never
// a renderer response.
func (h *ReadOnly) TrustedRoots() []string {
	roots := make([]string, 0, len(h.refs))
	for _, ref := range h.refs {
		roots = append(roots, h.roots[ref.ID])
	}
	return roots
}
