package okf

import (
	"sort"
	"strings"
)

// CandidateKind names what a projection proposes. Every kind is a proposal: the
// projection never asserts an accepted TEI meaning, an owner decision, or a host
// grant.
type CandidateKind string

const (
	// CandidateSubject proposes a TEI semantic subject for a concept. The proposed
	// ID is derived from the concept ID and is not a TEI Meaning ID.
	CandidateSubject CandidateKind = "tei-semantic-subject-candidate"
	// CandidateSourceKind proposes a source reference for one declared source
	// entry. It records the declaration, not a retrieval.
	CandidateSourceKind CandidateKind = "tei-source-reference-candidate"
	// CandidateRelation proposes a relation between two concepts, taken from a
	// body link. OKF does not type links, so the relation kind stays unspecified.
	CandidateRelation CandidateKind = "tei-relation-candidate"
	// CandidateComputation proposes a computation contract reference for a concept
	// that declares an Attested Computation. Nothing is executed or verified.
	CandidateComputation CandidateKind = "tei-computation-contract-candidate"
)

// admissionCandidate is the only admission value this package emits.
const admissionCandidate = "candidate"

// Candidate is one proposed TEI structure, with the bundle evidence it came from.
type Candidate struct {
	Kind CandidateKind `json:"candidateKind"`
	// ProposedID is not a TEI Meaning ID, a SHO Document ID, or an accepted ID.
	ProposedID string            `json:"proposedId"`
	Source     CandidateEvidence `json:"source"`
	// Basis states what the document said that produced the candidate.
	Basis string `json:"basis"`
	// Admission is always "candidate".
	Admission string `json:"admission"`
	// RequiresReview lists the qualifications this candidate lacks. It is never
	// empty: a format read cannot grant any of them.
	RequiresReview []string `json:"requiresReview"`
}

// CandidateEvidence points at the bytes a candidate was derived from.
type CandidateEvidence struct {
	ConceptID string `json:"conceptId"`
	Path      string `json:"path"`
	Digest    string `json:"artifactDigest"`
	// Field is the frontmatter key or body construct the candidate came from.
	Field string `json:"field"`
	Line  int    `json:"line,omitempty"`
	// Target is the raw declared value or link destination, never opened.
	Target string `json:"target,omitempty"`
}

// Loss is one piece of the source the projection does not carry. A consumer uses
// the manifest to tell "this projection is incomplete" from "the source said nothing".
type Loss struct {
	ConceptID   string `json:"conceptId,omitempty"`
	Information string `json:"information"`
	Reason      string `json:"reason"`
	// ReturnTo names where the information still lives.
	ReturnTo string `json:"returnTo"`
}

// Projection is the read-only result of deriving TEI structure candidates from an
// already-read bundle. It writes nothing and claims no acceptance.
type Projection struct {
	Revision   Revision `json:"bundleRevision"`
	OkfVersion string   `json:"okfVersion"`
	Profile    string   `json:"profile"`
	// Completeness is copied from the bundle read. When Complete is false the
	// candidates and losses cover only the files that were read.
	Completeness Completeness `json:"completeness"`
	// CandidateSetComplete is Completeness.Complete restated next to the candidates
	// so the list cannot be lifted out and read as covering the whole bundle.
	CandidateSetComplete bool        `json:"candidateSetComplete"`
	Candidates           []Candidate `json:"candidates"`
	Losses               []Loss      `json:"losses"`
	// NotProposed names the TEI structures the projection never proposes.
	NotProposed []string `json:"notProposed"`
	Admission   string   `json:"admission"`
	Note        string   `json:"note"`
}

// ProjectionProfile is the only profile implemented.
const ProjectionProfile = "read-only-candidates"

var notProposedItems = []string{
	"TEI Accepted Meaning",
	"TEI Owner Decision",
	"TEI Role or Trait adoption",
	"TEI Operator or Language selection",
	"TEI Required Source closure",
	"TEI Host Grant or runtime qualification",
	"TEI Validation result (F2)",
	"SHO Document or Document Revision",
	"SUI Card, Island, Tree, or Graph occurrence",
	"source retrieval or content verification",
	"computation execution, receipt, or attester verdict",
	"document write, relocation, or repair",
}

// Project derives candidates from an already-read bundle. It is a pure function of
// that value: it opens no file, URL, executor, attester, or computation.
func Project(bundle *Bundle) Projection {
	projection := Projection{
		Revision:             bundle.Revision,
		OkfVersion:           bundle.OkfVersion,
		Profile:              ProjectionProfile,
		Completeness:         bundle.Completeness,
		CandidateSetComplete: bundle.Completeness.Complete,
		Candidates:           []Candidate{},
		Losses:               []Loss{},
		NotProposed:          append([]string{}, notProposedItems...),
		Admission:            admissionCandidate,
		Note: "Every candidate is a proposal derived from the document's own text. " +
			"Format conformance (F0) is not acceptance, and this projection is not a TEI meaning.",
	}
	if projection.Completeness.Reasons == nil {
		projection.Completeness.Reasons = []Diagnostic{}
	}
	if !bundle.Completeness.Complete {
		projection.Note += " The bundle read was incomplete: these candidates cover only the files that were read."
	}

	byPath := map[string]*Concept{}
	for i := range bundle.Concepts {
		byPath[bundle.Concepts[i].Path] = &bundle.Concepts[i]
	}
	for i := range bundle.Concepts {
		concept := &bundle.Concepts[i]
		projection.Candidates = append(projection.Candidates, subjectCandidate(concept))
		projection.Candidates = append(projection.Candidates, sourceCandidates(concept)...)
		if concept.Computation != nil || concept.Executor != nil || concept.Attester != nil || concept.Runtime != "" {
			projection.Candidates = append(projection.Candidates, computationCandidate(concept))
		}
		relations := relationCandidates(concept, byPath)
		projection.Candidates = append(projection.Candidates, relations...)
		projection.Losses = append(projection.Losses, conceptLosses(concept, len(relations))...)
	}
	projection.Losses = append(projection.Losses, bundleLosses(bundle)...)

	sort.SliceStable(projection.Candidates, func(i, j int) bool {
		a, b := projection.Candidates[i], projection.Candidates[j]
		if a.Source.ConceptID != b.Source.ConceptID {
			return a.Source.ConceptID < b.Source.ConceptID
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.ProposedID < b.ProposedID
	})
	sort.SliceStable(projection.Losses, func(i, j int) bool {
		a, b := projection.Losses[i], projection.Losses[j]
		if a.ConceptID != b.ConceptID {
			return a.ConceptID < b.ConceptID
		}
		return a.Information < b.Information
	})
	return projection
}

func evidence(concept *Concept, field string) CandidateEvidence {
	return CandidateEvidence{ConceptID: concept.ConceptID, Path: concept.Path, Digest: concept.Digest, Field: field}
}

func subjectCandidate(concept *Concept) Candidate {
	return Candidate{
		Kind:       CandidateSubject,
		ProposedID: "candidate:" + concept.ConceptID,
		Source:     evidence(concept, "type"),
		Basis:      "the concept declares type " + quoteKey(concept.Type) + " with title " + quoteKey(concept.Title),
		Admission:  admissionCandidate,
		RequiresReview: []string{
			"TEI Role or Trait selection for this kind of subject",
			"TEI semantic namespace and subject ID assignment",
			"TEI Value Domain binding, when the concept carries data fields",
			"owner acceptance",
		},
	}
}

// sourceCandidates proposes one reference per declared source entry. The declared
// resource is copied as text; it is never fetched, opened, or resolved by this step.
func sourceCandidates(concept *Concept) []Candidate {
	var out []Candidate
	for index, source := range concept.Sources {
		proposed := concept.ConceptID + "#source-" + itoa(index+1)
		if source.ID != "" {
			proposed = concept.ConceptID + "#" + source.ID
		}
		ev := evidence(concept, "sources[].resource")
		ev.Target = source.Resource
		out = append(out, Candidate{
			Kind:       CandidateSourceKind,
			ProposedID: "candidate:" + proposed,
			Source:     ev,
			Basis:      "the concept declares a source entry with resource " + quoteKey(source.Resource) + " (" + string(source.Resolution) + ")",
			Admission:  admissionCandidate,
			RequiresReview: []string{
				"actual retrieval or byte comparison of the resource",
				"source identity and revision binding (MMI or the owning reader)",
				"source acceptance for any consumer purpose",
			},
		})
	}
	return out
}

func computationCandidate(concept *Concept) Candidate {
	return Candidate{
		Kind:       CandidateComputation,
		ProposedID: "candidate:" + concept.ConceptID + "#computation-contract",
		Source:     evidence(concept, "runtime"),
		Basis:      "the concept declares an Attested Computation contract with runtime " + quoteKey(concept.Runtime),
		Admission:  admissionCandidate,
		RequiresReview: []string{
			"a selected executor and a real run",
			"a receipt shaped by executor.receipt",
			"a deterministic attester verdict over that receipt",
			"an independent re-read of the authoritative result",
		},
	}
}

// relationCandidates proposes one relation per body link that resolves to another
// concept of this bundle. A link that resolves to nothing, to a URL, to a non-concept
// file, or ambiguously is not proposed; conceptLosses counts it.
func relationCandidates(concept *Concept, byPath map[string]*Concept) []Candidate {
	var out []Candidate
	for _, link := range concept.Links {
		ref := resolveTarget(concept.Path, link.Target, "body-link", link.Line, func(candidate string) bool {
			_, ok := byPath[candidate]
			return ok
		})
		if (ref.Resolution != ResolutionDocumentRelative && ref.Resolution != ResolutionBundleRoot) || len(ref.Resolved) == 0 {
			continue
		}
		target := byPath[ref.Resolved[0]]
		if target == nil {
			continue
		}
		ev := evidence(concept, "body-link")
		ev.Line, ev.Target = link.Line, link.Target
		out = append(out, Candidate{
			Kind:       CandidateRelation,
			ProposedID: "candidate:" + concept.ConceptID + "->" + target.ConceptID,
			Source:     ev,
			Basis:      "the body links " + quoteKey(link.Text) + " to " + quoteKey(target.ConceptID),
			Admission:  admissionCandidate,
			RequiresReview: []string{
				"the relation kind (parent, references, depends-on, ...) from the surrounding prose",
				"the relation cardinality and required inputs",
				"TEI relation identity and endpoint subjects",
			},
		})
	}
	return out
}

// conceptLosses lists what one concept's candidates do not carry. projectedLinks is
// the number of body links that became relation candidates.
func conceptLosses(concept *Concept, projectedLinks int) []Loss {
	back := concept.Path + " (" + concept.Digest + ")"
	loss := func(information, reason string) Loss {
		return Loss{ConceptID: concept.ConceptID, Information: information, Reason: reason, ReturnTo: back}
	}
	losses := []Loss{loss("description, body prose, tables, and fenced code",
		"the projection proposes subjects, sources, relations and contracts; it does not translate prose into TEI statements")}
	if !concept.FormatConformant {
		losses = append(losses, loss("this document's format errors",
			"its candidates were derived from a document that is not F0-conformant; see its diagnostics"))
	}
	if n := len(concept.Links) - projectedLinks; n > 0 {
		losses = append(losses, loss("body links not projected ("+itoa(n)+")",
			"only links that resolve to another concept of this bundle become relations; URLs, unresolved, ambiguous and non-concept targets are not followed"))
	}
	if concept.Resource != "" {
		losses = append(losses, loss("the concept's own resource "+quoteKey(concept.Resource),
			"it is a declared reference that this read does not open or retrieve"))
	}
	for _, source := range concept.Sources {
		if source.Title != "" || source.Author != "" || source.LastModified != "" || source.UsageCount != "" {
			losses = append(losses, loss("source metadata (title, author, lastModified, usageCount) of "+quoteKey(source.Resource),
				"a source candidate carries only the declared resource; descriptive metadata is a document claim"))
		}
	}
	if len(concept.Parameters) > 0 || concept.Computation != nil || concept.Executor != nil || concept.Attester != nil {
		losses = append(losses, loss("computation parameters and computation/executor/attester declarations",
			"they name resources that were not opened, and nothing was executed; the computation candidate holds only the declared runtime"))
	}
	if len(concept.Tags) > 0 {
		losses = append(losses, loss("tags "+strings.Join(concept.Tags, ", "),
			"OKF tags are cross-cutting labels, not TEI roles; no mapping is asserted"))
	}
	if len(concept.UnknownKeys) > 0 {
		losses = append(losses, loss("unknown frontmatter keys "+strings.Join(concept.UnknownKeys, ", "),
			"a producer extension has no TEI interpretation; carrying it would invent one"))
	}
	if concept.TrustTierLabel != "unverified" {
		losses = append(losses, loss("OKF trust tier "+concept.TrustTierLabel,
			"the tier is an advisory document label derived from `verified`; it is not a review record, an identity check, or an acceptance"))
	}
	if concept.Stale != "absent" {
		losses = append(losses, loss("staleness "+concept.Stale+" from stale_after "+concept.StaleAfter,
			"staleness is a comparison against the clock for this read; it is not a re-qualification of any earlier decision"))
	}
	if concept.Status != "stable" {
		losses = append(losses, loss("lifecycle status "+concept.Status,
			"OKF status is the exchange document's lifecycle; it is not a SHO delivery state or a TEI acceptance state"))
	}
	if concept.Generated != nil {
		losses = append(losses, loss("generation record by "+concept.Generated.By,
			"who wrote the document is not who verified it, and neither is an authenticated actor"))
	}
	if len(concept.Verified) > 0 {
		losses = append(losses, loss("verification events ("+itoa(len(concept.Verified))+")",
			"a `human:` label is not an authenticated identity, and a verification event is not an owner decision"))
	}
	return losses
}

// bundleLosses lists what no concept candidate can carry, including any file the
// read did not reach.
func bundleLosses(bundle *Bundle) []Loss {
	back := "the bundle root (" + bundle.Revision.Value + ", scope " + bundle.Revision.Scope + ")"
	losses := []Loss{{
		Information: "bundle-level index structure",
		Reason:      "index.md files describe the exchange bundle; they are not TEI declarations and are not projected",
		ReturnTo:    back,
	}}
	if len(bundle.UnresolvedReferences) > 0 {
		losses = append(losses, Loss{
			Information: "unresolved references (" + itoa(len(bundle.UnresolvedReferences)) + ")",
			Reason:      "a reference with no target is reported as unresolved; the projection does not create the missing structure",
			ReturnTo:    back,
		})
	}
	if len(bundle.Logs) > 0 {
		losses = append(losses, Loss{
			Information: "log.md chronology",
			Reason:      "OKF log entries are prose; the projection does not turn them into TEI change history or review history",
			ReturnTo:    back,
		})
	}
	for _, reason := range bundle.Completeness.Reasons {
		losses = append(losses, Loss{
			ConceptID:   reason.ConceptID,
			Information: "files or entries the read did not reach (" + reason.Code + ")" + pathSuffix(reason.Path),
			Reason:      "the bundle read was incomplete, so no candidate exists for this part: " + reason.Message,
			ReturnTo:    back,
		})
	}
	return losses
}

func pathSuffix(path string) string {
	if path == "" {
		return ""
	}
	return " at " + path
}
