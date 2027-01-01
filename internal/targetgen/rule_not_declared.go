package targetgen

import (
	"fmt"
	"sort"
	"strings"
)

// ruleNotDeclared refuses a Rule the Workspace does not declare and names the
// ones it does.
//
// A caller that mistyped a Rule ID in `-rule` has no way to recover from "not
// declared" alone: the ID is not derivable from the value it typed. The
// alternatives are the Rules the Workspace declares, which is exactly what
// Resources holds.
func ruleNotDeclared(resources Resources, ruleID string) error {
	declared := make([]string, 0, len(resources.rules))
	for id := range resources.rules {
		declared = append(declared, string(id))
	}
	sort.Strings(declared)
	if len(declared) == 0 {
		return fmt.Errorf("Rule %s is not declared in the Workspace; the Workspace declares no Rule", ruleID)
	}
	return fmt.Errorf("Rule %s is not declared in the Workspace; declared Rules: %s", ruleID, strings.Join(declared, ", "))
}
