package applicationview

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
)

// applicationNotDeclared refuses an Application the World does not declare and
// names the ones it does.
//
// A caller that mistyped an Application ID has no way to recover from "not found"
// on its own: the ID is not derivable from the value it typed. The alternatives
// are exactly the World's Applications, so they are what the refusal names.
func applicationNotDeclared(world ir.World, applicationID core.CanonicalID) error {
	declared := make([]string, 0, len(world.Applications))
	seen := map[string]bool{}
	for i := range world.Applications {
		id := string(world.Applications[i].ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		declared = append(declared, id)
	}
	sort.Strings(declared)
	if len(declared) == 0 {
		return fmt.Errorf("application %sが見つかりません; このworkspaceはapplicationを宣言していません", applicationID)
	}
	return fmt.Errorf("application %sが見つかりません; 宣言されているapplication: %s", applicationID, strings.Join(declared, ", "))
}
