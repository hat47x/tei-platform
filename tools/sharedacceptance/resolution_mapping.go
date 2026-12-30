package sharedacceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tei/internal/sourceindex"
	"tei/internal/threeelement"
)

// This file maps a resolved three-element merge (the unanimous reviews applied
// to a candidate model) onto the acceptance boundary's input shape.
//
// The Owner decisions (2026-12-09, recorded in the parallel-editing design
// §4.3) fix the three questions this mapping had to answer:
//
//   - ① the Delta is built by comparing the base and the resolved model per
//     identifier. The acceptance boundary's Operation has 14 kinds, so
//     Function/Business/CRUD/cross-reference changes and Data removals have no
//     operation. If ANY diff is inexpressible or ANY
//     conflict is left open, NO candidate is built and the
//     inexpressible identifiers are returned with reasons -- a partial
//     candidate would let a fraction of the agreed change be accepted.
//   - ② the caller declares the correspondence explicitly (workspace revision,
//     base model fingerprint, namespace, per-data placements). The mapping
//     never guesses a version. The base fingerprint is checked against the
//     proposal's record; the correspondence itself is recorded as an
//     unverified declaration.
//   - ③ the Evidence uses the existing artifact form with one new kind
//     (three-element-review-resolution) carrying the three versions, the
//     aggregation and the applied list. Review documents are not Workspace
//     sources, so the Source-position evidence form is not used.
//
// The mapping is a proposal-builder, not a writer: it produces a Candidate for
// the existing acceptance boundary and accepts nothing.

const (
	evidenceArtifactKindReviewResolution = "three-element-review-resolution"
	reviewResolutionArtifactSchema       = "tei.reference.review-resolution-artifact/v0"
)

// ReviewResolutionArtifact is the payload of the new artifact Evidence kind:
// what the resolution was computed from, what it produced, and the
// correspondence declaration behind it.
type ReviewResolutionArtifact struct {
	Schema string `json:"schema"`
	// Revisions are the three versions the proposal was computed from, as the
	// proposal recorded them.
	Revisions []threeelement.MergeProposalRevision `json:"revisions"`
	// ResolvedFingerprint is the fingerprint of the candidate model the
	// resolution produced.
	ResolvedFingerprint string `json:"resolvedFingerprint"`
	// Correspondence is the caller's declaration that ties this proposal to a
	// Workspace revision. The base fingerprint in it was checked against the
	// proposal; the workspace revision was not verified against anything.
	Correspondence ReviewResolutionCorrespondence `json:"correspondence"`
	// Aggregation is what the reviewers said, as aggregated.
	Aggregation threeelement.ReviewAggregation `json:"aggregation"`
	// Applied lists the identities the reviews settled.
	Applied []threeelement.AppliedReview `json:"applied"`
}

// ReviewResolutionCorrespondence is the decision-② declaration. Verified names
// what was actually checked, so a reader never takes the workspace revision for
// a verified fact.
type ReviewResolutionCorrespondence struct {
	WorkspaceRevision string `json:"workspaceRevision"`
	BaseFingerprint   string `json:"baseFingerprint"`
	Verified          string `json:"verified"`
}

const correspondenceVerificationBaseFingerprintOnly = "base-fingerprint-only"

func decodeReviewResolutionArtifact(data []byte) (ReviewResolutionArtifact, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var artifact ReviewResolutionArtifact
	if err := decoder.Decode(&artifact); err != nil {
		return ReviewResolutionArtifact{}, err
	}
	return artifact, nil
}

func reviewResolutionArtifactCanonicalBytes(artifact ReviewResolutionArtifact) ([]byte, error) {
	if artifact.Schema != reviewResolutionArtifactSchema {
		return nil, fmt.Errorf("review-resolution artifact のschema %q は未対応です（%q）",
			artifact.Schema, reviewResolutionArtifactSchema)
	}
	return json.Marshal(artifact)
}

// ResolutionDeclaration is the decision-② declaration: the caller states how
// the resolved model maps onto the Workspace. Every field is a statement the
// mapping refuses to guess.
type ResolutionDeclaration struct {
	// ID is the candidate id the boundary will address this change by.
	ID string `json:"id"`
	// Intent is the human-readable purpose carried on the candidate.
	Intent string `json:"intent"`
	// WorkspaceRevision is the Workspace revision this proposal is based on. It
	// becomes the candidate's baseModelRevision. It is an unverified
	// declaration: the mapping does not resolve it against the Workspace.
	WorkspaceRevision string `json:"workspaceRevision"`
	// BaseFingerprint is the base model fingerprint the caller read. It is
	// checked against the proposal's recorded base version.
	BaseFingerprint string `json:"baseFingerprint"`
	// Namespace is the semantic namespace the generated operations declare.
	Namespace string `json:"namespace"`
	// Placements declare, per added data identifier, the semantic file path the
	// add-data operation needs. An added data without one is inexpressible.
	Placements map[string]string `json:"placements,omitempty"`
	// Origin is provenance for the candidate. It carries no authority.
	Origin Origin `json:"origin,omitempty"`
}

// InexpressibleDiff identifies an unresolved conflict or a base→resolved
// change that has no operation in the acceptance boundary's closed vocabulary.
type InexpressibleDiff struct {
	Category string `json:"category"`
	ID       string `json:"id"`
	Reason   string `json:"reason"`
}

// The closed reasons no candidate is built. Except for conflict-left-open, which
// a review settles, each names what is missing, so lifting one later is a
// deliberate extension of the operation vocabulary.
const (
	// InexpressibleReasonConflictLeftOpen: the review has not settled the conflict.
	InexpressibleReasonConflictLeftOpen = "conflict-left-open"
	// InexpressibleReasonDataRemoval: the 14 operations cannot delete a Data.
	InexpressibleReasonDataRemoval = "data-removal-has-no-operation"
	// InexpressibleReasonCategoryNoOperation: the category has no operation.
	InexpressibleReasonCategoryNoOperation = "category-has-no-operation"
	// InexpressibleReasonSymbolNotIdentifier: the model's display name is not
	// an identifier-like symbol the operations can declare.
	InexpressibleReasonSymbolNotIdentifier = "symbol-is-not-an-identifier"
	// InexpressibleReasonIDNotCanonical: the identifier does not derive from
	// the declared namespace and symbol, and the mapping does not rewrite IDs.
	InexpressibleReasonIDNotCanonical = "id-does-not-match-namespace-and-symbol"
	// InexpressibleReasonAttributeNotCanonical: an attribute lacks a type or
	// its identifier does not derive from the owning element and symbol.
	InexpressibleReasonAttributeNotCanonical = "attribute-does-not-match-or-has-no-type"
	// InexpressibleReasonStructureNoOperation: relations, keys, table and
	// persistence declarations have no operation on an added data today.
	InexpressibleReasonStructureNoOperation = "relations-keys-table-have-no-operation"
	// InexpressibleReasonRenameNotSameSegment: set-symbol only renames within
	// the same identifier segment.
	InexpressibleReasonRenameNotSameSegment = "rename-does-not-derive-the-same-segment"
	// InexpressibleReasonAttributeDiff: attribute-level changes have no
	// operation (there is no add/change-attribute operation).
	InexpressibleReasonAttributeDiff = "attribute-changes-have-no-operation"
	// InexpressibleReasonNumberTypeUnresolved: a number without an established
	// type correspondence cannot be guessed as integer or decimal (#8277).
	InexpressibleReasonNumberTypeUnresolved = "number-type-has-no-established-correspondence"
	// InexpressibleReasonAuthorityNoOperation: add-data cannot carry authority limits.
	InexpressibleReasonAuthorityNoOperation = "authority-limits-have-no-operation"
	// InexpressibleReasonNoPlacement: an added data has no declared placement.
	InexpressibleReasonNoPlacement = "added-data-has-no-declared-placement"
)

// MapResolutionToCandidate builds an acceptance candidate from a resolved
// three-element merge, following the Owner decisions ①②③.
//
// It returns (candidate, nil inexpressible, nil error) when no conflict was left
// open and every diff was expressible, and (zero candidate, the inexpressible
// list, nil error) otherwise -- never a partial candidate. An error means the inputs were
// malformed: a bad declaration, a base fingerprint that does not match the
// proposal, or a resolved model the resolution did not produce.
func MapResolutionToCandidate(
	decl ResolutionDeclaration,
	proposal threeelement.MergeResult,
	aggregation threeelement.ReviewAggregation,
	resolution threeelement.ReviewResolution,
	base, resolved threeelement.ThreeElementModel,
) (Candidate, []InexpressibleDiff, error) {
	if strings.TrimSpace(decl.ID) == "" {
		return Candidate{}, nil, fmt.Errorf("the declaration needs a candidate id")
	}
	if !revisionPattern.MatchString(strings.TrimSpace(decl.WorkspaceRevision)) {
		return Candidate{}, nil, fmt.Errorf(
			"the declared workspace revision %q is not an exact sha256 revision", decl.WorkspaceRevision)
	}
	if strings.TrimSpace(decl.BaseFingerprint) == "" {
		return Candidate{}, nil, fmt.Errorf("the declaration needs the base model fingerprint it read")
	}
	if strings.TrimSpace(decl.Namespace) == "" {
		return Candidate{}, nil, fmt.Errorf("the declaration needs a semantic namespace")
	}
	if _, err := canonical("namespace", decl.Namespace); err != nil {
		return Candidate{}, nil, err
	}
	if len(proposal.Revisions) == 0 {
		return Candidate{}, nil, fmt.Errorf("the proposal records no versions; it cannot be tied to a base")
	}
	if proposal.Revisions[0].Side != threeelement.MergeProposalSideBase ||
		proposal.Revisions[0].Fingerprint != decl.BaseFingerprint {
		return Candidate{}, nil, fmt.Errorf(
			"the declared base fingerprint %s does not match the proposal's recorded base %s: the mapping does not merge against a base the caller did not read",
			decl.BaseFingerprint, proposal.Revisions[0].Fingerprint)
	}
	if threeelement.ModelFingerprint(resolved) != threeelement.ModelFingerprint(resolution.Resolved) {
		return Candidate{}, nil, fmt.Errorf(
			"the resolved model is not the one the resolution produced: the mapping does not apply a resolution to a different model")
	}

	// An open conflict need not appear in the diff (e.g. add-add or a
	// header retaining its base value). Refuse it before mapping any changes.
	if len(resolution.Unresolved) != 0 {
		inexpressible := make([]InexpressibleDiff, 0, len(resolution.Unresolved))
		for _, conflict := range resolution.Unresolved {
			inexpressible = append(inexpressible, InexpressibleDiff{
				Category: conflict.Category, ID: conflict.ID, Reason: InexpressibleReasonConflictLeftOpen,
			})
		}
		sortInexpressible(inexpressible)
		return Candidate{}, inexpressible, nil
	}

	diff := threeelement.DiffModels(base, resolved)
	var inexpressible []InexpressibleDiff
	var ops []Operation
	for _, entry := range diff.Added {
		if entry.Category != threeelement.DiffCategoryData {
			inexpressible = append(inexpressible, InexpressibleDiff{
				Category: entry.Category, ID: entry.ID, Reason: InexpressibleReasonCategoryNoOperation,
			})
			continue
		}
		op, reason := mapAddedData(decl, resolved, entry)
		if reason != "" {
			inexpressible = append(inexpressible, InexpressibleDiff{
				Category: entry.Category, ID: entry.ID, Reason: reason,
			})
			continue
		}
		ops = append(ops, op)
	}
	for _, entry := range diff.Changed {
		if entry.Category != threeelement.DiffCategoryData {
			inexpressible = append(inexpressible, InexpressibleDiff{
				Category: entry.Category, ID: entry.ID, Reason: InexpressibleReasonCategoryNoOperation,
			})
			continue
		}
		op, reason := mapChangedData(decl, base, resolved, entry)
		if reason != "" {
			inexpressible = append(inexpressible, InexpressibleDiff{
				Category: entry.Category, ID: entry.ID, Reason: reason,
			})
			continue
		}
		ops = append(ops, op)
	}
	for _, entry := range diff.Removed {
		reason := InexpressibleReasonCategoryNoOperation
		if entry.Category == threeelement.DiffCategoryData {
			reason = InexpressibleReasonDataRemoval
		}
		inexpressible = append(inexpressible, InexpressibleDiff{
			Category: entry.Category, ID: entry.ID, Reason: reason,
		})
	}
	if len(inexpressible) > 0 {
		sortInexpressible(inexpressible)
		return Candidate{}, inexpressible, nil
	}
	if len(ops) == 0 {
		return Candidate{}, nil, fmt.Errorf(
			"the base and the resolved model are identical; there is no agreed change to map")
	}
	sortOpsByID(ops)

	artifact := buildResolutionArtifact(proposal, aggregation, resolution, resolved, decl)
	payload, err := reviewResolutionArtifactCanonicalBytes(artifact)
	if err != nil {
		return Candidate{}, nil, err
	}
	candidate := Candidate{
		Schema:            candidateSchema,
		ID:                decl.ID,
		BaseModelRevision: decl.WorkspaceRevision,
		Origin:            decl.Origin,
		Intent:            decl.Intent,
		Evidence: []Evidence{{
			Artifact: &EvidenceArtifact{
				Kind:                evidenceArtifactKindReviewResolution,
				Schema:              reviewResolutionArtifactSchema,
				ArtifactFingerprint: sourceindex.Fingerprint(payload),
				Payload:             payload,
			},
		}},
		Delta: ops,
	}
	normalized, _, err := normalizeCandidate(candidate)
	if err != nil {
		return Candidate{}, nil, fmt.Errorf("the mapped candidate does not pass the acceptance boundary's own normalization: %w", err)
	}
	return normalized, nil, nil
}

// mapAddedData expresses one added Data element as add-data. It returns a
// reason instead of an operation when anything about the element falls outside
// the operation vocabulary, so the caller never receives a silently reduced
// declaration.
func mapAddedData(decl ResolutionDeclaration, resolved threeelement.ThreeElementModel, entry threeelement.DiffEntry) (Operation, string) {
	element, ok := findData(resolved, entry.ID)
	if !ok {
		return Operation{}, InexpressibleReasonSymbolNotIdentifier
	}
	segment, err := segmentOf(element.Name)
	if err != nil {
		return Operation{}, InexpressibleReasonSymbolNotIdentifier
	}
	wantID := decl.Namespace + "." + segment
	if element.ID != wantID {
		return Operation{}, InexpressibleReasonIDNotCanonical
	}
	if len(element.Relations) > 0 || len(element.ForeignKeys) > 0 ||
		len(element.UniqueConstraints) > 0 || len(element.CompositeKey) > 0 ||
		element.Table != "" || element.Description != "" {
		return Operation{}, InexpressibleReasonStructureNoOperation
	}
	if len(element.AuthorityLimits) > 0 {
		return Operation{}, InexpressibleReasonAuthorityNoOperation
	}
	placement, declared := decl.Placements[element.ID]
	if !declared || strings.TrimSpace(placement) == "" {
		return Operation{}, InexpressibleReasonNoPlacement
	}
	spec := DataSpec{Namespace: decl.Namespace, ID: element.ID, Symbol: element.Name}
	for _, attr := range element.Attributes {
		attrSegment, err := segmentOf(attr.Name)
		// Match the whitespace handling of the acceptance boundary's
		// canonical ID parser before deciding whether a type is expressible.
		attributeType := strings.TrimSpace(attr.Type)
		if err != nil || attributeType == "" || attr.ID != element.ID+"."+attrSegment {
			return Operation{}, InexpressibleReasonAttributeNotCanonical
		}
		if attributeType == "number" || attributeType == "std.number" {
			return Operation{}, InexpressibleReasonNumberTypeUnresolved
		}
		// The current operation has no representation for these declarations.
		// Do not infer a business key, storage column or Required from them.
		if attr.Key || attr.Column != "" || attr.Nullable {
			return Operation{}, InexpressibleReasonAttributeDiff
		}
		spec.Attributes = append(spec.Attributes, AttributeSpec{ID: attr.ID, Symbol: attr.Name, Type: attributeType})
	}
	if len(spec.Attributes) == 0 {
		return Operation{}, InexpressibleReasonAttributeNotCanonical
	}
	// The add-data operation carries everything inside its DataSpec (the
	// boundary's onlyFields refuses namespace/id on the operation itself) and
	// requires a placement for the new semantic file.
	return Operation{
		Op:        opAddData,
		Placement: placement,
		Data:      &spec,
	}, ""
}

// mapChangedData expresses one changed Data element. Only a rename whose new
// symbol derives the same identifier segment is expressible (set-symbol's own
// rule): everything else -- attribute changes, key changes, persistence moves --
// has no operation today.
func mapChangedData(decl ResolutionDeclaration, base, resolved threeelement.ThreeElementModel, entry threeelement.DiffEntry) (Operation, string) {
	baseElement, baseOK := findData(base, entry.ID)
	resolvedElement, resolvedOK := findData(resolved, entry.ID)
	if !baseOK || !resolvedOK {
		return Operation{}, InexpressibleReasonSymbolNotIdentifier
	}
	if !sameDataShape(baseElement, resolvedElement) {
		return Operation{}, InexpressibleReasonAttributeDiff
	}
	if baseElement.Name == resolvedElement.Name {
		return Operation{}, InexpressibleReasonAttributeDiff
	}
	segment, err := segmentOf(resolvedElement.Name)
	if err != nil || segment != lastIDSegment(resolvedElement.ID) {
		return Operation{}, InexpressibleReasonRenameNotSameSegment
	}
	return Operation{
		Op:     opSetSymbol,
		Kind:   "data",
		ID:     resolvedElement.ID,
		Symbol: resolvedElement.Name,
	}, ""
}

// findData returns the Data element with the given identifier. A model that
// declares the identifier twice is not found: the diff already reduced
// ambiguous identities, and choosing one would be a guess.
func findData(model threeelement.ThreeElementModel, id string) (threeelement.DataElement, bool) {
	found := -1
	for i, element := range model.DataElements {
		if element.ID == id {
			if found >= 0 {
				return threeelement.DataElement{}, false
			}
			found = i
		}
	}
	if found < 0 {
		return threeelement.DataElement{}, false
	}
	return model.DataElements[found], true
}

// sameDataShape compares all declarations other than the display name.
// Optional slices use the same JSON equivalence as the model comparison.
// AuthorityLimits participates here even though the structural fingerprint
// excludes it: a set-symbol operation cannot carry a changed authority limit.
func sameDataShape(a, b threeelement.DataElement) bool {
	a.Name, b.Name = "", ""
	left, leftErr := json.Marshal(a)
	right, rightErr := json.Marshal(b)
	return leftErr == nil && rightErr == nil && bytes.Equal(left, right)
}

func buildResolutionArtifact(
	proposal threeelement.MergeResult,
	aggregation threeelement.ReviewAggregation,
	resolution threeelement.ReviewResolution,
	resolved threeelement.ThreeElementModel,
	decl ResolutionDeclaration,
) ReviewResolutionArtifact {
	return ReviewResolutionArtifact{
		Schema:              reviewResolutionArtifactSchema,
		Revisions:           proposal.Revisions,
		ResolvedFingerprint: threeelement.ModelFingerprint(resolved),
		Correspondence: ReviewResolutionCorrespondence{
			WorkspaceRevision: decl.WorkspaceRevision,
			BaseFingerprint:   decl.BaseFingerprint,
			Verified:          correspondenceVerificationBaseFingerprintOnly,
		},
		Aggregation: aggregation,
		Applied:     resolution.Applied,
	}
}

func sortInexpressible(list []InexpressibleDiff) {
	sort.Slice(list, func(a, b int) bool {
		if list[a].Category != list[b].Category {
			return list[a].Category < list[b].Category
		}
		if list[a].ID != list[b].ID {
			return list[a].ID < list[b].ID
		}
		return list[a].Reason < list[b].Reason
	})
}

func sortOpsByID(ops []Operation) {
	sort.Slice(ops, func(a, b int) bool {
		if ops[a].ID != ops[b].ID {
			return ops[a].ID < ops[b].ID
		}
		return ops[a].Op < ops[b].Op
	})
}
