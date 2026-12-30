package sharedacceptance

import (
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// This file pins the resolution→acceptance mapping against expected values
// written by hand from the Owner decisions ①②③ (2026-12-09, design §4.3):
//
//   - ① the Delta compares base and resolved per identifier, and ANY
//     inexpressible diff refuses the whole candidate with reasons -- never a
//     partial candidate;
//   - ② the caller declares workspace revision, base fingerprint, namespace and
//     placements; the base fingerprint is checked against the proposal;
//   - ③ the Evidence is the existing artifact form with the new
//     three-element-review-resolution kind, whose fingerprint the boundary's
//     own normalization must verify.

// mappingModel builds a three-element model with the given data elements.
func mappingModel(data ...threeelement.DataElement) threeelement.ThreeElementModel {
	model := threeelement.NewThreeElementModel("mapping-probe", "Mapping probe")
	model.DataElements = data
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	return model
}

func mappingData(id, name string, attributes ...threeelement.DataAttribute) threeelement.DataElement {
	return threeelement.DataElement{ID: id, Name: name, Attributes: attributes}
}

func mappingAttribute(id, name, typ string) threeelement.DataAttribute {
	return threeelement.DataAttribute{ID: id, Name: name, Type: typ}
}

const mappingWorkspaceRevision = "sha256:" + "aaaa" +
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// mappingDeclaration returns a valid declaration for the fixture base model.
func mappingDeclaration(base threeelement.ThreeElementModel) ResolutionDeclaration {
	return ResolutionDeclaration{
		ID:                "cand-resolution-mapping",
		Intent:            "合意したレビューを受理入力へ写す",
		WorkspaceRevision: mappingWorkspaceRevision,
		BaseFingerprint:   threeelement.ModelFingerprint(base),
		Namespace:         "sales",
		Placements: map[string]string{
			"sales.order_line": "semantic/sales/order_line.tei",
		},
		Origin: Origin{Kind: "cli", Actor: "reviewer-a"},
	}
}

// mappingRun performs the whole chain: merge, aggregate (no reviews), resolve,
// and map. It returns everything a test needs to assert on.
func mappingRun(t *testing.T, base, ours, theirs threeelement.ThreeElementModel, decl ResolutionDeclaration) (
	Candidate, []InexpressibleDiff, threeelement.ReviewResolution, error,
) {
	t.Helper()
	merge := threeelement.MergeModels(base, ours, theirs)
	aggregation, err := threeelement.AggregateReviews(merge, nil)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	candidate, inexpressible, err := MapResolutionToCandidate(
		decl, merge, aggregation, resolution, base, resolution.Resolved)
	return candidate, inexpressible, resolution, err
}

// An added simple data maps to one add-data operation, the evidence is the new
// artifact kind with a verifiable fingerprint, and the correspondence records
// that only the base fingerprint was checked.
func TestResolutionMappingBuildsAddDataAndArtifactEvidence(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(
		mappingData("sales.order", "Order"),
		mappingData("sales.order_line",
			"OrderLine",
			mappingAttribute("sales.order_line.order_id", "OrderID", "std.identifier"),
			mappingAttribute("sales.order_line.quantity", "Quantity", "std.integer"),
		),
	)
	theirs := base
	decl := mappingDeclaration(base)

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if len(inexpressible) != 0 {
		t.Fatalf("inexpressible = %+v, want none", inexpressible)
	}
	if candidate.BaseModelRevision != mappingWorkspaceRevision {
		t.Errorf("baseModelRevision = %q, want the declared workspace revision", candidate.BaseModelRevision)
	}
	if len(candidate.Delta) != 1 {
		t.Fatalf("delta = %d operations, want 1", len(candidate.Delta))
	}
	op := candidate.Delta[0]
	if op.Op != opAddData {
		t.Errorf("op = %q, want %q", op.Op, opAddData)
	}
	if op.Data == nil || op.Data.ID != "sales.order_line" || op.Data.Symbol != "OrderLine" {
		t.Errorf("data spec = %+v", op.Data)
	}
	if len(op.Data.Attributes) != 2 {
		t.Fatalf("attributes = %d, want 2", len(op.Data.Attributes))
	}
	if op.Placement != "semantic/sales/order_line.tei" {
		t.Errorf("placement = %q, want the declared one", op.Placement)
	}
	if candidate.Origin.Actor != "reviewer-a" {
		t.Errorf("origin actor = %q, want the declaration's actor", candidate.Origin.Actor)
	}

	if len(candidate.Evidence) != 1 || candidate.Evidence[0].Artifact == nil {
		t.Fatalf("evidence = %+v, want one artifact", candidate.Evidence)
	}
	artifact := candidate.Evidence[0].Artifact
	if artifact.Kind != evidenceArtifactKindReviewResolution {
		t.Errorf("artifact kind = %q, want %q", artifact.Kind, evidenceArtifactKindReviewResolution)
	}
	if artifact.Schema != reviewResolutionArtifactSchema {
		t.Errorf("artifact schema = %q", artifact.Schema)
	}
	// The schema identifier is asserted as a literal, so a schema-version
	// coverage scan finds it named by a test.
	if artifact.Schema != "tei.reference.review-resolution-artifact/v0" {
		t.Errorf("artifact schema = %q, want tei.reference.review-resolution-artifact/v0", artifact.Schema)
	}
	if _, err := normalizeEvidenceArtifact(*artifact); err != nil {
		t.Errorf("the boundary's own normalization refuses the artifact: %v", err)
	}
	decoded, err := decodeReviewResolutionArtifact(artifact.Payload)
	if err != nil {
		t.Fatalf("decode the artifact payload: %v", err)
	}
	if decoded.Correspondence.Verified != correspondenceVerificationBaseFingerprintOnly {
		t.Errorf("correspondence.verified = %q, want %q",
			decoded.Correspondence.Verified, correspondenceVerificationBaseFingerprintOnly)
	}
	if decoded.Correspondence.WorkspaceRevision != mappingWorkspaceRevision {
		t.Errorf("correspondence.workspaceRevision = %q", decoded.Correspondence.WorkspaceRevision)
	}
}

// A declared base fingerprint that does not match the proposal's recorded base
// is an error: the mapping does not merge against a base the caller did not
// read (decision ②).
func TestResolutionMappingRefusesAMismatchedBaseFingerprint(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order (ours)"))
	theirs := base
	decl := mappingDeclaration(base)
	decl.BaseFingerprint = "sha256:" + strings.Repeat("b", 64)

	_, _, _, err := mappingRun(t, base, ours, theirs, decl)
	if err == nil {
		t.Fatal("a mismatched base fingerprint was accepted")
	}
	if !strings.Contains(err.Error(), "does not match the proposal's recorded base") {
		t.Errorf("the refusal does not say what mismatched: %v", err)
	}
}

// A resolved model that the resolution did not produce is an error.
func TestResolutionMappingRefusesAResolvedModelFromElsewhere(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order (ours)"))
	theirs := base
	decl := mappingDeclaration(base)

	merge := threeelement.MergeModels(base, ours, theirs)
	aggregation, err := threeelement.AggregateReviews(merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatal(err)
	}
	otherResolved := mappingModel(mappingData("sales.order", "Order (somewhere else)"))
	if _, _, err := MapResolutionToCandidate(
		decl, merge, aggregation, resolution, base, otherResolved); err == nil {
		t.Fatal("a resolved model from elsewhere was accepted")
	} else if !strings.Contains(err.Error(), "not the one the resolution produced") {
		t.Errorf("the refusal does not say what mismatched: %v", err)
	}
}

// An open conflict refuses the entire candidate for that reason, not because
// the omitted identity happens to look like a Data removal in the diff.
func TestResolutionMappingRefusesTheWholeCandidateOnAnOpenConflict(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order (ours)"))
	theirs := mappingModel(mappingData("sales.order", "Order (theirs)"))
	decl := mappingDeclaration(base)

	candidate, inexpressible, resolution, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(resolution.Applied) != 0 {
		t.Fatalf("applied = %+v, want none: the conflict was never settled", resolution.Applied)
	}
	if len(inexpressible) != 1 {
		t.Fatalf("inexpressible = %+v, want one entry", inexpressible)
	}
	if inexpressible[0].Category != threeelement.DiffCategoryData ||
		inexpressible[0].ID != "sales.order" ||
		inexpressible[0].Reason != InexpressibleReasonConflictLeftOpen {
		t.Fatalf("inexpressible = %+v, want conflict-left-open", inexpressible)
	}
}

// A function-level change has no operation in the acceptance boundary's closed
// vocabulary, so the candidate is refused with the category reason.
func TestResolutionMappingRefusesAFunctionChange(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	base.FunctionElements = []threeelement.FunctionElement{{
		ID: "sales.order.submit", Name: "Submit", Type: "XF200",
	}}
	ours := mappingModel(mappingData("sales.order", "Order"))
	ours.FunctionElements = []threeelement.FunctionElement{{
		ID: "sales.order.submit", Name: "SubmitOrder", Type: "XF200",
	}}
	theirs := base
	decl := mappingDeclaration(base)

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].Reason != InexpressibleReasonCategoryNoOperation {
		t.Fatalf("inexpressible = %+v, want the category reason", inexpressible)
	}
}

// A rename whose new symbol derives a different identifier segment is refused:
// set-symbol only renames within one identifier (decision ① keeps the segment
// rule the write side enforces).
func TestResolutionMappingRefusesARenameAcrossSegments(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "OrderLine"))
	theirs := base
	decl := mappingDeclaration(base)

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].Reason != InexpressibleReasonRenameNotSameSegment {
		t.Fatalf("inexpressible = %+v, want the rename reason", inexpressible)
	}
}

// An attribute-level change has no operation, so the candidate is refused.
func TestResolutionMappingRefusesAnAttributeChange(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order",
		mappingAttribute("sales.order.status", "Status", "std.text")))
	ours := mappingModel(mappingData("sales.order", "Order (ours)",
		mappingAttribute("sales.order.status", "Status", "std.number")))
	theirs := base
	decl := mappingDeclaration(base)

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].Reason != InexpressibleReasonAttributeDiff {
		t.Fatalf("inexpressible = %+v, want the attribute reason", inexpressible)
	}
}

// An added data that carries structure the operations cannot place (a
// relation) is refused with the structure reason.
func TestResolutionMappingRefusesAnAddedDataWithARelation(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	line := mappingData("sales.order_line", "OrderLine",
		mappingAttribute("sales.order_line.order_id", "OrderID", "std.identifier"))
	line.Relations = []threeelement.DataRelation{{
		ID: "sales.order_line.order", TargetID: "sales.order", Kind: "many-to-one",
	}}
	ours := mappingModel(mappingData("sales.order", "Order"), line)
	theirs := base
	decl := mappingDeclaration(base)

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].Reason != InexpressibleReasonStructureNoOperation {
		t.Fatalf("inexpressible = %+v, want the structure reason", inexpressible)
	}
}

// An added data without a declared placement is refused: the add-data
// operation needs one and the mapping does not invent file paths.
func TestResolutionMappingRefusesAnAddedDataWithoutAPlacement(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order"),
		mappingData("sales.order_line", "OrderLine",
			mappingAttribute("sales.order_line.order_id", "OrderID", "std.identifier")))
	theirs := base
	decl := mappingDeclaration(base)
	decl.Placements = nil

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].Reason != InexpressibleReasonNoPlacement {
		t.Fatalf("inexpressible = %+v, want the placement reason", inexpressible)
	}
}

// An added data whose identifier does not derive from the declared namespace
// and symbol is refused: the mapping does not rewrite identifiers.
func TestResolutionMappingRefusesANonCanonicalIdentifier(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order"),
		mappingData("warehouse.order_line", "OrderLine",
			mappingAttribute("warehouse.order_line.order_id", "OrderID", "std.identifier")))
	theirs := base
	decl := mappingDeclaration(base)

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].Reason != InexpressibleReasonIDNotCanonical {
		t.Fatalf("inexpressible = %+v, want the identifier reason", inexpressible)
	}
}

// An added data whose display name is not an identifier-like symbol is
// refused: the operations cannot declare such a symbol.
func TestResolutionMappingRefusesANonIdentifierSymbol(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order"),
		mappingData("sales.order_line", "Order line (new)",
			mappingAttribute("sales.order_line.order_id", "OrderID", "std.identifier")))
	theirs := base
	decl := mappingDeclaration(base)

	candidate, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	if candidate.ID != "" {
		t.Fatalf("a partial candidate was built: %+v", candidate)
	}
	if len(inexpressible) != 1 ||
		inexpressible[0].Reason != InexpressibleReasonSymbolNotIdentifier {
		t.Fatalf("inexpressible = %+v, want the symbol reason", inexpressible)
	}
}

// The artifact's fingerprint binds its bytes: a tampered payload is refused by
// the boundary's own normalization, which the mapping's evidence relies on.
func TestResolutionArtifactFingerprintBindsThePayload(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "Order"),
		mappingData("sales.order_line", "OrderLine",
			mappingAttribute("sales.order_line.order_id", "OrderID", "std.identifier")))
	theirs := base
	decl := mappingDeclaration(base)

	candidate, _, _, err := mappingRun(t, base, ours, theirs, decl)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	artifact := candidate.Evidence[0].Artifact
	if _, err := normalizeEvidenceArtifact(*artifact); err != nil {
		t.Fatalf("the untouched artifact was refused: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(artifact.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	payload["resolvedFingerprint"] = "sha256:" + strings.Repeat("f", 64)
	tampered, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	tamperedArtifact := *artifact
	tamperedArtifact.Payload = tampered
	if _, err := normalizeEvidenceArtifact(tamperedArtifact); err == nil {
		t.Fatal("a tampered artifact payload was accepted")
	}
}

// An identical base and resolved model has no agreed change to map: the
// mapping refuses rather than producing an empty candidate.
func TestResolutionMappingRefusesAnIdenticalBaseAndResolved(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := base
	theirs := base
	decl := mappingDeclaration(base)

	_, inexpressible, _, err := mappingRun(t, base, ours, theirs, decl)
	if err == nil {
		t.Fatal("an identical base and resolved was mapped")
	}
	if !strings.Contains(err.Error(), "no agreed change to map") {
		t.Errorf("the refusal does not say there is no change: %v", err)
	}
	if len(inexpressible) != 0 {
		t.Fatalf("inexpressible = %+v, want none: there was no diff at all", inexpressible)
	}
}

func TestResolutionMappingRefusesAnOpenConflictAlongsideAnExpressibleRename(t *testing.T) {
	for _, tc := range []struct {
		name     string
		kind     string
		category string
		id       string
	}{
		{"add-add", threeelement.MergeConflictAddAdd, threeelement.DiffCategoryData, "sales.order_line"},
		{"duplicate-identity", threeelement.MergeConflictDuplicateIdentity, threeelement.DiffCategoryData, "sales.order_line"},
		{"header", threeelement.MergeConflictHeader, threeelement.DiffCategoryModel, "name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := mappingModel(mappingData("sales.order", "Order"))
			ours := mappingModel(mappingData("sales.order", "order"))
			theirs := mappingModel(mappingData("sales.order", "Order"))
			switch tc.name {
			case "add-add":
				ours.DataElements = append(ours.DataElements, mappingData(tc.id, "Ours"))
				theirs.DataElements = append(theirs.DataElements, mappingData(tc.id, "Theirs"))
			case "duplicate-identity":
				ours.DataElements = append(ours.DataElements, mappingData(tc.id, "First"), mappingData(tc.id, "Second"))
			case "header":
				ours.Name, theirs.Name = "Ours name", "Theirs name"
			}
			merge := threeelement.MergeModels(base, ours, theirs)
			if len(merge.Conflicts) != 1 || merge.Conflicts[0].Kind != tc.kind ||
				merge.Conflicts[0].Category != tc.category || merge.Conflicts[0].ID != tc.id {
				t.Fatalf("unexpected fixture conflicts: %+v", merge.Conflicts)
			}
			candidate, inexpressible, resolution, err := mappingRun(t, base, ours, theirs, mappingDeclaration(base))
			if err != nil {
				t.Fatal(err)
			}
			if len(resolution.Unresolved) != 1 || resolution.Unresolved[0].ID != tc.id {
				t.Fatalf("unexpected unresolved conflicts: %+v", resolution.Unresolved)
			}
			if candidate.ID != "" || len(candidate.Delta) != 0 || len(candidate.Evidence) != 0 {
				t.Fatalf("partial candidate: %+v", candidate)
			}
			want := InexpressibleDiff{Category: tc.category, ID: tc.id, Reason: "conflict-left-open"}
			if len(inexpressible) != 1 || inexpressible[0] != want {
				t.Fatalf("inexpressible = %+v, want %+v", inexpressible, want)
			}
		})
	}
}

func TestResolutionMappingKeepsAnExpressibleRenameAfterAgreedElementOmission(t *testing.T) {
	base := mappingModel(mappingData("sales.order", "Order"))
	ours := mappingModel(mappingData("sales.order", "order"), mappingData("sales.order_line", "Ours"))
	theirs := mappingModel(mappingData("sales.order", "Order"), mappingData("sales.order_line", "Theirs"))
	merge := threeelement.MergeModels(base, ours, theirs)
	aggregation, err := threeelement.AggregateReviews(merge, []threeelement.MergeReview{{
		Reviewer: "reviewer",
		Decisions: []threeelement.ReviewDecision{{
			Category: threeelement.DiffCategoryData, ID: "sales.order_line", Choice: threeelement.ReviewChoiceOmit,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	resolution, err := threeelement.ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolution.Applied) != 1 || resolution.Applied[0].Choice != threeelement.ReviewChoiceOmit || len(resolution.Unresolved) != 0 {
		t.Fatalf("unexpected resolution: %+v", resolution)
	}
	candidate, inexpressible, err := MapResolutionToCandidate(mappingDeclaration(base), merge, aggregation, resolution, base, resolution.Resolved)
	if err != nil {
		t.Fatal(err)
	}
	if len(inexpressible) != 0 || candidate.ID == "" || len(candidate.Delta) != 1 || candidate.Delta[0].Op != opSetSymbol || len(candidate.Evidence) != 1 {
		t.Fatalf("agreed omission must leave one rename candidate, got %+v / %+v", candidate, inexpressible)
	}
}
