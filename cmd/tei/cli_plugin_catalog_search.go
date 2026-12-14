package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/plugin"
)

// pluginCatalogSearchJSON serves `plugin-catalog-search`.
//
// It answers "which declared plugins declare this capability, provider, feature
// or dependency" for a reader choosing what to adopt. It reads the Workspace the
// same way every read-only command does, filters the declarations, and never
// resolves, selects a provider or grants anything.
//
// Selection for a specific environment stays with `plugin-resolve`; this command
// answers the earlier question of what exists at all.
func pluginCatalogSearchJSON(out io.Writer, workspacePath, worldPath string, query plugin.CatalogSearchInput, extraArgs int) (int, error) {
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-catalog-search", "plugin-catalog-search requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-catalog-search", "plugin-catalog-search does not accept positional arguments")
	}
	// A kind outside the closed vocabulary is an input problem, not an empty
	// answer. Filtering on an unknown kind used to return ok:true with zero
	// matches, which a reader cannot tell apart from "this kind exists and
	// nothing declares it" — so asking for `operator` looked like evidence that
	// no operator plugin is declared, when in fact `operator` is not a
	// CapabilityKind at all (P0-3, #951). The vocabulary already exists; this
	// only enforces it at the boundary and names the accepted set.
	if query.CapabilityKind != "" && !plugin.CapabilityKind(query.CapabilityKind).Valid() {
		return resultInvalidArgument(out, "plugin-catalog-search", fmt.Sprintf(
			"unknown -capability-kind %q; accepted kinds are %s",
			query.CapabilityKind, strings.Join(capabilityKindWords(), ", ")))
	}
	if query.Runtime != "" && !plugin.RuntimeKind(query.Runtime).Valid() {
		return resultInvalidArgument(out, "plugin-catalog-search", fmt.Sprintf(
			"unknown -runtime %q; accepted kinds are %s",
			query.Runtime, strings.Join(runtimeKindWords(), ", ")))
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-catalog-search", err)
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	report := plugin.SearchCatalog(catalog, query)
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-catalog-search", "", report, identity), 0)
}

// capabilityKindWords and runtimeKindWords project the accepted vocabularies so
// the refusal cannot name a set that drifts from what the contract accepts.
func capabilityKindWords() []string {
	out := make([]string, 0, len(plugin.CapabilityKinds))
	for _, kind := range plugin.CapabilityKinds {
		out = append(out, string(kind))
	}
	return out
}

func runtimeKindWords() []string {
	out := make([]string, 0, len(plugin.RuntimeKinds))
	for _, kind := range plugin.RuntimeKinds {
		out = append(out, string(kind))
	}
	return out
}
