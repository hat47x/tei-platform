package main

import (
	"io"
	"os"

	"tei/internal/plugin"
)

// pluginDependencyCouplingReport keeps the closure and the coupling projection
// side by side: the closure says what resolves, the coupling says what each
// resolved dependency brings. They answer different questions.
//
// # Why there are two input modes
//
// The coupling projection is a function of the closure, and the closure walker
// accepts any declared Definition plus a Catalog. Only the CLI entry demanded
// SB-1 package bytes, so a workspace that had merely declared a plugin could not
// read its coupling at all. -plugin feeds the SAME walker and the SAME projection
// from the workspace catalog: it adds a lookup, not a second resolver.
//
// Source names which input was walked, and Package/DeclaredPlugin say exactly
// what that was, so a reader never has to guess which one ran.
type pluginDependencyCouplingReport struct {
	SchemaVersion string `json:"schemaVersion"`
	// Source is "package-bytes" or "declared-plugin".
	Source string `json:"source"`
	// Package is present only in package mode.
	Package *plugin.PackageVerification `json:"package,omitempty"`
	// DeclaredPlugin is present only in declared mode.
	DeclaredPlugin *pluginDependencyClosureDeclared `json:"declaredPlugin,omitempty"`
	Closure        plugin.DependencyClosure         `json:"closure"`
	Coupling       plugin.DependencyCoupling        `json:"coupling"`
}

// pluginDependencyCouplingJSON serves `plugin-dependency-coupling`.
//
// It answers "what am I actually coupled to when I name these plugin ids" by
// reporting, for each resolved dependency, the capabilities that dependency
// provides. An external author can read this and see how much vendor surface one
// plugin id binds them to.
//
// It is read-only and proposes no declaration change: the declaration language
// has one requirement form today, and this report only makes its consequence
// visible.
//
// Exactly one of -package and -plugin selects the input. -version selects one
// declaration when the workspace declares the same id at several versions, and
// belongs to the declared mode only. Neither mode selects an environment or
// invokes anything.
func pluginDependencyCouplingJSON(out io.Writer, packagePath, pluginID, pluginVersion, workspacePath, worldPath string, extraArgs int) (int, error) {
	if packagePath == "" && pluginID == "" {
		return resultInvalidArgument(out, "plugin-dependency-coupling",
			"plugin-dependency-coupling requires exactly one of -package or -plugin")
	}
	if packagePath != "" && pluginID != "" {
		return resultInvalidArgument(out, "plugin-dependency-coupling",
			"plugin-dependency-coupling accepts only one of -package or -plugin: they name different inputs to the same walk")
	}
	if packagePath != "" && pluginVersion != "" {
		return resultInvalidArgument(out, "plugin-dependency-coupling",
			"plugin-dependency-coupling accepts -version only with -plugin: package bytes already fix the version")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-dependency-coupling", "plugin-dependency-coupling requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-dependency-coupling", "plugin-dependency-coupling does not accept positional arguments")
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-dependency-coupling", err)
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}

	if pluginID != "" {
		declared, err := findDeclaredPlugin(w.Plugins, pluginID, pluginVersion)
		if err != nil {
			return resultInvalidArgument(out, "plugin-dependency-coupling", err.Error())
		}
		closure := plugin.ResolveDependencyClosure(declared, catalog)
		coupling := plugin.ProjectDependencyCoupling(closure, catalog)
		return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-coupling", "", pluginDependencyCouplingReport{
			SchemaVersion: resultSchemaVersion("plugin-dependency-coupling"),
			Source:        "declared-plugin",
			DeclaredPlugin: &pluginDependencyClosureDeclared{
				ID:          string(declared.ID),
				Version:     declared.Version,
				Fingerprint: plugin.DefinitionFingerprint(declared),
			},
			Closure:  closure,
			Coupling: coupling,
		}, identity), 0)
	}

	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-dependency-coupling", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified || verification.Definition == nil {
		return resultInvalidArgument(out, "plugin-dependency-coupling",
			"the package bytes were refused, so its declared dependencies were not walked")
	}
	closure := plugin.ResolveDependencyClosure(*verification.Definition, catalog)
	coupling := plugin.ProjectDependencyCoupling(closure, catalog)
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-coupling", "", pluginDependencyCouplingReport{
		SchemaVersion: resultSchemaVersion("plugin-dependency-coupling"),
		Source:        "package-bytes",
		Package:       &verification,
		Closure:       closure,
		Coupling:      coupling,
	}, identity), 0)
}
