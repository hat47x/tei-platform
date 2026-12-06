package main

import (
	"io"
	"os"

	"tei/internal/plugin"
)

// pluginVersionCompatibilityJSON serves `plugin-version-compatibility`.
//
// It answers "which versions does this package claim, and does each agree with
// what this host models". The answer is one row per axis, because the axes are
// versioned separately and the repair differs per axis.
func pluginVersionCompatibilityJSON(out io.Writer, packagePath string, extraArgs int) (int, error) {
	if packagePath == "" {
		return resultInvalidArgument(out, "plugin-version-compatibility", "plugin-version-compatibility requires -package")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-version-compatibility", "plugin-version-compatibility does not accept positional arguments")
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-version-compatibility", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())
	return emitResult(out, resultEnvelope("plugin-version-compatibility", "", report), 0)
}
