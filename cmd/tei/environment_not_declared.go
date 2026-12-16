package main

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
)

// environmentNotDeclared refuses an Environment the Workspace does not declare
// and names the ones it does.
//
// The guide passes `-environment development`; a caller that mistypes it has no
// way to recover from "not declared" alone, because the ID is not derivable from
// what it typed. The alternatives are exactly the Workspace's Environments.
func environmentNotDeclared(world ir.World, environmentID core.CanonicalID) error {
	declared := make([]string, 0, len(world.Environments))
	seen := map[string]bool{}
	for i := range world.Environments {
		id := string(world.Environments[i].ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		declared = append(declared, id)
	}
	sort.Strings(declared)
	if len(declared) == 0 {
		return fmt.Errorf("environment %s is not declared; the workspace declares no environment", environmentID)
	}
	return fmt.Errorf("environment %s is not declared; declared environments: %s", environmentID, strings.Join(declared, ", "))
}
