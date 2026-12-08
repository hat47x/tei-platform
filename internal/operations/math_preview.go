package operations

import "tei/internal/workspace"

// ReadSavedMathPreview reads the current saved Workspace once, then delegates
// selection and byte identity checks to the existing authoring Reader path.
// The caller must resolve the trusted Workspace root before entering here.
// It is a read-only projection, not a lock, Writer Grant or accepted expression.
// A successful read can become historical immediately after the observation.
func ReadSavedMathPreview(root string, request workspace.ExplicitMathPreviewUTF16Request) (workspace.ExplicitMathPreview, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return workspace.ExplicitMathPreview{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	return workspace.SelectExplicitMathPreviewUTF16(root, loaded, request)
}
