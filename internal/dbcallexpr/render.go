// Package dbcallexpr renders how a declared callable realization would be
// invoked in one provider's dialect.
//
// It is a pure text projection: it does not connect to a database, read an
// object signature, execute a call, or accept the declaration. The rendered
// text is what a runner would send if the executor were wired for that
// provider and form; the caller must state that distinctly from "executed".
package dbcallexpr

import (
	"fmt"
	"regexp"
	"strings"

	"tei/internal/environment"
	"tei/internal/realization"
)

// SchemaVersion identifies the shape of a rendered invocation.
const SchemaVersion = "tei.dbcallexpr/v0"

// Effect states what kind of answer a rendered invocation is.
const Effect = "read-only-rendering"

// InvocationSchemaVersion is the version this renderer produces. It is kept
// equal to SchemaVersion so a reader resolves one name.
const InvocationSchemaVersion = SchemaVersion

// postgresIdentifier accepts the identifiers this renderer puts into call
// text: lower-case unquoted PostgreSQL identifiers. A declaration is naming an
// existing object; accepting uppercase, quotes, operators or comment markers
// would let the declaration become call text that says something else.
var postgresIdentifier = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Invocation is one rendered call.
type Invocation struct {
	SchemaVersion string                       `json:"schemaVersion"`
	Effect        string                       `json:"effect"`
	Provider      environment.DatabaseProvider `json:"provider"`
	Form          realization.DBExecutionForm  `json:"form"`
	// Object is the database object the call names, as the declaration wrote it.
	Object string `json:"object"`
	// ArgumentOrder lists the physical parameter names in the order the
	// rendered call passes them. It is the declaration's input mapping order,
	// not an inferred function signature.
	ArgumentOrder []string `json:"argumentOrder,omitempty"`
	// CallText is the provider text with named placeholders. Values are never
	// put into the text.
	CallText string `json:"callText"`
	// Limits states what this rendering does not establish.
	Limits []string `json:"limits"`
}

// Render renders the invocation for a provider and execution form.
//
// Only PostgreSQL database functions are rendered in this version. The
// function's IN parameter names and its rowset shape are NOT verified against
// the database: the rendering assumes the declared object has those parameter
// names and returns a rowset, and says so in Limits.
func Render(
	provider environment.DatabaseProvider,
	realizationDef realization.ContractQueryCallableRealization,
) (Invocation, error) {
	if realizationDef.Form != realization.DBExecutionFormDatabaseFunction {
		return Invocation{}, fmt.Errorf(
			"call text renderingはdatabase-function realizationだけを対象にします (form=%q, provider=%q)",
			realizationDef.Form,
			provider,
		)
	}
	if provider != environment.ProviderPostgres {
		return Invocation{}, fmt.Errorf(
			"provider %q のcall text renderingは未実装です",
			provider,
		)
	}
	if !realizationDef.Callable.Valid() {
		return Invocation{}, fmt.Errorf("call text renderingへ渡されたdatabase function identityが不完全です")
	}
	if realizationDef.Callable.Schema != "" && !postgresIdentifier.MatchString(realizationDef.Callable.Schema) {
		return Invocation{}, fmt.Errorf(
			"call text renderingのschema %qは小文字の識別子ではありません",
			realizationDef.Callable.Schema,
		)
	}
	if !postgresIdentifier.MatchString(realizationDef.Callable.Name) {
		return Invocation{}, fmt.Errorf(
			"call text renderingのfunction名 %qは小文字の識別子ではありません",
			realizationDef.Callable.Name,
		)
	}

	object := realizationDef.Callable.Name
	if realizationDef.Callable.Schema != "" {
		object = realizationDef.Callable.Schema + "." + realizationDef.Callable.Name
	}
	var arguments strings.Builder
	order := make([]string, 0, len(realizationDef.Inputs))
	for index, mapping := range realizationDef.Inputs {
		if !postgresIdentifier.MatchString(mapping.Parameter) {
			return Invocation{}, fmt.Errorf(
				"call text renderingの物理parameter名 %qは小文字の識別子ではありません",
				mapping.Parameter,
			)
		}
		if index > 0 {
			arguments.WriteString(", ")
		}
		// Named-argument notation: the physical parameter name is the function's
		// own argument name, and the value comes from the named placeholder the
		// SQL runner binds. Position is not inferred from the Query's input order.
		arguments.WriteString(`"` + mapping.Parameter + `" => :` + mapping.Parameter)
		order = append(order, mapping.Parameter)
	}
	objectText := `"` + realizationDef.Callable.Name + `"`
	if realizationDef.Callable.Schema != "" {
		objectText = `"` + realizationDef.Callable.Schema + `".` + objectText
	}
	return Invocation{
		SchemaVersion: InvocationSchemaVersion,
		Effect:        Effect,
		Provider:      provider,
		Form:          realizationDef.Form,
		Object:        object,
		ArgumentOrder: order,
		CallText:      "SELECT * FROM " + objectText + "(" + arguments.String() + ")",
		Limits: []string{
			"rendering-the-call-text-is-not-executing-it",
			"the-function-in-parameter-names-and-rowset-shape-are-not-read-from-the-database",
			"named-argument-notation-is-a-provider-capability-this-renderer-assumes-for-postgresql",
		},
	}, nil
}
