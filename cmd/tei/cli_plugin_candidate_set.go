package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/plugin"
)

// pluginCandidateSetJSON serves `plugin-candidate-set`.
//
// It answers "which plugins could satisfy these requirements, and where is the
// choice still open". It is the read-only half of what a capability dependency
// would need: the choice itself stays with the resolver, so there is still one
// place that chooses.
func pluginCandidateSetJSON(
	out io.Writer,
	packagePath, capabilityKind, capabilityID, workspacePath, worldPath string,
	extraArgs int,
) (int, error) {
	if packagePath == "" {
		return resultInvalidArgument(out, "plugin-candidate-set", "plugin-candidate-set requires -package")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-candidate-set", "plugin-candidate-set requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-candidate-set", "plugin-candidate-set does not accept positional arguments")
	}
	var requirement *plugin.CapabilityRequirement
	if (capabilityKind == "") != (capabilityID == "") {
		return resultInvalidArgument(out, "plugin-candidate-set",
			"plugin-candidate-set requires -capability-kind and -capability-id together")
	}
	if capabilityKind != "" {
		// A kind outside the closed vocabulary is an input problem. Left
		// unchecked it became a reported MISSING REQUIREMENT for a capability
		// that cannot exist, which sends a reader looking for a provider instead
		// of correcting the kind (P0-3, #951). This is the same boundary
		// plugin-catalog-search enforces, on the flag it shares with it.
		if !plugin.CapabilityKind(capabilityKind).Valid() {
			return resultInvalidArgument(out, "plugin-candidate-set", fmt.Sprintf(
				"unknown -capability-kind %q; accepted kinds are %s",
				capabilityKind, strings.Join(capabilityKindWords(), ", ")))
		}
		parsed, err := core.ParseCanonicalID(capabilityID)
		if err != nil {
			return resultInvalidArgument(out, "plugin-candidate-set", "invalid -capability-id: "+err.Error())
		}
		requirement = &plugin.CapabilityRequirement{
			Kind: plugin.CapabilityKind(capabilityKind),
			ID:   parsed,
		}
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-candidate-set", err)
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-candidate-set", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified || verification.Definition == nil {
		return resultInvalidArgument(out, "plugin-candidate-set",
			"the package bytes were refused, so its declared requirements were not looked up")
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	report := plugin.ResolveCandidates(*verification.Definition, catalog, requirement)
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-candidate-set", "", report, identity), 0)
}
