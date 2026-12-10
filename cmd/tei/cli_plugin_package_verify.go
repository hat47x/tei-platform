package main

import (
	"errors"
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
func pluginPackageVerifyJSON(out io.Writer, packagePath, expectedPlanFingerprint, expectedDefinitionFingerprint, expectedArtifactDigest, signaturePath string, trustedKeys []string, trustedDirectoryPath string, revocationListPath string, extraArgs int) (int, error) {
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
	// The contract and the help text both say trust material requires -signature.
	// Without a signature the keys would be read nowhere, so a caller who
	// supplied trust material would get an answer that never used it.
	if signaturePath == "" && (len(trustedKeys) > 0 || trustedDirectoryPath != "") {
		return resultInvalidArgument(out, "plugin-package-verify",
			"plugin-package-verify requires -signature when -trusted-key or -trusted-keys is given")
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
		// The trusted keys are the caller's own supply of trust. Two supply
		// sources feed it: the directory document (read whole) and the repeated
		// flag. A malformed entry is refused rather than silently vouched for,
		// and the same pair arriving from both sources is refused too — the
		// caller's intent must be readable one way.
		trusted := make([]plugin.TrustedPublisherKey, 0, len(trustedKeys))
		seen := map[string]bool{}
		if trustedDirectoryPath != "" {
			directoryBytes, dirErr := os.ReadFile(trustedDirectoryPath)
			if dirErr != nil {
				return resultInputLoadFailure(out, "plugin-package-verify", dirErr)
			}
			directoryEvidence, supply := plugin.ReadPluginTrustDirectory(directoryBytes)
			if !directoryEvidence.Accepted {
				return emitResult(out, resultFailure("plugin-package-verify", resultCodeInvalidArgument, trustDirectoryError(directoryEvidence)), 2)
			}
			for _, entry := range supply {
				seen[entry.Publisher+"="+entry.PublicKey] = true
				trusted = append(trusted, entry)
			}
		}
		for _, entry := range trustedKeys {
			parsed, parseErr := plugin.ParseTrustedPublisherKey(entry)
			if parseErr != nil {
				return resultInvalidArgument(out, "plugin-package-verify", parseErr.Error())
			}
			if seen[parseErrKey(parsed)] {
				return resultInvalidArgument(out, "plugin-package-verify",
					"the pair "+parseErrKey(parsed)+" appears in both -trusted-keys and -trusted-key; the caller's intent must be readable one way")
			}
			seen[parseErrKey(parsed)] = true
			trusted = append(trusted, parsed)
		}
		// Revocation is checked BEFORE binding: a withdrawn key is unusable, and
		// a binding answer for an unusable key would be an answer the caller
		// cannot act on. A withdrawn key turns the evidence refused even though
		// the signature itself verified — the design (§3) says revocation wins.
		var withdrawn []plugin.RevocationEntry
		if revocationListPath != "" {
			listBytes, listErr := os.ReadFile(revocationListPath)
			if listErr != nil {
				return resultInputLoadFailure(out, "plugin-package-verify", listErr)
			}
			listEvidence, supply := plugin.ReadPluginRevocationList(listBytes)
			if !listEvidence.Accepted {
				return emitResult(out, resultFailure("plugin-package-verify", resultCodeInvalidArgument, revocationListError(listEvidence)), 2)
			}
			withdrawn = supply
		}
		plugin.ApplyRevocation(&evidence, withdrawn)
		// The binding question is asked by supplying trusted keys. Supplying
		// none asks nothing, so no binding is answered and the field stays
		// absent: an absent answer cannot be misread as a bound or unbound one.
		// A refused (revoked) signature is not bound either: the binding answer
		// for an unusable key would be an answer the caller cannot act on.
		if len(trusted) > 0 && evidence.Status == plugin.SignatureVerified {
			binding := plugin.ProjectPublisherKeyBinding(evidence, trusted)
			evidence.KeyBinding = &binding
		}
		verification.Signature = &evidence
	}
	return emitResult(out, resultEnvelope("plugin-package-verify", "", verification), 0)
}

// revocationListError flattens the list evidence's findings into one message,
// so the input failure names every refusal the reader produced.
func revocationListError(evidence plugin.RevocationListEvidence) error {
	msg := ""
	for i, finding := range evidence.Findings {
		if i > 0 {
			msg += "; "
		}
		msg += finding.Code + ": " + finding.Message
	}
	if msg == "" {
		msg = "the revocation list was refused"
	}
	return errors.New(msg)
}

// trustDirectoryError flattens the directory evidence's findings into one
// message, so the input failure names every refusal the reader produced.
func trustDirectoryError(evidence plugin.TrustDirectoryEvidence) error {
	msg := ""
	for i, finding := range evidence.Findings {
		if i > 0 {
			msg += "; "
		}
		msg += finding.Code + ": " + finding.Message
	}
	if msg == "" {
		msg = "the trust directory was refused"
	}
	return errors.New(msg)
}

func parseErrKey(parsed plugin.TrustedPublisherKey) string {
	return parsed.Publisher + "=" + parsed.PublicKey
}
