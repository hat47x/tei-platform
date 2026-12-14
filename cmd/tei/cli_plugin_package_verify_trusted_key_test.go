package main

import (
	"strings"
	"testing"
)

// The contract and the help text both say -trusted-key requires -signature. The
// keys are only read inside the signature branch, so before this guard a caller
// who supplied trust material without a signature got an answer that never
// looked at it: `ok` was true and no signature evidence appeared.
//
// Measured on 2026-12-09 before the guard: `plugin-package-verify -package <p>
// -trusted-key publisher.bind=<hex>` exited 0 with ok=true.
func TestVerifyCLIRefusesTrustedKeysWithoutASignature(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, _, key := bindingCLIFixture(t, root)
	code, _, raw := runVerifyCLI(t, binary, repo,
		"plugin-package-verify", "-package", packagePath,
		"-trusted-key", "publisher.bind="+key)
	if code != 2 {
		t.Fatalf("exit=%d, want 2 (invalid argument): %s", code, raw)
	}
	if !strings.Contains(raw, "INVALID_ARGUMENT") {
		t.Fatalf("the refusal is not INVALID_ARGUMENT: %s", raw)
	}
	if !strings.Contains(raw, "-signature") {
		t.Fatalf("the message does not name the missing flag: %s", raw)
	}
}

// The same keys with a signature are still accepted, so the guard above rejects
// the pairing that cannot be answered rather than the flag itself.
func TestVerifyCLIAcceptsTrustedKeysWithASignature(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, key := bindingCLIFixture(t, root)
	code, _, raw := runVerifyCLI(t, binary, repo,
		"plugin-package-verify", "-package", packagePath, "-signature", sidecarPath,
		"-trusted-key", "publisher.bind="+key)
	if code != 0 {
		t.Fatalf("exit=%d, the signed pairing was refused: %s", code, raw)
	}
}
