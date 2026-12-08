package threeelement

import (
	"fmt"
	"sort"
	"strings"
)

// Obligation discovery: given one accepted three-element model, which
// verification obligations does the model itself make checkable?
//
// This is #4134 P0-A. The issue's constraint is that the candidates stay
// candidates: a projection may list what a model obliges someone to verify, but
// it must not promote a guess to an accepted requirement, and it must not
// invent a constraint the model does not state. So every obligation names the
// declaration it came from, and an obligation that would need a constraint the
// model does not carry is reported as absent rather than produced.
//
// What it must not be read as: a test plan, a judgement that the obligations
// are sufficient, or Owner acceptance. A model can be complete under this
// projection and still miss obligations no field can state.

// ObligationKind is the closed vocabulary of what one obligation asks a test to
// establish. Each value names a check a person can perform against one model
// element, not an implementation detail.
const (
	// ObligationKeyUnique: the declared key attributes of a Data element are
	// unique across rows. Only stated when compositeKey (or a key attribute)
	// exists; a Data with no declared key yields no obligation.
	ObligationKeyUnique = "declared-key-is-unique"
	// ObligationKeyPresent: every declared key attribute is non-null. Stated
	// when the model declares the attribute but not its Nullability, because a
	// key that can be absent cannot identify a row.
	ObligationKeyPresent = "declared-key-is-present"
	// ObligationRelationTarget: a declared relation names a Data element the
	// model also declares. Stated only when the target is declared, so a
	// dangling target is a Validate finding, not an obligation.
	ObligationRelationResolves = "declared-relation-resolves"
	// ObligationActivityFunction: a business activity names functions the model
	// declares. Manual activities are excluded: the contract keeps them as
	// legitimate elements.
	ObligationActivityResolves = "declared-activity-function-resolves"
	// ObligationOperationData: a Function.Operations entry names a Data element
	// the model declares.
	ObligationOperationResolves = "declared-operation-resolves"
	// ObligationCRUDTarget: a CRUD definition names a Function and a Data the
	// model declares, and states at least one operation.
	ObligationCRUDResolves = "declared-crud-resolves"
	// ObligationCrossReferenceResolves: a declared cross reference names elements the
	// model declares, under the kinds it states. Validate reports this as
	// UNKNOWN_CROSS_REF_FROM/_TO; the obligation walk did not, so the list was silent
	// about a declaration kind the rest of the package checks.
	ObligationCrossReferenceResolves = "declared-cross-reference-resolves"
	// ObligationUniqueConstraint: the attributes a Data element declares unique are unique
	// across rows. Stated once per declared constraint, apart from the key, because a
	// source can require uniqueness on a column that is not the primary key.
	ObligationUniqueConstraint = "declared-unique-constraint-is-unique"
	// ObligationForeignKeyResolves: every value a row stores in the declared reference
	// attributes exists in the target element's rows. Without it a dangling reference read
	// as ordinary data.
	ObligationForeignKeyResolves = "declared-foreign-key-resolves"
	// ObligationRelationStorageResolves: every value a relation's own rows store holds exists
	// in the source element's rows for that attribute. A relation's storage records pairs;
	// without this, a row recording a value the source never has read as ordinary data.
	ObligationRelationStorageResolves = "declared-relation-storage-resolves"
)

var obligationKindList = []string{
	ObligationKeyUnique,
	ObligationKeyPresent,
	ObligationRelationResolves,
	ObligationActivityResolves,
	ObligationOperationResolves,
	ObligationCRUDResolves,
	ObligationCrossReferenceResolves,
	ObligationUniqueConstraint,
	ObligationForeignKeyResolves,
	ObligationRelationStorageResolves,
}

// ObligationKinds returns the closed set of obligation kinds.
func ObligationKinds() []string {
	return append([]string(nil), obligationKindList...)
}

// ObligationStatus is the closed vocabulary of how far the model already settles
// one obligation. The words are the repository's own status vocabulary, so a
// reader does not have to learn a second set.
const (
	// ObligationStated: the declaration exists and the check can be performed
	// against this model alone.
	ObligationStated = "stated"
	// ObligationNeedsData: the check names a row-level fact (uniqueness,
	// presence) that the model document cannot settle; a database or fixture is
	// needed.
	ObligationNeedsData = "needs-data"
	// ObligationBlocked: the declaration names something the model does not
	// declare, so the obligation cannot be performed until that is resolved.
	ObligationBlocked = "blocked"
)

var obligationStatusList = []string{ObligationStated, ObligationNeedsData, ObligationBlocked}

// ObligationStatuses returns the closed set of obligation statuses.
func ObligationStatuses() []string {
	return append([]string(nil), obligationStatusList...)
}

// Obligation is one verification the model makes checkable.
//
// SubjectKind and SubjectID name the declaration the obligation came from, so a
// reader can go and read it; they are not a test case identity. Claim states what
// the test would have to establish, in one sentence, and Source names the field
// the claim was read from. A caller that wants an executable case must still
// write the independent Expected (#4134, #2514).
type Obligation struct {
	Kind        string `json:"kind"`        // one of ObligationKinds()
	Status      string `json:"status"`      // one of ObligationStatuses()
	SubjectKind string `json:"subjectKind"` // data | function | business | relation | crud | model
	SubjectID   string `json:"subjectId"`
	Claim       string `json:"claim"`
	Source      string `json:"source"`
	// Detail names the attribute, target or operation the obligation is about,
	// when the subject is a container. Empty for a whole-subject obligation.
	Detail string `json:"detail,omitempty"`
}

// ObligationReport is the read-only list of obligations one model states.
type ObligationReport struct {
	SchemaVersion    string            `json:"schemaVersion"`
	ModelID          string            `json:"modelId"`
	ModelFingerprint string            `json:"modelFingerprint"`
	Obligations      []Obligation      `json:"obligations"`
	Summary          ObligationSummary `json:"summary"`
	// NotCovered names what this projection does not derive, as values.
	NotCovered      []string `json:"notCovered"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// ObligationSummary counts the obligations by kind and status, so a caller can
// tell an empty report from a report it failed to read.
type ObligationSummary struct {
	Total        int            `json:"total"`
	ByKind       map[string]int `json:"byKind"`
	ByStatus     map[string]int `json:"byStatus"`
	BlockedKinds []string       `json:"blockedKinds,omitempty"`
}

// Obligation schema version, distinct from the model's own version.
const obligationSchemaVersion = "tei.three-element.obligations/v0"

// What the projection does not derive. They are values, not prose.
const (
	// ObligationNotCoveredValueRange: the model does not declare a value range
	// for a non-key attribute, so no boundary case can be derived from it.
	ObligationNotCoveredValueRange = "attribute-value-ranges"
	// ObligationNotCoveredCardinality: the model does not declare row counts or
	// multiplicities, so no count case can be derived.
	ObligationNotCoveredCardinality = "relation-cardinality-bounds"
	// ObligationNotCoveredInteraction: obligations are per declaration; the
	// combinations of two declarations are not enumerated.
	ObligationNotCoveredInteraction = "pairwise-interaction-cases"
	// ObligationNotCoveredRuntime: no database, provider or consumer is read.
	ObligationNotCoveredRuntime = "runtime-state"
)

// DiscoverObligations lists what one model obliges a test to establish.
//
// The walk is deliberately shallow: one obligation per declaration, read from a
// field that already exists. A derived obligation never adds a constraint the
// model does not state — an attribute with no declared type produces no
// value-range obligation, and an element nothing references produces none.
func DiscoverObligations(model ThreeElementModel) ObligationReport {
	data, functions, _ := model.Index()

	report := ObligationReport{
		SchemaVersion:    obligationSchemaVersion,
		ModelID:          model.ModelID,
		ModelFingerprint: ModelFingerprint(model),
		Obligations:      []Obligation{},
		Summary: ObligationSummary{
			ByKind:   map[string]int{},
			ByStatus: map[string]int{},
		},
		NotCovered: []string{
			ObligationNotCoveredValueRange,
			ObligationNotCoveredCardinality,
			ObligationNotCoveredInteraction,
			ObligationNotCoveredRuntime,
		},
		AuthorityLimits: []string{
			"obligations-are-candidates-derived-from-the-model-not-accepted-requirements",
			"a-listed-obligation-does-not-say-the-model-is-complete",
			"an-unlisted-obligation-may-still-be-required-by-someone-the-model-does-not-record",
			"this-projection-does-not-write-test-cases-and-does-not-choose-an-implementation",
			"this-projection-does-not-assert-owner-acceptance",
		},
	}

	// --- Data: declared keys ------------------------------------------------
	// A Data element's keys are unique and present. Only declared keys oblige a
	// check; an element with no key has nothing to be unique about.
	for _, element := range model.DataElements {
		keys := declaredKeys(element)
		if len(keys) == 0 {
			continue
		}
		report.add(Obligation{
			Kind: ObligationKeyUnique, Status: ObligationNeedsData,
			SubjectKind: "data", SubjectID: element.ID,
			Claim:  fmt.Sprintf("rows of %s are unique on %v", element.ID, keys),
			Source: "dataElements[].compositeKey/dataElements[].attributes[].key",
			Detail: joinAll(keys),
		})
		for _, key := range keys {
			// A key attribute the model declares nullable (or does not declare at
			// all) cannot identify a row when it is absent.
			report.add(Obligation{
				Kind: ObligationKeyPresent, Status: ObligationNeedsData,
				SubjectKind: "data", SubjectID: element.ID,
				Claim:  fmt.Sprintf("every row of %s has a value for key attribute %s", element.ID, key),
				Source: "dataElements[].attributes[].nullable",
				Detail: key,
			})
		}
	}

	// A relation whose storage the model declares: its rows record source attribute
	// values, so each must exist in the source element's rows. Stated once per relation
	// with a declared storage; a relation with no storage states nothing to read.
	for _, element := range model.DataElements {
		for _, relation := range element.Relations {
			if strings.TrimSpace(relation.StorageTable) == "" || len(relation.StorageColumns) == 0 {
				continue
			}
			report.add(Obligation{
				Kind:        ObligationRelationStorageResolves,
				Status:      ObligationNeedsData,
				SubjectKind: "data", SubjectID: element.ID,
				Claim: fmt.Sprintf(
					"every value a row of relation %s stores exists in %s's rows", relation.ID, element.ID),
				Source: "dataElements[].relations[].storageColumns",
				Detail: relation.ID,
			})
		}
	}

	// A declared reference into another element. The status depends on whether the target
	// element is declared at all: a reference to nothing cannot be settled.
	for _, element := range model.DataElements {
		for _, reference := range element.ForeignKeys {
			if len(reference.Attributes) == 0 || len(reference.TargetAttributes) == 0 {
				// A reference naming no attribute states nothing to resolve.
				continue
			}
			status := ObligationStated
			if _, ok := data[reference.TargetDataID]; !ok {
				status = ObligationBlocked
			}
			report.add(Obligation{
				Kind:        ObligationForeignKeyResolves,
				Status:      status,
				SubjectKind: "data", SubjectID: element.ID,
				Claim: fmt.Sprintf("every row of %s has a value in %v that exists in %s.%v",
					element.ID, reference.Attributes, reference.TargetDataID,
					reference.TargetAttributes),
				Source: "dataElements[].foreignKeys[]",
				Detail: joinAll(reference.Attributes),
			})
		}
	}

	// A source can require uniqueness on a column that is not the primary key. That is a
	// constraint the model states, so it gets its own obligation; without it the list was
	// silent about a uniqueness the source enforces.
	for _, element := range model.DataElements {
		for _, constraint := range element.UniqueConstraints {
			attributes := constraint.Attributes
			if len(attributes) == 0 {
				// A constraint naming no attribute states nothing to be unique about, so
				// it yields no obligation rather than an empty claim.
				continue
			}
			report.add(Obligation{
				Kind: ObligationUniqueConstraint, Status: ObligationNeedsData,
				SubjectKind: "data", SubjectID: element.ID,
				Claim:  fmt.Sprintf("rows of %s are unique on %v", element.ID, attributes),
				Source: "dataElements[].uniqueConstraints[].attributes",
				Detail: joinAll(attributes),
			})
		}
	}

	// --- Data: declared relations ------------------------------------------
	for _, element := range model.DataElements {
		for _, relation := range element.Relations {
			status := ObligationStated
			if _, ok := data[relation.TargetID]; !ok {
				status = ObligationBlocked
			}
			report.add(Obligation{
				Kind: ObligationRelationResolves, Status: status,
				SubjectKind: "relation", SubjectID: relation.ID,
				Claim:  fmt.Sprintf("relation %s of %s names a declared Data element", relation.ID, element.ID),
				Source: "dataElements[].relations[].targetId",
				Detail: relation.TargetID,
			})
		}
	}

	// --- Cross references: declared endpoints resolve ----------------------
	//
	// A cross reference states a kind and two endpoints. Its obligation is that both
	// endpoints exist under the kinds the reference states — the same fact validate
	// reports as UNKNOWN_CROSS_REF_FROM and UNKNOWN_CROSS_REF_TO. Without this the
	// obligation list was silent about one of the declaration kinds the package
	// otherwise checks.
	for _, reference := range model.CrossReferences {
		fromExists := elementExistsAs(model, reference.FromKind, reference.FromID)
		toExists := elementExistsAs(model, reference.ToKind, reference.ToID)
		status := ObligationStated
		if !fromExists || !toExists {
			status = ObligationBlocked
		}
		report.add(Obligation{
			Kind: ObligationCrossReferenceResolves, Status: status,
			SubjectKind: "cross-reference", SubjectID: reference.ID,
			Claim:  fmt.Sprintf("cross reference %s names declared elements at both ends", reference.ID),
			Source: "crossReferences[].fromKind/fromId/toKind/toId",
			Detail: reference.FromKind + ":" + reference.FromID + "->" + reference.ToKind + ":" + reference.ToID,
		})
	}

	// --- Function: declared operations -------------------------------------
	for _, function := range model.FunctionElements {
		for _, operation := range function.Operations {
			status := ObligationStated
			if _, ok := data[operation.DataID]; !ok {
				status = ObligationBlocked
			}
			report.add(Obligation{
				Kind: ObligationOperationResolves, Status: status,
				SubjectKind: "function", SubjectID: function.ID,
				Claim:  fmt.Sprintf("operation %q of %s names a declared Data element", operation.Operations, function.ID),
				Source: "functionElements[].operations[].dataId",
				Detail: operation.DataID,
			})
		}
	}

	// --- Business: declared activities -------------------------------------
	// A manual activity is a legitimate element and obliges nothing here: it
	// names no function, which the contract allows.
	for _, element := range model.BusinessElements {
		for _, activity := range element.Activities {
			if activity.Manual {
				continue
			}
			for _, functionID := range activity.FunctionIDs {
				status := ObligationStated
				if _, ok := functions[functionID]; !ok {
					status = ObligationBlocked
				}
				report.add(Obligation{
					Kind: ObligationActivityResolves, Status: status,
					SubjectKind: "business", SubjectID: element.ID,
					Claim:  fmt.Sprintf("activity %s names a declared Function", activity.ID),
					Source: "businessElements[].activities[].functionIds",
					Detail: functionID,
				})
			}
		}
	}

	// --- CRUD definitions ---------------------------------------------------
	for _, crud := range model.CRUDDefinitions {
		_, functionOK := functions[crud.FunctionID]
		_, dataOK := data[crud.DataID]
		status := ObligationStated
		if !functionOK || !dataOK {
			status = ObligationBlocked
		}
		report.add(Obligation{
			Kind: ObligationCRUDResolves, Status: status,
			SubjectKind: "crud", SubjectID: crud.ID,
			Claim:  fmt.Sprintf("CRUD definition %s names a declared Function and Data element", crud.ID),
			Source: "crudDefinitions[].functionId/dataId",
			Detail: crud.FunctionID + "/" + crud.DataID,
		})
	}

	sort.SliceStable(report.Obligations, func(i, j int) bool {
		a, b := report.Obligations[i], report.Obligations[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.SubjectKind != b.SubjectKind {
			return a.SubjectKind < b.SubjectKind
		}
		if a.SubjectID != b.SubjectID {
			return a.SubjectID < b.SubjectID
		}
		return a.Detail < b.Detail
	})

	report.Summary.Total = len(report.Obligations)
	blocked := map[string]bool{}
	for _, obligation := range report.Obligations {
		report.Summary.ByKind[obligation.Kind]++
		report.Summary.ByStatus[obligation.Status]++
		if obligation.Status == ObligationBlocked {
			blocked[obligation.Kind] = true
		}
	}
	for kind := range blocked {
		report.Summary.BlockedKinds = append(report.Summary.BlockedKinds, kind)
	}
	sort.Strings(report.Summary.BlockedKinds)
	return report
}

// add appends one obligation. It exists so the walk above stays readable and so
// a future kind cannot be added without going through the same shape.
func (r *ObligationReport) add(obligation Obligation) {
	r.Obligations = append(r.Obligations, obligation)
}

// declaredKeys returns the attributes that identify a row, in declaration order:
// the compositeKey when stated, otherwise the attributes marked Key.
func declaredKeys(element DataElement) []string {
	if len(element.CompositeKey) > 0 {
		out := make([]string, 0, len(element.CompositeKey))
		for _, key := range element.CompositeKey {
			if key != "" {
				out = append(out, key)
			}
		}
		return out
	}
	var out []string
	for _, attribute := range element.Attributes {
		if attribute.Key {
			out = append(out, attribute.ID)
		}
	}
	return out
}

// joinAll is a local join so this file does not grow a general helper.
func joinAll(values []string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += ","
		}
		out += value
	}
	return out
}

// elementExistsAs reports whether the model declares id under the given kind. An
// unknown kind is treated as not resolving: the reference states a kind, and a kind
// the model vocabulary does not publish cannot name a declaration.
func elementExistsAs(model ThreeElementModel, kind, id string) bool {
	switch kind {
	case "data":
		for _, element := range model.DataElements {
			if element.ID == id {
				return true
			}
		}
	case "function":
		for _, element := range model.FunctionElements {
			if element.ID == id {
				return true
			}
		}
	case "function-to-data", "data-to-function":
		// These kinds describe an edge between two elements, so either endpoint may be
		// a Data or a Function element; the caller checks both against their own kind.
		return elementExistsAs(model, "function", id) || elementExistsAs(model, "data", id)
	case "business":
		for _, element := range model.BusinessElements {
			if element.ID == id {
				return true
			}
		}
	}
	return false
}
