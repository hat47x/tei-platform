package referenceread

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
)

// DeclaredEnvironmentIDs returns the Environment IDs the Workspace declares,
// sorted. Everything that refuses an Environment names the alternatives with
// this list, so two commands cannot disagree about what is declared.
func DeclaredEnvironmentIDs(world ir.World) []string {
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
	return declared
}

// EnvironmentNotDeclared refuses an Environment the Workspace does not declare
// and names the ones it does.
//
// The guide passes `-environment development`; a caller that mistypes it has no
// way to recover from "not declared" alone, because the ID is not derivable from
// what it typed. The alternatives are exactly the Workspace's Environments.
func EnvironmentNotDeclared(world ir.World, environmentID core.CanonicalID) error {
	declared := DeclaredEnvironmentIDs(world)
	if len(declared) == 0 {
		return fmt.Errorf("environment %s is not declared; the workspace declares no environment", environmentID)
	}
	return fmt.Errorf("environment %s is not declared; declared environments: %s", environmentID, strings.Join(declared, ", "))
}

// NoEnvironmentMessage names the Environments for the lifecycle and deployment
// commands, which phrase the same refusal as "workspace declares no environment".
// The leading phrase is kept because callers and tests key on it.
func NoEnvironmentMessage(world ir.World, environmentID core.CanonicalID) string {
	base := fmt.Sprintf("workspace declares no environment %s", environmentID)
	declared := DeclaredEnvironmentIDs(world)
	if len(declared) == 0 {
		return base
	}
	return base + "; declared environments: " + strings.Join(declared, ", ")
}
