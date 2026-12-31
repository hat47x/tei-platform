package main

import (
	"io"
	"os"

	"tei/internal/plugin"
)

// pluginDependencyCouplingReport keeps the closure and the coupling projection
// side by side: the closure says what resolves, the coupling says what each
// resolved dependency brings. They answer different questions.
type pluginDependencyCouplingReport struct {
	SchemaVersion string                    `json:"schemaVersion"`
	Closure       plugin.DependencyClosure  `json:"closure"`
	Coupling      plugin.DependencyCoupling `json:"coupling"`
}

// pluginDependencyCouplingJSON serves `plugin-dependency-coupling`.
//
// It answers "what am I actually coupled to when I name these plugin ids" by
// reporting, for each resolved dependency, the capabilities that dependency
// provides. An external author can read this and see how much vendor surface one
// plugin id binds them to.
//
// It is read-only and proposes no declaration change: the declaration language
// has two requirement forms (by id and by capability), and this report only
// makes the consequence of what the closure chose visible.
func pluginDependencyCouplingJSON(out io.Writer, packagePath, workspacePath, worldPath string, extraArgs int) (int, error) {
	if packagePath == "" {
		return resultInvalidArgument(out, "plugin-dependency-coupling", "plugin-dependency-coupling requires -package")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-dependency-coupling", "plugin-dependency-coupling requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-dependency-coupling", "plugin-dependency-coupling does not accept positional arguments")
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-dependency-coupling", err)
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-dependency-coupling", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified || verification.Definition == nil {
		return resultInvalidArgument(out, "plugin-dependency-coupling",
			"the package bytes were refused, so its declared dependencies were not walked")
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	closure := plugin.ResolveDependencyClosure(*verification.Definition, catalog)
	coupling := plugin.ProjectDependencyCoupling(closure, catalog)
	report := pluginDependencyCouplingReport{
		SchemaVersion: resultSchemaVersion("plugin-dependency-coupling"),
		Closure:       closure,
		Coupling:      coupling,
	}
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-coupling", "", report, identity), 0)
}
