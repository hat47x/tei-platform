package sharedacceptance

import (
	"encoding/json"
	"fmt"
	"strings"

	"tei/internal/threeelement"
)

// This file is the CLI face of the resolution→acceptance mapping
// (resolution_mapping.go): it reads the saved responses of the parallel-editing
// chain and one caller declaration, produces the acceptance boundary's
// Candidate, and answers with the inexpressible identifiers when the mapping
// refuses. It builds a candidate; it accepts nothing.

// decodeReviewAggregationDocument reads one saved review-aggregate response
// (CLI envelope or bare result).
func decodeReviewAggregationDocument(raw []byte) (threeelement.ReviewAggregation, error) {
	var envelope struct {
		Result *threeelement.ReviewAggregation `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Result != nil &&
		envelope.Result.SchemaVersion != "" {
		return *envelope.Result, nil
	}
	var bare threeelement.ReviewAggregation
	if err := json.Unmarshal(raw, &bare); err != nil {
		return threeelement.ReviewAggregation{}, err
	}
	if bare.SchemaVersion == "" {
		return threeelement.ReviewAggregation{}, fmt.Errorf("the file is neither a review-aggregate response nor an aggregation")
	}
	return bare, nil
}

// decodeReviewResolutionDocument reads one saved review-resolve response (CLI
// envelope or bare result).
func decodeReviewResolutionDocument(raw []byte) (threeelement.ReviewResolution, error) {
	var envelope struct {
		Result *threeelement.ReviewResolution `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Result != nil &&
		envelope.Result.SchemaVersion != "" {
		return *envelope.Result, nil
	}
	var bare threeelement.ReviewResolution
	if err := json.Unmarshal(raw, &bare); err != nil {
		return threeelement.ReviewResolution{}, err
	}
	if bare.SchemaVersion == "" {
		return threeelement.ReviewResolution{}, fmt.Errorf("the file is neither a review-resolve response nor a resolution")
	}
	return bare, nil
}

// decodeResolutionDeclaration reads one caller declaration. The declaration is
// decision ②: every field is a statement the mapping refuses to guess.
func decodeResolutionDeclaration(raw []byte) (ResolutionDeclaration, error) {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	var decl ResolutionDeclaration
	if err := decoder.Decode(&decl); err != nil {
		return ResolutionDeclaration{}, fmt.Errorf("declaration JSONを読めません: %w", err)
	}
	return decl, nil
}

// MapResolutionFromFiles is the in-process entrance the CLI calls. It decodes
// the saved responses, verifies the base fingerprint against the proposal, and
// maps the resolution onto the acceptance boundary's Candidate.
//
// The second return value carries the inexpressible identifiers when the
// mapping refused (candidate is then zero). An error means malformed inputs.
func MapResolutionFromFiles(
	declarationData, proposalData, aggregationData, resolutionData, baseData []byte,
) (Candidate, []InexpressibleDiff, error) {
	decl, err := decodeResolutionDeclaration(declarationData)
	if err != nil {
		return Candidate{}, nil, err
	}
	proposal, err := decodeMergeProposalDocument(proposalData)
	if err != nil {
		return Candidate{}, nil, err
	}
	aggregation, err := decodeReviewAggregationDocument(aggregationData)
	if err != nil {
		return Candidate{}, nil, err
	}
	resolution, err := decodeReviewResolutionDocument(resolutionData)
	if err != nil {
		return Candidate{}, nil, err
	}
	base, err := threeelement.DecodeModel(baseData)
	if err != nil {
		return Candidate{}, nil, fmt.Errorf("base model JSONを読めません: %w", err)
	}
	return MapResolutionToCandidate(decl, proposal, aggregation, resolution, base, resolution.Resolved)
}
