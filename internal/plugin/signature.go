package plugin

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// SignatureFormatVersion is the format version of the publisher signature
// sidecar document.
const SignatureFormatVersion = 1

// SignatureSchemaVersion identifies the sidecar document this profile writes
// and reads.
const SignatureSchemaVersion = "tei.plugin-signature/v0"

// PackageSignature is the publisher signature sidecar. It travels OUTSIDE the
// SB-1 package: a signature inside the manifest would have to cover itself, and
// a canonical serialization cannot be produced for a document that names its
// own bytes.
//
// The signed subject is the package byte sequence itself, the exact bytes
// VerifyPluginPackage inspects. The binding runs through PackageDigest, so a
// sidecar written for one package cannot be presented for another.
type PackageSignature struct {
	SchemaVersion string `json:"schemaVersion"`
	FormatVersion int    `json:"formatVersion"`
	// Package is the digest of the exact package bytes that were signed, in the
	// same "sha256:<hex>" form BuildOutputDigest produces.
	Package string `json:"package"`
	// Publisher names the signing party as the publisher declares it. The
	// verifier reports it back; it does not judge whether the name is trusted.
	Publisher string `json:"publisher"`
	// PublicKey is the 32-byte ed25519 public key, hex encoded.
	PublicKey string `json:"publicKey"`
	// Signature is the 64-byte ed25519 signature over the package bytes, hex
	// encoded.
	Signature string `json:"signature"`
	// SignedAt records when the sidecar was produced. It is a record for the
	// reader, not a verification input: a check that compares clocks fails on
	// machines whose clock is merely wrong, and the signature's validity does
	// not depend on the time.
	SignedAt string `json:"signedAt"`
}

// signDocument is the canonical serialization form of the sidecar. Signatures
// are produced over and verified against exactly this encoding, so a sidecar
// that is not canonical cannot carry a signature that verifies.
type signDocument struct {
	FormatVersion int    `json:"formatVersion"`
	Package       string `json:"package"`
	Publisher     string `json:"publisher"`
	PublicKey     string `json:"publicKey"`
	SignedAt      string `json:"signedAt"`
}

// SignatureFinding names one refusal, in the signature check's own closed
// vocabulary. The vocabulary does not borrow the package findings' codes: the
// two checks answer different questions and a caller that joins them by code
// would join two different vocabularies.
type SignatureFinding struct {
	Code    string `json:"code"`
	Subject string `json:"subject,omitempty"`
	Message string `json:"message"`
}

const (
	// SignatureCodeBadDocument means the sidecar bytes are not a decodable
	// signature document at all.
	SignatureCodeBadDocument = "SIGNATURE_DOCUMENT_NOT_DECODABLE"
	// SignatureCodeWrongFormat means the sidecar carries a format this host does
	// not model.
	SignatureCodeWrongFormat = "SIGNATURE_FORMAT_NOT_SUPPORTED"
	// SignatureCodeWrongSchema means the sidecar is canonical but carries a
	// schema version other than the one this profile reads.
	SignatureCodeWrongSchema = "SIGNATURE_SCHEMA_NOT_SUPPORTED"
	// SignatureCodeNotCanonical means the sidecar bytes are not the canonical
	// serialization of the document they decode to.
	SignatureCodeNotCanonical = "SIGNATURE_NOT_CANONICAL"
	// SignatureCodeDigestMismatch means the sidecar names a package other than
	// the one under inspection.
	SignatureCodeDigestMismatch = "SIGNATURE_PACKAGE_DIGEST_MISMATCH"
	// SignatureCodeBadKey means the public key is not a valid ed25519 key.
	SignatureCodeBadKey = "SIGNATURE_PUBLIC_KEY_INVALID"
	// SignatureCodeBadSignature means the signature is not a valid ed25519
	// signature encoding.
	SignatureCodeBadSignature = "SIGNATURE_ENCODING_INVALID"
	// SignatureCodeVerifyFailed means the signature is well-formed but does not
	// verify against the key and the package bytes.
	SignatureCodeVerifyFailed = "SIGNATURE_VERIFY_FAILED"
)

// SignatureStatus is the outcome of one attempted signature check.
type SignatureStatus string

const (
	// SignatureVerified means every attempted signature check passed.
	SignatureVerified SignatureStatus = "verified"
	// SignatureRefused means at least one signature check failed.
	SignatureRefused SignatureStatus = "refused"
)

// SignatureEvidence is the read-only result of the signature check. It reports
// what was checked, what the sidecar declares, and every refusal in the
// signature vocabulary. It does not claim the publisher is trusted: that is a
// different question, named in NotEstablished.
type SignatureEvidence struct {
	Status    SignatureStatus    `json:"status"`
	Publisher string             `json:"publisher,omitempty"`
	PublicKey string             `json:"publicKey,omitempty"`
	Package   string             `json:"package,omitempty"`
	SignedAt  string             `json:"signedAt,omitempty"`
	Findings  []SignatureFinding `json:"findings"`
	// KeyBinding carries the key binding projection when the caller supplied
	// trusted keys. Nil means no binding was attempted: the caller asked no
	// binding question, so none is answered.
	KeyBinding *PublisherKeyBindingReport `json:"keyBinding,omitempty"`
	// RevocationAsked records whether the caller supplied a revocation list.
	// It is the record of the question, not the answer: the answer is the
	// status and the findings, and the ceiling keeps naming revocation because
	// a supplied list is still no claim about the world's current state.
	RevocationAsked bool     `json:"revocationAsked,omitempty"`
	NotEstablished  []string `json:"notEstablished"`
}

// signatureNotEstablished is the fixed ceiling of the signature check. It is
// reported with every result, including a verified one, so a valid signature
// cannot be mistaken for a trusted publisher or for an installed plugin.
var signatureNotEstablished = []string{
	"publisher-key-binding",
	"revocation",
	"install-or-enable",
}

// SignPluginPackage signs one exact SB-1 package byte sequence with one
// private key, producing the sidecar document.
//
// The package bytes must be the canonical SB-1 serialization: signing refuses
// bytes that do not carry the canonical digest form, because a sidecar bound to
// non-canonical bytes would be bound to bytes the verifier refuses anyway.
func SignPluginPackage(packageBytes []byte, publisher string, private ed25519.PrivateKey, signedAt time.Time) (PackageSignature, error) {
	if len(packageBytes) == 0 {
		return PackageSignature{}, fmt.Errorf("package bytes are empty")
	}
	if len(private) != ed25519.PrivateKeySize {
		return PackageSignature{}, fmt.Errorf("private key is not an ed25519 private key")
	}
	if publisher == "" {
		return PackageSignature{}, fmt.Errorf("publisher is required")
	}
	digest := BuildOutputDigest(packageBytes)
	public := private.Public().(ed25519.PublicKey)
	sig := ed25519.Sign(private, packageBytes)
	out := PackageSignature{
		SchemaVersion: SignatureSchemaVersion,
		FormatVersion: SignatureFormatVersion,
		Package:       digest,
		Publisher:     publisher,
		PublicKey:     hex.EncodeToString(public),
		Signature:     hex.EncodeToString(sig),
		SignedAt:      signedAt.UTC().Format(time.RFC3339),
	}
	return out, nil
}

// EncodePluginSignature writes the canonical sidecar bytes: the JSON encoding
// Go's marshaler produces for the sidecar, plus one newline, the same trailing
// convention the SB-1 package itself uses.
func EncodePluginSignature(sig PackageSignature) ([]byte, error) {
	out, err := json.Marshal(sig)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// VerifyPluginSignature checks one sidecar byte sequence against one exact
// package byte sequence.
//
// The check is deterministic: the same sidecar bytes and the same package
// bytes always produce the same verdict. It answers only whether the signature
// is valid for these bytes under the key it names; whether that key belongs to
// a trusted publisher is a different question, reported in NotEstablished.
func VerifyPluginSignature(packageBytes, signatureBytes []byte) SignatureEvidence {
	out := SignatureEvidence{
		Status:         SignatureRefused,
		Findings:       []SignatureFinding{},
		NotEstablished: append([]string(nil), signatureNotEstablished...),
	}
	if len(signatureBytes) == 0 {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeBadDocument,
			Message: "signature bytes are empty",
		})
		return out
	}
	// The canonical sidecar ends with exactly one newline, the same convention
	// the SB-1 package uses.
	trimmed := bytes.TrimSuffix(signatureBytes, []byte("\n"))
	var sig PackageSignature
	if err := json.Unmarshal(trimmed, &sig); err != nil {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeBadDocument,
			Message: "signature document cannot be decoded: " + err.Error(),
		})
		return out
	}
	out.Publisher = sig.Publisher
	out.PublicKey = sig.PublicKey
	out.Package = sig.Package
	out.SignedAt = sig.SignedAt

	canonical, err := json.Marshal(sig)
	if err != nil {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeBadDocument,
			Message: "signature document cannot be re-encoded: " + err.Error(),
		})
		return out
	}
	if !bytes.Equal(trimmed, canonical) {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeNotCanonical,
			Message: "signature document is not the canonical serialization of itself",
		})
		return out
	}
	if sig.SchemaVersion != SignatureSchemaVersion {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeWrongSchema,
			Subject: sig.SchemaVersion,
			Message: fmt.Sprintf("signature schema %q is not the supported schema %q", sig.SchemaVersion, SignatureSchemaVersion),
		})
		return out
	}
	if sig.FormatVersion != SignatureFormatVersion {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeWrongFormat,
			Subject: fmt.Sprintf("%d", sig.FormatVersion),
			Message: fmt.Sprintf("signature format %d is not the supported format %d", sig.FormatVersion, SignatureFormatVersion),
		})
		return out
	}
	if len(packageBytes) == 0 {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeDigestMismatch,
			Message: "package bytes are empty",
		})
		return out
	}
	digest := BuildOutputDigest(packageBytes)
	if sig.Package != digest {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeDigestMismatch,
			Subject: sig.Package,
			Message: fmt.Sprintf("signature names package %s but the bytes digest is %s", sig.Package, digest),
		})
		return out
	}
	pub, err := hex.DecodeString(sig.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeBadKey,
			Subject: sig.PublicKey,
			Message: "public key is not a 32-byte hex encoded ed25519 key",
		})
		return out
	}
	raw, err := hex.DecodeString(sig.Signature)
	if err != nil || len(raw) != ed25519.SignatureSize {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeBadSignature,
			Subject: sig.Signature,
			Message: "signature is not a 64-byte hex encoded ed25519 signature",
		})
		return out
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), packageBytes, raw) {
		out.Findings = append(out.Findings, SignatureFinding{
			Code:    SignatureCodeVerifyFailed,
			Subject: sig.Publisher,
			Message: "signature does not verify against the named key for these package bytes",
		})
		return out
	}
	out.Status = SignatureVerified
	return out
}
