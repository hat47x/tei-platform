package main

import (
	"io"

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
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-catalog-search", err)
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	report, err := plugin.SearchCatalog(catalog, query)
	if err != nil {
		return resultInvalidArgument(out, "plugin-catalog-search", err.Error())
	}
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-catalog-search", "", report, identity), 0)
}
