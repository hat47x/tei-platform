package inspectoradapter

import (
	"errors"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/semantic"
)

// RuleDependencyReader is a Host-bound read capability. A consumer must
// obtain it from the selected Host, not create a fallback reader.
type RuleDependencyReader interface {
	Read(core.CanonicalID, string) (operations.RuleDependencyInspection, error)
}

var _ RuleDependencyReader = (*SelectedRuleDependencies)(nil)

// RuleDependencyProjection is the limited local consumer view shared by
// transports. It does not carry the full Inspector or Operator declaration,
// Workspace metadata, or Host observations. In particular, declared literals
// are still design information: this projection is not a disclosure grant.
type RuleDependencyProjection struct {
	Effect              string                   `json:"effect"`
	Reads               semantic.RuleDirectReads `json:"reads"`
	SourcePath          string                   `json:"sourcePath"`
	SourceLine          int                      `json:"sourceLine"`
	ModelRevision       string                   `json:"modelRevision"`
	SnapshotFingerprint string                   `json:"snapshotFingerprint"`
	DependencyScope     string                   `json:"dependencyScope"`
	TransitiveStatus    string                   `json:"transitiveStatus"`
	AuthorityLimits     []string                 `json:"authorityLimits"`
}

// RuleDependencyFailure contains only a consumer-safe code and fixed message.
// Exit status, protocol errors, workspace selection and disclosure checks
// remain the responsibility of each transport.
type RuleDependencyFailure struct {
	Code    string
	Message string
}

// ReadRuleDependencyProjection calls the supplied reader once, validates its
// response and compares the requested snapshot independently. It neither
// selects a Provider nor proves current read provenance or authorization;
// the enclosing Host must qualify those before supplying the reader.
func ReadRuleDependencyProjection(reader RuleDependencyReader, ruleID core.CanonicalID, expected string) (*RuleDependencyProjection, *RuleDependencyFailure) {
	fail := func(code, message string) (*RuleDependencyProjection, *RuleDependencyFailure) {
		return nil, &RuleDependencyFailure{Code: code, Message: message}
	}
	if reader == nil {
		return fail("INSPECTION_PROVIDER_UNAVAILABLE", "the selected rule dependency service is unavailable")
	}
	value, err := reader.Read(ruleID, expected)
	if err != nil {
		// Never forward Provider messages, wrapped errors or unknown codes.
		var inspection *operations.InspectionError
		if errors.As(err, &inspection) && inspection != nil {
			switch inspection.Code {
			case operations.InspectionNotFound, operations.InspectionAmbiguous,
				operations.InspectionInvalidSubject, operations.InspectionStaleSnapshot, operations.InspectionSnapshotUnsupported:
				return fail(inspection.Code, "rule dependency inspection reported "+inspection.Code)
			}
		}
		return fail("INSPECTION_FAILED", "rule dependency inspection failed")
	}
	if err := operations.ValidateRuleDependencyProjection(ruleID, value); err != nil {
		return fail("INSPECTION_PROVIDER_INVALID", "rule dependency service returned an inconsistent projection")
	}
	if err := operations.CheckInspectionSnapshot(value.Inspection.WorldFingerprint, value.Inspection.SourceIndexFingerprint, expected); err != nil {
		return fail(operations.InspectionStaleSnapshot, "rule dependency inspection reported STALE_SNAPSHOT")
	}
	return &RuleDependencyProjection{
		Effect:              "read-only",
		Reads:               value.Direct.Reads,
		SourcePath:          value.Direct.Declaration.ArtifactPath,
		SourceLine:          value.Direct.Declaration.Range.Start.Line,
		ModelRevision:       value.ModelRevision,
		SnapshotFingerprint: value.Inspection.SnapshotFingerprint,
		DependencyScope:     value.DependencyScope,
		TransitiveStatus:    value.TransitiveStatus,
		AuthorityLimits:     operations.InspectionAuthorityLimits(),
	}, nil
}
