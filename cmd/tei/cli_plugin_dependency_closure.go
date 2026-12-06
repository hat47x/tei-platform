package main

import (
	"io"
	"os"

	"tei/internal/plugin"
)

// pluginDependencyClosureJSON serves `plugin-dependency-closure`.
//
// It answers "what does this package need, and what of that is already here" for
// a caller deciding whether to adopt it. It walks the declared dependency closure
// with the same version choice the environment resolver makes, and reports every
// unsatisfied requirement at once instead of stopping at the first refusal.
func pluginDependencyClosureJSON(out io.Writer, packagePath, workspacePath, worldPath string, extraArgs int) (int, error) {
	if packagePath == "" {
		return resultInvalidArgument(out, "plugin-dependency-closure", "plugin-dependency-closure requires -package")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-dependency-closure", "plugin-dependency-closure requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-dependency-closure", "plugin-dependency-closure does not accept positional arguments")
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-dependency-closure", err)
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-dependency-closure", err)
	}

	// The closure is computed from the package's own verified declaration. A
	// refused package has no trustworthy declaration, so the report says that
	// rather than walking bytes that failed their own check.
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified || verification.Definition == nil {
		report := struct {
			SchemaVersion string                     `json:"schemaVersion"`
			Package       plugin.PackageVerification `json:"package"`
			Closure       *plugin.DependencyClosure  `json:"closure,omitempty"`
			Reason        string                     `json:"reason,omitempty"`
		}{
			SchemaVersion: resultSchemaVersion("plugin-dependency-closure"),
			Package:       verification,
			Reason:        "the package bytes were refused, so its declared dependencies were not walked",
		}
		return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-closure", "", report, identity), 0)
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	closure := plugin.ResolveDependencyClosure(*verification.Definition, catalog)
	report := struct {
		SchemaVersion string                     `json:"schemaVersion"`
		Package       plugin.PackageVerification `json:"package"`
		Closure       *plugin.DependencyClosure  `json:"closure,omitempty"`
	}{
		SchemaVersion: resultSchemaVersion("plugin-dependency-closure"),
		Package:       verification,
		Closure:       &closure,
	}
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-closure", "", report, identity), 0)
}
