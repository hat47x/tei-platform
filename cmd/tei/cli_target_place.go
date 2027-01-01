package main

import (
	"errors"

	"tei/internal/codegen/publish"
)

// targetPlacementBoundary states the limit of a placement: the generation was
// written into a Host directory that may hold other files. Only the member
// paths were written, the Host's other files were not touched, and this is not
// deployment, runtime authority or Owner acceptance.
const targetPlacementBoundary = "the generation was placed into a Host directory that may hold other files; only the member paths it names were written, the Host's other files were not touched, and this is not deployment, runtime authority or Owner acceptance"

// targetPlacementPlanBoundary states the limit of a placement plan: it reports
// what a placement would write and whether a Host path conflicts, and writes
// nothing.
const targetPlacementPlanBoundary = "the plan reports what a placement into a Host directory would write and whether a Host path conflicts; nothing was written, and this is not deployment, runtime authority or Owner acceptance"

// targetPlacementResultBoundary selects the boundary of a successful result:
// a placement describes a Host directory, and any other publication describes
// the generated output directory.
func targetPlacementResultBoundary(place bool) string {
	if place {
		return targetPlacementBoundary
	}
	return targetBoundary
}

// targetPlacementFailureCode distinguishes a placement that refused a Host path
// from a publication that failed for another reason: the caller fixes the Host
// file, not the generation.
func targetPlacementFailureCode(err error) string {
	if errors.Is(err, publish.ErrConflict) {
		return resultCodeTargetPlacementRefused
	}
	return resultCodeTargetPublishFailed
}

// targetPlacementReport is the placement part of a target result.
type targetPlacementReport struct {
	// HostAware is true when the destination may hold files this generation
	// does not manage, which is what makes the write a placement.
	HostAware bool `json:"hostAware"`
	// Previous is true when the Host already held a generation this placement
	// replaced its own members of.
	Previous bool `json:"previous"`
	// Boundary states the limit of the placement.
	Boundary string `json:"boundary"`
}

// targetPlanBoundaryFor selects the boundary of a plan: a placement plan
// describes a Host directory, and any other plan describes the generated
// output directory.
func targetPlanBoundaryFor(place bool) string {
	if place {
		return targetPlacementPlanBoundary
	}
	return targetPlanBoundary
}

// placementStageStatus names whether the plan considered a Host placement.
func placementStageStatus(place bool) string {
	if place {
		return "done"
	}
	return "not-requested"
}

// placementStageDetail states what the plan did about a Host placement.
func placementStageDetail(place bool) string {
	if place {
		return "member paths were checked against the Host's own files"
	}
	return "the destination is a generated output directory, not a Host directory; -place writes beside Host files"
}

// targetPlanRefusalMessage names what a plan could not accomplish: a
// placement would not be placed, and a publication would not be published.
func targetPlanRefusalMessage(place bool) string {
	if place {
		return "the generation would not be placed"
	}
	return "the generation would not be published"
}
