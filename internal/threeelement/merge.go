package threeelement

import (
	"sort"
)

// This file adds a three-way merge over the same element identities the diff
// already compares. Two people, or two agents, can edit the same model in
// parallel; a diff says what each side changed, but a reviewer still has to
// decide whether the two change sets can be applied together. MergeModels
// answers exactly that question and nothing more:
//
//   - an identity that only one side changed takes that side;
//   - an identity both sides changed the same way is applied once;
//   - an identity both sides changed differently is a conflict, is NOT resolved,
//     and is left out of the merged model so no reader can mistake a guess for
//     an agreement;
//   - a side that declares one identity twice is ambiguous: the merge cannot
//     tell which declaration the other side's change belongs to, so the identity
//     is reported and left out.
//
// The result is a proposal. It is not written to a source, and it does not
// accept business meaning: those are separate paths (see AuthorityLimits).

// MergeConflictKind is the closed vocabulary of the ways two sides can disagree.
//
// It is published as a package value and pinned by a test, because a prose list
// in a comment cannot notice when the code stops emitting a value (#6298/#6303
// fixed the same shape in the diff categories).
const (
	// MergeConflictAddAdd: neither side had the identity in the base, and the
	// two sides added it with different content.
	MergeConflictAddAdd = "add-add"
	// MergeConflictModifyModify: both sides changed the same identity and the
	// results differ.
	MergeConflictModifyModify = "modify-modify"
	// MergeConflictDeleteModify: one side deleted the identity and the other
	// changed it.
	MergeConflictDeleteModify = "delete-modify"
	// MergeConflictDuplicateIdentity: at least one side declares the identity
	// more than once, so a change cannot be attributed to one declaration.
	MergeConflictDuplicateIdentity = "duplicate-identity"
	// MergeConflictHeader: the model's own header field (modelId, name,
	// description) differs between the two sides.
	MergeConflictHeader = "header"
)

var (
	mergeConflictKindList = []string{
		MergeConflictAddAdd,
		MergeConflictModifyModify,
		MergeConflictDeleteModify,
		MergeConflictDuplicateIdentity,
		MergeConflictHeader,
	}
	mergeConflictKinds = sliceToSet(mergeConflictKindList)
)

// MergeConflictKinds returns the closed set of conflict kinds, so a consumer can
// branch on the vocabulary instead of the prose comment.
func MergeConflictKinds() []string {
	out := make([]string, len(mergeConflictKindList))
	copy(out, mergeConflictKindList)
	return out
}

// MergeResolutionStatus is the closed vocabulary of what happened to one
// identity. Only `conflict` leaves the identity out of the merged model.
const (
	// MergeResolutionUnchanged: neither side changed the identity.
	MergeResolutionUnchanged = "unchanged"
	// MergeResolutionOursOnly: only the ours side changed it; ours was applied.
	MergeResolutionOursOnly = "ours-only"
	// MergeResolutionTheirsOnly: only the theirs side changed it; theirs was
	// applied.
	MergeResolutionTheirsOnly = "theirs-only"
	// MergeResolutionBothIdentical: both sides made the same change; it was
	// applied once.
	MergeResolutionBothIdentical = "both-identical"
	// MergeResolutionConflict: the sides disagree; nothing was applied.
	MergeResolutionConflict = "conflict"
)

var (
	mergeResolutionStatusList = []string{
		MergeResolutionUnchanged,
		MergeResolutionOursOnly,
		MergeResolutionTheirsOnly,
		MergeResolutionBothIdentical,
		MergeResolutionConflict,
	}
	mergeResolutionStatuses = sliceToSet(mergeResolutionStatusList)
)

// MergeResolutionStatuses returns the closed set of resolution statuses.
func MergeResolutionStatuses() []string {
	out := make([]string, len(mergeResolutionStatusList))
	copy(out, mergeResolutionStatusList)
	return out
}

// MergeStatus is the closed vocabulary of the merge as a whole.
const (
	// MergeStatusClean: every identity was applied. This does NOT mean the two
	// sides agree on meaning; only that no identity conflicted.
	MergeStatusClean = "clean"
	// MergeStatusConflicted: at least one identity was left out. The merged
	// model is a partial proposal, not an integration.
	MergeStatusConflicted = "conflicted"
)

var (
	mergeStatusList = []string{MergeStatusClean, MergeStatusConflicted}
	mergeStatuses   = sliceToSet(mergeStatusList)
)

// MergeStatuses returns the closed set of merge statuses.
func MergeStatuses() []string {
	out := make([]string, len(mergeStatusList))
	copy(out, mergeStatusList)
	return out
}

// MergeResolution records what happened to one identity, including the ones that
// were applied. A reader needs both: a clean merge is only credible if it says
// which identities it merged and which side each came from.
type MergeResolution struct {
	Category string `json:"category"` // one of diffCategoryList
	ID       string `json:"id"`
	Status   string `json:"status"` // one of mergeResolutionStatusList
	// Side names the side whose value was applied: ours, theirs, both, or empty
	// when nothing was applied.
	Side string `json:"side,omitempty"`
}

// MergeConflict records one identity the merge refused to resolve. Ours and
// Theirs are the two proposals as written; Base is what the common ancestor
// said, or empty when the identity was absent there. The values are summaries,
// not the whole element: a reviewer who needs the element reads the source
// models, which the merge never modifies.
type MergeConflict struct {
	Category string `json:"category"`
	ID       string `json:"id"`
	Kind     string `json:"kind"` // one of mergeConflictKindList
	Base     string `json:"base,omitempty"`
	Ours     string `json:"ours,omitempty"`
	Theirs   string `json:"theirs,omitempty"`
	// Detail states what a reader must not conclude from this entry, e.g. that
	// the identity was deleted.
	Detail string `json:"detail,omitempty"`
}

// MergeResult is the full outcome of a three-way merge.
//
// Merged is a proposal built from the resolutions: conflicted identities are
// absent from it, and Status says so. Merged carries no Owner acceptance, and
// writing it to a source is a separate, governed path.
type MergeResult struct {
	SchemaVersion string `json:"schemaVersion"`
	BaseID        string `json:"baseId"`
	OursID        string `json:"oursId"`
	TheirsID      string `json:"theirsId"`
	// Revisions records the three input versions this proposal was computed
	// from. Without it a reader cannot tell later whether the files on disk are
	// still the ones this proposal stands on: a proposal computed against newer
	// files looks the same from the outside (see merge_proposal.go).
	Revisions   []MergeProposalRevision `json:"revisions,omitempty"`
	Status      string                  `json:"status"` // one of mergeStatusList
	Resolutions []MergeResolution       `json:"resolutions"`
	Conflicts   []MergeConflict         `json:"conflicts,omitempty"`
	// AmbiguousIdentities names every identity a side declares more than once.
	// It is reported separately from Conflicts because it describes the inputs,
	// not the disagreement.
	AmbiguousIdentities []AmbiguousIdentity `json:"ambiguousIdentities,omitempty"`
	// InputProblems names each input side or the merged model that does not
	// pass Validate. The merge still runs so a reviewer can inspect the
	// proposal; the conflict status does not establish structural validity.
	InputProblems   []DiffInputProblem `json:"inputProblems,omitempty"`
	Merged          ThreeElementModel  `json:"merged"`
	AuthorityLimits []string           `json:"authorityLimits,omitempty"`
}

// MergeAuthorityLimits states what a merge result does not establish.
func MergeAuthorityLimits() []string {
	return []string{
		"merge-produces-a-proposal-not-a-source-write",
		"merge-does-not-accept-owner-meaning",
		"conflicted-identities-are-omitted-not-resolved",
		"clean-merge-is-not-semantic-equivalence",
		"merge-compares-one-common-ancestor-not-a-history",
		"merged-fingerprint-identifies-the-proposal-not-authority",
	}
}

// mergeKey is one identity in one category.
type mergeKey struct {
	category string
	id       string
}

// mergeSide is one side's view of an identity: absent, present, and how many
// declarations it has.
type mergeSide struct {
	present bool
	count   int
}

// MergeModels combines ours and theirs against their common ancestor base.
//
// The three models are compared by element identity inside each category, which
// is the same reduction DiffModels performs. That reduction is reported
// (AmbiguousIdentities) instead of hidden: an identity a side declares twice
// cannot be merged, because a change cannot be attributed to one declaration.
//
// The function is deterministic: elements are applied in sorted identity order,
// so two runs over the same three documents produce byte-identical results.
func MergeModels(base, ours, theirs ThreeElementModel) MergeResult {
	res := MergeResult{
		SchemaVersion:   "tei.three-element.merge/v0",
		BaseID:          base.ModelID,
		OursID:          ours.ModelID,
		TheirsID:        theirs.ModelID,
		Revisions:       MergeProposalRevisions(base, ours, theirs),
		Status:          MergeStatusClean,
		AuthorityLimits: MergeAuthorityLimits(),
	}

	res.InputProblems = append(res.InputProblems, diffInputProblems(base, "base")...)
	res.InputProblems = append(res.InputProblems, diffInputProblems(ours, "ours")...)
	res.InputProblems = append(res.InputProblems, diffInputProblems(theirs, "theirs")...)

	ambiguous := map[mergeKey]bool{}
	// The ambiguity report is per side, and the side names are ours/theirs/base
	// rather than before/after, so it is built here instead of reusing the diff's
	// before/after vocabulary.
	for _, report := range []struct {
		side      string
		data      []DataElement
		functions []FunctionElement
		business  []BusinessElement
		crossRefs []CrossReference
		crud      []CRUDDefinition
	}{
		{"base", base.DataElements, base.FunctionElements, base.BusinessElements, base.CrossReferences, base.CRUDDefinitions},
		{"ours", ours.DataElements, ours.FunctionElements, ours.BusinessElements, ours.CrossReferences, ours.CRUDDefinitions},
		{"theirs", theirs.DataElements, theirs.FunctionElements, theirs.BusinessElements, theirs.CrossReferences, theirs.CRUDDefinitions},
	} {
		var entries []AmbiguousIdentity
		entries = append(entries, ambiguousIdentities(report.side, DiffCategoryData, report.data)...)
		entries = append(entries, ambiguousIdentities(report.side, DiffCategoryFunction, report.functions)...)
		entries = append(entries, ambiguousIdentities(report.side, DiffCategoryBusiness, report.business)...)
		entries = append(entries, ambiguousIdentities(report.side, DiffCategoryCrossReference, report.crossRefs)...)
		entries = append(entries, ambiguousIdentities(report.side, DiffCategoryCRUD, report.crud)...)
		res.AmbiguousIdentities = append(res.AmbiguousIdentities, entries...)
	}
	sort.Slice(res.AmbiguousIdentities, func(i, j int) bool {
		a, b := res.AmbiguousIdentities[i], res.AmbiguousIdentities[j]
		if a.Side != b.Side {
			return a.Side < b.Side
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return a.ID < b.ID
	})
	for _, entry := range res.AmbiguousIdentities {
		ambiguous[mergeKey{entry.Category, entry.ID}] = true
	}

	merged := NewThreeElementModel("", "")
	merged.SchemaVersion = ours.SchemaVersion
	merged.Effect = ours.Effect

	mergeHeader(&res, &merged, base, ours, theirs)

	res.Merged = merged

	mergeDataElements(&res, &merged, base, ours, theirs, ambiguous)
	mergeFunctionElements(&res, &merged, base, ours, theirs, ambiguous)
	mergeBusinessElements(&res, &merged, base, ours, theirs, ambiguous)
	mergeCrossReferences(&res, &merged, base, ours, theirs, ambiguous)
	mergeCRUDDefinitions(&res, &merged, base, ours, theirs, ambiguous)

	sort.Slice(res.Resolutions, func(i, j int) bool {
		a, b := res.Resolutions[i], res.Resolutions[j]
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return a.ID < b.ID
	})
	sort.Slice(res.Conflicts, func(i, j int) bool {
		a, b := res.Conflicts[i], res.Conflicts[j]
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Kind < b.Kind
	})

	if len(res.Conflicts) > 0 {
		res.Status = MergeStatusConflicted
	}
	res.Merged.ModelFingerprint = ModelFingerprint(res.Merged)
	res.InputProblems = append(res.InputProblems, diffInputProblems(res.Merged, "merged")...)
	return res
}

// mergeHeader three-way merges the model's own header fields. The header is not
// an element, so it cannot be an identity in the element categories; the diff
// already gives it the category "model", and the merge uses the field name as
// its identity.
func mergeHeader(res *MergeResult, merged *ThreeElementModel, base, ours, theirs ThreeElementModel) {
	for _, field := range []struct {
		name       string
		base, ours string
		theirs     string
		apply      func(string)
	}{
		{"modelId", base.ModelID, ours.ModelID, theirs.ModelID, func(v string) { merged.ModelID = v }},
		{"name", base.Name, ours.Name, theirs.Name, func(v string) { merged.Name = v }},
		{"description", base.Description, ours.Description, theirs.Description, func(v string) { merged.Description = v }},
	} {
		switch {
		case field.ours == field.theirs:
			field.apply(field.ours)
			status := MergeResolutionUnchanged
			if field.ours != field.base {
				status = MergeResolutionBothIdentical
			}
			res.Resolutions = append(res.Resolutions, MergeResolution{
				Category: DiffCategoryModel, ID: field.name, Status: status, Side: "both",
			})
		case field.ours == field.base:
			field.apply(field.theirs)
			res.Resolutions = append(res.Resolutions, MergeResolution{
				Category: DiffCategoryModel, ID: field.name, Status: MergeResolutionTheirsOnly, Side: "theirs",
			})
		case field.theirs == field.base:
			field.apply(field.ours)
			res.Resolutions = append(res.Resolutions, MergeResolution{
				Category: DiffCategoryModel, ID: field.name, Status: MergeResolutionOursOnly, Side: "ours",
			})
		default:
			res.Conflicts = append(res.Conflicts, MergeConflict{
				Category: DiffCategoryModel, ID: field.name, Kind: MergeConflictHeader,
				Base:   summarize(field.base),
				Ours:   summarize(field.ours),
				Theirs: summarize(field.theirs),
				Detail: "the merged model keeps the ours value for this field only because a value must be present; it is not an agreement",
			})
			// A header field has no "absent" state: the merged document must
			// carry something. Keep ours and say so in the conflict detail.
			field.apply(field.ours)
			res.Resolutions = append(res.Resolutions, MergeResolution{
				Category: DiffCategoryModel, ID: field.name, Status: MergeResolutionConflict,
			})
		}
	}
}

// mergeDecision is the outcome for one identity, computed from the three sides.
type mergeDecision struct {
	status string
	side   string
	kind   string
}

// decideMerge applies the three-way rule to one identity. base, ours and theirs
// are the elements as maps of id -> element so the caller can pass any category.
func decideMerge[T any](base, ours, theirs map[string]T, id string, equal func(a, b T) bool) mergeDecision {
	b, inBase := base[id]
	o, inOurs := ours[id]
	t, inTheirs := theirs[id]

	switch {
	case inOurs && inTheirs && equal(o, t):
		if inBase && equal(b, o) {
			return mergeDecision{status: MergeResolutionUnchanged, side: "both"}
		}
		return mergeDecision{status: MergeResolutionBothIdentical, side: "both"}
	case inOurs && inTheirs && inBase && equal(b, o):
		return mergeDecision{status: MergeResolutionTheirsOnly, side: "theirs"}
	case inOurs && inTheirs && inBase && equal(b, t):
		return mergeDecision{status: MergeResolutionOursOnly, side: "ours"}
	case inOurs && !inTheirs && inBase && equal(b, o):
		// Only theirs deleted it.
		return mergeDecision{status: MergeResolutionTheirsOnly, side: "theirs"}
	case !inOurs && inTheirs && inBase && equal(b, t):
		// Only ours deleted it.
		return mergeDecision{status: MergeResolutionOursOnly, side: "ours"}
	case !inBase && inOurs && !inTheirs:
		return mergeDecision{status: MergeResolutionOursOnly, side: "ours"}
	case !inBase && !inOurs && inTheirs:
		return mergeDecision{status: MergeResolutionTheirsOnly, side: "theirs"}
	case inBase && !inOurs && !inTheirs:
		return mergeDecision{status: MergeResolutionUnchanged, side: "both"}
	case !inBase && inOurs && inTheirs:
		return mergeDecision{status: MergeResolutionConflict, kind: MergeConflictAddAdd}
	case inBase && inOurs && !inTheirs:
		return mergeDecision{status: MergeResolutionConflict, kind: MergeConflictDeleteModify}
	case inBase && !inOurs && inTheirs:
		return mergeDecision{status: MergeResolutionConflict, kind: MergeConflictDeleteModify}
	default:
		return mergeDecision{status: MergeResolutionConflict, kind: MergeConflictModifyModify}
	}
}

// mergeCategory drives one category: it collects the union of identities, asks
// decideMerge for each, applies the clean decisions in sorted order, and records
// every outcome. It is generic over the element type so the five categories
// share one rule rather than five hand-copied ones that could drift.
func mergeCategory[T any](
	res *MergeResult,
	baseItems, oursItems, theirsItems []T,
	category string,
	equal func(a, b T) bool,
	apply func(*ThreeElementModel, []T),
	summary func(T) string,
	ambiguous map[mergeKey]bool,
) {
	base := byID(baseItems)
	ours := byID(oursItems)
	theirs := byID(theirsItems)

	union := map[string]struct{}{}
	for id := range base {
		union[id] = struct{}{}
	}
	for id := range ours {
		union[id] = struct{}{}
	}
	for id := range theirs {
		union[id] = struct{}{}
	}
	var applied []T
	for _, id := range sortedKeys(union) {
		if ambiguous[mergeKey{category, id}] {
			res.Conflicts = append(res.Conflicts, MergeConflict{
				Category: category, ID: id, Kind: MergeConflictDuplicateIdentity,
				Ours:   summarizePresent(ours, id, summary),
				Theirs: summarizePresent(theirs, id, summary),
				Detail: "the identity is declared more than once on at least one side; the merge cannot tell which declaration a change belongs to",
			})
			res.Resolutions = append(res.Resolutions, MergeResolution{
				Category: category, ID: id, Status: MergeResolutionConflict,
			})
			continue
		}

		decision := decideMerge(base, ours, theirs, id, equal)
		res.Resolutions = append(res.Resolutions, MergeResolution{
			Category: category, ID: id, Status: decision.status, Side: decision.side,
		})
		if decision.status == MergeResolutionConflict {
			conflict := MergeConflict{Category: category, ID: id, Kind: decision.kind}
			if b, ok := base[id]; ok {
				conflict.Base = summary(b)
			}
			if o, ok := ours[id]; ok {
				conflict.Ours = summary(o)
			}
			if t, ok := theirs[id]; ok {
				conflict.Theirs = summary(t)
			}
			conflict.Detail = conflictDetail(decision.kind)
			res.Conflicts = append(res.Conflicts, conflict)
			continue
		}

		switch decision.side {
		case "ours":
			// A side that won by deleting the identity has no element to apply:
			// appending the map's zero value would invent an empty identity.
			if item, ok := ours[id]; ok {
				applied = append(applied, item)
			}
		case "theirs":
			if item, ok := theirs[id]; ok {
				applied = append(applied, item)
			}
		case "both":
			if item, ok := ours[id]; ok {
				applied = append(applied, item)
			}
		}
	}
	apply(&res.Merged, applied)
}

// summarizePresent summarizes an element if the side declares it, so a conflict
// report distinguishes "absent" from "present with empty content".
func summarizePresent[T any](side map[string]T, id string, summary func(T) string) string {
	if item, ok := side[id]; ok {
		return summary(item)
	}
	return ""
}

// conflictDetail states what a reader must not conclude from a conflict.
func conflictDetail(kind string) string {
	switch kind {
	case MergeConflictDeleteModify:
		return "one side deleted the identity and the other changed it; the merge neither keeps nor deletes it"
	case MergeConflictAddAdd:
		return "both sides added the identity with different content; neither addition is preferred"
	case MergeConflictModifyModify:
		return "both sides changed the identity; neither change is preferred"
	}
	return ""
}

func mergeDataElements(res *MergeResult, merged *ThreeElementModel, base, ours, theirs ThreeElementModel, ambiguous map[mergeKey]bool) {
	mergeCategory(res, base.DataElements, ours.DataElements, theirs.DataElements, DiffCategoryData, equalData,
		func(m *ThreeElementModel, items []DataElement) { m.DataElements = items },
		func(item DataElement) string { return summarize(item) }, ambiguous)
}

func mergeFunctionElements(res *MergeResult, merged *ThreeElementModel, base, ours, theirs ThreeElementModel, ambiguous map[mergeKey]bool) {
	mergeCategory(res, base.FunctionElements, ours.FunctionElements, theirs.FunctionElements, DiffCategoryFunction, equalFunction,
		func(m *ThreeElementModel, items []FunctionElement) { m.FunctionElements = items },
		func(item FunctionElement) string { return summarize(item) }, ambiguous)
}

func mergeBusinessElements(res *MergeResult, merged *ThreeElementModel, base, ours, theirs ThreeElementModel, ambiguous map[mergeKey]bool) {
	mergeCategory(res, base.BusinessElements, ours.BusinessElements, theirs.BusinessElements, DiffCategoryBusiness, equalBusiness,
		func(m *ThreeElementModel, items []BusinessElement) { m.BusinessElements = items },
		func(item BusinessElement) string { return summarize(item) }, ambiguous)
}

func mergeCrossReferences(res *MergeResult, merged *ThreeElementModel, base, ours, theirs ThreeElementModel, ambiguous map[mergeKey]bool) {
	mergeCategory(res, base.CrossReferences, ours.CrossReferences, theirs.CrossReferences, DiffCategoryCrossReference, equalCrossRef,
		func(m *ThreeElementModel, items []CrossReference) { m.CrossReferences = items },
		func(item CrossReference) string { return summarize(item) }, ambiguous)
}

func mergeCRUDDefinitions(res *MergeResult, merged *ThreeElementModel, base, ours, theirs ThreeElementModel, ambiguous map[mergeKey]bool) {
	mergeCategory(res, base.CRUDDefinitions, ours.CRUDDefinitions, theirs.CRUDDefinitions, DiffCategoryCRUD, equalCRUD,
		func(m *ThreeElementModel, items []CRUDDefinition) { m.CRUDDefinitions = items },
		func(item CRUDDefinition) string { return summarize(item) }, ambiguous)
}
