package studiohost

import (
	"errors"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// This file is the Studio's read-only window onto the derived operation surface
// and onto one operation's screen form. Both are projections the CLI already
// produces from the same World (`tei operations`, `tei operation-form`); the
// Studio derives nothing of its own and gains no execution authority (#1127).
//
// The two entrances are separate on purpose:
//
//   - ViewOperationSurface lists what an application can do and where the
//     derivation found no operation, so a reader can navigate without naming an
//     operation first.
//   - ViewOperationForm answers what one chosen operation needs, so a screen
//     renders controls that exist only because the contract carries the fields.
//
// Neither answers with an empty projection for an operation the surface does not
// derive: an empty form reads like "nothing is required", which is the failure
// mode BuildOperationForm already refuses.

// OperationSurfaceResponse is a read-only projection of the derived surface.
// OK reports that the projection was produced. It does not accept the design,
// and the autonomy class it carries is not a runtime grant.
type OperationSurfaceResponse struct {
	OK      bool                         `json:"ok"`
	Value   *operations.OperationSurface `json:"value,omitempty"`
	Failure *Failure                     `json:"failure,omitempty"`
}

// OperationFormResponse is a read-only projection of one operation contract as a
// screen form. The form carries no execution authority and no editable scope the
// contract does not derive.
type OperationFormResponse struct {
	OK      bool                      `json:"ok"`
	Value   *operations.OperationForm `json:"value,omitempty"`
	Failure *Failure                  `json:"failure,omitempty"`
}

// ViewOperationSurface derives the standard operations of one application. An
// empty application ID asks for every application, which is the same rule the
// CLI's -application filter follows.
func (h *ReadOnly) ViewOperationSurface(workspaceID, applicationID string) OperationSurfaceResponse {
	root, denied := h.workspace(workspaceID)
	if denied != nil {
		return OperationSurfaceResponse{Failure: denied}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return OperationSurfaceResponse{Failure: operationFailure(err)}
	}
	value := operations.DeriveOperationSurface(loaded.World, strings.TrimSpace(applicationID))
	return OperationSurfaceResponse{OK: true, Value: &value}
}

// ViewOperationForm derives the screen form for one operation of one
// application. An empty or unknown identifier is refused rather than answered
// with a different operation's form.
func (h *ReadOnly) ViewOperationForm(workspaceID, applicationID, operationID string) OperationFormResponse {
	root, denied := h.workspace(workspaceID)
	if denied != nil {
		return OperationFormResponse{Failure: denied}
	}
	trimmedApplication := strings.TrimSpace(applicationID)
	trimmedOperation := strings.TrimSpace(operationID)
	if trimmedApplication == "" || trimmedOperation == "" {
		return OperationFormResponse{Failure: businessRejection(
			"INVALID_ARGUMENT",
			"viewing a form requires both an application ID and an operation ID",
		)}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return OperationFormResponse{Failure: operationFailure(err)}
	}
	value, err := operations.BuildOperationForm(
		loaded.World,
		core.CanonicalID(trimmedApplication),
		core.CanonicalID(trimmedOperation),
	)
	if err != nil {
		// BuildOperationForm reports an operation the surface does not derive as
		// a load-stage ValidationFailure. That is a request the caller can change,
		// not a host failure, so it must not be classified as retryable.
		var validation *operations.ValidationFailure
		if errors.As(err, &validation) {
			return OperationFormResponse{Failure: businessRejection(
				"OPERATION_NOT_DERIVED",
				"the requested operation is not derived for this application",
			)}
		}
		return OperationFormResponse{Failure: operationFailure(err)}
	}
	return OperationFormResponse{OK: true, Value: &value}
}

// ApplicationScreenResponse carries the existing application screen projection,
// not a new UI model or permission to execute any of its operations.
type ApplicationScreenResponse struct {
	OK      bool                          `json:"ok"`
	Value   *operations.ApplicationScreen `json:"value,omitempty"`
	Failure *Failure                      `json:"failure,omitempty"`
}

// ViewApplicationScreen loads one allowed Workspace and derives its screen
// using the same World and implementation as the CLI.
func (h *ReadOnly) ViewApplicationScreen(workspaceID, applicationID string) ApplicationScreenResponse {
	root, denied := h.workspace(workspaceID)
	if denied != nil {
		return ApplicationScreenResponse{Failure: denied}
	}
	id, err := core.ParseCanonicalID(strings.TrimSpace(applicationID))
	if err != nil {
		return ApplicationScreenResponse{Failure: businessRejection(
			"INVALID_ARGUMENT", "viewing a screen requires a valid application ID",
		)}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return ApplicationScreenResponse{Failure: operationFailure(err)}
	}
	value, err := operations.BuildApplicationScreen(loaded.World, id)
	if err != nil {
		return ApplicationScreenResponse{Failure: businessRejection(
			"APPLICATION_NOT_DERIVED", "the requested application screen is not derived",
		)}
	}
	return ApplicationScreenResponse{OK: true, Value: &value}
}
