package main

import (
	"fmt"
	"io"
	"os"

	"tei/internal/core"
	"tei/internal/plugin"
)

// pluginPackageConformanceJSON serves `plugin-package-conformance`.
//
// It answers one question for a first-time adopter: "is this package, as
// declared, fit for this environment, and if not, which stage do I fix first?"
// The report composes the four projections that already exist (verify,
// adoption, switch) instead of adding a fifth checker with its own rules.
func pluginPackageConformanceJSON(
	out io.Writer,
	packagePath, currentPath, workspacePath, worldPath, environmentID string,
	signaturePath string, trustedKeys []string, trustedDirectoryPath, revocationListPath string,
	extraArgs int,
) (int, error) {
	if packagePath == "" {
		return resultInvalidArgument(out, "plugin-package-conformance", "plugin-package-conformance requires -package")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-package-conformance", "plugin-package-conformance requires exactly one of -workspace or -world")
	}
	if environmentID == "" {
		return resultInvalidArgument(out, "plugin-package-conformance", "plugin-package-conformance requires -environment")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-package-conformance", "plugin-package-conformance does not accept positional arguments")
	}
	environmentCID, idErr := core.ParseCanonicalID(environmentID)
	if idErr != nil {
		return resultInvalidArgument(out, "plugin-package-conformance", "invalid -environment: "+idErr.Error())
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-conformance", err)
	}
	// The current package is optional: a first-time adopter has no baseline, and
	// the report names the comparison stage as not applicable rather than
	// silently passing it.
	var currentPackage *plugin.PackageVerification
	if currentPath != "" {
		currentRaw, readErr := os.ReadFile(currentPath)
		if readErr != nil {
			return resultInputLoadFailure(out, "plugin-package-conformance", readErr)
		}
		current := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: currentRaw})
		currentPackage = &current
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-package-conformance", err)
	}
	environment, ok := findEnvironment(w, environmentCID)
	if !ok {
		return emitResult(out, resultFailure("plugin-package-conformance", resultCodeUnknownEnvironment,
			fmt.Errorf("unknown environment %s", environmentCID)), 2)
	}

	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	// The aggregate report asks the same question about the same bytes as the
	// entries it composes, so it accepts the same material and reads it with the
	// same code. The signature stage answers it; the adoption and comparison
	// stages are unchanged.
	material, code, materialErr := loadPluginTrustMaterial("plugin-package-conformance", out, raw,
		signaturePath, trustedKeys, trustedDirectoryPath, revocationListPath)
	if code != 0 {
		return code, materialErr
	}
	material.applyTo(&verification)
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	report := plugin.CheckPackageConformance(verification, currentPackage, catalog, environment)
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-package-conformance", "", report, identity), 0)
}
