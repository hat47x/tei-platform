package dslsurface

// Canonical source citation. The explanation must not become a second source
// of meaning: where a declaration's identity and position are already recorded
// by the product's Source Index, the explanation *cites* that index rather than
// restating the position from its own reading.
//
// The citation is deliberately thin. It names the artifact and its byte
// fingerprint (both owned by sourceindex.Index), the range the index recorded,
// and the role the index gave it. It carries no position of its own and no
// meaning of its own: a consumer that needs to know where a rule is written
// asks the index, and the index already validates its ranges against the bytes
// it indexes.
//
// A subject the index does not carry is cited as absent, never approximated.
// Inventing a position for an unindexed subject would make the explanation the
// second source this design exists to avoid.

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/sourceindex"
)

// SourceCitation is one citation of the product's canonical Source Index. A
// zero Citation is not a citation: Found reports whether the index carried the
// subject at all.
type SourceCitation struct {
	// SubjectKind and SubjectID are the canonical identity the index uses.
	// They are the index's, not the surface's: a rule `demo.d.r` is cited as
	// the index's `semantic-validation:demo.d.r`.
	SubjectKind string `json:"subjectKind"`
	SubjectID   string `json:"subjectId"`
	// Found reports whether the index carried this subject. When false every
	// other field is empty and a consumer must not read a position from it.
	Found bool `json:"found"`
	// ArtifactPath is the workspace-relative path the index recorded, and
	// ArtifactFingerprint is the byte digest of the artifact the range was
	// validated against. A citation whose fingerprint no longer matches the
	// bytes is stale, which VerifyProvenance reports rather than hides.
	ArtifactPath        string `json:"artifactPath,omitempty"`
	ArtifactFingerprint string `json:"artifactFingerprint,omitempty"`
	// Role is the index's role: definition, authoring, implementation, derived
	// or usage. A rule's own declaration is a definition; a place another
	// declaration reads it is a usage.
	Role string `json:"role,omitempty"`
	// Range is the index's byte range, copied verbatim. The line and column
	// inside it are the index's own position metadata.
	Range *sourceindex.Range `json:"range,omitempty"`
	// UsageCount is how many usage sites the index recorded for this subject.
	// A reviewer reading a declaration needs to know it is read elsewhere
	// before changing it, so the count travels with the definition citation.
	UsageCount int `json:"usageCount,omitempty"`
}

// String renders the citation for the review packet. An absent citation says
// so in words rather than printing an empty place.
func (c SourceCitation) String() string {
	if !c.Found {
		return "(not indexed; the product Source Index carries no " + c.SubjectKind + " for " + c.SubjectID + ")"
	}
	return c.ArtifactPath + " " + rangeText(c.Range) + " [" + c.Role + "]"
}

// SourceIndexCite returns the citation for one canonical subject, or the
// absent citation when the index does not carry it. The usage count is
// computed from the index's own references so a definition citation and a
// usage citation never disagree about how many uses there are.
func SourceIndexCite(index *sourceindex.Index, kind, id string) SourceCitation {
	citation := SourceCitation{SubjectKind: kind, SubjectID: id}
	if index == nil {
		return citation
	}
	subject := sourceindex.Subject{Kind: kind, ID: id}
	for _, reference := range index.References {
		if reference.Subject != subject {
			continue
		}
		if reference.Role == sourceindex.RoleUsage {
			citation.UsageCount++
			continue
		}
		if citation.Found {
			// A second non-usage reference for one subject means the index
			// carries two definitions of it. The first is kept so the packet
			// can name a position; the duplicate is left for the index's own
			// duplicate diagnostics rather than silently resolved here.
			continue
		}
		citation.Found = true
		citation.ArtifactPath = reference.ArtifactPath
		citation.Role = string(reference.Role)
		rangeCopy := reference.Range
		citation.Range = &rangeCopy
	}
	if citation.Found {
		for _, artifact := range index.Artifacts {
			if artifact.Path == citation.ArtifactPath {
				citation.ArtifactFingerprint = artifact.Fingerprint
				break
			}
		}
	}
	return citation
}

// ProvenanceFinding is one disagreement between a citation and the bytes it
// cites. It is not a diagnostic about the source: the source may be correct and
// the file simply changed after the index was built.
type ProvenanceFinding struct {
	SubjectKind  string `json:"subjectKind"`
	SubjectID    string `json:"subjectId"`
	ArtifactPath string `json:"artifactPath"`
	// Code is STALE_FINGERPRINT (the artifact's bytes changed) or
	// STALE_RANGE (the range no longer sits inside the artifact).
	Code    string `json:"code"`
	Message string `json:"message"`
}

// HasIndexedCitations reports whether the packet has any found Source Index
// references to check. Positions from the reader are not indexed citations.
func (e Explanation) HasIndexedCitations() bool {
	if e.Citations != "source-index" {
		return false
	}
	for _, rule := range e.Rules {
		if rule.Citation.Found {
			return true
		}
	}
	for _, declaration := range e.Declarations {
		if declaration.Citation.Found {
			return true
		}
	}
	return false
}

// VerifyProvenance checks every citation in the packet against the bytes read
// by read. It uses the index's own validation rules, so a citation that the
// canonical index would reject is reported here rather than repeated.
//
// A finding means the packet and the workspace no longer agree, which is
// exactly the state a reviewer must not act on. It does not mean the source is
// wrong, and the packet says so.
func (e Explanation) VerifyProvenance(read func(string) ([]byte, error)) []ProvenanceFinding {
	var findings []ProvenanceFinding
	// A subject may appear in both tables. Skip only checks with identical
	// inputs, not different citations attached to the same subject.
	type checkKey struct {
		kind, id, path, fingerprint string
		hasRange                    bool
		rangeValue                  sourceindex.Range
	}
	seen := map[checkKey]bool{}
	check := func(citation SourceCitation) {
		if !citation.Found {
			return
		}
		key := checkKey{kind: citation.SubjectKind, id: citation.SubjectID, path: citation.ArtifactPath, fingerprint: citation.ArtifactFingerprint}
		if citation.Range != nil {
			key.hasRange = true
			key.rangeValue = *citation.Range
		}
		if seen[key] {
			return
		}
		seen[key] = true
		content, err := read(citation.ArtifactPath)
		if err != nil {
			findings = append(findings, ProvenanceFinding{
				SubjectKind: citation.SubjectKind, SubjectID: citation.SubjectID,
				ArtifactPath: citation.ArtifactPath, Code: "UNREADABLE_ARTIFACT",
				Message: err.Error(),
			})
			return
		}
		if got := sourceindex.Fingerprint(content); got != citation.ArtifactFingerprint {
			findings = append(findings, ProvenanceFinding{
				SubjectKind: citation.SubjectKind, SubjectID: citation.SubjectID,
				ArtifactPath: citation.ArtifactPath, Code: "STALE_FINGERPRINT",
				Message: fmt.Sprintf("artifact %s is now %s, the citation recorded %s",
					citation.ArtifactPath, got, citation.ArtifactFingerprint),
			})
			return
		}
		if citation.Range != nil {
			if err := citation.Range.Validate(content); err != nil {
				findings = append(findings, ProvenanceFinding{
					SubjectKind: citation.SubjectKind, SubjectID: citation.SubjectID,
					ArtifactPath: citation.ArtifactPath, Code: "STALE_RANGE",
					Message: err.Error(),
				})
			}
		}
	}
	for _, rule := range e.Rules {
		check(rule.Citation)
	}
	for _, declaration := range e.Declarations {
		check(declaration.Citation)
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].SubjectKind != findings[j].SubjectKind {
			return findings[i].SubjectKind < findings[j].SubjectKind
		}
		return findings[i].SubjectID < findings[j].SubjectID
	})
	return findings
}

// citationSummary renders the citation column of the packet: the artifact and
// range when the index carries it, the words "not indexed" when it does not,
// and the usage count beside a definition so a reviewer sees the blast radius
// before editing.
func citationSummary(citation SourceCitation) string {
	if !citation.Found {
		return "not indexed"
	}
	summary := citation.ArtifactPath + ":" + rangeText(citation.Range) + " (" + citation.Role + ")"
	if citation.UsageCount > 0 {
		summary += fmt.Sprintf(", %d use(s)", citation.UsageCount)
	}
	return summary
}

func rangeText(r *sourceindex.Range) string {
	if r == nil {
		return "?"
	}
	return fmt.Sprintf("%d:%d-%d:%d", r.Start.Line, r.Start.Column, r.End.Line, r.End.Column)
}

// citationKey is the stable key a test uses to compare citations without
// depending on the pointer identity of the range.
func citationKey(citation SourceCitation) string {
	if !citation.Found {
		return citation.SubjectKind + "/" + citation.SubjectID + "/absent"
	}
	return strings.Join([]string{
		citation.SubjectKind, citation.SubjectID, citation.ArtifactPath,
		citation.Role, citation.ArtifactFingerprint,
		fmt.Sprintf("%d-%d", citation.Range.Start.Offset, citation.Range.End.Offset),
		fmt.Sprint(citation.UsageCount),
	}, "/")
}
