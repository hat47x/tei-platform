package operations

import (
	"encoding/json"
	"fmt"
	"strings"

	"tei/internal/semantic"
	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// RequiredCellPreview is a local, read-only Source edit plan derived from one
// Workspace load. It is not a Shared Acceptance Review, permission to save,
// or a guarantee that the filesystem still matches this observation.
type RequiredCellPreview struct {
	Inspection    SubjectInspection
	ModelRevision string
	AttributeID   string
	Path          string
	Plan          sourceedit.RequiredCellPlan
}

// PlanRequiredCellAtSnapshot binds the existing required-cell planner to the
// exact parsed bytes of the selected Workspace. The caller must already have
// resolved the trusted Workspace root and bound the expected token to it;
// snapshot fingerprints alone do not distinguish identical Workspaces.
// This initial seam is not exposed to a renderer or a selected Provider.
func PlanRequiredCellAtSnapshot(root, dataID, attributeID, expectedSnapshot string, required bool) (RequiredCellPreview, error) {
	if expectedSnapshot == "" || strings.TrimSpace(expectedSnapshot) != expectedSnapshot {
		return RequiredCellPreview{}, fmt.Errorf("an exact previous snapshot fingerprint is required")
	}
	if dataID == "" || strings.TrimSpace(dataID) != dataID ||
		attributeID == "" || strings.TrimSpace(attributeID) != attributeID {
		return RequiredCellPreview{}, fmt.Errorf("exact Data and attribute identities are required")
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return RequiredCellPreview{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	if len(loaded.Imports) != 0 {
		return RequiredCellPreview{}, fmt.Errorf("required-cell planning across imported Workspaces is unsupported")
	}
	subject := sourceindex.Subject{Kind: "semantic-data", ID: dataID}
	canonical, err := inspectCanonical(loaded.World, subject)
	if err != nil {
		return RequiredCellPreview{}, err
	}
	var data semantic.Data
	if err := json.Unmarshal(canonical, &data); err != nil {
		return RequiredCellPreview{}, err
	}
	matches := 0
	var oldRequired bool
	for _, attr := range data.Attributes {
		if string(attr.ID) == attributeID {
			matches++
			oldRequired = attr.Required
		}
	}
	if matches != 1 {
		return RequiredCellPreview{}, fmt.Errorf("attribute %s has %d definitions in Data %s", attributeID, matches, dataID)
	}
	idx, read, err := workspace.IndexedLoadedSnapshot(root, loaded)
	if err != nil {
		return RequiredCellPreview{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	inspection, err := inspectionFromResolved(loaded, idx, subject, canonical)
	if err != nil {
		return RequiredCellPreview{}, err
	}
	if err := CheckInspectionSnapshot(inspection.WorldFingerprint, inspection.SourceIndexFingerprint, expectedSnapshot); err != nil {
		return RequiredCellPreview{}, err
	}
	// Resolve the source from the same index, not from a caller path, a
	// matching file name, or a second read of the live filesystem.
	var path string
	definitions := 0
	for _, ref := range inspection.Sources.References {
		if ref.Role == sourceindex.RoleDefinition {
			path = ref.ArtifactPath
			definitions++
		}
	}
	if definitions != 1 || !strings.HasSuffix(path, ".tei.md") {
		return RequiredCellPreview{}, fmt.Errorf("required-cell planning needs one indexed Markdown Data definition")
	}
	content, err := read(path)
	if err != nil {
		return RequiredCellPreview{}, err
	}
	plan, err := sourceedit.PlanRequiredCell(content, dataID, attributeID, required)
	if err != nil {
		return RequiredCellPreview{}, err
	}
	if (plan.Before == "yes") != oldRequired {
		return RequiredCellPreview{}, fmt.Errorf("required cell and Canonical attribute disagree")
	}
	return RequiredCellPreview{
		Inspection:    inspection,
		ModelRevision: sourceindex.ModelRevision(idx),
		AttributeID:   attributeID,
		Path:          path,
		Plan:          plan,
	}, nil
}
