package operations

import (
	"tei/internal/core"
	"tei/internal/ir"
)

// ApplicationDeclaredInWorld states whether the World declares this application
// ID. The projections that take -application filter their answer by it, and an
// unknown name currently yields an empty document — which a reader cannot tell
// apart from "this application is declared but reaches nothing here". The
// projections carry the answer of this function as applicationFound, so the
// two facts are distinguishable without changing what an empty document means.
// Whether an unknown name should instead fail the command is a separate,
// version-requiring decision that this helper does not make.
func ApplicationDeclaredInWorld(world ir.World, applicationID core.CanonicalID) bool {
	for _, app := range world.Applications {
		if app.ID == applicationID {
			return true
		}
	}
	return false
}
