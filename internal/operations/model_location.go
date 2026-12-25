package operations

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// ModelLocation answers "where is this element in the whole model" for one
// exact subject: its path from the top, its children and siblings, and the
// declared references that enter and leave it (RQ-036, design §19.8 G1/G3).
//
// It is derived from the same World and Source Index as ModelCatalog and
// carries the same fingerprints, so a person reading a diagram and an AI
// reading this text can confirm they look at one model version (MAP-21). It is
// a navigation aid: it neither accepts meaning nor grants edit authority, and
// it does not yet derive event flow, lifecycle or implementation bindings; the
// NotDerived list says so instead of letting an empty list read as "none".
type ModelLocation struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// SnapshotFingerprint binds WorldFingerprint and SourceIndexFingerprint to
	// one value a caller can hand back through LocateOptions.ExpectedFingerprint.
	// It is the same composer inspect uses, so a location read and an inspect
	// read of one Workspace report one token rather than two that happen to
	// agree.
	SnapshotFingerprint    string                       `json:"snapshotFingerprint"`
	WorldFingerprint       string                       `json:"worldFingerprint"`
	SourceIndexFingerprint string                       `json:"sourceIndexFingerprint"`
	ModelRevision          string                       `json:"modelRevision"`
	Workspace              *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
	Validation             CatalogValidation            `json:"validation"`
	Subject                ModelCatalogEntry            `json:"subject"`
	Path                   []ModelCatalogEntry          `json:"path"`
	Children               ModelLocationSlice           `json:"children"`
	Siblings               ModelLocationSlice           `json:"siblings"`
	Outgoing               []ModelLocationLink          `json:"outgoing"`
	Incoming               []ModelLocationLink          `json:"incoming"`
	Limit                  int                          `json:"limit"`
	// Attention counts the problems on this element and everything under it.
	// It is set by LocateWorkspace, which has the diagnostics; LocateInCatalog
	// alone leaves it nil rather than reporting zero problems it did not count.
	Attention       *ModelAttention       `json:"attention,omitempty"`
	Coverage        ModelLocationCoverage `json:"coverage"`
	AuthorityLimits []string              `json:"authorityLimits"`
}

// ModelLocationSlice is a bounded list. Total is the full count, Entries holds
// at most Limit items in catalog order, and Omitted is Total-len(Entries), so
// a truncated answer is never read as the whole set. KindCounts gives the
// shape of the full set even when Entries is cut.
type ModelLocationSlice struct {
	Total      int                 `json:"total"`
	Omitted    int                 `json:"omitted"`
	KindCounts []ModelKindCount    `json:"kindCounts"`
	Entries    []ModelCatalogEntry `json:"entries"`
}

type ModelKindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// ModelLocationLink is one declared reference between two subjects. Role names
// what the reference means, because a relation target, an attribute type and a
// pattern's data are different relations even when they look like one line in
// a diagram. An unresolved link is reported, not dropped. For a named rule
// input, resolution also requires an unambiguous operator signature binding.
type ModelLocationLink struct {
	Role     string              `json:"role"`
	From     sourceindex.Subject `json:"from"`
	To       sourceindex.Subject `json:"to"`
	Resolved bool                `json:"resolved"`
	// InputName identifies the explicit operator input, not the rule subject.
	InputName string `json:"inputName,omitempty"`
}

// ModelLocationCoverage states which relation families this answer derives
// and which it does not. A caller must not read an empty Incoming list as "no
// function uses this" for a family listed in NotDerived.
type ModelLocationCoverage struct {
	Derived    []string `json:"derived"`
	NotDerived []string `json:"notDerived"`
}

const (
	LocationCodeSubjectNotFound  = "SUBJECT_NOT_FOUND"
	LocationCodeSubjectAmbiguous = "SUBJECT_AMBIGUOUS"
	LocationCodeInvalidLimit     = "INVALID_LIMIT"

	// LocationDefaultLimit bounds each list so the answer stays readable for a
	// person and fits an AI's context; LocationMaxLimit stops a caller from
	// asking for an unbounded dump through this command.
	LocationDefaultLimit = 50
	LocationMaxLimit     = 500
)

// Link roles. They are the declared references the World already carries.
//
// Every entry names the field that holds the reference, so a reader can find the
// declaration rather than infer a relation from two IDs that happen to match.
// The set is the closed vocabulary of this projection: a role that is not here
// is not walked, and `coverage.derived` lists exactly these values. The set is
// NOT a copy of index.Build's dependency arrays; the two overlap without being
// equal (see the note on the rule-only families below).
//
// The first six families were the whole set until 2026-12-02. They left the
// rule side of the model one-directional: a rule that constrains
// `sales.order_line.quantity` produced a link from the rule and none into the
// attribute, so `model locate` on the attribute answered "nothing references
// this" while `trace` on the same subject answered two rows (the rule's
// `attribute` edge and a persistence `maps-column` edge). An empty list was
// therefore read as "no rule constrains this attribute".
//
// Of the twelve families added then, EIGHT are also emitted by index.Build into
// SemanticDependencies/DeclaredDependencies (rule attribute/relation, capability
// input/output/outcome, type underlying, application uses-semantic/uses-validation).
// FOUR are read here straight from the World's declaration fields and are NOT in
// those arrays: validation compared, validation groupBy, and the two sides of a
// relation key mapping. They are still declared references, so this projection
// answers for them; the index does not. The arrays also carry families this
// projection does not walk at all (maps-column, reads, writes, realizes,
// owns-pattern, contract-query*, targets-database). The two surfaces therefore
// answer different — overlapping — questions, and neither is the other's
// superset.
const (
	LinkRoleRelationTarget    = "relation-target"
	LinkRoleAttributeType     = "attribute-type"
	LinkRolePatternData       = "pattern-data"
	LinkRolePatternRelation   = "pattern-relation"
	LinkRolePatternQuery      = "pattern-query"
	LinkRolePatternCapability = "pattern-capability"

	// LinkRoleValidationAttribute is a rule's constrained attribute
	// (Validation.Attribute). The reported element for an attribute is the rule.
	LinkRoleValidationAttribute = "validation-attribute"
	// LinkRoleValidationRelation is a rule's constrained relation
	// (Validation.Relation), e.g. relation-unique rules.
	LinkRoleValidationRelation = "validation-relation"
	// LinkRoleValidationCompared is the second attribute a rule compares
	// against (Validation.Compared); not-after and required-if rules use it.
	LinkRoleValidationCompared = "validation-compared"
	// LinkRoleValidationGroupBy is the attribute a rule groups rows by
	// (Validation.GroupBy); no-overlap rules use it.
	LinkRoleValidationGroupBy = "validation-group-by"
	// LinkRoleValidationInputAttribute is an explicit named operand of a
	// rule's operator. The implicit first input already has the subject edge.
	LinkRoleValidationInputAttribute = "validation-input-attribute"
	// LinkRoleCapabilityInput is a capability's declared input type
	// (Capability.Inputs[].Type).
	LinkRoleCapabilityInput = "capability-input"
	// LinkRoleCapabilityOutput is a capability's declared output type
	// (Capability.Output).
	LinkRoleCapabilityOutput = "capability-output"
	// LinkRoleCapabilityOutcome is a capability's outcome payload
	// (Capability.Outcomes[].Payload).
	LinkRoleCapabilityOutcome = "capability-outcome"
	// LinkRoleTypeUnderlying is a derived type's base type (Type.Underlying).
	LinkRoleTypeUnderlying = "type-underlying"
	// LinkRoleApplicationSemantic is an application's declared namespace use
	// (Application.SemanticUses).
	LinkRoleApplicationSemantic = "application-semantic"
	// LinkRoleApplicationValidation is an application's declared rule use
	// (Application.Validations).
	LinkRoleApplicationValidation = "application-validation"
	// LinkRoleRelationKeySource and LinkRoleRelationKeyTarget are the two
	// attributes of one relation key mapping (Relation.Keys[]).
	LinkRoleRelationKeySource = "relation-key-source"
	LinkRoleRelationKeyTarget = "relation-key-target"
)

// linkRoleList is the closed vocabulary of LinkRole values, in declaration
// order. LinkRoleValues() returns a copy so a consumer cannot reorder the
// package's own list.
var linkRoleList = []string{
	LinkRoleRelationTarget,
	LinkRoleAttributeType,
	LinkRolePatternData,
	LinkRolePatternRelation,
	LinkRolePatternQuery,
	LinkRolePatternCapability,
	LinkRoleValidationAttribute,
	LinkRoleValidationRelation,
	LinkRoleValidationCompared,
	LinkRoleValidationGroupBy,
	LinkRoleValidationInputAttribute,
	LinkRoleCapabilityInput,
	LinkRoleCapabilityOutput,
	LinkRoleCapabilityOutcome,
	LinkRoleTypeUnderlying,
	LinkRoleApplicationSemantic,
	LinkRoleApplicationValidation,
	LinkRoleRelationKeySource,
	LinkRoleRelationKeyTarget,
}

// LinkRoleValues returns the closed set of link role values.
func LinkRoleValues() []string {
	return append([]string(nil), linkRoleList...)
}

// LocateWorkspace loads the Workspace once and answers the location of one
// subject. The catalog and the links are read from that single load, so the
// answer cannot mix two Source snapshots.
func LocateWorkspace(root string, subject sourceindex.Subject, limit int) (ModelLocation, error) {
	return LocateWorkspaceWithOptions(root, subject, limit, LocateOptions{})
}

// LocateOptions carries the caller's preconditions for one location read.
type LocateOptions struct {
	// ExpectedFingerprint is a snapshot fingerprint an earlier read of this
	// Workspace returned. A nonempty value that this read does not reproduce
	// fails with STALE_SNAPSHOT instead of answering, so a caller can prove
	// that two reads saw the same Workspace. An empty value performs no check.
	ExpectedFingerprint string
}

// LocateWorkspaceWithOptions is LocateWorkspace with the caller's preconditions
// applied. The subject is located before any precondition is judged, so a
// missing or ambiguous subject keeps its own code rather than being reported as
// a stale snapshot, and the fingerprints the comparison needs exist by then.
func LocateWorkspaceWithOptions(root string, subject sourceindex.Subject, limit int, options LocateOptions) (ModelLocation, error) {
	location, err := locateWorkspace(root, subject, limit)
	if err != nil {
		return ModelLocation{}, err
	}
	if err := CheckInspectionSnapshot(
		location.WorldFingerprint, location.SourceIndexFingerprint, options.ExpectedFingerprint,
	); err != nil {
		return ModelLocation{}, err
	}
	return location, nil
}

func locateWorkspace(root string, subject sourceindex.Subject, limit int) (ModelLocation, error) {
	if limit == 0 {
		limit = LocationDefaultLimit
	}
	if limit < 1 || limit > LocationMaxLimit {
		return ModelLocation{}, &CatalogError{Code: LocationCodeInvalidLimit,
			Message: fmt.Sprintf("limit must be between 1 and %d", LocationMaxLimit)}
	}
	if strings.TrimSpace(subject.Kind) == "" || strings.TrimSpace(subject.ID) == "" ||
		subject.Kind != strings.TrimSpace(subject.Kind) || subject.ID != strings.TrimSpace(subject.ID) {
		return ModelLocation{}, fmt.Errorf("subject kind and id must be nonempty and exact")
	}
	read, err := loadCatalogRead(root)
	if err != nil {
		return ModelLocation{}, err
	}
	location, failure := LocateInCatalog(read.Catalog, read.World, subject, limit)
	if failure != nil {
		return ModelLocation{}, failure
	}
	// The problems under this element, counted the same way model overview
	// counts a section (§19.8 G5), so the detail and the overview agree.
	attention := newCatalogTree(read.Catalog, read.World, read.Diagnostics).subtreeAttention(subject)
	location.Attention = &attention
	return location, nil
}

// LocateInCatalog is the transport-independent projection. It reads only the
// catalog entries and the declared references in world; it never searches
// Source text or guesses a missing parent.
func LocateInCatalog(catalog ModelCatalog, world ir.World, subject sourceindex.Subject, limit int) (ModelLocation, *CatalogError) {
	if limit < 1 || limit > LocationMaxLimit {
		return ModelLocation{}, &CatalogError{Code: LocationCodeInvalidLimit,
			Message: fmt.Sprintf("limit must be between 1 and %d", LocationMaxLimit)}
	}
	var matches []ModelCatalogEntry
	byKey := map[sourceindex.Subject]ModelCatalogEntry{}
	for _, entry := range catalog.Entries {
		if _, seen := byKey[entry.Subject]; !seen {
			byKey[entry.Subject] = entry
		}
		if entry.Subject == subject {
			matches = append(matches, entry)
		}
	}
	// A target declared more than once has no single referent. `byKey` keeps
	// the first entry, so without this set a link to a duplicated subject would
	// read `resolved:true` while locating that subject answers
	// SUBJECT_AMBIGUOUS — the same ID resolved or refused depending on which
	// command asked (#6723 review). Resolution means "exactly one referent".
	duplicated := map[sourceindex.Subject]bool{}
	for _, entry := range catalog.Entries {
		if entry.Ambiguous {
			duplicated[entry.Subject] = true
		}
	}
	switch {
	case len(matches) == 0:
		return ModelLocation{}, &CatalogError{Code: LocationCodeSubjectNotFound,
			Message: fmt.Sprintf("%s %s is not an element of this workspace's model catalog", subject.Kind, subject.ID)}
	case len(matches) > 1 || matches[0].Ambiguous:
		// The same Qualified ID declared twice has no single position. Picking
		// the first would show one of two places as "the" location.
		return ModelLocation{}, &CatalogError{Code: LocationCodeSubjectAmbiguous,
			Message: fmt.Sprintf("%s %s is declared more than once; its position is ambiguous", subject.Kind, subject.ID)}
	}
	self := matches[0]

	out := ModelLocation{
		SchemaVersion:          "tei.operations.model-location/v0",
		Effect:                 "read-only",
		SnapshotFingerprint:    InspectionSnapshotFingerprint(catalog.WorldFingerprint, catalog.SourceIndexFingerprint),
		WorldFingerprint:       catalog.WorldFingerprint,
		SourceIndexFingerprint: catalog.SourceIndexFingerprint,
		ModelRevision:          catalog.ModelRevision,
		Validation:             catalog.Validation,
		Subject:                self,
		Path:                   []ModelCatalogEntry{},
		Outgoing:               []ModelLocationLink{},
		Incoming:               []ModelLocationLink{},
		Limit:                  limit,
		Coverage: ModelLocationCoverage{
			// Derived names what the answer walks, not what the World declares.
			// "containment" is the catalog's parent relation; the rest are the
			// link roles declaredLinks emits. They are listed here one by one
			// rather than as a count, so adding a family to declaredLinks
			// without advertising it fails the family test instead of quietly
			// widening the promise.
			Derived: append([]string{"containment"}, LinkRoleValues()...),
			NotDerived: []string{
				"business-event-flow",
				"lifecycle-state-transition",
				"query-data-dependency",
				"implementation-binding",
				"test-and-evidence-binding",
			},
		},
		AuthorityLimits: []string{
			"location-is-a-derived-read-only-projection",
			"location-is-navigation-not-semantic-acceptance-or-edit-authority",
			"empty-lists-cover-only-the-derived-families",
		},
	}
	out.Workspace = catalog.Workspace

	// Path: walk parents from the top. A parent missing from the catalog ends
	// the walk; it is not invented. A cycle cannot occur in catalog parents,
	// but the guard keeps a malformed input from looping.
	visited := map[sourceindex.Subject]bool{self.Subject: true}
	for parent := self.Parent; parent != nil; {
		if visited[*parent] {
			break
		}
		visited[*parent] = true
		entry, ok := byKey[*parent]
		if !ok {
			break
		}
		out.Path = append([]ModelCatalogEntry{entry}, out.Path...)
		parent = entry.Parent
	}

	var children, siblings []ModelCatalogEntry
	for _, entry := range catalog.Entries {
		if entry.Parent != nil && *entry.Parent == self.Subject {
			children = append(children, entry)
		}
		if entry.Subject == self.Subject {
			continue
		}
		if sameParent(entry.Parent, self.Parent) && (self.Parent != nil || entry.Subject.Kind == self.Subject.Kind) {
			// Top-level elements have no parent; their siblings are the other
			// top-level elements of the same kind, not every root in the World.
			siblings = append(siblings, entry)
		}
	}
	out.Children = boundedSlice(children, limit)
	out.Siblings = boundedSlice(siblings, limit)

	for _, link := range declaredLinks(world, byKey, duplicated) {
		if link.From == self.Subject {
			out.Outgoing = append(out.Outgoing, link)
		}
		if link.To == self.Subject {
			out.Incoming = append(out.Incoming, link)
		}
	}
	sortLinks(out.Outgoing)
	sortLinks(out.Incoming)
	return out, nil
}

func sameParent(a, b *sourceindex.Subject) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func boundedSlice(entries []ModelCatalogEntry, limit int) ModelLocationSlice {
	counts := map[string]int{}
	for _, entry := range entries {
		counts[entry.Subject.Kind]++
	}
	kinds := make([]ModelKindCount, 0, len(counts))
	for kind, count := range counts {
		kinds = append(kinds, ModelKindCount{Kind: kind, Count: count})
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].Kind < kinds[j].Kind })
	kept := entries
	if len(kept) > limit {
		kept = kept[:limit]
	}
	return ModelLocationSlice{
		Total:      len(entries),
		Omitted:    len(entries) - len(kept),
		KindCounts: kinds,
		Entries:    append([]ModelCatalogEntry{}, kept...),
	}
}

// declaredLinks lists the references the World declares between catalog
// subjects. The target kind comes from the field that holds the reference, so
// a relation target is looked up as Data and a pattern's query as a Query; an
// ID that does not exist under that kind is reported with Resolved=false.
//
// The walk covers the reference families enumerated by the LinkRole constants
// above. It overlaps with, but is not the same as, index.Build's
// SemanticDependencies/DeclaredDependencies: four families here (validation
// compared, validation groupBy, and the two relation-key sides) are read from the
// World's declaration fields and never reach those arrays, and several families
// in the arrays (maps-column, reads, writes, realizes, owns-pattern) are not
// walked here. So `locate` and `trace` answer overlapping questions; they are not
// two views of one edge set.
//
// What the walk does NOT do is infer a reference that is not written: a rule
// constrains an attribute because Validation.Attribute says so, not because the
// attribute name appears in the rule's symbol.
func declaredLinks(world ir.World, byKey map[sourceindex.Subject]ModelCatalogEntry, duplicated map[sourceindex.Subject]bool) []ModelLocationLink {
	var links []ModelLocationLink
	kinds := newDeclaredKindIndex(world)
	addLink := func(role string, from sourceindex.Subject, toKind, toID, inputName string, bound bool) {
		if toID == "" {
			return
		}
		to := sourceindex.Subject{Kind: toKind, ID: toID}
		// Resolved means exactly one referent: the ID is in the catalog AND is
		// not one of the subjects declared twice. A duplicated target is
		// reported as unresolved rather than silently bound to whichever
		// declaration the catalog listed first.
		_, inCatalog := byKey[to]
		resolved := bound && inCatalog && !duplicated[to] && !kinds.ambiguous(to.ID)
		links = append(links, ModelLocationLink{Role: role, From: from, To: to, Resolved: resolved, InputName: inputName})
	}
	add := func(role string, from sourceindex.Subject, toKind, toID string) {
		addLink(role, from, toKind, toID, "", true)
	}
	var operators map[core.CanonicalID][]semantic.Operator
	for _, ns := range world.Semantics {
		for _, typ := range ns.Types {
			add(LinkRoleTypeUnderlying, sourceindex.Subject{Kind: "semantic-type", ID: string(typ.ID)},
				"semantic-type", string(typ.Underlying))
		}
		for _, data := range ns.Data {
			for _, attr := range data.Attributes {
				add(LinkRoleAttributeType, sourceindex.Subject{Kind: "semantic-attribute", ID: string(attr.ID)},
					"semantic-type", string(attr.TypeRef))
			}
			for _, rel := range data.Relations {
				relSubject := sourceindex.Subject{Kind: "semantic-relation", ID: string(rel.ID)}
				add(LinkRoleRelationTarget, relSubject, "semantic-data", string(rel.Target))
				for _, key := range rel.Keys {
					add(LinkRoleRelationKeySource, relSubject, "semantic-attribute", string(key.SourceAttribute))
					add(LinkRoleRelationKeyTarget, relSubject, "semantic-attribute", string(key.TargetAttribute))
				}
			}
		}
		for _, validation := range ns.Validations {
			// A rule is read from the attribute it constrains. Reporting the
			// edge in one direction only made the attribute answer "nothing
			// references this" while the rule answered the attribute, so a
			// reader looking for "which rules constrain this field" had to
			// enumerate every rule and filter (2026-12-02).
			rule := sourceindex.Subject{Kind: "semantic-validation", ID: string(validation.ID)}
			add(LinkRoleValidationAttribute, rule, "semantic-attribute", string(validation.Attribute))
			add(LinkRoleValidationRelation, rule, "semantic-relation", string(validation.Relation))
			add(LinkRoleValidationCompared, rule, "semantic-attribute", string(validation.Compared))
			add(LinkRoleValidationGroupBy, rule, "semantic-attribute", string(validation.GroupBy))
			if validation.Kind != semantic.ValidationOperator || len(validation.Inputs) == 0 {
				continue
			}
			if operators == nil {
				operators = make(map[core.CanonicalID][]semantic.Operator)
				for _, declarations := range world.Semantics {
					for _, op := range declarations.Operators {
						operators[op.ID] = append(operators[op.ID], op)
					}
				}
			}
			reads, err := semantic.ProjectRuleDirectReads(validation, operators[validation.Operator])
			if err != nil || duplicated[rule] {
				// Broken or ambiguous signatures do not make the written
				// references disappear. Preserve their named, qualified targets
				// without claiming these operands bind to the operator.
				for _, assignment := range validation.Inputs {
					if attribute := assignment.AttributeReference(); attribute != "" {
						addLink(LinkRoleValidationInputAttribute, rule, "semantic-attribute", string(attribute), assignment.Name, false)
					}
				}
				continue
			}
			for _, input := range reads.Inputs[1:] {
				addLink(LinkRoleValidationInputAttribute, rule, "semantic-attribute", string(input.Attribute), input.Name, true)
			}
		}
		for _, capability := range ns.Capabilities {
			capSubject := sourceindex.Subject{Kind: "semantic-capability", ID: string(capability.ID)}
			// An input parameter names a type. The parameter name is not a
			// catalog subject, so two inputs of the same type produce two
			// identical links; declaredLinks does not deduplicate them, because
			// "two inputs of type X" and "one input of type X" are different
			// declarations and the caller can count the links.
			for _, input := range capability.Inputs {
				add(LinkRoleCapabilityInput, capSubject, kinds.kind(string(input.Type)), string(input.Type))
			}
			add(LinkRoleCapabilityOutput, capSubject, kinds.kind(string(capability.Output)), string(capability.Output))
			for _, outcome := range capability.Outcomes {
				add(LinkRoleCapabilityOutcome, capSubject, kinds.kind(string(outcome.Payload)), string(outcome.Payload))
			}
		}
	}
	for _, app := range world.Applications {
		appSubject := sourceindex.Subject{Kind: "application", ID: string(app.ID)}
		for _, use := range app.SemanticUses {
			add(LinkRoleApplicationSemantic, appSubject, "semantic", string(use))
		}
		for _, validation := range app.Validations {
			add(LinkRoleApplicationValidation, appSubject, "semantic-validation", string(validation))
		}
		for _, pattern := range app.Patterns {
			from := sourceindex.Subject{Kind: "application-pattern", ID: string(pattern.ID)}
			add(LinkRolePatternData, from, "semantic-data", string(pattern.Data))
			add(LinkRolePatternRelation, from, "semantic-relation", string(pattern.Relation))
			add(LinkRolePatternQuery, from, "query", string(pattern.Query))
			add(LinkRolePatternCapability, from, "semantic-capability", string(pattern.Capability))
		}
	}
	return links
}

// declaredKindIndex answers "which catalog kind does this ID name" in one pass
// over the World. It exists because a capability's input/output/outcome payload
// may name a type (the common case) or a data element, and the canonical writer
// cannot tell the two apart by their text.
//
// A rescan per payload would be quadratic in the size of the World for a model
// with many capabilities; this indexes once. An ID that names BOTH a type and a
// data element is recorded as ambiguous rather than resolved to whichever the
// scan met first, because picking one would silently retarget a declared
// payload.
type declaredKindIndex map[string]string

// declaredKindAmbiguous marks an ID that names more than one kind in this World.
// It is not a catalog kind, so a link to it carries Resolved=false.
const declaredKindAmbiguous = "ambiguous"

func newDeclaredKindIndex(world ir.World) declaredKindIndex {
	index := declaredKindIndex{}
	add := func(kind, id string) {
		if id == "" {
			return
		}
		previous, seen := index[id]
		if seen && previous != kind {
			index[id] = declaredKindAmbiguous
			return
		}
		index[id] = kind
	}
	for _, ns := range world.Semantics {
		for _, typ := range ns.Types {
			add("semantic-type", string(typ.ID))
		}
		for _, data := range ns.Data {
			add("semantic-data", string(data.ID))
		}
	}
	return index
}

// kind reports the kind an ID names. "semantic-type" is the fallback for an ID
// this World does not declare under either kind: it is the kind the generators
// name for a payload, and the caller marks the resulting link Resolved=false, so
// the fallback never claims a resolution it did not find.
func (i declaredKindIndex) kind(id string) string {
	if id == "" {
		return ""
	}
	if kind, ok := i[id]; ok {
		return kind
	}
	return "semantic-type"
}

// ambiguous reports whether the ID names both a type and a data element, in
// which case neither kind is the referent and a link to it must not resolve.
func (i declaredKindIndex) ambiguous(id string) bool {
	return i[id] == declaredKindAmbiguous
}

func sortLinks(links []ModelLocationLink) {
	sort.SliceStable(links, func(i, j int) bool {
		a, b := links[i], links[j]
		if a.Role != b.Role {
			return a.Role < b.Role
		}
		if a.From != b.From {
			return a.From.Kind+"\x00"+a.From.ID < b.From.Kind+"\x00"+b.From.ID
		}
		if a.To != b.To {
			return a.To.Kind+"\x00"+a.To.ID < b.To.Kind+"\x00"+b.To.ID
		}
		return a.InputName < b.InputName
	})
}
