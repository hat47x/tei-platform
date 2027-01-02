package main

import (
	"errors"
	"io"
	"os"
	"strings"

	"tei/internal/plugin"
)

// pluginTrustMaterial is the trust material a caller supplied about one package
// and the answer it produced. The same material is asked at every entry that
// checks the same bytes (byte observation, adoption decision, install plan), so
// it is assembled in one place: three copies of the reading rules would be three
// answers to one question (#2044, #5877, #6055).
type pluginTrustMaterial struct {
	// Evidence is the signature answer, or nil when no sidecar was named. Nil
	// means the signature check was not asked about, which is not a pass.
	Evidence *plugin.SignatureEvidence
	// Binding is the key binding answer, or nil when the caller supplied no
	// trusted keys: a binding nobody asked about is not answered.
	Binding *plugin.PublisherKeyBindingReport
	// Asked reports whether any trust material was supplied at all. It exists
	// so a command can refuse trust material that would be read nowhere.
	Asked bool
}

// applyTo attaches the material to a completed byte-level verification. It
// never synthesizes an answer: an unasked question adds no field.
func (m pluginTrustMaterial) applyTo(verification *plugin.PackageVerification) {
	if m.Evidence == nil {
		return
	}
	evidence := *m.Evidence
	if m.Binding != nil {
		evidence.KeyBinding = m.Binding
	}
	verification.Signature = &evidence
}

// loadPluginTrustMaterial reads and checks the caller's trust material against
// the exact package bytes.
//
// The rules are the ones the byte observation already established:
//   - trust material without a signature is an argument error: the keys would
//     be read nowhere, so the caller would get an answer that never used them;
//   - a malformed trusted entry or a refused directory/list is an input failure,
//     not a silently accepted voucher;
//   - the same pair arriving from both supply sources is refused: the caller's
//     intent must be readable one way;
//   - revocation is applied before binding, so a withdrawn key never carries a
//     binding answer the caller cannot act on.
//
// It returns the exit code and error to hand back to main when the material
// itself was refused; (nil, 0, nil) means nothing was asked.
func loadPluginTrustMaterial(command string, out io.Writer, packageBytes []byte, signaturePath string, trustedKeys []string, trustedDirectoryPath, revocationListPath string) (pluginTrustMaterial, int, error) {
	fail := func(code int, err error) (pluginTrustMaterial, int, error) {
		return pluginTrustMaterial{}, code, err
	}
	material := pluginTrustMaterial{
		Asked: signaturePath != "" || len(trustedKeys) > 0 || trustedDirectoryPath != "" || revocationListPath != "",
	}
	if signaturePath == "" {
		if len(trustedKeys) > 0 || trustedDirectoryPath != "" || revocationListPath != "" {
			return fail(resultInvalidArgument(out, command,
				command+" requires -signature when -trusted-key, -trusted-keys or -revocations is given"))
		}
		return material, 0, nil
	}
	signatureBytes, err := os.ReadFile(signaturePath)
	if err != nil {
		return fail(resultInputLoadFailure(out, command, err))
	}
	evidence := plugin.VerifyPluginSignature(packageBytes, signatureBytes)

	// Two supply sources feed the trusted set: the directory document (read
	// whole) and the repeated flag. A malformed entry is refused rather than
	// silently vouched for, and the same pair from both sources is refused too.
	trusted := make([]plugin.TrustedPublisherKey, 0, len(trustedKeys))
	seen := map[string]bool{}
	if trustedDirectoryPath != "" {
		directoryBytes, dirErr := os.ReadFile(trustedDirectoryPath)
		if dirErr != nil {
			return fail(resultInputLoadFailure(out, command, dirErr))
		}
		directoryEvidence, supply := plugin.ReadPluginTrustDirectory(directoryBytes)
		if !directoryEvidence.Accepted {
			return fail(emitResult(out, resultFailure(command, resultCodeInvalidArgument, trustDirectoryError(directoryEvidence)), 2))
		}
		for _, entry := range supply {
			seen[entry.Publisher+"="+strings.ToLower(entry.PublicKey)] = true
			trusted = append(trusted, entry)
		}
	}
	for _, entry := range trustedKeys {
		parsed, parseErr := plugin.ParseTrustedPublisherKey(entry)
		if parseErr != nil {
			return fail(resultInvalidArgument(out, command, parseErr.Error()))
		}
		if seen[parseErrKey(parsed)] {
			return fail(resultInvalidArgument(out, command,
				"the pair "+parseErrKey(parsed)+" appears in both -trusted-keys and -trusted-key; the caller's intent must be readable one way"))
		}
		seen[parseErrKey(parsed)] = true
		trusted = append(trusted, parsed)
	}

	var withdrawn []plugin.RevocationEntry
	if revocationListPath != "" {
		listBytes, listErr := os.ReadFile(revocationListPath)
		if listErr != nil {
			return fail(resultInputLoadFailure(out, command, listErr))
		}
		listEvidence, supply := plugin.ReadPluginRevocationList(listBytes)
		if !listEvidence.Accepted {
			return fail(emitResult(out, resultFailure(command, resultCodeInvalidArgument, revocationListError(listEvidence)), 2))
		}
		withdrawn = supply
		evidence.RevocationAsked = true
	}
	plugin.ApplyRevocation(&evidence, withdrawn)

	// A binding is answered only for a usable key: the binding of a refused
	// (revoked or invalid) signature would be an answer the caller cannot act on.
	if len(trusted) > 0 && evidence.Status == plugin.SignatureVerified {
		binding := plugin.ProjectPublisherKeyBinding(evidence, trusted)
		material.Binding = &binding
	}
	material.Evidence = &evidence
	return material, 0, nil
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
	return parsed.Publisher + "=" + strings.ToLower(parsed.PublicKey)
}
