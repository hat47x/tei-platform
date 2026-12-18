package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/plugin"
)

// pluginCandidateSetReport keeps the CandidateSet's existing top-level fields
// exactly where they were (the embedded struct is flattened by encoding/json)
// and adds which input the answer was computed from.
//
// # Why there are two input modes
//
// plugin.ResolveCandidates takes a Definition plus a Catalog. Only the CLI entry
// demanded SB-1 package bytes, so a workspace that had merely DECLARED a plugin
// could not ask what its requirements resolve to. -plugin feeds the same
// function from the same workspace catalog: it adds a lookup, not a second
// resolver and not a second candidate rule.
//
// Source is "package-bytes" or "declared-plugin". It is an added field, so a
// reader that only knows the older shape keeps working; a reader that needs to
// know which input was walked can now tell.
type pluginCandidateSetReport struct {
	plugin.CandidateSet
	Source string `json:"source"`
	// DeclaredPlugin is present only in declared mode.
	DeclaredPlugin *pluginDependencyClosureDeclared `json:"declaredPlugin,omitempty"`
	// Package is present only in package mode.
	Package *plugin.PackageVerification `json:"package,omitempty"`
}

// pluginCandidateSetJSON serves `plugin-candidate-set`.
//
// It answers "which plugins could satisfy these requirements, and where is the
// choice still open". It is the read-only half of what a capability dependency
// would need: the choice itself stays with the resolver, so there is still one
// place that chooses.
//
// Exactly one of -package and -plugin selects the input. Neither mode selects an
// environment or invokes anything.
func pluginCandidateSetJSON(
	out io.Writer,
	packagePath, pluginID, pluginVersion, capabilityKind, capabilityID, workspacePath, worldPath string,
	extraArgs int,
) (int, error) {
	if packagePath == "" && pluginID == "" {
		return resultInvalidArgument(out, "plugin-candidate-set",
			"plugin-candidate-set requires exactly one of -package or -plugin")
	}
	if packagePath != "" && pluginID != "" {
		return resultInvalidArgument(out, "plugin-candidate-set",
			"plugin-candidate-set accepts only one of -package or -plugin: they name different inputs to the same lookup")
	}
	if packagePath != "" && pluginVersion != "" {
		return resultInvalidArgument(out, "plugin-candidate-set",
			"plugin-candidate-set accepts -version only with -plugin: package bytes already fix the version")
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
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-candidate-set", err)
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}

	if pluginID != "" {
		declared, err := findDeclaredPlugin(w.Plugins, pluginID, pluginVersion)
		if err != nil {
			return resultInvalidArgument(out, "plugin-candidate-set", err.Error())
		}
		report := plugin.ResolveCandidates(declared, catalog, requirement)
		return emitResult(out, resultEnvelopeWithWorkspace("plugin-candidate-set", "", pluginCandidateSetReport{
			CandidateSet: report,
			Source:       "declared-plugin",
			DeclaredPlugin: &pluginDependencyClosureDeclared{
				ID:          string(declared.ID),
				Version:     declared.Version,
				Fingerprint: plugin.DefinitionFingerprint(declared),
			},
		}, identity), 0)
	}

	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-candidate-set", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified || verification.Definition == nil {
		return resultInvalidArgument(out, "plugin-candidate-set",
			"the package bytes were refused, so its declared requirements were not looked up")
	}
	report := plugin.ResolveCandidates(*verification.Definition, catalog, requirement)
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-candidate-set", "", pluginCandidateSetReport{
		CandidateSet: report,
		Source:       "package-bytes",
		Package:      &verification,
	}, identity), 0)
}
