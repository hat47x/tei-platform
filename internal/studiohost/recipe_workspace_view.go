package studiohost

import (
	"tei/internal/operations"
	"tei/internal/workspace"
)

// WorkspaceRecipesResponse is a read-only projection of the standard-recipe
// composition status of the whole Workspace. It exists beside RecipesResponse
// rather than replacing it: the two reads answer different questions, and the
// report states which question it answered (an application-scoped report names
// its application and a workspace-wide report names none, and the basis of each
// proposal states the scope of its counts). OK reports that the projection was
// produced; it does not accept the design, does not grant execution, and `rank`
// is a coverage order within the reported set, not a business priority.
type WorkspaceRecipesResponse struct {
	OK      bool                             `json:"ok"`
	Value   *operations.StandardRecipeReport `json:"value,omitempty"`
	Failure *Failure                         `json:"failure,omitempty"`
}

// ViewRecipesWorkspace derives the standard-recipe composition status of every
// application in one Workspace, the same projection `tei recipes` writes when
// `-application` is omitted. The Workspace-wide read is the one that shows a
// declaration clearing entries in more than one application; a filtered report
// cannot show that, because its counts cover the filtered application only.
func (h *ReadOnly) ViewRecipesWorkspace(workspaceID string) WorkspaceRecipesResponse {
	root, denied := h.workspace(workspaceID)
	if denied != nil {
		return WorkspaceRecipesResponse{Failure: denied}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return WorkspaceRecipesResponse{Failure: operationFailure(err)}
	}
	value := operations.DeriveStandardRecipes(loaded.World, "")
	return WorkspaceRecipesResponse{OK: true, Value: &value}
}
