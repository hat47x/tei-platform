package threeelement

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// The impact projection answers one question a developer asks before an edit:
// "if this element changes, which declared elements point at it?" It reuses
// AnalyzeImpact, which existed in this package with no caller (#6113, §35.3), so
// the same walk is not written twice and the reach table shrinks rather than
// grows.
//
// What it must not be read as: a transitive closure, a runtime dependency, an
// effect estimate, or Owner acceptance. The edges it reports are the references
// the model document itself declares, in whichever direction each edge was
// written; the result therefore says how the subject is *linked*, not what
// breaks. Those limits are returned as data (authorityLimits, notCovered) rather
// than left to prose, because a consumer that reads only `impacts` cannot see
// them (#6113 §35.3).

// ImpactSubjectKinds is the closed set of subject kinds the impact projection
// resolves. It is the same set AnalyzeImpact walks; a kind outside it is
// refused instead of answering an empty list, because "no impact" and "this
// surface cannot judge that kind" are different answers (#6113).
const (
	ImpactSubjectKindData     = "data"
	ImpactSubjectKindFunction = "function"
	ImpactSubjectKindBusiness = "business"
)

var (
	impactSubjectKindList = []string{
		ImpactSubjectKindData,
		ImpactSubjectKindFunction,
		ImpactSubjectKindBusiness,
	}
	impactSubjectKinds = sliceToSet(impactSubjectKindList)
)

// ImpactSubjectKinds returns the closed set of kinds the projection resolves.
func ImpactSubjectKinds() []string {
	return append([]string(nil), impactSubjectKindList...)
}

// ErrImpactSubjectKindUnsupported reports a kind outside ImpactSubjectKinds().
var ErrImpactSubjectKindUnsupported = errors.New("impact subject kind is not one the projection resolves")

// ErrImpactSubjectNotFound reports a subject ID the model does not declare with
// the given kind. It is separate from an empty impact list: a misspelt ID and an
// element nothing references are different facts.
var ErrImpactSubjectNotFound = errors.New("impact subject is not declared in the model")

// ImpactAnalysis is the read-only result of one impact question.
//
// Subject is echoed with its resolved kind, so a caller that passed a kind and an
// ID can tell which element the answer is about. Impacts may be empty; EmptyMeans
// says what an empty list does and does not establish.
type ImpactAnalysis struct {
	SchemaVersion string `json:"schemaVersion"`
	SubjectID     string `json:"subjectId"`
	SubjectKind   string `json:"subjectKind"`
	// Impacts lists the declared references that name the subject, each with the
	// edge kind that produced it. The order is deterministic (kind, then ID).
	Impacts []ModelChangeImpact `json:"impacts"`
	// EmptyMeans is present only when Impacts is empty. A consumer that branches
	// on len(Impacts)==0 without reading this treats "the model declares no edge"
	// as "nothing depends on this element".
	EmptyMeans      string   `json:"emptyMeans,omitempty"`
	NotCovered      []string `json:"notCovered"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// impactSchemaVersion is the inner document's version. The CLI envelope carries
// its own version beside it, the same way diff and the CRUD projections do.
const impactSchemaVersion = "tei.three-element.impact/v0"

// notCoveredReasons names what this projection deliberately does not judge. They
// are values, not prose, so a consumer can list them.
const (
	// NotCoveredTransitive: only direct declared edges are walked.
	NotCoveredTransitive = "transitive-dependencies"
	// NotCoveredRuntime: no Provider, Host or Consumer is consulted.
	NotCoveredRuntime = "runtime-consumers"
	// NotCoveredSource: no *.tei.md Source position or revision is read.
	NotCoveredSource = "source-references"
	// NotCoveredOwner: the model does not record Owner acceptance.
	NotCoveredOwner = "owner-acceptance"
)

// AnalyzeChangeImpact resolves one subject and returns the declared edges that
// name it. It refuses a kind it cannot resolve and an ID the model does not
// declare, so an empty Impacts list always means "the subject is declared and no
// edge names it".
func AnalyzeChangeImpact(model ThreeElementModel, subjectID, subjectKind string) (ImpactAnalysis, error) {
	if _, ok := impactSubjectKinds[subjectKind]; !ok {
		return ImpactAnalysis{}, fmt.Errorf("%w: %q (want one of %v)",
			ErrImpactSubjectKindUnsupported, subjectKind, impactSubjectKindList)
	}
	subjectID = strings.TrimSpace(subjectID)
	if subjectID == "" {
		return ImpactAnalysis{}, fmt.Errorf("%w: the subject ID is empty", ErrImpactSubjectNotFound)
	}
	if !modelDeclaresSubject(model, subjectID, subjectKind) {
		return ImpactAnalysis{}, fmt.Errorf("%w: %s %q", ErrImpactSubjectNotFound, subjectKind, subjectID)
	}

	impacts := AnalyzeImpact(model, subjectID, subjectKind)
	sort.SliceStable(impacts, func(i, j int) bool {
		if impacts[i].Impact != impacts[j].Impact {
			return impacts[i].Impact < impacts[j].Impact
		}
		if impacts[i].Direction != impacts[j].Direction {
			return impacts[i].Direction < impacts[j].Direction
		}
		if impacts[i].SubjectKind != impacts[j].SubjectKind {
			return impacts[i].SubjectKind < impacts[j].SubjectKind
		}
		return impacts[i].SubjectID < impacts[j].SubjectID
	})

	out := ImpactAnalysis{
		SchemaVersion: impactSchemaVersion,
		SubjectID:     subjectID,
		SubjectKind:   subjectKind,
		Impacts:       impacts,
		NotCovered: []string{
			NotCoveredTransitive,
			NotCoveredRuntime,
			NotCoveredSource,
			NotCoveredOwner,
		},
		AuthorityLimits: []string{
			"impact-lists-the-model-documents-declared-references-only",
			"impact-is-not-a-transitive-closure",
			"an-edge-is-not-an-effect-estimate-and-its-direction-names-which-declaration-carries-it",
			"a-declared-reference-is-not-a-runtime-consumer",
			"a-referenced-by-edge-does-not-say-what-the-edit-would-break",
			"this-projection-does-not-assert-owner-acceptance",
		},
	}
	if len(out.Impacts) == 0 {
		out.EmptyMeans = "the model declares no reference between this subject and another element; it does not mean nothing depends on it"
	}
	if out.Impacts == nil {
		// An absent array would encode "unknown"; an empty one says the walk found
		// nothing. Keep the two apart in the wire form.
		out.Impacts = []ModelChangeImpact{}
	}
	return out, nil
}

// modelDeclaresSubject reports whether the model declares the ID with that kind.
func modelDeclaresSubject(model ThreeElementModel, subjectID, subjectKind string) bool {
	switch subjectKind {
	case ImpactSubjectKindData:
		for _, data := range model.DataElements {
			if data.ID == subjectID {
				return true
			}
		}
	case ImpactSubjectKindFunction:
		for _, function := range model.FunctionElements {
			if function.ID == subjectID {
				return true
			}
		}
	case ImpactSubjectKindBusiness:
		for _, business := range model.BusinessElements {
			if business.ID == subjectID {
				return true
			}
		}
	}
	return false
}
