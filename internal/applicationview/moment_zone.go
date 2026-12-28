package applicationview

import (
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// MomentZone is the time zone the application declares for a value of typeRef
// entered without an offset. It is empty when typeRef is no date-time or the
// application declares no zone.
func MomentZone(world ir.World, applicationID, typeRef core.CanonicalID) string {
	types := map[core.CanonicalID]semantic.Type{}
	for _, namespace := range world.Semantics {
		for _, typ := range namespace.Types {
			types[typ.ID] = typ
		}
	}
	if primitiveTypeOf(typeRef, types) != "std.datetime" {
		return ""
	}
	for _, app := range world.Applications {
		if app.ID == applicationID {
			return app.TimeZone
		}
	}
	return ""
}
