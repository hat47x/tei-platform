package studiohost

// The Studio reads the same command system the CLI advertises (P0-2, #1158):
// its read-only surface mirrors four CLI commands. Studio responses are typed
// Wails values rather than CLI envelopes, so the agreement is at the command
// level: the command exists in the catalogue, is advertised read-only, and has
// a typed CLI contract. `-command-catalog` on the Studio binary makes this a
// startup check instead of a documentation claim.

import (
	"fmt"

	"tei/internal/cliops"
)

// studioCommandSurfaces maps the Studio read-only entry to the CLI command it
// mirrors. It is declared, not derived, because the two surfaces name the
// operations differently (a Wails method vs a CLI word).
var studioCommandSurfaces = map[string]string{
	"validate":      "ValidateWorkspace",
	"model catalog": "CatalogWorkspace",
	"inspect":       "InspectSubject",
	"graph":         "GraphProjection",
}

// VerifyCommandCatalog checks that the commands the Studio read-only surface
// mirrors exist in the CLI command system as advertised read-only commands with
// a typed CLI contract. A disagreement fails closed: a Studio started with a
// catalogue it does not match must not present the operation as the CLI's.
func VerifyCommandCatalog(catalog cliops.Catalog) error {
	for command, surface := range studioCommandSurfaces {
		entry, ok := cliops.LookupCommand(catalog, command)
		if !ok {
			return fmt.Errorf("Studio surface %s mirrors %q, which the command catalogue does not list", surface, command)
		}
		if !entry.Advertised {
			return fmt.Errorf("Studio surface %s mirrors %q, which is not advertised read-only", surface, command)
		}
		if entry.Effect != "read-only" {
			return fmt.Errorf("Studio surface %s mirrors %q with effect %q, want read-only", surface, command, entry.Effect)
		}
		if entry.SchemaVersion == "" {
			return fmt.Errorf("Studio surface %s mirrors %q, which advertises no typed output contract", surface, command)
		}
	}
	return nil
}
