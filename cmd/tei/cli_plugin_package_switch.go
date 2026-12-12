package main

import (
	"fmt"
	"io"
	"os"

	"tei/internal/core"
	"tei/internal/plugin"
)

// pluginPackageSwitchReport keeps the two byte observations, the adoption answer
// and the switch comparison in separate fields. A caller that reads only one of
// them cannot mistake it for another.
type pluginPackageSwitchReport struct {
	SchemaVersion   string                     `json:"schemaVersion"`
	ScanState       string                     `json:"scanState"`
	Current         plugin.PackageVerification `json:"current"`
	Target          plugin.PackageVerification `json:"target"`
	Adoption        plugin.PackageAdoption     `json:"targetAdoption"`
	Switch          plugin.PackageSwitch       `json:"switch"`
	AuthorityLimits []string                   `json:"authorityLimits"`
}

// pluginPackageSwitchJSON serves `plugin-package-switch`.
//
// It answers what changes if this environment moves from the current package to
// the target package. It verifies both byte sequences, runs the existing adoption
// check on the target, and compares the two declarations. It never switches,
// restarts, regenerates or undoes anything.
func pluginPackageSwitchJSON(out io.Writer, currentPath, targetPath, workspacePath, worldPath, environmentID string, signaturePath string, trustedKeys []string, trustedDirectoryPath, revocationListPath string, extraArgs int) (int, error) {
	if currentPath == "" || targetPath == "" {
		return resultInvalidArgument(out, "plugin-package-switch", "plugin-package-switch requires -current and -target")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-package-switch", "plugin-package-switch requires exactly one of -workspace or -world")
	}
	if environmentID == "" {
		return resultInvalidArgument(out, "plugin-package-switch", "plugin-package-switch requires -environment")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-package-switch", "plugin-package-switch does not accept positional arguments")
	}
	environmentCID, idErr := core.ParseCanonicalID(environmentID)
	if idErr != nil {
		return resultInvalidArgument(out, "plugin-package-switch", "invalid -environment: "+idErr.Error())
	}
	currentRaw, err := os.ReadFile(currentPath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-switch", err)
	}
	targetRaw, err := os.ReadFile(targetPath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-switch", err)
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-package-switch", err)
	}
	environment, ok := findEnvironment(w, environmentCID)
	if !ok {
		return emitResult(out, resultFailure("plugin-package-switch", resultCodeUnknownEnvironment,
			fmt.Errorf("unknown environment %s", environmentCID)), 2)
	}

	current := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: currentRaw})
	target := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: targetRaw})
	// The trust material answers the target's question: the switch compares what
	// the target would change, and the target is the package being moved to. The
	// current package is already in use, so it is not asked about again here.
	material, code, materialErr := loadPluginTrustMaterial("plugin-package-switch", out, targetRaw,
		signaturePath, trustedKeys, trustedDirectoryPath, revocationListPath)
	if code != 0 {
		return code, materialErr
	}
	material.applyTo(&target)
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	adoption := plugin.CheckPackageAdoption(target, catalog, environment)
	switchReport := plugin.CheckPackageSwitch(current, target, catalog, environment)

	report := pluginPackageSwitchReport{
		SchemaVersion: resultSchemaVersion("plugin-package-switch"),
		ScanState:     "complete",
		Current:       current,
		Target:        target,
		Adoption:      adoption,
		Switch:        switchReport,
		AuthorityLimits: []string{
			"this is a read-only comparison of two byte sequences and the existing resolver",
			"it does not switch, restart, regenerate, install, enable or accept either package",
			"the version an in-progress operation completes under is not decided here",
			"data written and migrations applied by the target are not observable here",
		},
	}
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-package-switch", "", report, identity), 0)
}
