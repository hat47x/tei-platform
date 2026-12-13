package operations

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
)

// DBCatalogDeclarationCheck statuses. A check compares a declared callable
// realization with the facts the database catalog reports; it never executes
// the object and never accepts its body semantics.
const (
	DBCatalogCheckCurrent                 = "current"
	DBCatalogCheckObjectMissing           = "object-missing"
	DBCatalogCheckObjectAmbiguous         = "object-ambiguous"
	DBCatalogCheckScopeUnverified         = "catalog-scope-unverified"
	DBCatalogCheckArgumentMissing         = "argument-missing"
	DBCatalogCheckArgumentShapeUnverified = "argument-shape-unverified"
	DBCatalogCheckKindMismatch            = "kind-mismatch"
	DBCatalogCheckNotRowset               = "not-a-rowset"
	// DBCatalogCheckResultColumnMissing means the catalog's TABLE result text
	// or observed structured result names do not name a declared raw result column.
	DBCatalogCheckResultColumnMissing   = "result-column-missing"
	// DBCatalogCheckResultColumnUnmapped names a known raw column without a mapping.
	DBCatalogCheckResultColumnUnmapped  = "result-column-unmapped"
	DBCatalogCheckDeclaredNotExecutable = "declared-not-executable"
)

// DBCatalogRoutine is the part of a routine's catalog facts a declaration can
// be checked against. The text fields are carried as the catalog wrote them.
type DBCatalogRoutine struct {
	Schema         string                   `json:"schema"`
	Name           string                   `json:"name"`
	Kind           string                   `json:"kind"`
	Arguments      string                   `json:"arguments"`
	Result         string                   `json:"result"`
	Volatility     string                   `json:"volatility"`
	ReturnsRowset  bool                     `json:"returnsRowset"`
	InputSignature *DBCatalogInputSignature `json:"inputSignature,omitempty"`
	OutputNames    []string                 `json:"outputNames,omitempty"`
	// Nil is unobserved, not a known empty row shape.
	CompositeResultColumns []string `json:"compositeResultColumns"`
}

// DBCatalogInputSignature carries names in physical input order (IN, INOUT,
// VARIADIC), including empty names for unnamed inputs. OUT/TABLE are not inputs.
// RequiredCount excludes trailing defaults. Variadic call shape is not checked.
type DBCatalogInputSignature struct {
	Names         []string `json:"names"`
	RequiredCount int      `json:"requiredCount"`
	Variadic      bool     `json:"variadic"`
}

// DBCatalogDeclarationCheck is one declared callable realization compared with
// the catalog. Status is a conservative finding: "current" means the named
// object exists with the declared-kind and declared parameter names (and, for
// the function form, a rowset); it does not mean the body or types match the
// Contract semantics.
type DBCatalogDeclarationCheck struct {
	Database           core.CanonicalID             `json:"database"`
	Contract           core.CanonicalID             `json:"contract"`
	Query              core.LocalName               `json:"query"`
	Form               realization.DBExecutionForm  `json:"form"`
	Provider           environment.DatabaseProvider `json:"provider"`
	CatalogObject      string                       `json:"catalogObject"`
	Status             string                       `json:"status"`
	DeclaredParameters []string                     `json:"declaredParameters,omitempty"`
	// DeclaredResultColumns are the raw result columns the realization maps.
	// They are compared with the catalog result text when it exposes names.
	DeclaredResultColumns []string `json:"declaredResultColumns,omitempty"`
	Reasons               []string `json:"reasons,omitempty"`
}

// CheckCallableDeclarations compares the callable realizations of the given
// provider with the catalog facts. Routines of other providers are not checked
// because the catalog answer only describes one provider's database.
func CheckCallableDeclarations(world ir.World, routines []DBCatalogRoutine, provider environment.DatabaseProvider) []DBCatalogDeclarationCheck {
	return CheckCallableDeclarationsInSchema(world, routines, provider, "")
}

// CheckCallableDeclarationsInSchema describes the observed catalog scope, not
// a search_path or a binding. An unqualified name cannot be established as
// unique by a single-schema observation. PostgreSQL system schemas are
// excluded by the discovery query even when no filter was supplied.
func CheckCallableDeclarationsInSchema(world ir.World, routines []DBCatalogRoutine, provider environment.DatabaseProvider, schemaFilter string) []DBCatalogDeclarationCheck {
	if schemaFilter != "" {
		observed := make([]DBCatalogRoutine, 0, len(routines))
		for _, routine := range routines {
			if routine.Schema == schemaFilter {
				observed = append(observed, routine)
			}
		}
		routines = observed
	}
	checks := make([]DBCatalogDeclarationCheck, 0, len(world.ContractQueryCallableRealizations))
	for _, callableRealization := range world.ContractQueryCallableRealizations {
		if callableRealization.Provider != provider {
			continue
		}
		check := DBCatalogDeclarationCheck{
			Database:      callableRealization.Target.Database,
			Contract:      callableRealization.Target.Contract,
			Query:         callableRealization.Target.Query,
			Form:          callableRealization.Form,
			Provider:      callableRealization.Provider,
			CatalogObject: callableRealization.Callable.Identity(),
		}
		for _, mapping := range callableRealization.Inputs {
			if strings.TrimSpace(mapping.Parameter) != "" {
				check.DeclaredParameters = append(check.DeclaredParameters, mapping.Parameter)
			}
		}
		for _, mapping := range callableRealization.ResultColumns {
			if strings.TrimSpace(mapping.Column) != "" {
				check.DeclaredResultColumns = append(check.DeclaredResultColumns, mapping.Column)
			}
		}

		matches := matchingCatalogRoutines(routines, callableRealization.Callable.Schema, callableRealization.Callable.Name)
		schema := callableRealization.Callable.Schema
		switch {
		case (schemaFilter != "" && schema != "" && schema != schemaFilter) ||
			(provider == environment.ProviderPostgres && (schema == "pg_catalog" || schema == "information_schema")):
			check.Status = DBCatalogCheckScopeUnverified
			check.Reasons = []string{"the declared schema is outside the observed routine catalog"}
		case schemaFilter != "" && schema == "" && len(matches) < 2:
			check.Status = DBCatalogCheckScopeUnverified
			check.Reasons = []string{"a single-schema observation cannot establish absence or uniqueness of an unqualified routine name"}
		case len(matches) == 0:
			check.Status = DBCatalogCheckObjectMissing
			check.Reasons = []string{"no catalog routine has this schema and name"}
		case len(matches) > 1:
			check.Status = DBCatalogCheckObjectAmbiguous
			check.Reasons = []string{"more than one catalog routine matches this name (schema ambiguity or overload); the check does not pick one"}
		default:
			setDBCatalogDeclarationStatus(&check, matches[0], callableRealization.Form)
		}
		checks = append(checks, check)
	}
	sort.Slice(checks, func(i, j int) bool {
		if checks[i].Database != checks[j].Database {
			return checks[i].Database < checks[j].Database
		}
		if checks[i].Contract != checks[j].Contract {
			return checks[i].Contract < checks[j].Contract
		}
		if checks[i].Query != checks[j].Query {
			return checks[i].Query < checks[j].Query
		}
		if checks[i].Form != checks[j].Form {
			return checks[i].Form < checks[j].Form
		}
		return checks[i].CatalogObject < checks[j].CatalogObject
	})
	return checks
}

// setDBCatalogDeclarationStatus fills the status for exactly one matching
// routine. The procedure form is never executable here, so a matching
// procedure is reported as declared-not-executable rather than current.
func setDBCatalogDeclarationStatus(check *DBCatalogDeclarationCheck, routine DBCatalogRoutine, form realization.DBExecutionForm) {
	wantedKind := "function"
	if form == realization.DBExecutionFormStoredProcedure {
		wantedKind = "procedure"
	}
	if routine.Kind != wantedKind {
		check.Status = DBCatalogCheckKindMismatch
		check.Reasons = []string{"the catalog routine is a " + routine.Kind + ", but the " + string(form) + " form needs a " + wantedKind}
		return
	}
	if routine.InputSignature != nil {
		if status, reasons := checkStructuredCatalogInputs(check.DeclaredParameters, *routine.InputSignature); status != "" {
			check.Status, check.Reasons = status, reasons
			return
		}
	} else {
		missing := missingDeclaredParameters(check.DeclaredParameters, routine.Arguments)
		if len(missing) > 0 {
			check.Status = DBCatalogCheckArgumentMissing
			check.Reasons = []string{"the catalog argument text does not name " + strings.Join(missing, ", ")}
			return
		}
	}
	if form == realization.DBExecutionFormStoredProcedure {
		check.Status = DBCatalogCheckDeclaredNotExecutable
		check.Reasons = []string{"the stored-procedure form is declared but not executed by this binary"}
		return
	}
	if !routine.ReturnsRowset {
		check.Status = DBCatalogCheckNotRowset
		check.Reasons = []string{"the catalog routine does not return a rowset, so it cannot answer the Query as a function"}
		return
	}
	// A direct composite rowset exposes its physical attributes. A single
	// OUT parameter of composite type may instead name the whole value.
	outputNames := routine.OutputNames
	outputSource := "output parameters"
	compositeObserved := routine.CompositeResultColumns != nil
	if compositeObserved {
		outputNames = routine.CompositeResultColumns
		outputSource = "composite result columns"
	}
	if compositeObserved || len(outputNames) > 0 {
		// Empty output names are not invented from types or aliases.
		for _, name := range outputNames {
			if name == "" {
				check.Status = DBCatalogCheckCurrent
				check.Reasons = []string{"the catalog has unnamed outputs, so the declared result mapping was not fully checked; this is not a body or type match"}
				return
			}
		}
		var missing []string
		for _, column := range check.DeclaredResultColumns {
			found := false
			for _, name := range outputNames {
				if name == column {
					found = true
					break
				}
			}
			if !found {
				missing = append(missing, column)
			}
		}
		// The executable function renders SELECT * and its existing result
		// mapper rejects unmapped columns. A complete catalog name list can
		// reveal that mismatch without executing the routine.
		var unmapped []string
		for _, name := range outputNames {
			found := false
			for _, column := range check.DeclaredResultColumns {
				if column == name {
					found = true
					break
				}
			}
			if !found {
				unmapped = append(unmapped, name)
			}
		}
		if len(missing) > 0 {
			check.Status = DBCatalogCheckResultColumnMissing
			check.Reasons = []string{"the catalog " + outputSource + " do not name the declared raw columns " + strings.Join(missing, ", ")}
			if len(unmapped) > 0 {
				check.Reasons = append(check.Reasons, "observed raw result columns have no declared mapping: "+strings.Join(unmapped, ", "))
			}
			return
		}
		if len(unmapped) > 0 {
			check.Status = DBCatalogCheckResultColumnUnmapped
			check.Reasons = []string{"observed raw result columns have no declared mapping: " + strings.Join(unmapped, ", ")}
			return
		}
		if compositeObserved {
			check.Status = DBCatalogCheckCurrent
			check.Reasons = []string{"the catalog names this routine with the declared kind, parameter names and composite result columns; this is not a body or type match"}
			return
		}
	} else if missing, parseable := missingDeclaredResultColumns(check.DeclaredResultColumns, routine.Result); parseable && len(missing) > 0 {
		check.Status = DBCatalogCheckResultColumnMissing
		check.Reasons = []string{"the catalog result text does not name the declared raw columns " + strings.Join(missing, ", ")}
		return
	}
	check.Status = DBCatalogCheckCurrent
	check.Reasons = []string{"the catalog names this routine with the declared kind and parameter names; this is not a body or type match"}
	if len(check.DeclaredResultColumns) > 0 && len(routine.OutputNames) == 0 {
		if _, parseable := catalogResultColumnNames(routine.Result); !parseable {
			check.Reasons = []string{"the catalog result text does not expose column names, so the declared result mapping was not checked; this is not a body or type match"}
		}
	}
}

// checkStructuredCatalogInputs never treats OUT parameters as inputs or a
// mapped subset of required inputs as a complete named call.
func checkStructuredCatalogInputs(declared []string, signature DBCatalogInputSignature) (string, []string) {
	if signature.RequiredCount < 0 || signature.RequiredCount > len(signature.Names) || signature.Variadic {
		return DBCatalogCheckArgumentShapeUnverified, []string{"the catalog input shape is not checked for variadic or inconsistent signatures"}
	}
	mapped := map[string]bool{}
	available := map[string]bool{}
	for _, name := range signature.Names {
		if name != "" {
			available[name] = true
		}
	}
	var reasons []string
	for _, name := range declared {
		if !available[name] {
			reasons = append(reasons, "declared parameter is not a named input: "+name)
		}
		mapped[name] = true
	}
	for index, name := range signature.Names[:signature.RequiredCount] {
		if name == "" {
			reasons = append(reasons, fmt.Sprintf("required input at position %d is unnamed and cannot be mapped by name", index+1))
		} else if !mapped[name] {
			reasons = append(reasons, "required input is not mapped: "+name)
		}
	}
	if len(reasons) > 0 {
		return DBCatalogCheckArgumentMissing, reasons
	}
	return "", nil
}

// matchingCatalogRoutines finds the routines a declaration names. A declaration
// without a schema matches by name in any schema; the caller reports the
// ambiguity instead of choosing one.
func matchingCatalogRoutines(routines []DBCatalogRoutine, schema, name string) []DBCatalogRoutine {
	matches := make([]DBCatalogRoutine, 0, 1)
	for _, routine := range routines {
		if routine.Name != name {
			continue
		}
		if schema != "" && routine.Schema != schema {
			continue
		}
		matches = append(matches, routine)
	}
	return matches
}

// catalogArgumentNames reads the parameter names out of a catalog argument
// text such as "p_customer_id bigint, p_status text". Chunks are split at top
// level commas so a type like numeric(12,3) stays one chunk. A chunk whose
// first token is only a type (an unnamed argument) contributes no name.
func catalogArgumentNames(arguments string) []string {
	arguments = strings.TrimSpace(arguments)
	if arguments == "" {
		return nil
	}
	chunks := splitTopLevelCatalogArguments(arguments)
	names := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		fields := strings.Fields(chunk)
		if len(fields) < 2 {
			// A single token is a type without a name; it cannot be matched by
			// name and the declaration check must not pretend it did.
			continue
		}
		names = append(names, fields[0])
	}
	return names
}

// splitTopLevelCatalogArguments splits on commas outside parentheses, so
// numeric(12,3) and other type modifiers do not split an argument.
func splitTopLevelCatalogArguments(arguments string) []string {
	var chunks []string
	depth := 0
	start := 0
	for index, character := range arguments {
		switch character {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				chunks = append(chunks, arguments[start:index])
				start = index + 1
			}
		}
	}
	chunks = append(chunks, arguments[start:])
	return chunks
}

// missingDeclaredParameters reports which declared parameter names the catalog
// argument text does not carry as a named argument.
func missingDeclaredParameters(declared []string, catalogArguments string) []string {
	catalogNames := catalogArgumentNames(catalogArguments)
	if len(declared) == 0 {
		return nil
	}
	var missing []string
	for _, parameter := range declared {
		found := false
		for _, catalogName := range catalogNames {
			if catalogName == parameter {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, parameter)
		}
	}
	return missing
}

// catalogResultColumnNames reads the column names out of a catalog TABLE
// result text such as "TABLE(customer_id bigint, name text)". A scalar,
// SETOF record, or otherwise non-TABLE result is not parseable: the caller
// reports the check as not performed instead of inventing column names.
func catalogResultColumnNames(result string) ([]string, bool) {
	trimmed := strings.TrimSpace(result)
	upper := strings.ToUpper(trimmed)
	if !strings.HasPrefix(upper, "TABLE(") {
		return nil, false
	}
	inner := strings.TrimSuffix(strings.TrimSpace(trimmed[len("TABLE("):]), ")")
	chunks := splitTopLevelCatalogArguments(inner)
	names := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		fields := strings.Fields(chunk)
		if len(fields) == 0 {
			continue
		}
		names = append(names, fields[0])
	}
	if len(names) == 0 {
		return nil, false
	}
	return names, true
}

// missingDeclaredResultColumns reports declared raw columns the catalog TABLE
// result text does not name. parseable is false when the result text does not
// expose column names; a missing check is then not performed.
func missingDeclaredResultColumns(declared []string, result string) ([]string, bool) {
	catalogColumns, parseable := catalogResultColumnNames(result)
	if !parseable {
		return nil, false
	}
	if len(declared) == 0 {
		return nil, true
	}
	var missing []string
	for _, column := range declared {
		found := false
		for _, catalogColumn := range catalogColumns {
			if catalogColumn == column {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, column)
		}
	}
	return missing, true
}
