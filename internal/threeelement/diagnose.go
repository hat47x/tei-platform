package threeelement

import (
	"sort"
	"strings"
)

// Diagnose: turn a validation report into something a developer can act on.
//
// Validate already names a code, a severity, a message and the SubjectIDs a
// finding is about. What it does not say is which *kind* of declaration the
// subject is and what the next edit would be. A developer reading `ok:false`
// otherwise has to open the model and guess.
//
// The next action is derived from the code, deterministically, and only from the
// code: this projection does not read a Provider, does not know whether the
// developer wants to rename or remove, and does not pick an implementation. So
// every action is phrased as "this declaration is the problem; here is the field
// to look at", never as "do this and it will pass".
//
// What it must not be read as: a fix. Applying the named edit is the developer's
// work, and the result must be re-validated.

// DiagnosisSubject is one declaration a diagnostic is about, resolved to the kind
// of element it names.
type DiagnosisSubject struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	// Declared says whether the model declares this ID under this kind. A finding
	// that names an ID the model does not declare is about a reference, not an
	// element, and the distinction is what tells a developer whether to edit
	// something or add something.
	Declared bool `json:"declared"`
}

// Diagnosis is one diagnostic with its subjects resolved and a next action.
type Diagnosis struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	// Subjects is the diagnostic's SubjectIDs, each resolved to the element kind
	// the model declares them under. An ID the model does not declare keeps an
	// empty kind, so a dangling reference is not mistaken for a declaration.
	Subjects []DiagnosisSubject `json:"subjects"`
	// NextAction is the field or declaration to look at. It is derived from the
	// code alone and is not a promise that the edit makes the model valid.
	NextAction string `json:"nextAction"`
}

// DiagnosisReport is the actionable view of one model's validation.
type DiagnosisReport struct {
	SchemaVersion    string      `json:"schemaVersion"`
	ModelID          string      `json:"modelId"`
	ModelFingerprint string      `json:"modelFingerprint"`
	OK               bool        `json:"ok"`
	ErrorCount       int         `json:"errorCount"`
	WarningCount     int         `json:"warningCount"`
	Diagnoses        []Diagnosis `json:"diagnoses"`
	// ByCode counts the findings per code, so a caller can tell "no findings" from
	// "one code repeated twenty times".
	ByCode          map[string]int `json:"byCode"`
	NotCovered      []string       `json:"notCovered"`
	AuthorityLimits []string       `json:"authorityLimits"`
}

// Diagnostic diagnosis schema version, distinct from the model's own version.
const diagnosisSchemaVersion = "tei.three-element.diagnoses/v0"

// What diagnosing does not judge. They are values, not prose.
const (
	// DiagnosisNotCoveredFix: naming the field to look at is not a fix, and the
	// result must be re-validated.
	DiagnosisNotCoveredFix = "the-fix-itself"
	// DiagnosisNotCoveredIntent: the projection cannot know whether the developer
	// means to rename, remove or add.
	DiagnosisNotCoveredIntent = "the-developers-intent"
	// DiagnosisNotCoveredRuntime: no database or provider is read.
	DiagnosisNotCoveredRuntime = "runtime-state"
	// DiagnosisNotCoveredSemantics: a valid model is not an accepted one.
	DiagnosisNotCoveredSemantics = "meaning-acceptance"
)

// nextActions maps every diagnostic code to the field or declaration a developer
// should look at. It is a total map over the codes Validate emits: a code with no
// entry is reported by DiagnoseModel as unreachable rather than silently given a
// generic sentence, because a generic sentence teaches a developer nothing.
var nextActions = map[string]string{
	"UNKNOWN_ATTRIBUTE_TYPE":                    "dataElements[].attributes[].type: set it to one of the published attribute types, or remove the attribute",
	"EMPTY_ATTRIBUTE_TYPE":                      "dataElements[].attributes[].type: state the type",
	"NULLABLE_KEY_ATTRIBUTE":                    "dataElements[].attributes[].nullable: a key attribute must be required, so clear nullable",
	"DUPLICATE_ATTRIBUTE_ID":                    "dataElements[].attributes[].id: two attributes of one Data share this id",
	"EMPTY_ATTRIBUTE_ID":                        "dataElements[].attributes[].id: state an id",
	"COMPOSITE_KEY_MISSING_ATTRIBUTE":           "dataElements[].compositeKey: it names an attribute this Data does not declare",
	"COMPOSITE_KEY_DUPLICATE_ATTRIBUTE":         "dataElements[].compositeKey: name each attribute once",
	"KEY_DECLARATION_MISMATCH":                  "dataElements[].compositeKey and attributes[].key: make both name the same attributes, or state only one of them",
	"DUPLICATE_DATA_ID":                         "dataElements[].id: two Data elements share this id",
	"EMPTY_DATA_ID":                             "dataElements[].id: state an id",
	"EMPTY_DATA_NAME":                           "dataElements[].name: state a name",
	"UNKNOWN_RELATION_KIND":                     "dataElements[].relations[].kind: set it to one of the published relation kinds",
	"MISSING_RELATION_KIND":                     "dataElements[].relations[].kind: state the kind",
	"EMPTY_RELATION_ID":                         "dataElements[].relations[].id: state an id",
	"EMPTY_RELATION_TARGET":                     "dataElements[].relations[].targetId: state the target",
	"UNKNOWN_RELATION_TARGET":                   "dataElements[].relations[].targetId: it names a Data element the model does not declare",
	"DUPLICATE_RELATION_ID":                     "dataElements[].relations[].id: two relations of one Data share this id",
	"UNKNOWN_INVOKE_TARGET":                     "functionElements[].invokes: it names a Function the model does not declare",
	"UNKNOWN_OPERATION_LETTER":                  "functionElements[].operations[].operations: use only C, R, U and D",
	"UNKNOWN_OPERATION_TARGET":                  "functionElements[].operations[].dataId: it names a Data element the model does not declare",
	"DUPLICATE_FUNCTION_ID":                     "functionElements[].id: two Function elements share this id",
	"EMPTY_FUNCTION_ID":                         "functionElements[].id: state an id",
	"EMPTY_FUNCTION_NAME":                       "functionElements[].name: state a name",
	"UNKNOWN_BUSINESS_ROLE":                     "businessElements[].role: set it to one of the published roles",
	"DUPLICATE_BUSINESS_ID":                     "businessElements[].id: two Business elements share this id",
	"EMPTY_BUSINESS_ID":                         "businessElements[].id: state an id",
	"EMPTY_BUSINESS_NAME":                       "businessElements[].name: state a name",
	"EMPTY_ACTIVITY_ID":                         "businessElements[].activities[].id: state an id",
	"UNKNOWN_ACTIVITY_FUNCTION":                 "businessElements[].activities[].functionIds: it names a Function the model does not declare",
	"MANUAL_ACTIVITY_NAMES_FUNCTIONS":           "businessElements[].activities: an activity is manual or names Functions, not both",
	"UNKNOWN_CROSS_REF_KIND":                    "crossReferences[].kind: set it to one of the published cross-reference kinds",
	"CROSS_REF_KIND_CONTRADICTS_ENDPOINTS":      "crossReferences[].kind: it disagrees with fromKind/toKind",
	"UNKNOWN_CROSS_REF_FROM":                    "crossReferences[].fromId: it names an element the model does not declare under fromKind",
	"UNKNOWN_CROSS_REF_TO":                      "crossReferences[].toId: it names an element the model does not declare under toKind",
	"DUPLICATE_CROSS_REF_ID":                    "crossReferences[].id: two cross references share this id",
	"EMPTY_CROSS_REF_ID":                        "crossReferences[].id: state an id",
	"DECLARED_CROSS_REF_NOT_PROJECTED":          "crossReferences[]: this declaration has no derived edge, so the projections cannot show it",
	"DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED": "crossReferences[].role: the declared role disagrees with the derived edge",
	"UNKNOWN_CRUD_FUNCTION":                     "crudDefinitions[].functionId: it names a Function the model does not declare",
	"UNKNOWN_CRUD_DATA":                         "crudDefinitions[].dataId: it names a Data element the model does not declare",
	"UNKNOWN_CRUD_SOURCE":                       "crudDefinitions[].source: set it to one of the published sources",
	"DUPLICATE_CRUD_ID":                         "crudDefinitions[].id: two CRUD definitions share this id",
	"EMPTY_CRUD_DEFINITION":                     "crudDefinitions[]: a definition states no operation",
	"UNKNOWN_MODEL_EFFECT":                      "effect: no reader in this package grants a write effect, so state read-only or omit it",
}

// DiagnoseModel lists each finding with the declarations it is about and the
// field to look at next.
//
// The order is deterministic (severity, then code, then subjects) so two runs on
// the same model produce the same document.
func DiagnoseModel(model ThreeElementModel) DiagnosisReport {
	report := ValidateModel(model)

	out := DiagnosisReport{
		SchemaVersion:    diagnosisSchemaVersion,
		ModelID:          model.ModelID,
		ModelFingerprint: ModelFingerprint(model),
		OK:               report.OK,
		ErrorCount:       report.ErrorCount,
		WarningCount:     report.WarningCount,
		Diagnoses:        make([]Diagnosis, 0, len(report.Diagnostics)),
		ByCode:           map[string]int{},
		NotCovered: []string{
			DiagnosisNotCoveredFix,
			DiagnosisNotCoveredIntent,
			DiagnosisNotCoveredRuntime,
			DiagnosisNotCoveredSemantics,
		},
		AuthorityLimits: []string{
			"a-named-field-is-where-to-look-not-a-proof-that-editing-it-fixes-the-model",
			"the-projection-does-not-know-whether-the-developer-means-to-rename-remove-or-add",
			"a-valid-model-is-not-an-accepted-meaning",
			"re-validate-after-every-edit",
		},
	}

	// The table is checked against the codes this model actually emitted, so a code
	// added to Validate cannot lose its guidance silently. The unregistered ones are
	// reported as such in each diagnosis below; they are NOT counted here, because
	// the loop that builds the diagnoses counts every code once. Counting them here
	// as well made an unregistered code appear twice in ByCode, which would have
	// reported two findings where the model had one.
	unregistered := map[string]bool{}
	for _, diagnostic := range report.Diagnostics {
		if _, ok := nextActions[diagnostic.Code]; !ok {
			unregistered[diagnostic.Code] = true
		}
	}
	if report.OK && len(report.Diagnostics) == 0 {
		// Nothing to diagnose. The limits still travel, so a consumer that reads
		// only the list does not conclude the model is accepted.
		return out
	}

	for _, diagnostic := range report.Diagnostics {
		d := Diagnosis{
			Code:       diagnostic.Code,
			Severity:   diagnostic.Severity,
			Message:    diagnostic.Message,
			NextAction: nextActions[diagnostic.Code],
		}
		if d.NextAction == "" {
			// An unregistered code is reported as such; a generic sentence would
			// hide that the table fell behind the codes Validate emits.
			if unregistered[diagnostic.Code] {
				d.NextAction = "no next action is registered for " + diagnostic.Code + "; the diagnose table is behind the emitted codes"
			}
		}
		for _, id := range diagnostic.SubjectIDs {
			subject := DiagnosisSubject{ID: id}
			if kind, ok := elementKindOf(model, id); ok {
				subject.Kind = kind
				subject.Declared = true
			}
			d.Subjects = append(d.Subjects, subject)
		}
		out.Diagnoses = append(out.Diagnoses, d)
		out.ByCode[d.Code]++
	}

	sort.SliceStable(out.Diagnoses, func(i, j int) bool {
		a, b := out.Diagnoses[i], out.Diagnoses[j]
		if a.Severity != b.Severity {
			// Errors before warnings, so a developer reads the blocking findings first.
			return a.Severity == SeverityError && b.Severity != SeverityError
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return subjectKey(a.Subjects) < subjectKey(b.Subjects)
	})
	return out
}

// elementKindOf reports the kind the model declares one id under. The same id can
// exist under more than one kind, so the answer names the first kind found and
// leaves ambiguity to Validate, which reports duplicate identities.
func elementKindOf(model ThreeElementModel, id string) (string, bool) {
	// Top-level elements first: an id that is an element is named as one.
	for _, data := range model.DataElements {
		if data.ID == id {
			return "data", true
		}
	}
	for _, function := range model.FunctionElements {
		if function.ID == id {
			return "function", true
		}
	}
	for _, business := range model.BusinessElements {
		if business.ID == id {
			return "business", true
		}
	}
	// Then the declarations a diagnostic also names: an attribute of any Data, a
	// relation, a CRUD definition, an activity of any Business. Reporting these as
	// undeclared was a false negative — the model declares them, as parts of a
	// container — so it told a developer to add something that already exists.
	for _, data := range model.DataElements {
		for _, attribute := range data.Attributes {
			if attribute.ID == id {
				return "attribute", true
			}
		}
		for _, relation := range data.Relations {
			if relation.ID == id {
				return "relation", true
			}
		}
	}
	for _, crud := range model.CRUDDefinitions {
		if crud.ID == id {
			return "crud", true
		}
	}
	for _, business := range model.BusinessElements {
		for _, activity := range business.Activities {
			if activity.ID == id {
				return "activity", true
			}
		}
	}
	return "", false
}

// DiagnosisSubjectKinds returns the closed set of kinds a diagnosis subject can
// resolve to. An id the model does not declare resolves to none of them and keeps
// an empty kind.
func DiagnosisSubjectKinds() []string {
	return []string{"data", "function", "business", "attribute", "relation", "crud", "activity"}
}

// subjectKey renders subjects for the stable sort.
func subjectKey(subjects []DiagnosisSubject) string {
	var parts []string
	for _, subject := range subjects {
		parts = append(parts, subject.Kind+":"+subject.ID)
	}
	return strings.Join(parts, ",")
}

// UnregisteredDiagnosticCodes returns the diagnostic codes DiagnoseModel has no
// next action for. The package's tests require it to be empty, so a code added to
// Validate cannot silently lose its guidance.
func UnregisteredDiagnosticCodes() []string {
	var codes []string
	for _, model := range []ThreeElementModel{{}, NewThreeElementModel("probe", "Probe")} {
		for _, diagnostic := range ValidateModel(model).Diagnostics {
			if _, ok := nextActions[diagnostic.Code]; !ok {
				codes = append(codes, diagnostic.Code)
			}
		}
	}
	return codes
}
