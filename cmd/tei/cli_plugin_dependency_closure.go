package main

import (
	"fmt"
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
// supplies the catalog the closure is judged against. -version selects one
// declaration when the workspace declares the same id at several versions; it
// belongs to the declared mode only, because package bytes already fix a version.
// Neither mode selects an environment, invokes a provider or decides adoption.
func pluginDependencyClosureJSON(out io.Writer, packagePath, pluginID, pluginVersion, workspacePath, worldPath string, extraArgs int) (int, error) {
	if packagePath == "" && pluginID == "" {
		return resultInvalidArgument(out, "plugin-dependency-closure",
			"plugin-dependency-closure requires exactly one of -package or -plugin")
	}
	if packagePath != "" && pluginID != "" {
		return resultInvalidArgument(out, "plugin-dependency-closure",
			"plugin-dependency-closure accepts only one of -package or -plugin: they name different inputs to the same walk")
	}
	// -version picks among declarations, so it has no meaning for package bytes.
	// Ignoring it silently would let a caller believe they had selected a version.
	if packagePath != "" && pluginVersion != "" {
		return resultInvalidArgument(out, "plugin-dependency-closure",
			"plugin-dependency-closure accepts -version only with -plugin: package bytes already fix the version")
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
		declared, err := findDeclaredPlugin(w.Plugins, pluginID, pluginVersion)
		if err != nil {
			return resultInvalidArgument(out, "plugin-dependency-closure", err.Error())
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

// findDeclaredPlugin reads a unique declaration from the supplied catalog.
// It does not choose a version or fall back to another id.
// findDeclaredPlugin reads a declaration from the supplied catalog.
//
// # Why a version is needed
//
// A Workspace can declare the same plugin id at several versions. The loaded
// catalog's order must never decide which one a reader walked: for -workspace the
// loader normalizes the order, but for -world the decoded array keeps whatever
// order the JSON had, so an order-based pick would answer differently depending
// on the input path. This lookup therefore does not choose by position:
//
//   - version == "": only a unique declaration is accepted. Two versions are an
//     ambiguity and are refused, so no order can pick the root.
//   - version != "": the declaration with that exact version is selected; a
//     version the catalog does not declare is refused by name.
//
// It does not fall back to another id or another version.
//
// It deliberately does not reuse internal/plugin's exactDefinition: that helper is
// unexported and returns the FIRST definition matching id+version, so reusing it
// would silently reintroduce the order-dependent pick this function exists to
// prevent. The refusal semantics below (unique-or-explicit) are the point.
func findDeclaredPlugin(plugins []plugin.Definition, id, version string) (plugin.Definition, error) {
	var found plugin.Definition
	matches := 0
	for _, definition := range plugins {
		if string(definition.ID) != id {
			continue
		}
		if version != "" && definition.Version != version {
			continue
		}
		found = definition
		matches++
	}
	if matches == 1 {
		return found, nil
	}
	if matches > 1 {
		return plugin.Definition{}, fmt.Errorf("plugin %s has multiple declarations at version %q in the supplied catalog: -plugin requires one unambiguous declaration", id, version)
	}
	if version != "" {
		return plugin.Definition{}, fmt.Errorf("plugin %s is not declared at version %q in the supplied catalog", id, version)
	}
	return plugin.Definition{}, fmt.Errorf("plugin %s is not declared in the supplied catalog", id)
}
