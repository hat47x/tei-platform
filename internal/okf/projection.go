package okf

import (
	"sort"
	"strings"
)

// MaxProjectedCandidates is the hard cap on Projection.Candidates. Each candidate
// is a few hundred bytes, so the cap keeps the candidate list near 10000 x ~0.7 KB
// (single-digit MB) however many sources and body links a hostile bundle packs
// into its 16 MiB; a default 512-concept read does not come near it. Candidates
// are added in (concept ID, kind, proposed ID) order and the rest are counted
// exactly in a Loss entry, so truncation is deterministic and never silent.
const MaxProjectedCandidates = 10000

// attestedComputationType is the type the spec names for an Attested Computation.
const attestedComputationType = "Attested Computation"

// clipBasis bounds the document text quoted inside a Basis or Loss so a huge title
// or link label cannot be repeated per candidate. Evidence.Target stays verbatim.
func clipBasis(text string) string {
	const limit = 120
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && text[cut]&0xC0 == 0x80 {
		cut--
	}
	return text[:cut] + "..."
}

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
	// that declares computation fields (runtime, executor, attester, computation).
	// Nothing is executed or verified.
	CandidateComputation CandidateKind = "tei-computation-contract-candidate"
)

// admissionCandidate is the only admission value this package emits.
const admissionCandidate = "candidate"

// Candidate is one proposed TEI structure, with the bundle evidence it came from.
type Candidate struct {
	Kind CandidateKind `json:"candidateKind"`
	// ProposedID is not a TEI Meaning ID, a SHO Document ID, or an accepted ID. It is
	// unique within a projection: when the same ID would repeat (duplicate
	// sources[].id, duplicate concept IDs) later occurrences get the first free
	// "~2", "~3", ... in candidate order. Links from one concept to one target are
	// a single relation (see LinkCount), so they do not repeat.
	ProposedID string            `json:"proposedId"`
	Source     CandidateEvidence `json:"source"`
	// Basis states what the document literally said that produced the candidate.
	// Constant text is not repeated per candidate: see Projection.Admission and
	// Projection.RequiresReviewByKind.
	Basis string `json:"basis"`
	// LinkCount is, for a relation candidate, how many body links of the source
	// concept resolve to the target; Source is the first of them.
	LinkCount int `json:"linkCount,omitempty"`
}

// CandidateEvidence points at the bytes a candidate was derived from.
type CandidateEvidence struct {
	ConceptID string `json:"conceptId"`
	Path      string `json:"path"`
	Digest    string `json:"artifactDigest"`
	// Field is the frontmatter key or body construct the candidate came from.
	Field string `json:"field"`
	Line  int    `json:"line,omitempty"`
	// Target is the raw declared value or link destination, never opened. It is
	// document content copied verbatim: a document may declare an absolute path such
	// as "/etc/passwd"; that is the document's text, not a leak of the read root.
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

// ProjectionFormat is the F0 summary of the bundle read behind a projection.
type ProjectionFormat struct {
	Conformant       bool           `json:"conformant"`
	FormatErrorCount int            `json:"formatErrorCount"`
	FormatErrorCodes map[string]int `json:"formatErrorCodes"`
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
	// Format is the bundle's F0 verdict copied from the read, so a projection of a
	// non-conformant bundle reads as such without the bundle value beside it.
	Format ProjectionFormat `json:"format"`
	// CandidateSetComplete is not a plain copy of Completeness.Complete: it is true
	// only when the read was complete AND MaxProjectedCandidates did not truncate
	// the list. It sits next to the candidates so the list cannot be lifted out and
	// read as covering the whole bundle.
	CandidateSetComplete bool        `json:"candidateSetComplete"`
	Candidates           []Candidate `json:"candidates"`
	// RequiresReviewByKind lists, once per candidate kind, the qualifications every
	// candidate of that kind lacks: a format read cannot grant any of them.
	RequiresReviewByKind map[CandidateKind][]string `json:"requiresReviewByKind"`
	Losses               []Loss                     `json:"losses"`
	// NotProposed names the TEI structures the projection never proposes.
	NotProposed []string `json:"notProposed"`
	// Admission is "candidate" and applies to every candidate in this projection.
	Admission string `json:"admission"`
	Note      string `json:"note"`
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

var requiresReviewTable = map[CandidateKind][]string{
	CandidateSubject: {
		"TEI Role or Trait selection for this kind of subject",
		"TEI semantic namespace and subject ID assignment",
		"TEI Value Domain binding, when the concept carries data fields",
		"owner acceptance",
	},
	CandidateSourceKind: {
		"actual retrieval or byte comparison of the resource",
		"source identity and revision binding (MMI or the owning reader)",
		"source acceptance for any consumer purpose",
	},
	CandidateComputation: {
		"a selected executor and a real run",
		"a receipt shaped by executor.receipt",
		"a deterministic attester verdict over that receipt",
		"an independent re-read of the authoritative result",
	},
	CandidateRelation: {
		"the relation kind (parent, references, depends-on, ...) from the surrounding prose",
		"the relation cardinality and required inputs",
		"TEI relation identity and endpoint subjects",
	},
}

// Project derives candidates from an already-read bundle. It is a pure function of
// that value: it opens no file, URL, executor, attester, or computation. Paths and
// resources that the documents declare (even absolute ones) are copied as text; the
// root the caller read is not part of Bundle and so never appears.
func Project(bundle *Bundle) Projection {
	projection := Projection{
		Revision:     bundle.Revision,
		OkfVersion:   bundle.OkfVersion,
		Profile:      ProjectionProfile,
		Completeness: bundle.Completeness,
		Format: ProjectionFormat{
			Conformant:       bundle.Format.Conformant,
			FormatErrorCount: len(bundle.Format.FormatErrors),
			FormatErrorCodes: map[string]int{},
		},
		Candidates:           []Candidate{},
		RequiresReviewByKind: map[CandidateKind][]string{},
		Losses:               []Loss{},
		NotProposed:          append([]string{}, notProposedItems...),
		Admission:            admissionCandidate,
		Note: "Every candidate is a proposal derived from the document's own text. " +
			"Format conformance (F0) is not acceptance, and this projection is not a TEI meaning.",
	}
	for kind, items := range requiresReviewTable {
		projection.RequiresReviewByKind[kind] = append([]string{}, items...)
	}
	for _, diag := range bundle.Format.FormatErrors {
		projection.Format.FormatErrorCodes[diag.Code]++
	}
	if projection.Completeness.Reasons == nil {
		projection.Completeness.Reasons = []Diagnostic{}
	}
	if !bundle.Completeness.Complete {
		projection.Note += " The bundle read was incomplete: these candidates cover only the files that were read."
	}
	if !bundle.Format.Conformant {
		projection.Note += " The bundle read was not F0-conformant (see format): candidates come from non-conformant documents."
	}

	byPath := map[string]*Concept{}
	order := make([]int, len(bundle.Concepts))
	for i := range bundle.Concepts {
		byPath[bundle.Concepts[i].Path] = &bundle.Concepts[i]
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := &bundle.Concepts[order[i]], &bundle.Concepts[order[j]]
		if a.ConceptID != b.ConceptID {
			return a.ConceptID < b.ConceptID
		}
		return a.Path < b.Path
	})

	seenIDs := map[string]bool{}
	notProjected := 0
	conceptBack := map[string]string{}
	for _, index := range order {
		concept := &bundle.Concepts[index]
		if _, ok := conceptBack[concept.ConceptID]; !ok {
			conceptBack[concept.ConceptID] = concept.Path + " (" + concept.Digest + ")"
		}
		var own []Candidate
		if namesAKind(concept) {
			own = append(own, subjectCandidate(concept))
		}
		own = append(own, sourceCandidates(concept)...)
		if concept.Computation != nil || concept.Executor != nil || concept.Attester != nil || concept.Runtime != "" {
			own = append(own, computationCandidate(concept))
		}
		relations, linksProjected := relationCandidates(concept, byPath)
		own = append(own, relations...)
		sort.SliceStable(own, func(i, j int) bool {
			if own[i].Kind != own[j].Kind {
				return own[i].Kind < own[j].Kind
			}
			return own[i].ProposedID < own[j].ProposedID
		})
		written := map[string]bool{}
		for _, candidate := range own {
			written[candidate.ProposedID] = true
		}
		for _, candidate := range own {
			if len(projection.Candidates) >= MaxProjectedCandidates {
				notProjected++
				continue
			}
			// A suffix must not take an ID another candidate wrote (same, same,
			// same~2) nor one already assigned, so the written same~2 keeps its ID.
			base := candidate.ProposedID
			for n := 2; seenIDs[candidate.ProposedID] || (candidate.ProposedID != base && written[candidate.ProposedID]); n++ {
				candidate.ProposedID = base + "~" + itoa(n)
			}
			seenIDs[candidate.ProposedID] = true
			projection.Candidates = append(projection.Candidates, candidate)
		}
		projection.Losses = append(projection.Losses, conceptLosses(concept, linksProjected)...)
	}
	projection.CandidateSetComplete = bundle.Completeness.Complete && notProjected == 0
	projection.Losses = append(projection.Losses, bundleLosses(bundle)...)
	projection.Losses = append(projection.Losses, diagnosticLosses(bundle, conceptBack)...)
	if notProjected > 0 {
		projection.Losses = append(projection.Losses, Loss{
			Information: "candidates not projected (" + itoa(notProjected) + ")",
			Reason: "the projection holds at most MaxProjectedCandidates (" + itoa(MaxProjectedCandidates) +
				") candidates; they were added in concept ID, kind, proposed ID order and the rest were not projected, so candidateSetComplete is false",
			ReturnTo: "the bundle root (" + bundle.Revision.Value + ", scope " + bundle.Revision.Scope + ")",
		})
		projection.Note += " The candidate list was truncated at " + itoa(MaxProjectedCandidates) + "; see losses."
	}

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

// subjectCandidate is called only for a concept with a non-empty type.
func subjectCandidate(concept *Concept) Candidate {
	return Candidate{
		Kind:       CandidateSubject,
		ProposedID: "candidate:" + concept.ConceptID,
		Source:     evidence(concept, "type"),
		Basis:      "the concept declares type " + quoteKey(clipBasis(concept.Type)) + " with title " + quoteKey(clipBasis(concept.Title)),
	}
}

// sourceLabel names a source entry without assuming it has a resource.
func sourceLabel(index int, source Source) string {
	label := "source entry " + itoa(index+1)
	if source.ID != "" {
		label += " (id " + quoteKey(clipBasis(source.ID)) + ")"
	}
	return label
}

// sourceCandidates proposes one reference per declared source entry that has a
// resource. The declared resource is copied as text; it is never fetched, opened, or
// resolved by this step. An entry without a resource gets no candidate (conceptLosses
// reports it). An entry without an id is named "#source-<ordinal>".
func sourceCandidates(concept *Concept) []Candidate {
	var out []Candidate
	for index, source := range concept.Sources {
		if source.Resource == "" {
			continue
		}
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
			Basis:      "the concept declares a source entry with resource " + quoteKey(clipBasis(source.Resource)) + " (" + string(source.Resolution) + ")",
		})
	}
	return out
}

// computationCandidate states only which computation fields the document literally
// carried. It names an Attested Computation only when the concept's type is that type.
func computationCandidate(concept *Concept) Candidate {
	var parts []string
	field := ""
	add := func(name, text string) {
		parts = append(parts, text)
		if field == "" {
			field = name
		}
	}
	if concept.Runtime != "" {
		add("runtime", "a runtime field with value "+quoteKey(clipBasis(concept.Runtime)))
	}
	if concept.Computation != nil {
		add("computation", "a computation field")
	}
	if concept.Executor != nil {
		add("executor", "an executor field")
	}
	if concept.Attester != nil {
		add("attester", "an attester field")
	}
	basis := "the concept has " + strings.Join(parts, ", ")
	if concept.Type == attestedComputationType {
		basis = "the concept declares type " + quoteKey(attestedComputationType) + " and has " + strings.Join(parts, ", ")
	}
	return Candidate{
		Kind:       CandidateComputation,
		ProposedID: "candidate:" + concept.ConceptID + "#computation-contract",
		Source:     evidence(concept, field),
		Basis:      basis,
	}
}

// relationCandidates proposes one relation per body link that the Reader resolved,
// against the whole bundle file set, to exactly one file that is a concept read
// here. A link that resolves to nothing, to a URL, to a non-concept file, to a
// concept outside a partial read, or ambiguously is not proposed; conceptLosses
// counts it.
func relationCandidates(concept *Concept, byPath map[string]*Concept) ([]Candidate, int) {
	var out []Candidate
	at := map[string]int{} // target concept ID -> index in out
	projected := 0
	for _, link := range concept.Links {
		ref := link.ref
		if (ref.Resolution != ResolutionDocumentRelative && ref.Resolution != ResolutionBundleRoot) || len(ref.Resolved) != 1 {
			continue
		}
		target := byPath[ref.Resolved[0]]
		if target == nil {
			continue
		}
		projected++
		// One relation per (from, to): the first link is the evidence, the rest
		// only raise LinkCount.
		if index, ok := at[target.ConceptID]; ok {
			out[index].LinkCount++
			continue
		}
		ev := evidence(concept, "body-link")
		ev.Line, ev.Target = link.Line, link.Target
		at[target.ConceptID] = len(out)
		out = append(out, Candidate{
			Kind:       CandidateRelation,
			ProposedID: "candidate:" + concept.ConceptID + "->" + target.ConceptID,
			Source:     ev,
			Basis:      "the body links " + quoteKey(clipBasis(link.Text)) + " to " + quoteKey(clipBasis(target.ConceptID)),
			LinkCount:  1,
		})
	}
	for i := range out {
		if out[i].LinkCount > 1 {
			out[i].Basis += " (" + itoa(out[i].LinkCount) + " body links to this concept; the first is the evidence)"
		}
	}
	return out, projected
}

// namesAKind is the one rule for both the subject candidate and its loss: only a
// type the Reader classified as a string names a kind.
func namesAKind(concept *Concept) bool { return concept.TypeClass == "string" }

// conceptLosses lists what one concept's candidates do not carry. projectedLinks is
// the number of body links that became relation candidates. Diagnostics are reported
// by diagnosticLosses.
func conceptLosses(concept *Concept, projectedLinks int) []Loss {
	back := concept.Path + " (" + concept.Digest + ")"
	loss := func(information, reason string) Loss {
		return Loss{ConceptID: concept.ConceptID, Information: information, Reason: reason, ReturnTo: back}
	}
	losses := []Loss{loss("description, body prose, tables, fenced code (count), type classification and the computation-section marker",
		"the projection proposes subjects, sources, relations and contracts; it does not translate prose into TEI statements")}
	if !namesAKind(concept) {
		reason := "a subject candidate quotes the declared type; a missing, empty or non-string type is a format error, so nothing is proposed"
		if concept.TypeClass == "blank" {
			reason = "a subject candidate quotes the declared type; a whitespace-only type is a non-empty string but names no kind, so nothing is proposed"
		}
		losses = append(losses, loss("no subject candidate: the concept's type names no kind (type class "+quoteKey(concept.TypeClass)+")", reason))
	}
	if !concept.FormatConformant {
		losses = append(losses, loss("this document's format errors",
			"its candidates were derived from a document that is not F0-conformant; see its diagnostics"))
	}
	if n := len(concept.Links) - projectedLinks; n > 0 {
		losses = append(losses, loss("body links not projected ("+itoa(n)+")",
			"only links that resolve to another concept of this bundle become relations; URLs, unresolved, ambiguous and non-concept targets are not followed"))
	}
	if len(concept.Footnotes) > 0 {
		losses = append(losses, loss("footnotes ("+itoa(len(concept.Footnotes))+")",
			"footnote labels, use counts and their join with sources[].id are structure of the prose; no attribution is projected"))
	}
	if concept.Resource != "" {
		losses = append(losses, loss("the concept's own resource "+quoteKey(clipBasis(concept.Resource))+" (resolution "+string(concept.ResourceResolution)+")",
			"it is a declared reference that this read does not open or retrieve"))
	}
	for index, source := range concept.Sources {
		label := sourceLabel(index, source)
		if source.Resource == "" {
			losses = append(losses, loss(label+" has no resource (no source candidate)",
				"a source candidate needs the declared resource; the entry is reported as SOURCE_MISSING_RESOURCE"))
		}
		if source.Title != "" || source.Author != "" || source.LastModified != "" || source.UsageCount != "" {
			losses = append(losses, loss("source metadata (title, author, lastModified, usageCount) of "+label,
				"a source candidate carries only the declared resource; descriptive metadata is a document claim"))
		}
	}
	if len(concept.Sources) > 0 {
		losses = append(losses, loss("source resource kind and resolution of "+itoa(len(concept.Sources))+" source entr(ies)",
			"the candidate carries the resource text and its resolution only as a basis note; the kind and resolved targets are reader classification, not a TEI source identity"))
	}
	if len(concept.Parameters) > 0 || concept.Computation != nil || concept.Executor != nil || concept.Attester != nil {
		losses = append(losses, loss("computation parameters and computation/executor/attester declarations",
			"they name resources that were not opened, and nothing was executed; the computation candidate holds only which fields were declared"))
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
	if concept.Status != "stable" || concept.StatusAbsent {
		absent := ""
		if concept.StatusAbsent {
			absent = " (the document has no status key)"
		}
		losses = append(losses, loss("lifecycle status "+concept.Status+absent,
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
		Information: "bundle-level index structure (" + itoa(len(bundle.Indexes)) + " index file(s))",
		Reason:      "index.md files describe the exchange bundle; they are not TEI declarations and are not projected",
		ReturnTo:    back,
	}, {
		Information: "read options (" + itoa(int(bundle.Options.MaxFileBytes)) + " bytes per file, " + itoa(int(bundle.Options.MaxBundleBytes)) + " per bundle, " + itoa(bundle.Options.MaxConcepts) + " concepts)",
		Reason:      "the limits of this read explain a partial result; they are reader parameters, not bundle content",
		ReturnTo:    back,
	}}
	if len(bundle.NotEvaluated.Items) > 0 {
		losses = append(losses, Loss{
			Information: "questions this read did not evaluate (" + itoa(len(bundle.NotEvaluated.Items)) + ")",
			Reason:      "a format read does not answer: " + strings.Join(bundle.NotEvaluated.Items, "; "),
			ReturnTo:    back,
		})
	}
	if len(bundle.UnresolvedReferences) > 0 {
		losses = append(losses, Loss{
			Information: "unresolved references (" + itoa(len(bundle.UnresolvedReferences)) + ")",
			Reason:      "a reference with no target is reported as unresolved; the projection does not create the missing structure",
			ReturnTo:    back,
		})
	}
	if len(bundle.Logs) > 0 {
		losses = append(losses, Loss{
			Information: "log.md chronology (" + itoa(len(bundle.Logs)) + " log file(s))",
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

// diagnosticLosses reports every reader observation (concept, index, log and
// bundle level, F0 errors included) once per (concept, code) with the exact count,
// so nothing the read said disappears and a bundle of many findings stays linear in
// its concepts. Completeness reasons are already reported by bundleLosses.
func diagnosticLosses(bundle *Bundle, conceptBack map[string]string) []Loss {
	back := "the bundle root (" + bundle.Revision.Value + ", scope " + bundle.Revision.Scope + ")"
	type key struct{ owner, code string }
	type group struct {
		count    int
		severity Severity
		first    string
	}
	seen := map[Diagnostic]bool{}
	for _, reason := range bundle.Completeness.Reasons {
		seen[reason] = true
	}
	groups := map[key]*group{}
	var keys []key
	collect := func(owner string, diags []Diagnostic) {
		for _, diag := range diags {
			if seen[diag] {
				continue
			}
			seen[diag] = true
			who := owner
			if diag.ConceptID != "" {
				who = diag.ConceptID
			}
			k := key{who, diag.Code}
			g := groups[k]
			if g == nil {
				g = &group{severity: diag.Severity, first: diag.Message}
				groups[k] = g
				keys = append(keys, k)
			}
			g.count++
		}
	}
	for i := range bundle.Concepts {
		collect(bundle.Concepts[i].ConceptID, bundle.Concepts[i].Diagnostics)
	}
	for i := range bundle.Indexes {
		collect("", bundle.Indexes[i].Diagnostics)
	}
	for i := range bundle.Logs {
		collect("", bundle.Logs[i].Diagnostics)
	}
	collect("", bundle.Diagnostics)

	var losses []Loss
	for _, k := range keys {
		g := groups[k]
		returnTo := back
		if b, ok := conceptBack[k.owner]; ok && k.owner != "" {
			returnTo = b
		}
		losses = append(losses, Loss{
			ConceptID:   k.owner,
			Information: "reader observation " + k.code + " (" + itoa(g.count) + ", " + string(g.severity) + ")",
			Reason:      "the read reported this; the projection carries no diagnostics. First message: " + clipBasis(g.first),
			ReturnTo:    returnTo,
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
