package applicationview

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
)

// patternNotDeclared refuses a Pattern the Application does not declare and
// names the ones it does.
//
// A caller that mistyped a Pattern ID has no way to recover from "not found" on
// its own: the ID is not derivable from the value it typed, and the World may
// hold other Applications' Patterns under the same lookup, so "every Pattern in
// the World" would be the wrong answer too. The alternatives a caller can use
// are exactly this Application's Patterns.
func patternNotDeclared(app *application.Application, patternID core.CanonicalID) error {
	if app == nil {
		return fmt.Errorf("application pattern %sが見つかりません", patternID)
	}
	declared := make([]string, 0, len(app.Patterns))
	seen := map[string]bool{}
	for _, pattern := range app.Patterns {
		id := string(pattern.ID)
		if seen[id] {
			continue
		}
		seen[id] = true
		declared = append(declared, id)
	}
	sort.Strings(declared)
	if len(declared) == 0 {
		return fmt.Errorf("application pattern %sが見つかりません; application %sはpatternを宣言していません", patternID, app.ID)
	}
	return fmt.Errorf("application pattern %sが見つかりません; application %sのpattern: %s", patternID, app.ID, strings.Join(declared, ", "))
}
