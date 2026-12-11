package studiohost

import (
	"strings"

	"tei/internal/operations"
	"tei/internal/workspace"
)

// RecipesResponse is a read-only projection of the standard-recipe composition
// status of one application. OK reports that the projection was produced. It
// does not accept the design, does not grant execution, and the `rank` it
// carries is a coverage order within the reported set, not a business
// priority: which work matters first is the Owner's judgement.
type RecipesResponse struct {
	OK      bool                             `json:"ok"`
	Value   *operations.StandardRecipeReport `json:"value,omitempty"`
	Failure *Failure                         `json:"failure,omitempty"`
}

// ViewRecipes derives the standard-recipe composition status of one
// application, the same projection `tei recipes` writes. An empty application
// is refused rather than read as "every application": a screen that asks for
// nothing should get an argument failure, not a report it cannot place.
func (h *ReadOnly) ViewRecipes(workspaceID, applicationID string) RecipesResponse {
	root, denied := h.workspace(workspaceID)
	if denied != nil {
		return RecipesResponse{Failure: denied}
	}
	trimmedApplication := strings.TrimSpace(applicationID)
	if trimmedApplication == "" {
		return RecipesResponse{Failure: businessRejection(
			"INVALID_ARGUMENT",
			"viewing the standard-recipe composition requires an application ID",
		)}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return RecipesResponse{Failure: operationFailure(err)}
	}
	value := operations.DeriveStandardRecipes(loaded.World, trimmedApplication)
	return RecipesResponse{OK: true, Value: &value}
}
