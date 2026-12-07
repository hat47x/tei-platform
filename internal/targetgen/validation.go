package targetgen

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/validation"
	"tei/internal/workspace"
)

// refuseInvalidWorkspace stops a generation whose Workspace the product itself
// rejects.
//
// The generator reads the same World the validator does, and a Workspace that
// maps a result column to an Attribute that is not part of the Query's result
// Data is one the product refuses to read (CONTRACT_QUERY_SQL_RESULT_ATTRIBUTE_OUTSIDE_RESULT_DATA).
// Generating from it would emit a reader that fills an Attribute the Workspace
// never declared, and the failure would surface at run time in the generated
// application instead of here, naming neither the column nor the Source.
//
// Only errors stop a generation. A warning is a state the product still reads
// (for example a column the persistence mapping does not store, which arrives
// as not-read), so a warning is carried into the report rather than refused.
func refuseInvalidWorkspace(loaded workspace.Result) ([]string, error) {
	return ValidateWorkspace(loaded)
}

// ValidateWorkspace reports whether the product refuses this World, and
// carries the warnings when it does not.
//
// It is exported so a command that reads a Workspace without generating from
// it makes the same judgement a generation makes: two commands that disagreed
// about which Workspaces are usable would be one rule written twice.
func ValidateWorkspace(loaded workspace.Result) ([]string, error) {
	diagnostics := validation.Validate(loaded.World)
	var errors, warnings []string
	for _, diagnostic := range diagnostics {
		switch diagnostic.Severity {
		case validation.Error:
			errors = append(errors, diagnostic.Code+": "+diagnostic.Message)
		case validation.Warning:
			warnings = append(warnings, diagnostic.Code+": "+diagnostic.Message)
		}
	}
	if len(errors) != 0 {
		sort.Strings(errors)
		return nil, fmt.Errorf("the Workspace does not validate (%d error(s)):\n  %s",
			len(errors), strings.Join(errors, "\n  "))
	}
	sort.Strings(warnings)
	return warnings, nil
}
