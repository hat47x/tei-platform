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
// When the caller names a signature sidecar, the signature is checked against
// the same package bytes and reported in the `signature` field. Naming no
// sidecar is an honest observation, not a default pass: the verification keeps
// `publisher-signature` in its notEstablished list so a caller cannot read the
// absence of a signature check as the presence of one.
//
// Exit codes follow the other read-only commands: 2 for an argument or input
// problem, 0 for a completed observation. A package that fails verification is
// a completed observation (the bytes were readable and were refused), so it is
// reported as a result with `verified: false`, not as a process failure. The
// caller decides what to do with the refusal. The same holds for a refused
// signature: it is a completed observation, not a process failure.
func pluginPackageVerifyJSON(out io.Writer, packagePath, expectedPlanFingerprint, expectedDefinitionFingerprint, expectedArtifactDigest, signaturePath string, trustedKeys []string, extraArgs int) (int, error) {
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
	// The contract and the help text both say -trusted-key requires -signature.
	// Without a signature the keys would be read nowhere, so a caller who
	// supplied trust material would get an answer that never used it.
	if signaturePath == "" && len(trustedKeys) > 0 {
		return resultInvalidArgument(out, "plugin-package-verify",
			"plugin-package-verify requires -signature when -trusted-key is given")
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{
		Bytes:                         raw,
		ExpectedPlanFingerprint:       expectedPlanFingerprint,
		ExpectedDefinitionFingerprint: expectedDefinitionFingerprint,
		ExpectedArtifactDigest:        expectedArtifactDigest,
	})
	if signaturePath != "" {
		signatureBytes, sigErr := os.ReadFile(signaturePath)
		if sigErr != nil {
			return resultInputLoadFailure(out, "plugin-package-verify", sigErr)
		}
		evidence := plugin.VerifyPluginSignature(raw, signatureBytes)
		// The trusted keys are the caller's own supply of trust. A malformed
		// entry is refused rather than silently vouched for: a trust set holding
		// an unusable key would make the binding answer unverifiable.
		trusted := make([]plugin.TrustedPublisherKey, 0, len(trustedKeys))
		for _, entry := range trustedKeys {
			parsed, parseErr := plugin.ParseTrustedPublisherKey(entry)
			if parseErr != nil {
				return resultInvalidArgument(out, "plugin-package-verify", parseErr.Error())
			}
			trusted = append(trusted, parsed)
		}
		// The binding question is asked by supplying trusted keys. Supplying
		// none asks nothing, so no binding is answered and the field stays
		// absent: an absent answer cannot be misread as a bound or unbound one.
		if len(trusted) > 0 {
			binding := plugin.ProjectPublisherKeyBinding(evidence, trusted)
			evidence.KeyBinding = &binding
		}
		verification.Signature = &evidence
	}
	return emitResult(out, resultEnvelope("plugin-package-verify", "", verification), 0)
}
