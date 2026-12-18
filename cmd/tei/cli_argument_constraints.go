package main

import (
	"tei/internal/cliops"
	"tei/internal/operations"
)

// Argument constraints are the typed bounds a caller needs when it turns a
// command's flags into an input schema (the MCP adapter, #3420). They are kept
// beside the single command declarations rather than copied into each record:
// the table is keyed by the same canonical command name the catalogue uses, and
// the catalogue builder projects it into the wire document.
//
// Only flags that a downstream entrance must bound are listed. A flag with no
// row is an unconstrained string unless the declaration's ArgumentType says
// otherwise.
type cliArgumentConstraint = cliops.ArgumentConstraint

func intBound(value int) *int {
	return &value
}

var commandArgumentConstraints = map[string]map[string]cliArgumentConstraint{
	"model catalog": {
		"namespace": {Type: "string"},
	},
	"model locate": {
		"subject-kind": {Type: "string"},
		"subject-id":   {Type: "string"},
		"limit":        {Type: "integer", Minimum: intBound(1), Maximum: intBound(operations.LocationMaxLimit)},
	},
	"model overview": {
		"limit": {Type: "integer", Minimum: intBound(1), Maximum: intBound(operations.OverviewMaxLimit)},
	},
	"trace": {
		"scope":                {Type: "string"},
		"subject-kind":         {Type: "string"},
		"subject-id":           {Type: "string"},
		"direction":            {Type: "string"},
		"mode":                 {Type: "string"},
		"offset":               {Type: "integer", Minimum: intBound(0)},
		"limit":                {Type: "integer", Minimum: intBound(0)},
		"expected-fingerprint": {Type: "string"},
	},
}

// commandArgumentConstraint returns the declared bounds for one command's flag,
// if any.
func commandArgumentConstraint(command, flag string) (cliArgumentConstraint, bool) {
	rows, ok := commandArgumentConstraints[command]
	if !ok {
		return cliArgumentConstraint{}, false
	}
	constraint, found := rows[flag]
	return constraint, found
}

// cloneArgumentConstraints copies one command's row so the catalogue entry
// cannot share mutable state with the table.
func cloneArgumentConstraints(rows map[string]cliArgumentConstraint) map[string]cliArgumentConstraint {
	if len(rows) == 0 {
		return nil
	}
	out := make(map[string]cliArgumentConstraint, len(rows))
	for flag, constraint := range rows {
		copied := constraint
		if constraint.Minimum != nil {
			minimum := *constraint.Minimum
			copied.Minimum = &minimum
		}
		if constraint.Maximum != nil {
			maximum := *constraint.Maximum
			copied.Maximum = &maximum
		}
		out[flag] = copied
	}
	return out
}
