package realization

import (
	"fmt"
	"strings"

	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/query"
)

// storedProcedureRealizationKind and databaseFunctionRealizationKind are the
// labels the two callable forms use in validation errors and plan entries.
const (
	storedProcedureRealizationKind  = "Contract Query stored procedure realization"
	databaseFunctionRealizationKind = "Contract Query database function realization"
)

// ContractQueryCallable is the physical identity of an existing database
// procedure or function. The schema is optional because some providers resolve
// an unqualified name; the name is the object the database itself holds and
// TEI neither generates nor renames it.
type ContractQueryCallable struct {
	Schema string `json:"schema,omitempty"`
	Name   string `json:"name"`
}

// Valid reports whether the callable has a usable name. Whitespace, quotes and
// parentheses are refused because a callable name is an identifier, not a call
// expression: the argument list comes from the declared input mappings.
func (c ContractQueryCallable) Valid() bool {
	if strings.TrimSpace(c.Name) == "" || c.Name != strings.TrimSpace(c.Name) {
		return false
	}
	if strings.ContainsAny(c.Name, " \t\r\n\"'`()") {
		return false
	}
	if strings.ContainsAny(c.Schema, " \t\r\n\"'`()") {
		return false
	}
	return true
}

// Identity is the physical object name a reader can look up in the database.
func (c ContractQueryCallable) Identity() string {
	if c.Schema == "" {
		return c.Name
	}
	return c.Schema + "." + c.Name
}

// ParseContractQueryCallable reads "schema.name" or "name" as the physical
// object identity. It does not accept a call expression or an argument list:
// inputs are mapped separately so no argument order is inferred from text.
func ParseContractQueryCallable(text string) (ContractQueryCallable, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ContractQueryCallable{}, fmt.Errorf("callable object name is empty")
	}
	if strings.ContainsAny(trimmed, " \t\r\n\"'`()") {
		return ContractQueryCallable{}, fmt.Errorf("callable object name %q must be a bare object name, not a call expression", text)
	}
	if index := strings.LastIndex(trimmed, "."); index >= 0 {
		if strings.Count(trimmed, ".") > 1 {
			return ContractQueryCallable{}, fmt.Errorf("callable object name %q has more than one qualifier; write schema.name", text)
		}
		if index == 0 || index == len(trimmed)-1 {
			return ContractQueryCallable{}, fmt.Errorf("callable object name %q has an empty schema or name part", text)
		}
		return ContractQueryCallable{Schema: trimmed[:index], Name: trimmed[index+1:]}, nil
	}
	return ContractQueryCallable{Name: trimmed}, nil
}

// ContractQueryCallableRealization binds one existing stored procedure or
// database function to one Database Contract Query.
//
// The database object is the authority for the execution body; the Workspace
// declares only how the Contract Query's inputs reach the object's parameters
// and how its raw result columns reach Semantic attributes. TEI does not
// inspect, regenerate or rewrite the object body, so a declaration here is a
// reuse decision, not a claim that the body matches the Query semantically.
type ContractQueryCallableRealization struct {
	Target        ContractQueryTarget                  `json:"target"`
	Provider      environment.DatabaseProvider         `json:"provider"`
	Form          DBExecutionForm                      `json:"form"`
	Callable      ContractQueryCallable                `json:"callable"`
	Inputs        []ContractQueryInputParameterMapping `json:"inputs,omitempty"`
	ResultColumns []query.ResultColumnMapping          `json:"resultColumns,omitempty"`
	// AssetRevision is a declaration about the revision of the database object
	// this realization reuses. An empty value means the Workspace does not
	// declare one; it is not evidence that the object is current.
	AssetRevision string `json:"assetRevision,omitempty"`
	// ContractRevision is the Contract Query signature digest the database
	// object was authored against. An empty value means "not declared": drift
	// cannot be decided from it and the plan reports the state as unbound.
	ContractRevision string `json:"contractRevision,omitempty"`
}

// Identity keeps the target, the form and the provider apart. A procedure and
// a function that happen to serve the same Query therefore never collide, and
// SQL-body revisions cannot rename this realization.
func (r ContractQueryCallableRealization) Identity() string {
	return r.Target.Identity() + "/" + string(r.Form) + "/" + string(r.Provider)
}

// kind returns the label for validation errors and plan entries.
func (r ContractQueryCallableRealization) kind() string {
	if r.Form == DBExecutionFormDatabaseFunction {
		return databaseFunctionRealizationKind
	}
	return storedProcedureRealizationKind
}

// ValidateContract checks that the callable realization maps the Contract
// Query only through declared inputs and result columns. The mapping rules are
// the same single copy the native SQL form uses.
func (r ContractQueryCallableRealization) ValidateContract(contract database.QueryContract) error {
	if !r.Target.Valid() {
		return fmt.Errorf("%sのtarget identityが不完全です", r.kind())
	}
	if !r.Provider.Known() {
		return fmt.Errorf("%s %sのDatabase provider %qは未定義です", r.kind(), r.Target.Identity(), r.Provider)
	}
	if !r.Form.Known() || !r.Form.Callable() {
		return fmt.Errorf("%s %sの実行形 %q は手続き・関数のrealizationではありません", r.kind(), r.Identity(), r.Form)
	}
	if !r.Callable.Valid() {
		return fmt.Errorf("%s %sに呼び出すdatabase objectの名前がありません", r.kind(), r.Identity())
	}
	if string(r.Target.Query) != contract.Name {
		return fmt.Errorf("%s %sのQuery %sとsignature %sが一致しません", r.kind(), r.Identity(), r.Target.Query, contract.Name)
	}
	if err := validateContractQueryInputMappings(r.kind(), r.Identity(), r.Inputs, contract); err != nil {
		return err
	}
	return validateContractQueryResultColumns(r.kind(), r.Identity(), r.ResultColumns)
}

// MapRuntimeParameters maps the Contract Query inputs onto the callable's
// declared parameter names with the same rules as the native SQL form: no
// name-based completion, no silent drop, and missing/NULL/value stay distinct.
func (r ContractQueryCallableRealization) MapRuntimeParameters(parameters map[string]any) (map[string]any, error) {
	return mapContractQueryRuntimeParameters(r.kind(), r.Identity(), r.Inputs, parameters)
}
