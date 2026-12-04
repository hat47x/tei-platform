package main

import (
	"io"
	"os"

	"tei/internal/plugin"
)

// pluginPackageVerifyJSON serves `plugin-package-verify`. It reads the exact
// bytes the caller points at and reports whether they are one canonical SB-1
// package whose declared fingerprints agree, and whether the caller's own
// expectations match. It does not load a Workspace, resolve dependencies, start
// a plugin, or write anything: the command is a byte-level observation, not an
// installation.
//
// Exit codes follow the other read-only commands: 2 for an argument or input
// problem, 0 for a completed observation. A package that fails verification is
// a completed observation (the bytes were readable and were refused), so it is
// reported as a result with `verified: false`, not as a process failure. The
// caller decides what to do with the refusal.
func pluginPackageVerifyJSON(out io.Writer, packagePath, expectedPlanFingerprint, expectedDefinitionFingerprint, expectedArtifactDigest string, extraArgs int) (int, error) {
	if packagePath == "" {
		return resultInvalidArgument(out, "plugin-package-verify", "plugin-package-verify requires -package")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-package-verify", "plugin-package-verify does not accept positional arguments")
	}
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-verify", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{
		Bytes:                         raw,
		ExpectedPlanFingerprint:       expectedPlanFingerprint,
		ExpectedDefinitionFingerprint: expectedDefinitionFingerprint,
		ExpectedArtifactDigest:        expectedArtifactDigest,
	})
	return emitResult(out, resultEnvelope("plugin-package-verify", "", verification), 0)
}
