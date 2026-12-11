package main

import (
	"fmt"
	"io"
	"os"

	"tei/internal/core"
	"tei/internal/plugin"
)

// pluginPackageAdoptionReport keeps the byte observation and the adoption answer
// side by side. They answer different questions and are never merged into one
// boolean: a package can be byte-canonical and still not adoptable, and an
// adoptable package is still not installed.
type pluginPackageAdoptionReport struct {
	SchemaVersion   string                     `json:"schemaVersion"`
	ScanState       string                     `json:"scanState"`
	Verification    plugin.PackageVerification `json:"verification"`
	Adoption        plugin.PackageAdoption     `json:"adoption"`
	AuthorityLimits []string                   `json:"authorityLimits"`
}

// pluginPackageAdoptionJSON serves `plugin-package-adoption`.
//
// It answers one question: if this exact package were added to this
// environment's catalog, would the environment still resolve, and does the
// environment already grant every permission the package declares? The package
// bytes are verified first, so a caller never derives an adoption answer from
// bytes that failed their own check.
//
// It is a read-only observation. It does not install, enable or run anything,
// and it deliberately does not re-derive the Workspace validator's provider
// binding rules; those stay with `tei validate`.
func pluginPackageAdoptionJSON(out io.Writer, packagePath, workspacePath, worldPath, environmentID, expectedPlanFingerprint string, signaturePath string, trustedKeys []string, trustedDirectoryPath, revocationListPath string, extraArgs int) (int, error) {
	if packagePath == "" {
		return resultInvalidArgument(out, "plugin-package-adoption", "plugin-package-adoption requires -package")
	}
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, "plugin-package-adoption", "plugin-package-adoption requires exactly one of -workspace or -world")
	}
	if environmentID == "" {
		return resultInvalidArgument(out, "plugin-package-adoption", "plugin-package-adoption requires -environment")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-package-adoption", "plugin-package-adoption does not accept positional arguments")
	}
	environmentCID, idErr := core.ParseCanonicalID(environmentID)
	if idErr != nil {
		return resultInvalidArgument(out, "plugin-package-adoption", "invalid -environment: "+idErr.Error())
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-adoption", err)
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, "plugin-package-adoption", err)
	}
	environment, ok := findEnvironment(w, environmentCID)
	if !ok {
		return emitResult(out, resultFailure("plugin-package-adoption", resultCodeUnknownEnvironment,
			fmt.Errorf("unknown environment %s", environmentCID)), 2)
	}

	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{
		Bytes:                   raw,
		ExpectedPlanFingerprint: expectedPlanFingerprint,
	})
	// The adoption decision is asked about these bytes, so the trust material
	// that answers the same question about them belongs here too. It reaches
	// only the verification half of the report: the adoption answer and its
	// ceiling stay exactly as they were, because "who signed it" and "does this
	// environment resolve with it" are different questions.
	material, code, materialErr := loadPluginTrustMaterial("plugin-package-adoption", out, raw,
		signaturePath, trustedKeys, trustedDirectoryPath, revocationListPath)
	if materialErr != nil {
		return code, materialErr
	}
	material.applyTo(&verification)
	catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
	adoption := plugin.CheckPackageAdoption(verification, catalog, environment)
	report := pluginPackageAdoptionReport{
		SchemaVersion: resultSchemaVersion("plugin-package-adoption"),
		ScanState:     "complete",
		Verification:  verification,
		Adoption:      adoption,
		// The report never grants anything. The adoption projection already
		// carries its own ceiling; this repeats it at the envelope so a caller
		// that reads only one level still sees it.
		AuthorityLimits: []string{
			"this is a read-only projection of the existing resolver and the environment's declared grants",
			"it does not install, enable, start or accept the package",
			"provider-binding coverage is not evaluated here; declare the plugin in a Workspace and run tei validate",
		},
	}
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-package-adoption", "", report, identity), 0)
}
