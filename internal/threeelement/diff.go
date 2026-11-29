package threeelement

import (
	"fmt"
	"sort"
	"strings"
)

// DiffEntry is one change between two models.
type DiffEntry struct {
	Kind     string `json:"kind"`     // added | removed | changed
	Category string `json:"category"` // data | function | business | cross-reference | crud
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after,omitempty"`
}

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
	Category string `json:"category"` // data | function | business | cross-reference | crud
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
	AuthorityLimits     []string            `json:"authorityLimits,omitempty"`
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
		},
	}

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

	res.AmbiguousIdentities = append(ambiguousIdentities("before", "data", before.DataElements),
		ambiguousIdentities("before", "function", before.FunctionElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("before", "business", before.BusinessElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("before", "cross-reference", before.CrossReferences)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("before", "crud", before.CRUDDefinitions)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", "data", after.DataElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", "function", after.FunctionElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", "business", after.BusinessElements)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", "cross-reference", after.CrossReferences)...)
	res.AmbiguousIdentities = append(res.AmbiguousIdentities,
		ambiguousIdentities("after", "crud", after.CRUDDefinitions)...)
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
			res.Added = append(res.Added, DiffEntry{Kind: "added", Category: "data", ID: a.ID, Name: a.Name, Detail: "data element"})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: "removed", Category: "data", ID: b.ID, Name: b.Name, Detail: "data element"})
		case !equalData(b, a):
			// The fields that differ are named, and Before/After carry them.
			// A truncated JSON blob used to be the only evidence, and a change
			// late in the blob fell outside the cut, so the reader saw two
			// identical-looking prefixes for a real difference (#6173).
			detail := dataChangeDetail(b, a)
			res.Changed = append(res.Changed, DiffEntry{Kind: "changed", Category: "data", ID: b.ID, Name: b.Name, Detail: detail})
		}
	}

	for _, id := range sortedKeys(allFn) {
		b, a := beforeFn[id], afterFn[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: "added", Category: "function", ID: a.ID, Name: a.Name, Detail: "function element"})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: "removed", Category: "function", ID: b.ID, Name: b.Name, Detail: "function element"})
		case !equalFunction(b, a):
			detail := functionChangeDetail(b, a)
			res.Changed = append(res.Changed, DiffEntry{Kind: "changed", Category: "function", ID: b.ID, Name: b.Name, Detail: detail})
		}
	}

	for _, id := range sortedKeys(allBus) {
		b, a := beforeBus[id], afterBus[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: "added", Category: "business", ID: a.ID, Name: a.Name, Detail: "business element"})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: "removed", Category: "business", ID: b.ID, Name: b.Name, Detail: "business element"})
		case !equalBusiness(b, a):
			detail := businessChangeDetail(b, a)
			res.Changed = append(res.Changed, DiffEntry{Kind: "changed", Category: "business", ID: b.ID, Name: b.Name, Detail: detail})
		}
	}

	for _, id := range sortedKeys(allCrossRef) {
		b, a := beforeCrossRef[id], afterCrossRef[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: "added", Category: "cross-reference", ID: a.ID, Detail: fmt.Sprintf("%s:%s->%s:%s", a.FromKind, a.FromID, a.ToKind, a.ToID)})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: "removed", Category: "cross-reference", ID: b.ID, Detail: fmt.Sprintf("%s:%s->%s:%s", b.FromKind, b.FromID, b.ToKind, b.ToID)})
		case !equalCrossRef(b, a):
			res.Changed = append(res.Changed, DiffEntry{Kind: "changed", Category: "cross-reference", ID: b.ID, Before: fmt.Sprintf("%s:%s->%s:%s", b.FromKind, b.FromID, b.ToKind, b.ToID), After: fmt.Sprintf("%s:%s->%s:%s", a.FromKind, a.FromID, a.ToKind, a.ToID)})
		}
	}

	for _, id := range sortedKeys(allCRUD) {
		b, a := beforeCRUD[id], afterCRUD[id]
		switch {
		case b.ID == "" && a.ID != "":
			res.Added = append(res.Added, DiffEntry{Kind: "added", Category: "crud", ID: a.ID, Detail: fmt.Sprintf("function %s -> data %s", a.FunctionID, a.DataID)})
		case b.ID != "" && a.ID == "":
			res.Removed = append(res.Removed, DiffEntry{Kind: "removed", Category: "crud", ID: b.ID, Detail: fmt.Sprintf("function %s -> data %s", b.FunctionID, b.DataID)})
		case !equalCRUD(b, a):
			res.Changed = append(res.Changed, DiffEntry{Kind: "changed", Category: "crud", ID: b.ID, Before: crudSummary(b), After: crudSummary(a)})
		}
	}

	sort.Slice(res.Added, func(i, j int) bool { return entryLess(res.Added[i], res.Added[j]) })
	sort.Slice(res.Removed, func(i, j int) bool { return entryLess(res.Removed[i], res.Removed[j]) })
	sort.Slice(res.Changed, func(i, j int) bool { return entryLess(res.Changed[i], res.Changed[j]) })

	return res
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

// equalData compares every field a Data element declares, including the
// contents of its attributes and relations.
//
// It used to compare only the attribute and relation counts and return true
// otherwise, with a comment claiming the JSON summary would surface content
// changes as `changed`. That claim was wrong: a Changed entry is built only
// when this function returns false, so summarize was never reached. An edit to
// an attribute's nullability, an attribute id, or a relation's kind produced an
// empty diff (#6173).
func equalData(a, b DataElement) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Description != b.Description ||
		len(a.CompositeKey) != len(b.CompositeKey) ||
		len(a.Attributes) != len(b.Attributes) || len(a.Relations) != len(b.Relations) ||
		len(a.AuthorityLimits) != len(b.AuthorityLimits) {
		return false
	}
	for i := range a.CompositeKey {
		if a.CompositeKey[i] != b.CompositeKey[i] {
			return false
		}
	}
	for i := range a.AuthorityLimits {
		if a.AuthorityLimits[i] != b.AuthorityLimits[i] {
			return false
		}
	}
	for i := range a.Attributes {
		if !equalAttribute(a.Attributes[i], b.Attributes[i]) {
			return false
		}
	}
	for i := range a.Relations {
		if !equalRelation(a.Relations[i], b.Relations[i]) {
			return false
		}
	}
	return true
}

// equalAttribute compares one attribute's declaration. The order inside a
// Data element is the declaration order, so two elements that declare the same
// attributes in a different order are different documents: the positional
// comparison above would otherwise hide the reordering.
func equalAttribute(a, b DataAttribute) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Type == b.Type &&
		a.Nullable == b.Nullable && a.Key == b.Key
}

// equalRelation compares one relation's declaration, including its kind: the
// kind decides how the relation is read, so a kind change is a change.
func equalRelation(a, b DataRelation) bool {
	return a.ID == b.ID && a.Name == b.Name && a.TargetID == b.TargetID &&
		a.Kind == b.Kind && a.Directed == b.Directed && a.Role == b.Role
}

// equalFunction compares every field a Function element declares, including
// the contents of its operations and invokes.
func equalFunction(a, b FunctionElement) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Description != b.Description || a.Type != b.Type ||
		len(a.Invokes) != len(b.Invokes) || len(a.Operations) != len(b.Operations) ||
		len(a.AuthorityLimits) != len(b.AuthorityLimits) {
		return false
	}
	for i := range a.Invokes {
		if a.Invokes[i] != b.Invokes[i] {
			return false
		}
	}
	for i := range a.AuthorityLimits {
		if a.AuthorityLimits[i] != b.AuthorityLimits[i] {
			return false
		}
	}
	for i := range a.Operations {
		if a.Operations[i] != b.Operations[i] {
			return false
		}
	}
	return true
}

// equalBusiness compares every field a Business element declares, including
// the contents of its activities.
func equalBusiness(a, b BusinessElement) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Description != b.Description || a.Role != b.Role ||
		len(a.Activities) != len(b.Activities) || len(a.AuthorityLimits) != len(b.AuthorityLimits) {
		return false
	}
	for i := range a.AuthorityLimits {
		if a.AuthorityLimits[i] != b.AuthorityLimits[i] {
			return false
		}
	}
	for i := range a.Activities {
		if !equalActivity(a.Activities[i], b.Activities[i]) {
			return false
		}
	}
	return true
}

// equalActivity compares one activity's declaration, including the functions it
// names and whether it is declared manual. FunctionIDs is a slice, so the
// declaration order is compared as written rather than as a set: reordering it
// is a different document, and comparing as a set would hide that.
func equalActivity(a, b BusinessActivity) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Description != b.Description || a.Manual != b.Manual ||
		len(a.FunctionIDs) != len(b.FunctionIDs) {
		return false
	}
	for i := range a.FunctionIDs {
		if a.FunctionIDs[i] != b.FunctionIDs[i] {
			return false
		}
	}
	return true
}

func equalCrossRef(a, b CrossReference) bool {
	return a.Kind == b.Kind && a.FromID == b.FromID && a.FromKind == b.FromKind &&
		a.ToID == b.ToID && a.ToKind == b.ToKind && a.Directed == b.Directed && a.Role == b.Role
}

func equalCRUD(a, b CRUDDefinition) bool {
	return a.FunctionID == b.FunctionID && a.DataID == b.DataID && a.Create == b.Create &&
		a.Read == b.Read && a.Update == b.Update && a.Delete == b.Delete && a.Source == b.Source
}

// dataChangeDetail names the fields of one Data element that differ, in a
// stable order. The value is a short sentence rather than a JSON blob because a
// truncated blob hides the difference it was meant to show (#6173).
func dataChangeDetail(b, a DataElement) string {
	var parts []string
	if b.Name != a.Name {
		parts = append(parts, fmt.Sprintf("name %q -> %q", b.Name, a.Name))
	}
	if b.Description != a.Description {
		parts = append(parts, "description")
	}
	if !equalStringSlice(b.CompositeKey, a.CompositeKey) {
		parts = append(parts, fmt.Sprintf("compositeKey %v -> %v", b.CompositeKey, a.CompositeKey))
	}
	if len(b.Attributes) != len(a.Attributes) {
		parts = append(parts, fmt.Sprintf("attributes %d -> %d", len(b.Attributes), len(a.Attributes)))
	} else {
		for i := range b.Attributes {
			if !equalAttribute(b.Attributes[i], a.Attributes[i]) {
				parts = append(parts, fmt.Sprintf("attributes[%d] %s", i, attributeChange(b.Attributes[i], a.Attributes[i])))
			}
		}
	}
	if len(b.Relations) != len(a.Relations) {
		parts = append(parts, fmt.Sprintf("relations %d -> %d", len(b.Relations), len(a.Relations)))
	} else {
		for i := range b.Relations {
			if !equalRelation(b.Relations[i], a.Relations[i]) {
				parts = append(parts, fmt.Sprintf("relations[%d] %s", i, relationChange(b.Relations[i], a.Relations[i])))
			}
		}
	}
	if !equalStringSlice(b.AuthorityLimits, a.AuthorityLimits) {
		parts = append(parts, "authorityLimits")
	}
	if len(parts) == 0 {
		return "data element"
	}
	return strings.Join(parts, "; ")
}

// attributeChange names the fields of one attribute that differ.
func attributeChange(b, a DataAttribute) string {
	var parts []string
	if b.ID != a.ID {
		parts = append(parts, fmt.Sprintf("id %q -> %q", b.ID, a.ID))
	}
	if b.Name != a.Name {
		parts = append(parts, fmt.Sprintf("name %q -> %q", b.Name, a.Name))
	}
	if b.Type != a.Type {
		parts = append(parts, fmt.Sprintf("type %q -> %q", b.Type, a.Type))
	}
	if b.Nullable != a.Nullable {
		parts = append(parts, fmt.Sprintf("nullable %t -> %t", b.Nullable, a.Nullable))
	}
	if b.Key != a.Key {
		parts = append(parts, fmt.Sprintf("key %t -> %t", b.Key, a.Key))
	}
	return strings.Join(parts, ", ")
}

// relationChange names the fields of one relation that differ. The kind is one
// of them: it decides how the relation is read (section 33.6 SDM-01).
func relationChange(b, a DataRelation) string {
	var parts []string
	if b.ID != a.ID {
		parts = append(parts, fmt.Sprintf("id %q -> %q", b.ID, a.ID))
	}
	if b.Name != a.Name {
		parts = append(parts, fmt.Sprintf("name %q -> %q", b.Name, a.Name))
	}
	if b.TargetID != a.TargetID {
		parts = append(parts, fmt.Sprintf("targetId %q -> %q", b.TargetID, a.TargetID))
	}
	if b.Kind != a.Kind {
		parts = append(parts, fmt.Sprintf("kind %q -> %q", b.Kind, a.Kind))
	}
	if b.Directed != a.Directed {
		parts = append(parts, fmt.Sprintf("directed %t -> %t", b.Directed, a.Directed))
	}
	if b.Role != a.Role {
		parts = append(parts, fmt.Sprintf("role %q -> %q", b.Role, a.Role))
	}
	return strings.Join(parts, ", ")
}

// functionChangeDetail names the fields of one Function element that differ.
func functionChangeDetail(b, a FunctionElement) string {
	var parts []string
	if b.Name != a.Name {
		parts = append(parts, fmt.Sprintf("name %q -> %q", b.Name, a.Name))
	}
	if b.Description != a.Description {
		parts = append(parts, "description")
	}
	if b.Type != a.Type {
		parts = append(parts, fmt.Sprintf("type %q -> %q", b.Type, a.Type))
	}
	if len(b.Operations) != len(a.Operations) {
		parts = append(parts, fmt.Sprintf("operations %d -> %d", len(b.Operations), len(a.Operations)))
	} else {
		for i := range b.Operations {
			if b.Operations[i] != a.Operations[i] {
				parts = append(parts, fmt.Sprintf("operations[%d] %s -> %s", i, b.Operations[i].Operations, a.Operations[i].Operations))
			}
		}
	}
	if !equalStringSlice(b.Invokes, a.Invokes) {
		parts = append(parts, fmt.Sprintf("invokes %v -> %v", b.Invokes, a.Invokes))
	}
	if !equalStringSlice(b.AuthorityLimits, a.AuthorityLimits) {
		parts = append(parts, "authorityLimits")
	}
	if len(parts) == 0 {
		return "function element"
	}
	return strings.Join(parts, "; ")
}

// businessChangeDetail names the fields of one Business element that differ.
func businessChangeDetail(b, a BusinessElement) string {
	var parts []string
	if b.Name != a.Name {
		parts = append(parts, fmt.Sprintf("name %q -> %q", b.Name, a.Name))
	}
	if b.Description != a.Description {
		parts = append(parts, "description")
	}
	if b.Role != a.Role {
		parts = append(parts, fmt.Sprintf("role %q -> %q", b.Role, a.Role))
	}
	if len(b.Activities) != len(a.Activities) {
		parts = append(parts, fmt.Sprintf("activities %d -> %d", len(b.Activities), len(a.Activities)))
	} else {
		for i := range b.Activities {
			if !equalActivity(b.Activities[i], a.Activities[i]) {
				parts = append(parts, fmt.Sprintf("activities[%d] %s", i, activityChange(b.Activities[i], a.Activities[i])))
			}
		}
	}
	if !equalStringSlice(b.AuthorityLimits, a.AuthorityLimits) {
		parts = append(parts, "authorityLimits")
	}
	if len(parts) == 0 {
		return "business element"
	}
	return strings.Join(parts, "; ")
}

// activityChange names the fields of one activity that differ.
func activityChange(b, a BusinessActivity) string {
	var parts []string
	if b.Name != a.Name {
		parts = append(parts, fmt.Sprintf("name %q -> %q", b.Name, a.Name))
	}
	if b.Description != a.Description {
		parts = append(parts, "description")
	}
	if b.Manual != a.Manual {
		parts = append(parts, fmt.Sprintf("manual %t -> %t", b.Manual, a.Manual))
	}
	if !equalStringSlice(b.FunctionIDs, a.FunctionIDs) {
		parts = append(parts, fmt.Sprintf("functionIds %v -> %v", b.FunctionIDs, a.FunctionIDs))
	}
	return strings.Join(parts, ", ")
}

// equalStringSlice compares two string slices position by position. Declaration
// order is part of the document, so a reordering is a difference.
func equalStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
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
type ModelChangeImpact struct {
	SubjectID   string `json:"subjectId"`
	SubjectKind string `json:"subjectKind"`
	Impact      string `json:"impact"`
	Detail      string `json:"detail,omitempty"`
}

// AnalyzeImpact returns downstream elements affected by changing the subject.
func AnalyzeImpact(model ThreeElementModel, subjectID, subjectKind string) []ModelChangeImpact {
	var impacts []ModelChangeImpact
	switch subjectKind {
	case "function":
		for _, crud := range model.CRUDDefinitions {
			if crud.FunctionID == subjectID {
				impacts = append(impacts, ModelChangeImpact{
					SubjectID:   crud.DataID,
					SubjectKind: "data",
					Impact:      "crud-definition",
					Detail:      fmt.Sprintf("CRUD %s uses function %s", crud.ID, subjectID),
				})
			}
		}
		for _, ref := range model.CrossReferences {
			if ref.FromKind == "business" && ref.ToKind == "function" && ref.ToID == subjectID {
				impacts = append(impacts, ModelChangeImpact{
					SubjectID:   ref.FromID,
					SubjectKind: "business",
					Impact:      "cross-reference",
					Detail:      fmt.Sprintf("cross-reference %s depends on function %s", ref.ID, subjectID),
				})
			}
		}
		for _, fn := range model.FunctionElements {
			for _, inv := range fn.Invokes {
				if inv == subjectID {
					impacts = append(impacts, ModelChangeImpact{
						SubjectID:   fn.ID,
						SubjectKind: "function",
						Impact:      "invoke",
						Detail:      fmt.Sprintf("function %s invokes %s", fn.ID, subjectID),
					})
				}
			}
		}
	case "data":
		for _, crud := range model.CRUDDefinitions {
			if crud.DataID == subjectID {
				impacts = append(impacts, ModelChangeImpact{
					SubjectID:   crud.FunctionID,
					SubjectKind: "function",
					Impact:      "crud-definition",
					Detail:      fmt.Sprintf("CRUD %s uses data %s", crud.ID, subjectID),
				})
			}
		}
		for _, ref := range model.CrossReferences {
			if ref.FromKind == "function" && ref.ToKind == "data" && ref.ToID == subjectID {
				impacts = append(impacts, ModelChangeImpact{
					SubjectID:   ref.FromID,
					SubjectKind: "function",
					Impact:      "cross-reference",
					Detail:      fmt.Sprintf("cross-reference %s depends on data %s", ref.ID, subjectID),
				})
			}
		}
		for _, d := range model.DataElements {
			for _, rel := range d.Relations {
				if rel.TargetID == subjectID {
					impacts = append(impacts, ModelChangeImpact{
						SubjectID:   d.ID,
						SubjectKind: "data",
						Impact:      "relation",
						Detail:      fmt.Sprintf("data %s has relation %s to %s", d.ID, rel.ID, subjectID),
					})
				}
			}
		}
	case "business":
		for _, bus := range model.BusinessElements {
			if bus.ID != subjectID {
				continue
			}
			for _, act := range bus.Activities {
				for _, fid := range act.FunctionIDs {
					impacts = append(impacts, ModelChangeImpact{
						SubjectID:   fid,
						SubjectKind: "function",
						Impact:      "activity",
						Detail:      fmt.Sprintf("activity %s uses function %s", act.ID, fid),
					})
				}
			}
		}
		for _, ref := range model.CrossReferences {
			if ref.FromKind == "business" && ref.FromID == subjectID {
				impacts = append(impacts, ModelChangeImpact{
					SubjectID:   ref.ToID,
					SubjectKind: ref.ToKind,
					Impact:      "cross-reference",
					Detail:      fmt.Sprintf("cross-reference %s starts from business %s", ref.ID, subjectID),
				})
			}
		}
	}

	sort.Slice(impacts, func(i, j int) bool {
		if impacts[i].SubjectKind != impacts[j].SubjectKind {
			return impacts[i].SubjectKind < impacts[j].SubjectKind
		}
		return impacts[i].SubjectID < impacts[j].SubjectID
	})
	return impacts
}
