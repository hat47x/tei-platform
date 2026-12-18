package threeelement

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// DiffEntry is one change between two models.
//
// Category is a closed vocabulary published as diffCategoryList: the five element
// kinds, plus "model" for a header change. The comment used to list only the five
// element kinds, and adding "model" (#6298) left the comment describing a set the
// code no longer emitted. A prose list cannot notice that, so the set is a
// package value and a test pins it (#6298).
type DiffEntry struct {
	Kind     string `json:"kind"`     // one of diffKindList
	Category string `json:"category"` // one of diffCategoryList
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after,omitempty"`
}

// The closed vocabulary of a diff entry's Category. It names what a change is
// about: one element kind, or the model's own header. "model" was added when the
// header comparison landed (#6298) and is listed here so a consumer can branch on
// the set instead of the comment.
const (
	DiffCategoryData           = "data"
	DiffCategoryFunction       = "function"
	DiffCategoryBusiness       = "business"
	DiffCategoryCrossReference = "cross-reference"
	DiffCategoryCRUD           = "crud"
	DiffCategoryModel          = "model"
)

var (
	diffCategoryList = []string{
		DiffCategoryData,
		DiffCategoryFunction,
		DiffCategoryBusiness,
		DiffCategoryCrossReference,
		DiffCategoryCRUD,
		DiffCategoryModel,
	}
	diffCategories = sliceToSet(diffCategoryList)
)

// The closed vocabulary of a diff entry's Kind. The comment used to list the three
// values as prose, which cannot notice when the code stops emitting one (#6303 is
// the same problem for Category).
const (
	DiffKindAdded   = "added"
	DiffKindRemoved = "removed"
	DiffKindChanged = "changed"
)

var (
	diffKindList = []string{DiffKindAdded, DiffKindRemoved, DiffKindChanged}
	diffKinds    = sliceToSet(diffKindList)
)

// AmbiguousIdentity names an identity that one side of the comparison declares
// more than once.
//
// A diff works by identity, so two declarations that share one name can only be
// compared as one. That reduction is invisible unless it is reported: the same
// model then projects two rows in a cross-reference and one entry in a diff,
// and a reader cannot tell which declaration the entry stands for (#6113).
// The entry states what the diff had to reduce; it does not choose a winner.
type AmbiguousIdentity struct {
	// Side is "before" or "after": the model that declares the duplicate.
	Side     string `json:"side"`
	Category string `json:"category"` // one of diffCategoryList
	ID       string `json:"id"`
	Count    int    `json:"count"`
}

// DiffResult is the full diff between two models.
type DiffResult struct {
	SchemaVersion       string              `json:"schemaVersion"`
	BeforeID            string              `json:"beforeId"`
	AfterID             string              `json:"afterId"`
	Added               []DiffEntry         `json:"added"`
	Removed             []DiffEntry         `json:"removed"`
	Changed             []DiffEntry         `json:"changed"`
	AmbiguousIdentities []AmbiguousIdentity `json:"ambiguousIdentities,omitempty"`
	// InputProblems names each side whose model does not pass Validate, so the
	// comparison is a comparison of documents that are already structurally
	// invalid. Before this field, such a pair still produced ok:true and a
	// changed entry, and a consumer that read only `changed` took it as a change
	// between two sound models (#6369).
	InputProblems   []DiffInputProblem `json:"inputProblems,omitempty"`
	AuthorityLimits []string           `json:"authorityLimits,omitempty"`
}

// DiffInputProblem names one side of a comparison that does not pass Validate,
// together with the codes that failed. It states the fact; it does not stop the
// comparison, because a reader may need to see what a broken document would
// change.
type DiffInputProblem struct {
	Side  string   `json:"side"` // before | after
	Model string   `json:"modelId"`
	Codes []string `json:"codes"`
}

// DiffModels computes a deterministic diff between two models.
func DiffModels(before, after ThreeElementModel) DiffResult {
	res := DiffResult{
		SchemaVersion: "tei.three-element.diff/v0",
		BeforeID:      before.ModelID,
		AfterID:       after.ModelID,
		AuthorityLimits: []string{
			"diff-is-read-only-comparison",
			"identical-fingerprints-are-not-guaranteed-by-empty-diff",
			"input-problems-are-named-not-repaired",
		},
	}

	res.InputProblems = append(res.InputProblems, diffInputProblems(before, "before")...)
	res.InputProblems = append(res.InputProblems, diffInputProblems(after, "after")...)

	beforeData := byID(before.DataElements)
	afterData := byID(after.DataElements)
	beforeFn := byID(before.FunctionElements)
	afterFn := byID(after.FunctionElements)
	beforeBus := byID(before.BusinessElements)
	afterBus := byID(after.BusinessElements)
	beforeCrossRef := byID(before.CrossReferences)
	afterCrossRef := byID(after.CrossReferences)
	beforeCRUD := byID(before.CRUDDefinitions)
	afterCRUD := byID(after.CRUDDefinitions)

	res.AmbiguousIdentities = append(ambiguousIdentities("before", DiffCategoryData, before.DataElements),
		ambiguousIdentities("before", DiffCategoryFunction, before.FunctionElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("before", DiffCategoryBusiness, before.BusinessElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("before", DiffCategoryCrossReference, before.CrossReferences)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("before", DiffCategoryCRUD, before.CRUDDefinitions)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", DiffCategoryData, after.DataElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", DiffCategoryFunction, after.FunctionElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", DiffCategoryBusiness, after.BusinessElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", DiffCategoryCrossReference, after.CrossReferences)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", DiffCategoryCRUD, after.CRUDDefinitions)...)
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

	allData := stringKeys(beforeData, afterData)
	allFn := stringKeys(beforeFn, afterFn)
	allBus := stringKeys(beforeBus, afterBus)
	allCrossRef := stringKeys(beforeCrossRef, afterCrossRef)
	allCRUD := stringKeys(beforeCRUD, afterCRUD)

	for _, id := range sortedKeys(allData) {
		b, a := beforeData[id], afterData[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: DiffKindAdded, Category: DiffCategoryData, ID: a.ID, Name: a.Name, Detail: "data element"})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: DiffKindRemoved, Category: DiffCategoryData, ID: b.ID, Name: b.Name, Detail: "data element"})
		case !equalData(b, a):
			before, after := dataChangeSummary(b, a)
			res.Changed = append(res.Changed, DiffEntry{Kind: DiffKindChanged, Category: DiffCategoryData, ID: b.ID, Name: b.Name, Before: before, After: after})
		}
	}

	for _, id := range sortedKeys(allFn) {
		b, a := beforeFn[id], afterFn[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: DiffKindAdded, Category: DiffCategoryFunction, ID: a.ID, Name: a.Name, Detail: "function element"})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: DiffKindRemoved, Category: DiffCategoryFunction, ID: b.ID, Name: b.Name, Detail: "function element"})
		case !equalFunction(b, a):
			before, after := functionChangeSummary(b, a)
			res.Changed = append(res.Changed, DiffEntry{Kind: DiffKindChanged, Category: DiffCategoryFunction, ID: b.ID, Name: b.Name, Before: before, After: after})
		}
	}

	for _, id := range sortedKeys(allBus) {
		b, a := beforeBus[id], afterBus[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: DiffKindAdded, Category: DiffCategoryBusiness, ID: a.ID, Name: a.Name, Detail: "business element"})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: DiffKindRemoved, Category: DiffCategoryBusiness, ID: b.ID, Name: b.Name, Detail: "business element"})
		case !equalBusiness(b, a):
			before, after := businessChangeSummary(b, a)
			res.Changed = append(res.Changed, DiffEntry{Kind: DiffKindChanged, Category: DiffCategoryBusiness, ID: b.ID, Name: b.Name, Before: before, After: after})
		}
	}

	for _, id := range sortedKeys(allCrossRef) {
		b, a := beforeCrossRef[id], afterCrossRef[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: DiffKindAdded, Category: DiffCategoryCrossReference, ID: a.ID, Detail: fmt.Sprintf("%s:%s->%s:%s", a.FromKind, a.FromID, a.ToKind, a.ToID)})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: DiffKindRemoved, Category: DiffCategoryCrossReference, ID: b.ID, Detail: fmt.Sprintf("%s:%s->%s:%s", b.FromKind, b.FromID, b.ToKind, b.ToID)})
		case !equalCrossRef(b, a):
			res.Changed = append(res.Changed, DiffEntry{Kind: DiffKindChanged, Category: DiffCategoryCrossReference, ID: b.ID, Before: fmt.Sprintf("%s:%s->%s:%s", b.FromKind, b.FromID, b.ToKind, b.ToID), After: fmt.Sprintf("%s:%s->%s:%s", a.FromKind, a.FromID, a.ToKind, a.ToID)})
		}
	}

	for _, id := range sortedKeys(allCRUD) {
		b, a := beforeCRUD[id], afterCRUD[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: DiffKindAdded, Category: DiffCategoryCRUD, ID: a.ID, Detail: fmt.Sprintf("function %s -> data %s", a.FunctionID, a.DataID)})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: DiffKindRemoved, Category: DiffCategoryCRUD, ID: b.ID, Detail: fmt.Sprintf("function %s -> data %s", b.FunctionID, b.DataID)})
		case !equalCRUD(b, a):
			res.Changed = append(res.Changed, DiffEntry{Kind: DiffKindChanged, Category: DiffCategoryCRUD, ID: b.ID, Before: crudSummary(b), After: crudSummary(a)})
		}
	}

	// The model's own header declarations are compared too. Before this, a
	// renamed model, a changed description, or a different effect produced an
	// empty diff: the report said "nothing changed" about a document whose header
	// had changed (#6295). Element-level changes were compared, the header was
	// not.
	//
	// The set is exactly the header fields ModelFingerprint treats as content.
	// That function clears ModelFingerprint, Diagnostics and AuthorityLimits
	// because they describe observation and authority rather than the document, so
	// those stay out of this comparison too: a diff that reported a model-level
	// AuthorityLimits change would claim content changed while the fingerprint
	// stayed the same. SchemaVersion and ModelID are also left out: DecodeModel
	// admits one version only, and ModelID is the diff's own beforeId/afterId.
	for _, change := range modelLevelChanges(before, after) {
		res.Changed = append(res.Changed, DiffEntry{
			Kind:     DiffKindChanged,
			Category: DiffCategoryModel,
			ID:       change.field,
			Name:     change.field,
			Detail:   change.detail,
			Before:   change.before,
			After:    change.after,
		})
	}

	sort.Slice(res.Added, func(i, j int) bool { return entryLess(res.Added[i], res.Added[j]) })
	sort.Slice(res.Removed, func(i, j int) bool { return entryLess(res.Removed[i], res.Removed[j]) })
	sort.Slice(res.Changed, func(i, j int) bool { return entryLess(res.Changed[i], res.Changed[j]) })

	return res
}

// modelLevelChange is one header field that differs between two models.
type modelLevelChange struct {
	field  string
	before string
	after  string
	detail string
}

// modelLevelChanges lists the model's own declarations that differ. SchemaVersion
// is not compared: DecodeModel only admits one version, so two admitted models
// always agree on it. ModelID is the identity the diff already reports as
// beforeId/afterId, so a renamed identity would be two different models rather
// than a change. Effect and Name and Description are declarations the document
// states, and AuthorityLimits is the model's own stated limit set (the per-element
// limit sets are compared with their elements).
func modelLevelChanges(before, after ThreeElementModel) []modelLevelChange {
	var changes []modelLevelChange
	if before.Name != after.Name {
		changes = append(changes, modelLevelChange{field: "name", before: before.Name, after: after.Name, detail: "name=" + before.Name + " -> " + after.Name})
	}
	if before.Description != after.Description {
		changes = append(changes, modelLevelChange{field: "description", before: before.Description, after: after.Description, detail: "description changed"})
	}
	if before.Effect != after.Effect {
		changes = append(changes, modelLevelChange{field: "effect", before: before.Effect, after: after.Effect, detail: "effect=" + before.Effect + " -> " + after.Effect})
	}
	return changes
}

func byID[T any](items []T) map[string]T {
	out := map[string]T{}
	for _, item := range items {
		id := idOf(item)
		if id != "" {
			out[id] = item
		}
	}
	return out
}

// ambiguousIdentities names every id a side declares more than once, so the
// reduction byID performs is reported instead of hidden.
func ambiguousIdentities[T any](side, category string, items []T) []AmbiguousIdentity {
	counts := map[string]int{}
	for _, item := range items {
		if id := idOf(item); id != "" {
			counts[id]++
		}
	}
	var out []AmbiguousIdentity
	for id, count := range counts {
		if count > 1 {
			out = append(out, AmbiguousIdentity{Side: side, Category: category, ID: id, Count: count})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func idOf(item any) string {
	switch v := item.(type) {
	case DataElement:
		return v.ID
	case FunctionElement:
		return v.ID
	case BusinessElement:
		return v.ID
	case CrossReference:
		return v.ID
	case CRUDDefinition:
		return v.ID
	}
	return ""
}

func stringKeys[T any](a, b map[string]T) map[string]struct{} {
	out := map[string]struct{}{}
	for k := range a {
		out[k] = struct{}{}
	}
	for k := range b {
		out[k] = struct{}{}
	}
	return out
}

func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func equalData(a, b DataElement) bool {
	// Compare every declared field. The JSON tags already define the equivalence
	// of omitted and empty optional slices. AuthorityLimits is a declaration
	// for diff/merge (#8277); the structural ModelFingerprint remains separate.
	return equalJSON(a, b)
}

// dataChangeSummary names the parts of two data elements that differ, rather
// than encoding the whole element. summarize() truncates at 120 bytes, which
// sits before the relations of a realistic element, so a relation-only edit
// produced identical Before/After text even after the change was detected
// (#6173).
func dataChangeSummary(before, after DataElement) (string, string) {
	switch {
	case before.Name != after.Name:
		return "name=" + before.Name, "name=" + after.Name
	case before.Description != after.Description:
		return "description=" + before.Description, "description=" + after.Description
	case !slices.Equal(before.CompositeKey, after.CompositeKey):
		return "compositeKey=" + summarize(before.CompositeKey), "compositeKey=" + summarize(after.CompositeKey)
	case !(len(before.Attributes) == 0 && len(after.Attributes) == 0) && !equalJSON(before.Attributes, after.Attributes):
		return "attributes=" + summarize(before.Attributes), "attributes=" + summarize(after.Attributes)
	case !(len(before.Relations) == 0 && len(after.Relations) == 0) && !equalJSON(before.Relations, after.Relations):
		return "relations=" + summarize(before.Relations), "relations=" + summarize(after.Relations)
	case before.Table != after.Table:
		return "table=" + before.Table, "table=" + after.Table
	case !(len(before.UniqueConstraints) == 0 && len(after.UniqueConstraints) == 0) && !equalJSON(before.UniqueConstraints, after.UniqueConstraints):
		return "uniqueConstraints=" + summarize(before.UniqueConstraints), "uniqueConstraints=" + summarize(after.UniqueConstraints)
	case !(len(before.ForeignKeys) == 0 && len(after.ForeignKeys) == 0) && !equalJSON(before.ForeignKeys, after.ForeignKeys):
		return "foreignKeys=" + summarize(before.ForeignKeys), "foreignKeys=" + summarize(after.ForeignKeys)
	default:
		return "authorityLimits=" + summarize(before.AuthorityLimits), "authorityLimits=" + summarize(after.AuthorityLimits)
	}
}

// equalJSON reports whether two values encode to the same JSON. It is used to
// compare structure content field-by-field without a hand-written field list
// that could drift from the struct.
func equalJSON(a, b any) bool {
	left, leftErr := json.Marshal(a)
	right, rightErr := json.Marshal(b)
	if leftErr != nil || rightErr != nil {
		// An unencodable value cannot be shown equal; the models this package
		// holds are plain data, so this is unreachable in practice.
		return false
	}
	return bytes.Equal(left, right)
}

func equalFunction(a, b FunctionElement) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Description != b.Description || a.Type != b.Type || len(a.Invokes) != len(b.Invokes) || len(a.Operations) != len(b.Operations) {
		return false
	}
	for i := range a.Invokes {
		if a.Invokes[i] != b.Invokes[i] {
			return false
		}
	}
	// The operations carry the CRUD intent for each Data target, so their
	// contents are a declaration, not just a count. Comparing only the count
	// left a change from R to D invisible (#6173).
	if !equalJSON(a.Operations, b.Operations) {
		return false
	}
	return equalJSON(a.AuthorityLimits, b.AuthorityLimits)
}

func equalBusiness(a, b BusinessElement) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Description != b.Description || a.Role != b.Role || len(a.Activities) != len(b.Activities) {
		return false
	}
	// An activity names the functions it uses and whether it is manual; those
	// are declarations, so a content change is a change (#6173).
	if !equalJSON(a.Activities, b.Activities) {
		return false
	}
	return equalJSON(a.AuthorityLimits, b.AuthorityLimits)
}

func equalCrossRef(a, b CrossReference) bool {
	// Role is part of the reference's declaration, so it is compared like the
	// endpoints and the kind (#6173).
	return a.Kind == b.Kind && a.FromID == b.FromID && a.FromKind == b.FromKind && a.ToID == b.ToID && a.ToKind == b.ToKind && a.Directed == b.Directed && a.Role == b.Role
}

func equalCRUD(a, b CRUDDefinition) bool {
	return a.FunctionID == b.FunctionID && a.DataID == b.DataID && a.Create == b.Create && a.Read == b.Read && a.Update == b.Update && a.Delete == b.Delete && a.Source == b.Source
}

func summarize(v any) string {
	b, _ := json.Marshal(v)
	if len(b) > 120 {
		b = append(b[:120], []byte("...")...)
	}
	return string(b)
}

// functionChangeSummary names the parts of two Function elements that differ,
// then summarizes only those parts. The same reasoning as dataChangeSummary
// applies: summarize truncates at 120 bytes, so encoding the whole element put
// the operations outside the cut and an operation change produced identical
// Before/After text (#6173).
func functionChangeSummary(before, after FunctionElement) (string, string) {
	switch {
	case before.Name != after.Name:
		return "name=" + before.Name, "name=" + after.Name
	case before.Type != after.Type:
		return "type=" + before.Type, "type=" + after.Type
	case before.Description != after.Description:
		return "description=" + before.Description, "description=" + after.Description
	case !equalJSON(before.Operations, after.Operations):
		return "operations=" + summarize(before.Operations), "operations=" + summarize(after.Operations)
	case !equalJSON(before.Invokes, after.Invokes):
		return "invokes=" + summarize(before.Invokes), "invokes=" + summarize(after.Invokes)
	default:
		return "authorityLimits=" + summarize(before.AuthorityLimits), "authorityLimits=" + summarize(after.AuthorityLimits)
	}
}

// businessChangeSummary names the parts of two Business elements that differ.
func businessChangeSummary(before, after BusinessElement) (string, string) {
	switch {
	case before.Name != after.Name:
		return "name=" + before.Name, "name=" + after.Name
	case before.Role != after.Role:
		return "role=" + before.Role, "role=" + after.Role
	case before.Description != after.Description:
		return "description=" + before.Description, "description=" + after.Description
	case !equalJSON(before.Activities, after.Activities):
		return "activities=" + summarize(before.Activities), "activities=" + summarize(after.Activities)
	default:
		return "authorityLimits=" + summarize(before.AuthorityLimits), "authorityLimits=" + summarize(after.AuthorityLimits)
	}
}

func crudSummary(c CRUDDefinition) string {
	var ops []string
	if c.Create {
		ops = append(ops, "C")
	}
	if c.Read {
		ops = append(ops, "R")
	}
	if c.Update {
		ops = append(ops, "U")
	}
	if c.Delete {
		ops = append(ops, "D")
	}
	return fmt.Sprintf("function=%s data=%s ops=%s source=%s", c.FunctionID, c.DataID, ops, c.Source)
}

func entryLess(a, b DiffEntry) bool {
	if a.Category != b.Category {
		return a.Category < b.Category
	}
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	return a.Detail < b.Detail
}

// ModelChangeImpact describes the impact of changing an element.
//
// Impact is the closed vocabulary impactKindList (published as ImpactKinds()).
// Direction says which side of the reference the reported element is on:
//
//   - "referenced-by": the reported element declares a reference whose target is
//     the subject. Editing the subject can invalidate that reference.
//   - "references": the subject declares a reference whose target is the reported
//     element. Editing the subject can change what it points at.
//
// Both are reported, because "which element do I have to look at" differs between
// them, and a single undirected list let a reader take a reference as an edit
// obligation in the wrong direction (#6113 §35.3).
type ModelChangeImpact struct {
	SubjectID   string `json:"subjectId"`
	SubjectKind string `json:"subjectKind"`
	Impact      string `json:"impact"` // one of impactKindList
	Direction   string `json:"direction"`
	Detail      string `json:"detail,omitempty"`
}

// The closed vocabulary of how one element references another. Each value names
// the declaration that carries the edge, so a reader can find it in the model.
const (
	ImpactKindRelation       = "relation"        // DataElement.Relations
	ImpactKindCrossReference = "cross-reference" // CrossReferences
	ImpactKindCRUD           = "crud-definition" // CRUDDefinitions
	ImpactKindOperation      = "operation"       // FunctionElement.Operations
	ImpactKindInvoke         = "invoke"          // FunctionElement.Invokes
	ImpactKindActivity       = "activity"        // BusinessElement.Activities
)

// Direction values. See ModelChangeImpact.
const (
	ImpactDirectionReferencedBy = "referenced-by"
	ImpactDirectionReferences   = "references"
)

// operationsWords spells the CRUD letters as the words a reader uses. An empty
// definition says "no operation", which is different from an absent one: a
// definition present with no bits claims no access at all.
func operationsWords(letters string) string {
	if letters == "" {
		return "no operation"
	}
	names := map[string]string{"C": "create", "R": "read", "U": "update", "D": "delete"}
	var words []string
	for _, letter := range letters {
		if name, ok := names[string(letter)]; ok {
			words = append(words, name)
		}
	}
	if len(words) == 0 {
		return "no operation"
	}
	return strings.Join(words, ",")
}

var impactKindList = []string{
	ImpactKindRelation, ImpactKindCrossReference, ImpactKindCRUD,
	ImpactKindOperation, ImpactKindInvoke, ImpactKindActivity,
}

// AnalyzeImpact returns the elements the subject references and the elements that
// reference it.
//
// The walk covers every declared reference kind this package can see — the same
// kinds UnusedData counts (#6113) — so one model does not answer "unused" here and
// "no dependency" there. It does not walk transitively, does not read Source
// positions, and does not consult a runtime Consumer; AnalyzeChangeImpact states
// those limits as data.
func AnalyzeImpact(model ThreeElementModel, subjectID, subjectKind string) []ModelChangeImpact {
	var impacts []ModelChangeImpact
	_, fnByID, _ := model.Index()

	// add records one edge. fromKind/fromID reference toKind/toID; one of the two
	// is the subject.
	add := func(kind string, fromKind, fromID, toKind, toID, detail string) {
		switch {
		case toKind == subjectKind && toID == subjectID:
			impacts = append(impacts, ModelChangeImpact{
				SubjectID: fromID, SubjectKind: fromKind, Impact: kind,
				Direction: ImpactDirectionReferencedBy, Detail: detail,
			})
		case fromKind == subjectKind && fromID == subjectID:
			impacts = append(impacts, ModelChangeImpact{
				SubjectID: toID, SubjectKind: toKind, Impact: kind,
				Direction: ImpactDirectionReferences, Detail: detail,
			})
		}
	}

	// DataElement.Relations: the declaring element references the target.
	for _, data := range model.DataElements {
		for _, relation := range data.Relations {
			add(ImpactKindRelation, "data", data.ID, "data", relation.TargetID,
				fmt.Sprintf("data %s declares relation %s to %s", data.ID, relation.ID, relation.TargetID))
		}
	}
	// Declared cross references, whatever their two kinds are. Reading only the
	// function/data pairs hid a business-to-business reference (#6113).
	for _, ref := range model.CrossReferences {
		add(ImpactKindCrossReference, ref.FromKind, ref.FromID, ref.ToKind, ref.ToID,
			fmt.Sprintf("cross-reference %s goes %s:%s -> %s:%s", ref.ID, ref.FromKind, ref.FromID, ref.ToKind, ref.ToID))
	}
	// An explicit CRUD definition is a Function->Data reference.
	//
	// The detail names the effective operations because the question a change
	// starts from is "who writes this" against "who reads it"; a CRUD edge that
	// only said "links" left a newcomer to infer the operations from another
	// edge. When the definition overrides the Function's own operations, the
	// derived intent is named too, so the reader knows which one the model
	// treats as effective (GenerateCRUDTable made the same choice).
	derivedOps := derivedOperationsByPair(model)
	for _, crud := range model.CRUDDefinitions {
		// A CRUD definition whose Function does not resolve still names a Data
		// element, but it does not establish that any Function uses it. Validate
		// reports the dangling reference separately.
		effective := operationsForCRUD(crud)
		detail := fmt.Sprintf("CRUD definition %s links function %s to data %s (%s)",
			crud.ID, crud.FunctionID, crud.DataID, operationsWords(effective))
		if derived := derivedOps[[2]string{crud.FunctionID, crud.DataID}]; derived != "" && derived != effective {
			detail += fmt.Sprintf("; the declared operations replace the function's own %s", operationsWords(derived))
		}
		add(ImpactKindCRUD, "function", crud.FunctionID, "data", crud.DataID, detail)
	}
	// A Function's declared operation is the same Function->Data reference by
	// another route; GenerateCRUDTable derives a row from it.
	for _, function := range model.FunctionElements {
		for _, operation := range function.Operations {
			add(ImpactKindOperation, "function", function.ID, "data", operation.DataID,
				fmt.Sprintf("function %s declares operation %s on data %s", function.ID, operationsWords(strings.ToUpper(operation.Operations)), operation.DataID))
		}
		for _, invoked := range function.Invokes {
			// An invoke edge is Function->Function. Only a declared callee is
			// reported: an unresolvable ID is a dangling reference, which Validate
			// names, not an impact on an element the model does not have.
			if _, ok := fnByID[invoked]; !ok {
				continue
			}
			add(ImpactKindInvoke, "function", function.ID, "function", invoked,
				fmt.Sprintf("function %s invokes %s", function.ID, invoked))
		}
	}
	// A business activity references each Function it names. The subject here is
	// the activity's owning element, so the edge is Business->Function.
	for _, business := range model.BusinessElements {
		for _, activity := range business.Activities {
			for _, functionID := range activity.FunctionIDs {
				if _, ok := fnByID[functionID]; !ok {
					continue
				}
				add(ImpactKindActivity, "business", business.ID, "function", functionID,
					fmt.Sprintf("activity %s of business %s uses function %s", activity.ID, business.ID, functionID))
			}
		}
	}

	sort.Slice(impacts, func(i, j int) bool {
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
	return impacts
}

// diffInputProblems returns one entry when the model does not pass Validate, with
// the failing codes. A model that passes yields nothing.
func diffInputProblems(model ThreeElementModel, side string) []DiffInputProblem {
	report := ValidateModel(model)
	if report.OK {
		return nil
	}
	codes := make([]string, 0, len(report.Diagnostics))
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Severity != SeverityError {
			continue
		}
		codes = append(codes, diagnostic.Code)
	}
	sort.Strings(codes)
	return []DiffInputProblem{{
		Side:  side,
		Model: model.ModelID,
		Codes: codes,
	}}
}
