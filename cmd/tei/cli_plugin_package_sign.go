package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"tei/internal/plugin"
)

// pluginPackageSignReport is the author-side result of signing: what was signed,
// with which publisher, and what a consumer needs in order to check it. The
// private key never appears here — the report names the public key's fingerprint
// so the author can tell a consumer which key to trust without handing one over.
type pluginPackageSignReport struct {
	SchemaVersion string `json:"schemaVersion"`
	// PackagePath and BytesDigest identify exactly what was signed.
	PackagePath string `json:"packagePath"`
	BytesDigest string `json:"bytesDigest"`
	BytesLength int    `json:"bytesLength"`
	// OutputPath and OutputDigest identify exactly the sidecar that was written.
	OutputPath   string `json:"outputPath"`
	OutputDigest string `json:"outputDigest"`
	// Publisher and PublicKeyFingerprint are what the author tells a consumer.
	// The public key itself is in the sidecar — it is public by construction —
	// but the fingerprint is the short name a caller compares against its own
	// trust set.
	Publisher            string `json:"publisher"`
	PublicKeyFingerprint string `json:"publicKeyFingerprint"`
	SignedAt             string `json:"signedAt"`
	// Written reports whether the sidecar file was created. A refused package
	// never reaches this point, so a false here is not a signature.
	Written bool `json:"written"`
	// NotEstablished is the fixed ceiling of this command. A signature is not
	// a trusted publisher, and it is not an installation: the author's key is
	// their own claim, and the consumer's trust set is the consumer's.
	NotEstablished []string `json:"notEstablished"`
}

// signNotEstablished is reported with every result, including a clean one.
var signNotEstablished = []string{
	"publisher-key-binding",
	"revocation",
	"trust-directory",
	"install-or-enable",
}

// signingKeySizeWords names the two accepted key encodings, so the refusal can
// say what was expected instead of only what was wrong.
const (
	signingKeySeedBytes       = ed25519.SeedSize       // 32
	signingKeyPrivateKeyBytes = ed25519.PrivateKeySize // 64
)

// pluginPackageSignJSON serves `plugin-package-sign`.
//
// It is the author-side counterpart to `plugin-package-verify -signature`. An
// author names the exact SB-1 bytes and their own ed25519 private key; the
// command verifies the bytes first (a signature over non-canonical bytes means
// nothing), signs them, and writes the sidecar without overwriting anything.
//
// It does not decide who is trustworthy: the author's key is the author's own
// claim, and a consumer that vouches for it does so in its own trust set.
func pluginPackageSignJSON(out io.Writer, packagePath, publisher, keyPath, outputPath, signedAt string, extraArgs int) (int, error) {
	if packagePath == "" || publisher == "" || keyPath == "" || outputPath == "" {
		return resultInvalidArgument(out, "plugin-package-sign",
			"plugin-package-sign requires -package, -publisher, -key and -out")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-package-sign", "plugin-package-sign does not accept positional arguments")
	}

	raw, err := os.ReadFile(packagePath)
	if err != nil {
		return resultInputLoadFailure(out, "plugin-package-sign", err)
	}
	// A signature over non-canonical bytes means nothing: the signature covers
	// the exact bytes, so signing bytes the verifier would refuse would hand the
	// consumer a sidecar for a package nothing accepts.
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified {
		codes := make([]string, 0, len(verification.Findings))
		for _, finding := range verification.Findings {
			codes = append(codes, finding.Code)
		}
		return emitResult(out, resultFailure("plugin-package-sign", resultCodeInvalidArgument,
			fmt.Errorf("the package is not a canonical SB-1 package, so there is nothing to sign: %s", strings.Join(codes, ", "))), 2)
	}

	privateKey, keyErr := readSigningKey(keyPath)
	if keyErr != nil {
		return resultInvalidArgument(out, "plugin-package-sign", keyErr.Error())
	}
	signed := time.Now().UTC()
	if signedAt != "" {
		parsed, parseErr := time.Parse(time.RFC3339, signedAt)
		if parseErr != nil {
			return resultInvalidArgument(out, "plugin-package-sign", "invalid -signed-at: "+parseErr.Error())
		}
		signed = parsed.UTC()
	}

	sidecar, signErr := plugin.SignPluginPackage(raw, publisher, privateKey, signed)
	if signErr != nil {
		return resultInvalidArgument(out, "plugin-package-sign", signErr.Error())
	}
	sidecarBytes, encodeErr := plugin.EncodePluginSignature(sidecar)
	if encodeErr != nil {
		return emitResult(out, resultFailure("plugin-package-sign", resultCodeInvalidArgument, encodeErr), 2)
	}
	// A sidecar is a distributable artifact: silently replacing one a consumer
	// already holds would change what its recorded evidence refers to.
	if err := writeFileNoClobber(outputPath, sidecarBytes); err != nil {
		return resultInputLoadFailure(out, "plugin-package-sign", err)
	}
	// The bytes are re-read from the file, so the digest names what a consumer
	// will receive rather than what this command held in memory.
	written, readErr := os.ReadFile(outputPath)
	if readErr != nil {
		return resultInputLoadFailure(out, "plugin-package-sign", readErr)
	}

	report := pluginPackageSignReport{
		SchemaVersion:        resultSchemaVersion("plugin-package-sign"),
		PackagePath:          packagePath,
		BytesDigest:          verification.BytesDigest,
		BytesLength:          verification.BytesLength,
		OutputPath:           outputPath,
		OutputDigest:         plugin.BuildOutputDigest(written),
		Publisher:            sidecar.Publisher,
		PublicKeyFingerprint: plugin.SignaturePublicKeyFingerprint(sidecar.PublicKey),
		SignedAt:             sidecar.SignedAt,
		Written:              true,
		NotEstablished:       append([]string(nil), signNotEstablished...),
	}
	return emitResult(out, resultEnvelope("plugin-package-sign", "", report), 0)
}

// readSigningKey reads one ed25519 private key from a file of hex.
//
// Two encodings are accepted: the 32-byte seed (the key as most tools print it)
// and the 64-byte private key Go's crypto package uses. Anything else is refused
// rather than truncated or coerced, because a key that was mis-read would sign
// with a key the author does not hold.
func readSigningKey(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the signing key: %w", err)
	}
	text := strings.TrimSpace(string(raw))
	// A trailing newline is normal in files; nothing else may be trimmed, so a
	// key with other whitespace inside is refused below rather than repaired.
	decoded, decodeErr := hex.DecodeString(text)
	if decodeErr != nil {
		return nil, fmt.Errorf("the signing key is not hex: %w", decodeErr)
	}
	switch len(decoded) {
	case signingKeySeedBytes:
		return ed25519.NewKeyFromSeed(decoded), nil
	case signingKeyPrivateKeyBytes:
		return ed25519.PrivateKey(decoded), nil
	default:
		return nil, fmt.Errorf("the signing key is %d bytes; a %d-byte seed or a %d-byte private key is expected",
			len(decoded), signingKeySeedBytes, signingKeyPrivateKeyBytes)
	}
}
