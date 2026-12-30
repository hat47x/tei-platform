package mdpverify

import (
	"tei/internal/ir"
	"tei/internal/semantic"
)

// worldWithOneCollectionCapability returns a copy of the World where only one
// capability can replace school.course.enrollments. The shipped reference
// workspace declares two (school.enrollment.save_all and save_all_direct) and
// the derivation refuses to choose one by ID (fail-closed, #8095 S-8095-ID1),
// so the shipped workspace derives no collection operation. The browser
// acceptances and the contracts in case12/case13 need ONE derivable collection
// operation and remove the direct capability from an in-memory copy. The
// shipped workspace stays unchanged, and case12 still executes
// save_all_direct on it.
//
// The copy is deep at the level it mutates: the Semantics slice and each
// namespace's Capabilities slice are rebuilt, so no other test observing the
// shared World can see the removal.
func worldWithOneCollectionCapability(world ir.World) ir.World {
	out := world
	out.Semantics = append([]semantic.Namespace(nil), world.Semantics...)
	for i := range out.Semantics {
		caps := out.Semantics[i].Capabilities[:0:0]
		for _, capability := range out.Semantics[i].Capabilities {
			if capability.ID != "school.enrollment.save_all_direct" {
				caps = append(caps, capability)
			}
		}
		out.Semantics[i].Capabilities = caps
	}
	return out
}
