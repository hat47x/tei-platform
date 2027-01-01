package threeelement

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const schemaVersion = "tei.three-element.model/v0"

// The closed vocabularies the model declares. They are package values, not
// prose in a comment, so Validate can compare a document against them and a
// test can pin the set: a comment cannot notice a value outside it (#6113).
var (
	// dataRelationKinds is the multiplicity of a data relation. one-to-many
	// and many-to-one are the same edge read from each end, so the direction
	// is Directed and both spellings are accepted.
	dataRelationKindList = []string{"one-to-many", "many-to-one", "many-to-many", "one-to-one", "lookup"}
	dataRelationKinds    = sliceToSet(dataRelationKindList)

	// crossReferenceKinds is the typed reference between elements. It decides
	// behaviour in GenerateCRUDGaps, so it is closed for the same reason.
	crossReferenceKindList = []string{"business-to-function", "function-to-data", "data-to-data", "business-to-data"}
	crossReferenceKinds    = sliceToSet(crossReferenceKindList)

	// crossReferenceKindLayers says which two layers each Kind connects. A
	// reference's Kind and its endpoints are two declarations of the same fact, so
	// Validate requires them to agree (CROSS_REF_KIND_CONTRADICTS_ENDPOINTS).
	crossReferenceKindLayers = map[string]struct{ from, to string }{
		"business-to-function": {"business", "function"},
		"function-to-data":     {"function", "data"},
		"data-to-data":         {"data", "data"},
		"business-to-data":     {"business", "data"},
	}

	// modelEffects is the closed vocabulary of a model's Effect. A model
	// document can only declare that it is a read-only projection; no reader in
	// this package grants or evaluates a write authority, so a value claiming
	// one would be a declaration nothing acts on. Validate reports it instead of
	// accepting it silently (#6212).
	modelEffectList = []string{EffectReadOnly}
	modelEffects    = sliceToSet(modelEffectList)

	// crudDefinitionSources is the closed vocabulary of a CRUD definition's
	// source. It decides what the row's source label means, so a value outside
	// the set is reported rather than carried (#6113). The values are constants
	// because GenerateCRUDTable writes "derived" itself: a list of literals with
	// the writer using its own literal is the drift the other vocabularies
	// already removed (#6309).
	crudDefinitionSourceList = []string{
		CRUDSourceDeclared, CRUDSourceDerived, CRUDSourceInferred,
	}
	crudDefinitionSources = sliceToSet(crudDefinitionSourceList)

	// businessElementRoles is the closed vocabulary of a business element's
	// Role. It is a declaration a reader uses to tell an actor from an
	// organisation, and nothing validated it before (#6113).
	businessElementRoleList = []string{"actor", "role", "organization"}
	businessElementRoles    = sliceToSet(businessElementRoleList)

	// dataAttributeTypes is the closed vocabulary of an attribute's Type. The
	// implementation never interprets the type, so the vocabulary records the
	// spellings the model may state; a value outside it is reported so a
	// document cannot claim a type the reader would have to guess (#6113).
	dataAttributeTypeList = []string{"text", "number", "boolean", "date", "list", "identifier", "decimal", "object"}
	dataAttributeTypes    = sliceToSet(dataAttributeTypeList)
)

// sliceToSet turns a vocabulary into a lookup set without a second list to keep
// in step with the first.
func sliceToSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	return set
}

// EffectReadOnly marks a projection that does not authorize source writes.
const EffectReadOnly = "read-only"

// DataElement is a stable Identity for a data entity in the Data Model.
type DataElement struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Description     string          `json:"description,omitempty"`
	Attributes      []DataAttribute `json:"attributes,omitempty"`
	Relations       []DataRelation  `json:"relations,omitempty"`
	CompositeKey    []string        `json:"compositeKey,omitempty"`
	AuthorityLimits []string        `json:"authorityLimits,omitempty"`
	// Table is the database table that stores this element's rows. An empty field
	// means the model declares no persistence mapping for this element, and a reader
	// must then refuse to read rather than guess a name from the identity.
	Table string `json:"table,omitempty"`
	// UniqueConstraints are the attribute sets the model states are unique besides the
	// key. A source can declare uniqueness on a column that is not the primary key, and
	// without this the row check had no way to know it: the key was the only thing it
	// could test for uniqueness.
	UniqueConstraints []UniqueConstraint `json:"uniqueConstraints,omitempty"`
	// ForeignKeys are the references this element's rows make into another element's
	// rows. Without this the row check could not tell that a child value has no parent,
	// so a dangling reference read as ordinary data.
	ForeignKeys []ForeignKeyConstraint `json:"foreignKeys,omitempty"`
}

// UniqueConstraint is one declared attribute set that must not repeat.
type UniqueConstraint struct {
	// Attributes are the attribute identities that together must be unique.
	Attributes []string `json:"attributes"`
}

// ForeignKeyConstraint is one declared reference from this element's rows to another
// element's rows.
type ForeignKeyConstraint struct {
	// Attributes are the attribute identities whose values must exist in the target.
	Attributes []string `json:"attributes"`
	// TargetDataID identifies the Data element the values must exist in.
	TargetDataID string `json:"targetDataId"`
	// TargetAttributes are the target attributes the values are matched against.
	TargetAttributes []string `json:"targetAttributes"`
}

// DataAttribute describes one field of a DataElement.
type DataAttribute struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable,omitempty"`
	Key      bool   `json:"key,omitempty"`
	// Column is the database column that stores this attribute. An empty field means
	// the attribute's identity is used as the column name; the derivation states which
	// names came from an explicit declaration and which fell back to the identity, so a
	// consumer is never left guessing which it got.
	Column string `json:"column,omitempty"`
}

// DataRelation describes a directed or undirected relation between data entities.
//
// Kind is a closed vocabulary: one-to-many, many-to-one, many-to-many,
// one-to-one, lookup. The first two are the same edge read from each end, which
// is why the direction lives in Directed and why the earlier comment listing only
// one-to-many was wrong: the shipped order-system fixture already writes
// many-to-one (#6113). A value outside the set is reported by Validate as
// UNKNOWN_RELATION_KIND.
type DataRelation struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	TargetID string `json:"targetId"`
	Kind     string `json:"kind"`
	Directed bool   `json:"directed,omitempty"`
	Role     string `json:"role,omitempty"`
	// StorageTable is the table that holds this relation's rows, as the declaration
	// states it. Empty means the model declares no storage for the relation, and a reader
	// must not read one rather than guess a name.
	StorageTable string `json:"storageTable,omitempty"`
	// StorageColumns are the columns that hold the relation's source attributes. They are
	// what a read of the relation's rows would select.
	StorageColumns []RelationStorageColumn `json:"storageColumns,omitempty"`
}

// RelationStorageColumn is one column of a relation's storage, holding one source
// attribute of the relation.
type RelationStorageColumn struct {
	SourceAttribute string `json:"sourceAttribute"`
	Column          string `json:"column"`
}

// FunctionElement is a stable Identity for a function in the Function Model.
type FunctionElement struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Description     string              `json:"description,omitempty"`
	Type            string              `json:"type,omitempty"` // e.g. XF200, batch, report, integration
	Operations      []FunctionOperation `json:"operations,omitempty"`
	Invokes         []string            `json:"invokes,omitempty"` // stable function IDs
	AuthorityLimits []string            `json:"authorityLimits,omitempty"`
}

// FunctionOperation records declared or derived CRUD intent for one data target.
type FunctionOperation struct {
	DataID     string `json:"dataId"`
	Operations string `json:"operations"` // subset of C,R,U,D
}

// BusinessElement is a stable Identity for a business element in the Business Model.
type BusinessElement struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Description     string             `json:"description,omitempty"`
	Role            string             `json:"role,omitempty"` // actor, role, organization
	Activities      []BusinessActivity `json:"activities,omitempty"`
	AuthorityLimits []string           `json:"authorityLimits,omitempty"`
}

// BusinessActivity describes one business activity and the functions it uses.
//
// Manual marks an activity a person performs without the system, which is a
// legitimate element of the business model (the method contract keeps a
// Function-less TaskAction). Before this field existed, every such activity was
// reported as a missing Function mapping, so the same state the contract calls
// legitimate was called a gap (#6113).
type BusinessActivity struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	FunctionIDs []string `json:"functionIds,omitempty"`
	Manual      bool     `json:"manual,omitempty"`
}

// CrossReference is a typed, directed or undirected relation between elements.
//
// Kind is a closed vocabulary: business-to-function, function-to-data,
// data-to-data, business-to-data. GenerateCRUDGaps reads only
// function-to-data, so the kind decides behaviour, not just how a row is
// labelled; a value outside the set is reported by Validate as
// UNKNOWN_CROSS_REF_KIND. FromKind and ToKind are the closed element kinds
// business, function, data, reported as UNKNOWN_CROSS_REF_FROM/TO when they do
// not resolve.
type CrossReference struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	FromID   string `json:"fromId"`
	FromKind string `json:"fromKind"`
	ToID     string `json:"toId"`
	ToKind   string `json:"toKind"`
	Role     string `json:"role,omitempty"`
	Directed bool   `json:"directed,omitempty"`
}

// CRUDDefinition records one Function→Data CRUD mapping.
type CRUDDefinition struct {
	ID         string `json:"id"`
	FunctionID string `json:"functionId"`
	DataID     string `json:"dataId"`
	Create     bool   `json:"create,omitempty"`
	Read       bool   `json:"read,omitempty"`
	Update     bool   `json:"update,omitempty"`
	Delete     bool   `json:"delete,omitempty"`
	Source     string `json:"source,omitempty"` // one of crudDefinitionSourceList
}

// Diagnostic is a finding from validation or derivation.
//
// Severity is a closed vocabulary published as diagnosticSeverityList. The
// comment used to list "error | warning | info" as prose, which cannot notice
// when the code stops emitting one of them; the value is a package value so a
// test can pin the set and the counts in ValidationReport can be derived from it
// (#6212, #6244).
type Diagnostic struct {
	Code       string   `json:"code"`
	Severity   string   `json:"severity"` // one of diagnosticSeverityList
	Message    string   `json:"message"`
	SubjectIDs []string `json:"subjectIds,omitempty"`
}

// The closed vocabulary of a Diagnostic's Severity. Validate emits error and
// warning today; info is kept because ValidationReport counts it and a Consumer
// may branch on it, and dropping a value a caller branches on is a contract
// change rather than a cleanup.
// The closed vocabulary of a CRUDDefinition's Source. GenerateCRUDTable writes
// CRUDSourceDerived for a pair it derived from Function.Operations, and a
// CRUDDefinition states its own source; a reader branches on the value to tell a
// stated declaration from a derived one.
const (
	CRUDSourceDeclared = "declared"
	CRUDSourceDerived  = "derived"
	CRUDSourceInferred = "inferred"
)

const (
	SeverityError   = "error"
	SeverityWarning = "warning"
	SeverityInfo    = "info"
)

var (
	diagnosticSeverityList = []string{SeverityError, SeverityWarning, SeverityInfo}
	diagnosticSeverities   = sliceToSet(diagnosticSeverityList)
)

func severityRank(s string) int {
	for i, severity := range diagnosticSeverityList {
		if s == severity {
			return i
		}
	}
	// A severity outside the vocabulary sorts last. Validate does not produce one,
	// and a stored diagnostic is not echoed, so this only affects a hand-built
	// model's own copy.
	return len(diagnosticSeverityList)
}

// ModelFingerprint returns a stable digest for the model content without
// changing the caller's model. The derived fingerprint must not hash itself.
//
// "Model content" excludes the observation and authority fields, so two models
// that differ only in them share a fingerprint:
//   - ThreeElementModel.ModelFingerprint (a stale stamp is not content)
//   - ThreeElementModel.Diagnostics (Validate computes them; a stored copy is
//     an observation, not a declaration)
//   - ThreeElementModel.AuthorityLimits and each DataElement/FunctionElement/
//     BusinessElement AuthorityLimits (authority, not structure)
//
// Every other field IS content: changing a name, an operation, a relation or a
// CRUD definition moves the digest. The CLI exposes this value as
// modelFingerprint so a consumer can tell two model revisions apart.
func ModelFingerprint(model ThreeElementModel) string {
	// These fields describe observation and authority, not the structural
	// model content. Clear them only on the local projection being hashed.
	model.ModelFingerprint = ""
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	if len(model.DataElements) > 0 {
		model.DataElements = append([]DataElement(nil), model.DataElements...)
		for i := range model.DataElements {
			model.DataElements[i].AuthorityLimits = nil
		}
	}
	if len(model.FunctionElements) > 0 {
		model.FunctionElements = append([]FunctionElement(nil), model.FunctionElements...)
		for i := range model.FunctionElements {
			model.FunctionElements[i].AuthorityLimits = nil
		}
	}
	if len(model.BusinessElements) > 0 {
		model.BusinessElements = append([]BusinessElement(nil), model.BusinessElements...)
		for i := range model.BusinessElements {
			model.BusinessElements[i].AuthorityLimits = nil
		}
	}
	b, _ := json.Marshal(model)
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ThreeElementModel is the unified three-element analysis model.
type ThreeElementModel struct {
	SchemaVersion    string            `json:"schemaVersion"`
	Effect           string            `json:"effect"`
	ModelID          string            `json:"modelId"`
	Name             string            `json:"name"`
	Description      string            `json:"description,omitempty"`
	ModelFingerprint string            `json:"modelFingerprint"`
	DataElements     []DataElement     `json:"dataElements"`
	FunctionElements []FunctionElement `json:"functionElements"`
	BusinessElements []BusinessElement `json:"businessElements"`
	CrossReferences  []CrossReference  `json:"crossReferences,omitempty"`
	CRUDDefinitions  []CRUDDefinition  `json:"crudDefinitions,omitempty"`
	Diagnostics      []Diagnostic      `json:"diagnostics,omitempty"`
	AuthorityLimits  []string          `json:"authorityLimits,omitempty"`
}

// NewThreeElementModel creates a minimal valid model.
func NewThreeElementModel(modelID, name string) ThreeElementModel {
	return ThreeElementModel{
		SchemaVersion:   schemaVersion,
		Effect:          EffectReadOnly,
		ModelID:         strings.TrimSpace(modelID),
		Name:            strings.TrimSpace(name),
		AuthorityLimits: []string{"derivation-does-not-authorize-writes", "owner-acceptance-may-be-required"},
	}
}

// Index builds lookup maps by stable ID for each element kind.
// A duplicate ID WITHIN a kind is ambiguous: leave it out of the lookup
// instead of silently selecting the last definition. Validate reports each
// collision as an error. Equal IDs across different kinds remain distinct.
func (m ThreeElementModel) Index() (map[string]DataElement, map[string]FunctionElement, map[string]BusinessElement) {
	data := map[string]DataElement{}
	ambiguousData := map[string]bool{}
	for _, e := range m.DataElements {
		if ambiguousData[e.ID] {
			continue
		}
		if _, exists := data[e.ID]; exists {
			delete(data, e.ID)
			ambiguousData[e.ID] = true
			continue
		}
		data[e.ID] = e
	}
	fn := map[string]FunctionElement{}
	ambiguousFunction := map[string]bool{}
	for _, e := range m.FunctionElements {
		if ambiguousFunction[e.ID] {
			continue
		}
		if _, exists := fn[e.ID]; exists {
			delete(fn, e.ID)
			ambiguousFunction[e.ID] = true
			continue
		}
		fn[e.ID] = e
	}
	bus := map[string]BusinessElement{}
	ambiguousBusiness := map[string]bool{}
	for _, e := range m.BusinessElements {
		if ambiguousBusiness[e.ID] {
			continue
		}
		if _, exists := bus[e.ID]; exists {
			delete(bus, e.ID)
			ambiguousBusiness[e.ID] = true
			continue
		}
		bus[e.ID] = e
	}
	return data, fn, bus
}

// Validate runs structural checks and returns diagnostics.
func (m ThreeElementModel) Validate() []Diagnostic {
	var diags []Diagnostic
	// A declared Effect that names no write authority this package can honour
	// is reported instead of accepted silently. No reader grants or evaluates
	// one, so a model that says "write-allowed" would carry a promise nothing
	// acts on; an empty Effect means the declaration is absent, which is the
	// same state NewThreeElementModel starts from (#6212).
	if m.Effect != "" {
		if _, ok := modelEffects[m.Effect]; !ok {
			diags = append(diags, Diagnostic{
				Code:       "UNKNOWN_MODEL_EFFECT",
				Severity:   SeverityWarning,
				Message:    fmt.Sprintf("model effect %q is not one of %s; no reader in this package grants a write effect, so the declaration is carried and not acted on", m.Effect, strings.Join(modelEffectList, ", ")),
				SubjectIDs: []string{m.ModelID},
			})
		}
	}
	// Detect collisions against the source arrays before looking anything up.
	// Code values are literal so repository-wide diagnostic coverage verifies
	// each public diagnostic contract against its independent test.
	dataPositions := map[string]int{}
	for i, e := range m.DataElements {
		if e.ID == "" {
			continue // EMPTY_DATA_ID is separately diagnosed below.
		}
		if first, exists := dataPositions[e.ID]; exists {
			diags = append(diags, Diagnostic{
				Code:       "DUPLICATE_DATA_ID",
				Severity:   SeverityError,
				Message:    fmt.Sprintf("data id %q is duplicated at positions %d and %d", e.ID, first, i+1),
				SubjectIDs: []string{e.ID},
			})
		} else {
			dataPositions[e.ID] = i + 1
		}
	}
	functionPositions := map[string]int{}
	for i, e := range m.FunctionElements {
		if e.ID == "" {
			continue // EMPTY_FUNCTION_ID is separately diagnosed below.
		}
		if first, exists := functionPositions[e.ID]; exists {
			diags = append(diags, Diagnostic{
				Code:       "DUPLICATE_FUNCTION_ID",
				Severity:   SeverityError,
				Message:    fmt.Sprintf("function id %q is duplicated at positions %d and %d", e.ID, first, i+1),
				SubjectIDs: []string{e.ID},
			})
		} else {
			functionPositions[e.ID] = i + 1
		}
	}
	businessPositions := map[string]int{}
	for i, e := range m.BusinessElements {
		if e.ID == "" {
			continue // EMPTY_BUSINESS_ID is separately diagnosed below.
		}
		if first, exists := businessPositions[e.ID]; exists {
			diags = append(diags, Diagnostic{
				Code:       "DUPLICATE_BUSINESS_ID",
				Severity:   SeverityError,
				Message:    fmt.Sprintf("business id %q is duplicated at positions %d and %d", e.ID, first, i+1),
				SubjectIDs: []string{e.ID},
			})
		} else {
			businessPositions[e.ID] = i + 1
		}
	}
	dataByID, fnByID, busByID := m.Index()

	for _, e := range m.DataElements {
		if e.ID == "" {
			diags = append(diags, Diagnostic{Code: "EMPTY_DATA_ID", Severity: SeverityError, Message: "data element has empty id"})
		}
		if e.Name == "" {
			diags = append(diags, Diagnostic{Code: "EMPTY_DATA_NAME", Severity: SeverityWarning, Message: fmt.Sprintf("data element %q has empty name", e.ID)})
		}
		for _, attr := range e.Attributes {
			if attr.ID == "" {
				diags = append(diags, Diagnostic{Code: "EMPTY_ATTRIBUTE_ID", Severity: SeverityError, Message: fmt.Sprintf("data %q has attribute with empty id", e.ID), SubjectIDs: []string{e.ID}})
			}
			// The type and the key flags are declarations a reader needs, and
			// nothing in this package reads them today: a missing type, or an
			// attribute that is both a primary key and nullable, was accepted
			// silently (#6219). Report them so the document cannot claim a
			// shape the reader would have to guess.
			if strings.TrimSpace(attr.Type) == "" {
				diags = append(diags, Diagnostic{Code: "EMPTY_ATTRIBUTE_TYPE", Severity: SeverityWarning, Message: fmt.Sprintf("data %q attribute %q declares no type", e.ID, attr.ID), SubjectIDs: []string{e.ID, attr.ID}})
			}
			if attr.Key && attr.Nullable {
				diags = append(diags, Diagnostic{Code: "NULLABLE_KEY_ATTRIBUTE", Severity: SeverityWarning, Message: fmt.Sprintf("data %q attribute %q is declared both a key and nullable", e.ID, attr.ID), SubjectIDs: []string{e.ID, attr.ID}})
			}
			// A non-empty type outside the vocabulary is reported: it is a
			// declaration the model states and the implementation has no meaning
			// for, so a reader would have to guess it (#6113).
			if declaredType := strings.TrimSpace(attr.Type); declaredType != "" {
				if _, ok := dataAttributeTypes[declaredType]; !ok {
					diags = append(diags, Diagnostic{Code: "UNKNOWN_ATTRIBUTE_TYPE", Severity: SeverityWarning, Message: fmt.Sprintf("data %q attribute %q declares type %q, which is not one of %s", e.ID, attr.ID, declaredType, strings.Join(dataAttributeTypeList, ", ")), SubjectIDs: []string{e.ID, attr.ID}})
				}
			}
		}
		// A duplicated nested identity is ambiguous the same way a duplicated
		// top-level identity is: two declarations claim one name, and a
		// projection that keeps either one answers for a declaration it did
		// not choose (#6113). Empty ids are reported as empty, not as
		// duplicates of each other.
		attributePositions := map[string]int{}
		for i, attr := range e.Attributes {
			if attr.ID == "" {
				continue
			}
			if first, exists := attributePositions[attr.ID]; exists {
				diags = append(diags, Diagnostic{
					Code:       "DUPLICATE_ATTRIBUTE_ID",
					Severity:   SeverityError,
					Message:    fmt.Sprintf("data %q declares attribute id %q at positions %d and %d", e.ID, attr.ID, first, i+1),
					SubjectIDs: []string{e.ID, attr.ID},
				})
			} else {
				attributePositions[attr.ID] = i + 1
			}
		}
		relationPositions := map[string]int{}
		for i, rel := range e.Relations {
			// A relation is the projection's identity now that DataDataCrossReference
			// carries RelationID (#6118): an empty id leaves a row that names no
			// declaration, so it is reported rather than silently projected.
			if rel.ID == "" {
				diags = append(diags, Diagnostic{
					Code:       "EMPTY_RELATION_ID",
					Severity:   SeverityError,
					Message:    fmt.Sprintf("data %q has relation with empty id at position %d", e.ID, i+1),
					SubjectIDs: []string{e.ID},
				})
				continue
			}
			if first, exists := relationPositions[rel.ID]; exists {
				diags = append(diags, Diagnostic{
					Code:       "DUPLICATE_RELATION_ID",
					Severity:   SeverityError,
					Message:    fmt.Sprintf("data %q declares relation id %q at positions %d and %d", e.ID, rel.ID, first, i+1),
					SubjectIDs: []string{e.ID, rel.ID},
				})
			} else {
				relationPositions[rel.ID] = i + 1
			}
		}
		for _, rel := range e.Relations {
			if rel.TargetID == "" {
				diags = append(diags, Diagnostic{Code: "EMPTY_RELATION_TARGET", Severity: SeverityError, Message: fmt.Sprintf("data relation %q has empty target", rel.ID), SubjectIDs: []string{e.ID, rel.ID}})
			} else if _, ok := dataByID[rel.TargetID]; !ok {
				diags = append(diags, Diagnostic{Code: "UNKNOWN_RELATION_TARGET", Severity: SeverityWarning, Message: fmt.Sprintf("data relation %q targets unknown data %q", rel.ID, rel.TargetID), SubjectIDs: []string{e.ID, rel.TargetID}})
			}
			// Kind decides how a relation is read, and the comment on the type
			// states a closed set. An absent kind is an unknown multiplicity
			// (a loss to report, not a claim outside the vocabulary), while a
			// stated value outside the set is a declaration the model cannot
			// interpret (#6113).
			if rel.Kind == "" {
				diags = append(diags, Diagnostic{Code: "MISSING_RELATION_KIND", Severity: SeverityWarning, Message: fmt.Sprintf("data relation %q on data %q states no kind, so its multiplicity is unknown", rel.ID, e.ID), SubjectIDs: []string{e.ID, rel.ID}})
			} else if _, ok := dataRelationKinds[rel.Kind]; !ok {
				diags = append(diags, Diagnostic{Code: "UNKNOWN_RELATION_KIND", Severity: SeverityWarning, Message: fmt.Sprintf("data relation %q on data %q has kind %q, which is not one of %s", rel.ID, e.ID, rel.Kind, strings.Join(dataRelationKindList, ", ")), SubjectIDs: []string{e.ID, rel.ID}})
			}
		}
		if len(e.CompositeKey) > 0 {
			for _, k := range e.CompositeKey {
				found := false
				for _, attr := range e.Attributes {
					if attr.ID == k {
						found = true
						break
					}
				}
				if !found {
					diags = append(diags, Diagnostic{Code: "COMPOSITE_KEY_MISSING_ATTRIBUTE", Severity: SeverityError, Message: fmt.Sprintf("composite key %q on data %q does not match any attribute", k, e.ID), SubjectIDs: []string{e.ID}})
				}
			}
			// compositeKey and the attribute key flags are two spellings of one
			// logical key (#5844). Order is not compared: only compositeKey can state it.
			member := map[string]bool{}
			for _, k := range e.CompositeKey {
				if member[k] {
					diags = append(diags, Diagnostic{Code: "COMPOSITE_KEY_DUPLICATE_ATTRIBUTE", Severity: SeverityError, Message: fmt.Sprintf("composite key on data %q names %q twice", e.ID, k), SubjectIDs: []string{e.ID}})
				}
				member[k] = true
			}
			flagged, differs := 0, false
			for _, attr := range e.Attributes {
				if attr.Key {
					flagged++
					differs = differs || !member[attr.ID]
				} else if member[attr.ID] && attr.Nullable {
					diags = append(diags, Diagnostic{Code: "NULLABLE_KEY_ATTRIBUTE", Severity: SeverityWarning, Message: fmt.Sprintf("data %q attribute %q is declared both a key and nullable", e.ID, attr.ID), SubjectIDs: []string{e.ID, attr.ID}})
				}
			}
			if flagged > 0 && (differs || flagged != len(member)) {
				diags = append(diags, Diagnostic{Code: "KEY_DECLARATION_MISMATCH", Severity: SeverityWarning, Message: fmt.Sprintf("data %q: compositeKey and the attribute key flags name different attributes", e.ID), SubjectIDs: []string{e.ID}})
			}
		}
	}

	for _, e := range m.FunctionElements {
		if e.ID == "" {
			diags = append(diags, Diagnostic{Code: "EMPTY_FUNCTION_ID", Severity: SeverityError, Message: "function element has empty id"})
		}
		if e.Name == "" {
			diags = append(diags, Diagnostic{Code: "EMPTY_FUNCTION_NAME", Severity: SeverityWarning, Message: fmt.Sprintf("function element %q has empty name", e.ID)})
		}
		for _, op := range e.Operations {
			if _, ok := dataByID[op.DataID]; !ok {
				diags = append(diags, Diagnostic{Code: "UNKNOWN_OPERATION_TARGET", Severity: SeverityError, Message: fmt.Sprintf("function %q operates on unknown data %q", e.ID, op.DataID), SubjectIDs: []string{e.ID, op.DataID}})
			}
			for _, ch := range op.Operations {
				if !strings.Contains("CRUD", strings.ToUpper(string(ch))) {
					diags = append(diags, Diagnostic{Code: "UNKNOWN_OPERATION_LETTER", Severity: SeverityError, Message: fmt.Sprintf("function %q has unknown operation %q on data %q", e.ID, string(ch), op.DataID), SubjectIDs: []string{e.ID, op.DataID}})
				}
			}
		}
		for _, inv := range e.Invokes {
			if _, ok := fnByID[inv]; !ok {
				diags = append(diags, Diagnostic{Code: "UNKNOWN_INVOKE_TARGET", Severity: SeverityWarning, Message: fmt.Sprintf("function %q invokes unknown function %q", e.ID, inv), SubjectIDs: []string{e.ID, inv}})
			}
		}
	}

	for _, e := range m.BusinessElements {
		if e.ID == "" {
			diags = append(diags, Diagnostic{Code: "EMPTY_BUSINESS_ID", Severity: SeverityError, Message: "business element has empty id"})
		}
		if e.Name == "" {
			diags = append(diags, Diagnostic{Code: "EMPTY_BUSINESS_NAME", Severity: SeverityWarning, Message: fmt.Sprintf("business element %q has empty name", e.ID)})
		}
		// An empty role means the declaration is absent; a non-empty one outside
		// the vocabulary is a claim the reader cannot place (#6113).
		if declaredRole := strings.TrimSpace(e.Role); declaredRole != "" {
			if _, ok := businessElementRoles[declaredRole]; !ok {
				diags = append(diags, Diagnostic{Code: "UNKNOWN_BUSINESS_ROLE", Severity: SeverityWarning, Message: fmt.Sprintf("business element %q declares role %q, which is not one of %s", e.ID, declaredRole, strings.Join(businessElementRoleList, ", ")), SubjectIDs: []string{e.ID}})
			}
		}
		for _, act := range e.Activities {
			if act.ID == "" {
				diags = append(diags, Diagnostic{Code: "EMPTY_ACTIVITY_ID", Severity: SeverityError, Message: fmt.Sprintf("business element %q has activity with empty id", e.ID), SubjectIDs: []string{e.ID}})
			}
			for _, fid := range act.FunctionIDs {
				if _, ok := fnByID[fid]; !ok {
					diags = append(diags, Diagnostic{Code: "UNKNOWN_ACTIVITY_FUNCTION", Severity: SeverityWarning, Message: fmt.Sprintf("business activity %q references unknown function %q", act.ID, fid), SubjectIDs: []string{e.ID, act.ID, fid}})
				}
			}
			// `manual` means a person performs the activity WITHOUT the system, so it
			// cannot also name Functions: the two claims contradict. The method contract
			// states this (§35.1: 「人の判断は manual: true の活動とし、Function に対応させない」),
			// and MissingBusinessFunctionMapping already treats the second claim as what
			// makes an activity mapped. Acceptance without a diagnostic let a model
			// assert both at once and have neither claim questioned.
			if act.Manual && len(act.FunctionIDs) > 0 {
				diags = append(diags, Diagnostic{Code: "MANUAL_ACTIVITY_NAMES_FUNCTIONS", Severity: SeverityError, Message: fmt.Sprintf("business activity %q is marked manual but names %d Function(s) (%s); a manual activity is performed without the system, so it cannot also map to Functions", act.ID, len(act.FunctionIDs), strings.Join(act.FunctionIDs, ", ")), SubjectIDs: []string{e.ID, act.ID}})
			}
		}
	}

	for _, ref := range m.CrossReferences {
		if ref.ID == "" {
			diags = append(diags, Diagnostic{Code: "EMPTY_CROSS_REF_ID", Severity: SeverityError, Message: "cross-reference has empty id"})
		}
		// Kind selects behaviour in GenerateCRUDGaps, so an unknown value would
		// make a reference silently ineligible for a rule that reads kinds.
		if _, ok := crossReferenceKinds[ref.Kind]; !ok {
			diags = append(diags, Diagnostic{Code: "UNKNOWN_CROSS_REF_KIND", Severity: SeverityError, Message: fmt.Sprintf("cross-reference %q has kind %q, which is not one of %s", ref.ID, ref.Kind, strings.Join(crossReferenceKindList, ", ")), SubjectIDs: []string{ref.ID}})
		}
		if _, ok := resolveSubject(ref.FromKind, ref.FromID, dataByID, fnByID, busByID); !ok {
			diags = append(diags, Diagnostic{Code: "UNKNOWN_CROSS_REF_FROM", Severity: SeverityWarning, Message: fmt.Sprintf("cross-reference %q from unknown %s/%s", ref.ID, ref.FromKind, ref.FromID), SubjectIDs: []string{ref.ID, ref.FromID}})
		}
		if _, ok := resolveSubject(ref.ToKind, ref.ToID, dataByID, fnByID, busByID); !ok {
			diags = append(diags, Diagnostic{Code: "UNKNOWN_CROSS_REF_TO", Severity: SeverityWarning, Message: fmt.Sprintf("cross-reference %q to unknown %s/%s", ref.ID, ref.ToKind, ref.ToID), SubjectIDs: []string{ref.ID, ref.ToID}})
		}
		// Kind says which two layers the reference connects, and GenerateCRUDGaps
		// BRANCHES on it: it reads only the references whose Kind is
		// "function-to-data". A reference whose endpoints are function/data but whose
		// Kind says something else is therefore silently ineligible for the gap rule,
		// and the same model reports a gap or no gap depending only on the spelling.
		// The endpoints and the Kind are two declarations of the same fact, so they
		// must agree.
		if fromLayer, fromOK := subjectLayer(ref.FromKind); fromOK {
			if toLayer, toOK := subjectLayer(ref.ToKind); toOK {
				if want, hasMapping := crossReferenceKindLayers[ref.Kind]; hasMapping {
					if want.from != fromLayer || want.to != toLayer {
						diags = append(diags, Diagnostic{
							Code:     "CROSS_REF_KIND_CONTRADICTS_ENDPOINTS",
							Severity: SeverityError,
							Message: fmt.Sprintf("cross-reference %q declares kind %q (which connects %s to %s) but its endpoints are %s/%s and %s/%s",
								ref.ID, ref.Kind, want.from, want.to, ref.FromKind, ref.FromID, ref.ToKind, ref.ToID),
							SubjectIDs: []string{ref.ID, ref.FromID, ref.ToID},
						})
					}
				}
			}
		}
	}
	// A declared cross-reference that the derived projection does not show is a
	// declaration nothing acts on: cross-reference derives businessFunction,
	// functionData and dataData from Operations and Activities, so a reference whose
	// edge is not implied by those never reaches the product surface (#6472). Report
	// it as a warning rather than dropping it silently, but only when both endpoints
	// resolve -- otherwise UNKNOWN_CROSS_REF_FROM/TO already names the defect.
	derivedEdges := derivedCrossReferenceEdges(m)
	for _, ref := range m.CrossReferences {
		if _, ok := crossReferenceKinds[ref.Kind]; !ok {
			continue
		}
		if _, ok := resolveSubject(ref.FromKind, ref.FromID, dataByID, fnByID, busByID); !ok {
			continue
		}
		if _, ok := resolveSubject(ref.ToKind, ref.ToID, dataByID, fnByID, busByID); !ok {
			continue
		}
		if derived, ok := derivedEdges[derivedCrossReferenceEdgeKey{ref.Kind, ref.FromID, ref.ToID}]; ok {
			// The edge is projected, so the declaration is not silently dropped.
			// A declared role conflicts only if none of the projected edges
			// with these endpoints carries it. A matching role is not evidence
			// that the declaration selected a unique relation or entered the
			// projection. The projection remains derived (#6548, #6113).
			if conflict := declaredCrossReferenceConflictWithAll(ref, derived); conflict != "" {
				diags = append(diags, Diagnostic{
					Code:       "DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED",
					Severity:   SeverityWarning,
					Message:    fmt.Sprintf("cross-reference %q (%s %s/%s -> %s/%s) declares %s, but the projection derives %s from the DataRelation entries instead, so the declared role does not reach the projection", ref.ID, ref.Kind, ref.FromKind, ref.FromID, ref.ToKind, ref.ToID, conflict, derivedCrossReferenceAttributes(derived)),
					SubjectIDs: []string{ref.ID, ref.FromID, ref.ToID},
				})
			}
			continue
		}
		diags = append(diags, Diagnostic{
			Code:       "DECLARED_CROSS_REF_NOT_PROJECTED",
			Severity:   SeverityWarning,
			Message:    fmt.Sprintf("cross-reference %q (%s %s/%s -> %s/%s) is declared but not implied by any Function operation or Data relation, so cross-reference does not show it", ref.ID, ref.Kind, ref.FromKind, ref.FromID, ref.ToKind, ref.ToID),
			SubjectIDs: []string{ref.ID, ref.FromID, ref.ToID},
		})
	}

	crossRefPositions := map[string]int{}
	for i, ref := range m.CrossReferences {
		if ref.ID == "" {
			continue
		}
		if first, exists := crossRefPositions[ref.ID]; exists {
			diags = append(diags, Diagnostic{
				Code:       "DUPLICATE_CROSS_REF_ID",
				Severity:   SeverityError,
				Message:    fmt.Sprintf("cross-reference id %q is declared at positions %d and %d", ref.ID, first, i+1),
				SubjectIDs: []string{ref.ID},
			})
		} else {
			crossRefPositions[ref.ID] = i + 1
		}
	}

	for _, crud := range m.CRUDDefinitions {
		if _, ok := fnByID[crud.FunctionID]; !ok {
			diags = append(diags, Diagnostic{Code: "UNKNOWN_CRUD_FUNCTION", Severity: SeverityError, Message: fmt.Sprintf("CRUD %q references unknown function %q", crud.ID, crud.FunctionID), SubjectIDs: []string{crud.ID, crud.FunctionID}})
		}
		if _, ok := dataByID[crud.DataID]; !ok {
			diags = append(diags, Diagnostic{Code: "UNKNOWN_CRUD_DATA", Severity: SeverityError, Message: fmt.Sprintf("CRUD %q references unknown data %q", crud.ID, crud.DataID), SubjectIDs: []string{crud.ID, crud.DataID}})
		}
		if !crud.Create && !crud.Read && !crud.Update && !crud.Delete {
			diags = append(diags, Diagnostic{Code: "EMPTY_CRUD_DEFINITION", Severity: SeverityWarning, Message: fmt.Sprintf("CRUD %q has no operations", crud.ID), SubjectIDs: []string{crud.ID}})
		}
		// The source decides what the row's label means, so it is closed. An
		// absent source keeps the historical default; a stated one outside the
		// vocabulary is reported (#6113).
		if declaredSource := strings.TrimSpace(crud.Source); declaredSource != "" {
			if _, ok := crudDefinitionSources[declaredSource]; !ok {
				diags = append(diags, Diagnostic{Code: "UNKNOWN_CRUD_SOURCE", Severity: SeverityWarning, Message: fmt.Sprintf("CRUD %q declares source %q, which is not one of %s", crud.ID, declaredSource, strings.Join(crudDefinitionSourceList, ", ")), SubjectIDs: []string{crud.ID}})
			}
		}
	}
	crudPositions := map[string]int{}
	for i, crud := range m.CRUDDefinitions {
		if crud.ID == "" {
			continue
		}
		if first, exists := crudPositions[crud.ID]; exists {
			diags = append(diags, Diagnostic{
				Code:       "DUPLICATE_CRUD_ID",
				Severity:   SeverityError,
				Message:    fmt.Sprintf("CRUD definition id %q is declared at positions %d and %d", crud.ID, first, i+1),
				SubjectIDs: []string{crud.ID},
			})
		} else {
			crudPositions[crud.ID] = i + 1
		}
	}

	sort.Slice(diags, func(i, j int) bool {
		if diags[i].Severity != diags[j].Severity {
			return severityRank(diags[i].Severity) < severityRank(diags[j].Severity)
		}
		return diags[i].Code < diags[j].Code
	})
	return diags
}

// subjectLayer returns the layer a subject kind names, for comparing a reference's
// Kind with its endpoints.
func subjectLayer(kind string) (string, bool) {
	switch kind {
	case "data", "function", "business":
		return kind, true
	}
	return "", false
}

func resolveSubject(kind, id string, data map[string]DataElement, fn map[string]FunctionElement, bus map[string]BusinessElement) (string, bool) {
	switch kind {
	case "data":
		_, ok := data[id]
		return "data", ok
	case "function":
		_, ok := fn[id]
		return "function", ok
	case "business":
		_, ok := bus[id]
		return "business", ok
	}
	return kind, false
}

// CopyDiagnostics returns a model with diagnostics replaced.
func (m ThreeElementModel) CopyDiagnostics(diags []Diagnostic) ThreeElementModel {
	m.Diagnostics = diags
	return m
}

// UnusedData returns data IDs that no Function reaches.
//
// "Reaches" is every declared business reference: a Function.Operations entry,
// an explicit CRUDDefinition whose Function resolves, a DataRelation to the
// element, or a CrossReference ending at it. A physical ForeignKeys entry is
// not counted: obligations and the row check deal with it (#6113), so an
// element listed here may still be the target of a foreign key.
// Reporting only the Function and CRUD paths made one model answer two ways:
// a Data element that a DataRelation points at was "unused" here while
// AnalyzeImpact listed the same relation as a dependency (#6113).
//
// A declared CrossReference counts as a reach EVEN WHEN the cross-reference
// projection does not show it: Validate warns about that case as
// DECLARED_CROSS_REF_NOT_PROJECTED (#6472). So an element can be absent from
// this list and still be absent from every projection. That is the reverse
// direction of section 29.1's rule: "no reference observed" is not "not used",
// and "a reference exists" is not "it is projected".
//
// This is a statement about the model document, not about the application:
// the method contract's section 29.1 separates "no reference observed" from
// "not used", and a model file cannot close the sources, runtime, or
// disclosure a "not used" claim would need. A Consumer must not promote this
// list to a deletion or a runtime-freedom conclusion.
func (m ThreeElementModel) UnusedData() []string {
	_, fnByID, _ := m.Index()
	used := map[string]bool{}
	for _, fn := range fnByID {
		for _, op := range fn.Operations {
			used[op.DataID] = true
		}
	}
	// An explicit-only CRUD mapping is still a Function→Data reference.
	// Only a uniquely resolved Function proves usage; unknown/ambiguous
	// Function IDs must not hide an otherwise unused Data element.
	for _, crud := range m.CRUDDefinitions {
		if _, ok := fnByID[crud.FunctionID]; ok {
			used[crud.DataID] = true
		}
	}
	// A relation is a declared reference to the target. Counting only the
	// Function and CRUD paths made the same Data element unused in this
	// projection and a dependency in AnalyzeImpact.
	for _, d := range m.DataElements {
		for _, rel := range d.Relations {
			if rel.TargetID != "" {
				used[rel.TargetID] = true
			}
		}
	}
	for _, ref := range m.CrossReferences {
		// Only a reference that names Data as its target is a Data reference.
		// Counting by ToID alone would let two elements of different kinds
		// share an id and mark the Data one used by a reference that points at
		// the other kind (#6113).
		if ref.ToKind == "data" && ref.ToID != "" {
			used[ref.ToID] = true
		}
	}
	var out []string
	for _, d := range m.DataElements {
		if !used[d.ID] {
			out = append(out, d.ID)
		}
	}
	sort.Strings(out)
	return out
}

// UnreferencedFunctions returns function IDs not invoked by any business activity.
func (m ThreeElementModel) UnreferencedFunctions() []string {
	_, fnByID, busByID := m.Index()
	referenced := map[string]bool{}
	for _, bus := range busByID {
		for _, act := range bus.Activities {
			for _, fid := range act.FunctionIDs {
				referenced[fid] = true
			}
		}
	}
	var out []string
	for id := range fnByID {
		if !referenced[id] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// MissingBusinessFunctionMapping returns business activities that declare no
// Function and are not marked manual.
//
// An activity with no Function can be a manual step, which the method contract
// keeps as a legitimate element. Reporting every such activity as a missing
// mapping told a Consumer that a correct business model had a gap, so an
// activity is reported here only when it is neither linked to a Function nor
// declared manual (#6113).
func (m ThreeElementModel) MissingBusinessFunctionMapping() []string {
	_, _, busByID := m.Index()
	var out []string
	for _, bus := range busByID {
		for _, act := range bus.Activities {
			if len(act.FunctionIDs) == 0 && !act.Manual {
				out = append(out, act.ID)
			}
		}
	}
	sort.Strings(out)
	return out
}

// ContradictoryCRUDs returns every later CRUD definition whose operation
// flags conflict with the preceding definition for the same Function/Data pair.
// Keep source order and the source definition intact; never silently choose a
// winning definition when constructing validation evidence.
func (m ThreeElementModel) ContradictoryCRUDs() []CRUDDefinition {
	type pair struct{ fn, data string }
	best := map[pair]CRUDDefinition{}
	var conflicts []CRUDDefinition
	for _, crud := range m.CRUDDefinitions {
		key := pair{crud.FunctionID, crud.DataID}
		if prev, ok := best[key]; ok {
			if prev.Create != crud.Create || prev.Read != crud.Read || prev.Update != crud.Update || prev.Delete != crud.Delete {
				conflicts = append(conflicts, crud)
			}
		}
		best[key] = crud
	}
	return conflicts
}

// OpposingCRUDPairs returns the Function/Data pairs where a declared CRUD
// definition and the intent in Function.Operations genuinely contradict each
// other: each side asserts an operation the other does not.
//
// A one-sided difference is not reported. When the declared operations are a
// subset of the Function intent, or the Function intent is a subset of the
// declared operations, the narrower side denies nothing the wider side claims,
// so an ordinary model that simply records Read alongside a write is not
// forced into review. Both sides remain source facts; this reports the
// disagreement and never decides which side wins.
//
// The answer depends only on the pair and the two intents, never on the order
// in which declarations appear, so reordering cannot hide a finding.
func (m ThreeElementModel) OpposingCRUDPairs() [][2]string {
	type pair struct{ fn, data string }
	derived := map[pair]string{}
	for _, fn := range m.FunctionElements {
		for _, op := range fn.Operations {
			key := pair{fn.ID, op.DataID}
			derived[key] += strings.ToUpper(op.Operations)
		}
	}
	normalized := map[pair]string{}
	for key, intent := range derived {
		normalized[key] = normalizeOperations(intent)
	}
	opposing := map[pair]bool{}
	for _, crud := range m.CRUDDefinitions {
		key := pair{crud.FunctionID, crud.DataID}
		intent, ok := normalized[key]
		if !ok {
			continue
		}
		if operationsMutuallyOppose(operationsForCRUD(crud), intent) {
			opposing[key] = true
		}
	}
	out := make([][2]string, 0, len(opposing))
	for key := range opposing {
		out = append(out, [2]string{key.fn, key.data})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][0] != out[j][0] {
			return out[i][0] < out[j][0]
		}
		return out[i][1] < out[j][1]
	})
	return out
}

// operationsMutuallyOppose reports whether neither operation set contains the
// other. Inputs are already normalized to C,R,U,D order, so equal intent never
// opposes and a pure narrowing or widening never opposes.
//
// An operation set that asserts nothing is a special case: it is a subset of
// every set, so the subset rule alone would let an empty declaration silently
// erase a declared operation set. A declaration that grants nothing opposes any
// non-empty intent it overrides, because the override removes every operation
// the Function declared and says so with no operations at all.
func operationsMutuallyOppose(a, b string) bool {
	if a == "" && b != "" {
		return true
	}
	if b == "" && a != "" {
		return true
	}
	return !operationsSubset(a, b) && !operationsSubset(b, a)
}

func operationsSubset(a, b string) bool {
	for _, ch := range a {
		if !strings.ContainsRune(b, ch) {
			return false
		}
	}
	return true
}

// UnknownDependencies returns function invokes that reference nonexistent functions.
func (m ThreeElementModel) UnknownDependencies() [][2]string {
	_, fnByID, _ := m.Index()
	var out [][2]string
	for _, fn := range fnByID {
		for _, inv := range fn.Invokes {
			if _, ok := fnByID[inv]; !ok {
				out = append(out, [2]string{fn.ID, inv})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][0] != out[j][0] {
			return out[i][0] < out[j][0]
		}
		return out[i][1] < out[j][1]
	})
	return out
}

// SameNameConflicts returns IDs that share a name across different elements of the same kind.
func (m ThreeElementModel) SameNameConflicts() map[string][]string {
	byName := map[string][]string{}
	add := func(kind string, elements []struct{ id, name string }) {
		for _, e := range elements {
			if e.id == "" || e.name == "" {
				continue
			}
			key := kind + ":" + strings.ToLower(e.name)
			byName[key] = append(byName[key], e.id)
		}
	}
	var dataNames []struct{ id, name string }
	for _, d := range m.DataElements {
		dataNames = append(dataNames, struct{ id, name string }{d.ID, d.Name})
	}
	var fnNames []struct{ id, name string }
	for _, f := range m.FunctionElements {
		fnNames = append(fnNames, struct{ id, name string }{f.ID, f.Name})
	}
	var busNames []struct{ id, name string }
	for _, b := range m.BusinessElements {
		busNames = append(busNames, struct{ id, name string }{b.ID, b.Name})
	}
	add("data", dataNames)
	add("function", fnNames)
	add("business", busNames)
	out := map[string][]string{}
	for key, ids := range byName {
		if len(ids) > 1 {
			out[key] = ids
		}
	}
	return out
}

// derivedCrossReferenceEdge carries the comparable role of one projected edge.
// Endpoints alone cannot tell a declaration that agrees from one that
// contradicts (#6548). Directed is not compared because presence is not known.
type derivedCrossReferenceEdge struct {
	role string
	// comparable is true only when the projection for this kind actually states
	// the attributes this struct carries. A declaration for a kind whose
	// projection carries none has nothing to contradict, and comparing against a
	// zero value would turn every such declaration into a false conflict
	// (#6548).
	comparable bool
}

// derivedCrossReferenceEdgeKey is the endpoint identity of a derived edge.
type derivedCrossReferenceEdgeKey struct {
	kind, from, to string
}

// derivedCrossReferenceEdges returns the edges the cross-reference subcommand
// projects: the business-to-function, function-to-data and data-to-data edges the
// three generators derive. A declared business-to-data reference is never derived
// directly (business to data goes through a function chain), so it is absent from
// this map by construction.
//
// Only data-to-data carries comparable attributes in the projection; the other
// two kinds have no `directed` or `role` field to contradict, so their derived
// value is the zero struct. Every parallel edge is retained in its endpoint group.
//
// declaredCrossReferenceConflict names the way a declared cross-reference
// disagrees with the derived entry it matches, or "" when the declaration agrees.
//
// Only data-to-data has attributes a declaration can contradict; the other
// derived kinds have no `directed` or `role` in the projection, so nothing to
// compare and the empty result means "no conflict".
func declaredCrossReferenceConflict(ref CrossReference, derived derivedCrossReferenceEdge) string {
	if !derived.comparable {
		// The projection for this kind states neither `role` nor `directed`, so
		// the declaration contradicts nothing.
		return ""
	}
	// Only a role the author actually stated is compared, and only when the
	// projection derives a different one. Two directions are deliberately not
	// conflicts:
	//
	//   - An empty declared role against a derived role. The author stated no
	//     role, and the projected role comes from the DataRelation, a different
	//     declaration. Reporting that would say the author claimed something
	//     they did not.
	//   - `directed` at all. `CrossReference.Directed` is
	//     `json:"directed,omitempty"`, so an author who writes nothing decodes to
	//     the same `false` as one who writes `directed: false`: the model cannot
	//     tell them apart, and comparing it would report a contradiction the
	//     author never stated.
	if strings.TrimSpace(ref.Role) == "" {
		return ""
	}
	if strings.TrimSpace(ref.Role) != derived.role {
		return fmt.Sprintf("role=%q", ref.Role)
	}
	return ""
}

// derivedCrossReferenceAttributes states what the projection derives, in the
// same `name=value` form declaredCrossReferenceConflict uses, so the two halves
// of the message can be read against each other.
func derivedCrossReferenceAttributes(derived []derivedCrossReferenceEdge) string {
	seen := map[string]bool{}
	var roles []string
	for _, edge := range derived {
		if !seen[edge.role] {
			roles = append(roles, edge.role)
			seen[edge.role] = true
		}
	}
	sort.Strings(roles)
	for i, role := range roles {
		roles[i] = fmt.Sprintf("role=%q", role)
	}
	return strings.Join(roles, ", ")
}

// declaredCrossReferenceConflictWithAll reports a contradiction only when all
// candidates disagree. A declaration has endpoint identity, not a relation ID.
func declaredCrossReferenceConflictWithAll(ref CrossReference, derived []derivedCrossReferenceEdge) string {
	conflict := ""
	for _, edge := range derived {
		conflict = declaredCrossReferenceConflict(ref, edge)
		if conflict == "" {
			return ""
		}
	}
	return conflict
}

func derivedCrossReferenceEdges(m ThreeElementModel) map[derivedCrossReferenceEdgeKey][]derivedCrossReferenceEdge {
	edges := map[derivedCrossReferenceEdgeKey][]derivedCrossReferenceEdge{}
	for _, entry := range GenerateBusinessFunctionCrossReference(m) {
		key := derivedCrossReferenceEdgeKey{"business-to-function", entry.BusinessID, entry.FunctionID}
		edges[key] = append(edges[key], derivedCrossReferenceEdge{})
	}
	for _, entry := range GenerateFunctionDataCrossReference(m) {
		key := derivedCrossReferenceEdgeKey{"function-to-data", entry.FunctionID, entry.DataID}
		edges[key] = append(edges[key], derivedCrossReferenceEdge{})
	}
	for _, entry := range GenerateDataDataCrossReference(m) {
		key := derivedCrossReferenceEdgeKey{"data-to-data", entry.SourceID, entry.TargetID}
		edges[key] = append(edges[key], derivedCrossReferenceEdge{
			role:       entry.Role,
			comparable: true,
		})
	}
	return edges
}
