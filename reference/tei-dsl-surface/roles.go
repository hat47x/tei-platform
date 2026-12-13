package dslsurface

import (
	"fmt"
	"strings"
)

// ValidateRoles checks the shape each role binding declares. A binding is a
// projection: it records the use a declaration gave to a subject, and each role
// has a minimum shape without which the use cannot mean what the role says.
//
// The checks are the same minimum the lowering enforces while reading. Running
// them over a finished Workspace makes the projection itself inspectable: a
// caller that builds or edits bindings (a tool, a test, a later surface) gets
// the same refusal instead of an accepted half-shape.
func ValidateRoles(w *Workspace) []Diagnostic {
	var diags []Diagnostic
	for _, binding := range w.Roles {
		if _, ok := parseCanonical(binding.Subject); !ok {
			diags = append(diags, Diagnostic{Code: "E_ROLE_SUBJECT", Message: fmt.Sprintf("role %s has subject %q, which is not a canonical id", binding.Role, binding.Subject), Line: binding.Source.Line, Col: binding.Source.Col})
			continue
		}
		missing := roleMissing(binding)
		if missing != "" {
			diags = append(diags, Diagnostic{Code: "E_ROLE_SHAPE", Message: fmt.Sprintf("role %s of %s lacks %s", binding.Role, binding.Subject, missing), Line: binding.Source.Line, Col: binding.Source.Col})
		}
	}
	return diags
}

func roleMissing(binding RoleBinding) string {
	switch binding.Role {
	case RoleData:
		if !hasKeyPrefix(binding.Keys, "attribute") {
			return "an attribute"
		}
	case RoleOperator:
		if !hasKeyPrefix(binding.Keys, "takes") {
			return "a takes line"
		}
	case RoleRule:
		if len(binding.Keys) == 0 {
			return "a predicate or the structured attribute/is lines"
		}
		if hasKeyPrefix(binding.Keys, "attribute") && !hasKeyPrefix(binding.Keys, "is") {
			return "an is line"
		}
	case RoleImplementation:
		if countKeyPrefix(binding.Keys, "use:") != 1 {
			return "exactly one use:<implementation>"
		}
	case RoleMapping:
		if countKeyPrefix(binding.Keys, "alias:") != 1 {
			return "exactly one alias:<name>"
		}
	case "rule-subject":
		if countKeyPrefix(binding.Keys, "by:") != 1 {
			return "exactly one by:<rule>"
		}
	case RoleExample:
		if !hasKeyPrefix(binding.Keys, "rule:") {
			return "at least one rule:<rule> expectation"
		}
	}
	return ""
}

func hasKeyPrefix(keys []string, prefix string) bool { return countKeyPrefix(keys, prefix) > 0 }

func countKeyPrefix(keys []string, prefix string) int {
	n := 0
	for _, key := range keys {
		if strings.HasPrefix(key, prefix) {
			n++
		}
	}
	return n
}
