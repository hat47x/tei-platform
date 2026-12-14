package main

import (
	"io"
	"os"

	"tei/internal/plugin"
)

// pluginDependencyClosureReport is the single shape both modes answer in.
//
// # Why there are two modes
//
// The closure walker itself already accepts any declared Definition plus a
// Catalog (plugin.ResolveDependencyClosure). Only the CLI entry demanded SB-1
// package bytes, so a workspace that had merely declared a plugin could not read
// its dependency closure at all — the reader had to possess the package first.
// Adding -plugin feeds the SAME walker with the SAME workspace catalog; it adds a
// lookup, not a second resolver and not a second selection rule.
//
// The two modes are not folded into one "verified" answer: a package mode closes
// over bytes that passed their own package check, while a declared mode closes
// over the declaration the Workspace already carries. Source names which one ran,
// and Package/DeclaredPlugin say exactly what was walked.
type pluginDependencyClosureReport struct {
	SchemaVersion string `json:"schemaVersion"`
	// Source is "package-bytes" or "declared-plugin". It is not a trust claim:
	// both modes report what the same walker found, over different inputs.
	Source string `json:"source"`
	// Package is present only in package mode.
	Package *plugin.PackageVerification `json:"package,omitempty"`
	// DeclaredPlugin is present only in declared mode.
	DeclaredPlugin *pluginDependencyClosureDeclared `json:"declaredPlugin,omitempty"`
	Closure        *plugin.DependencyClosure        `json:"closure,omitempty"`
	Reason         string                           `json:"reason,omitempty"`
}

// pluginDependencyClosureDeclared identifies the declaration that was walked.
// Fingerprint lets a reader recompute it, the way every other plugin command
// names the definition it read.
type pluginDependencyClosureDeclared struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Fingerprint string `json:"fingerprint"`
}

// pluginDependencyClosureJSON serves `plugin-dependency-closure`.
//
// It answers "what does this package need, and what of that is already here" for
// a caller deciding whether to adopt it. It walks the declared dependency closure
// with the same version choice the environment resolver makes, and reports every
// unsatisfied requirement at once instead of stopping at the first refusal.
//
// Exactly one of -package and -plugin selects the input: package bytes, or a
// plugin the Workspace already declares. Exactly one of -workspace and -world
// supplies the catalog the closure is judged against. Neither mode selects an
// environment, invokes a provider or decides adoption.
func pluginDependencyClosureJSON(out io.Writer, packagePath, pluginID, workspacePath, worldPath string, extraArgs int) (int, error) {
	if packagePath == "" && pluginID == "" {
		return resultInvalidArgument(out, "plugin-dependency-closure",
			"plugin-dependency-closure requires exactly one of -package or -plugin")
	}
	if packagePath != "" && pluginID != "" {
		return resultInvalidArgument(out, "plugin-dependency-closure",
			"plugin-dependency-closure accepts only one of -package or -plugin: they name different inputs to the same walk")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-dependency-closure", "plugin-dependency-closure requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-dependency-closure", "plugin-dependency-closure does not accept positional arguments")
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-dependency-closure", err)
	}
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}

	if pluginID != "" {
		declared, ok := findDeclaredPlugin(w.Plugins, pluginID)
		if !ok {
			// A plugin the Workspace does not declare is an input problem: the
			// closure would have nothing trustworthy to walk, and reporting an
			// empty closure would read as "it needs nothing".
			return resultInvalidArgument(out, "plugin-dependency-closure",
				"plugin "+pluginID+" is not declared in this workspace: -plugin walks a declaration, so it must come from the workspace")
		}
		cl := plugin.ResolveDependencyClosure(declared, catalog)
		return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-closure", "", pluginDependencyClosureReport{
			SchemaVersion: resultSchemaVersion("plugin-dependency-closure"),
			Source:        "declared-plugin",
			DeclaredPlugin: &pluginDependencyClosureDeclared{
				ID:          string(declared.ID),
				Version:     declared.Version,
				Fingerprint: plugin.DefinitionFingerprint(declared),
			},
			Closure: &cl,
		}, identity), 0)
	}

	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-dependency-closure", err)
	}

	// The closure is computed from the package's own verified declaration. A
	// refused package has no trustworthy declaration, so the report says that
	// rather than walking bytes that failed their own check.
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified || verification.Definition == nil {
		return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-closure", "", pluginDependencyClosureReport{
			SchemaVersion: resultSchemaVersion("plugin-dependency-closure"),
			Source:        "package-bytes",
			Package:       &verification,
			Reason:        "the package bytes were refused, so its declared dependencies were not walked",
		}, identity), 0)
	}
	closure := plugin.ResolveDependencyClosure(*verification.Definition, catalog)
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-dependency-closure", "", pluginDependencyClosureReport{
		SchemaVersion: resultSchemaVersion("plugin-dependency-closure"),
		Source:        "package-bytes",
		Package:       &verification,
		Closure:       &closure,
	}, identity), 0)
}

// findDeclaredPlugin returns the plugin the Workspace declares under this id.
// It reads the catalog the loader already produced; it does not resolve, select
// or fall back to another id.
func findDeclaredPlugin(plugins []plugin.Definition, id string) (plugin.Definition, bool) {
	for _, definition := range plugins {
		if string(definition.ID) == id {
			return definition, true
		}
	}
	return plugin.Definition{}, false
}
