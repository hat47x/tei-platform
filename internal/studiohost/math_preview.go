package studiohost

import (
	"errors"

	"tei/internal/failure"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// MathPreviewResponse reports a local read-only observation, not an editor
// revision, acceptance record, disclosure grant or renderer result.
// No browser or HTTP binding is added by this Go-only entry point.
type MathPreviewResponse struct {
	// WorkspaceID identifies the successful read within this Host instance.
	// It is not a persistent Workspace identity or request generation.
	WorkspaceID string                         `json:"workspaceId,omitempty"`
	OK          bool                           `json:"ok"`
	Value       *workspace.ExplicitMathPreview `json:"value,omitempty"`
	Failure     *Failure                       `json:"failure,omitempty"`
}

// ReadSavedMathPreview uses the same startup Workspace allowlist as Inspect.
// Only the built-in local operation is connected here. A host with selected
// services must explicitly compose a compatible read service before exposing
// math preview; silently loading the local Workspace would bypass selection.
// The root is checked again after reading, but this is not an atomic snapshot
// or a guarantee that a subsequent read sees the same bytes.
func (h *ReadOnly) ReadSavedMathPreview(id string, request workspace.ExplicitMathPreviewUTF16Request) MathPreviewResponse {
	root, denied := h.workspace(id)
	if denied != nil {
		return MathPreviewResponse{Failure: denied}
	}
	if h.services != nil {
		return MathPreviewResponse{Failure: businessRejection(
			"MATH_PREVIEW_UNSUPPORTED", "selected services do not expose a saved math preview operation",
		)}
	}
	value, err := operations.ReadSavedMathPreview(root, request)
	if _, denied := h.workspace(id); denied != nil {
		return MathPreviewResponse{Failure: denied}
	}
	if errors.Is(err, workspace.ErrMathPreviewUnsupported) {
		return MathPreviewResponse{Failure: businessRejection(
			"MATH_PREVIEW_UNSUPPORTED", "the selected math delimiter is not supported",
		)}
	}
	if err != nil {
		// The operation is read-only, so even a load or index failure cannot
		// leave an unknown write effect. Do not expose internal paths or
		// raw source text through error messages.
		return MathPreviewResponse{Failure: &Failure{
			Code:      "MATH_PREVIEW_UNAVAILABLE",
			Message:   "the saved source or selection could not be read at the requested revision",
			Kind:      string(failure.TechnicalFailure),
			Retryable: string(failure.NotRetryable),
		}}
	}
	return MathPreviewResponse{WorkspaceID: id, OK: true, Value: &value}
}
