package plugin

import (
	"crypto/sha256"
	"encoding/hex"
)

// PackageTrustFacts is the record of the trust questions asked about one
// package, in the words every entry that reports them already uses: the
// install plan's snapshot and this package's conformance and switch reports all
// read the same projection, so a caller who learns the words once reads every
// report.
//
// Signature is the record of the question, not the permission: "not-asked"
// means no signature check was made, and a reader must not read it as verified.
type PackageTrustFacts struct {
	// Signature is "not-asked", "verified" or "refused".
	Signature string `json:"signature"`
	// Publisher is the signer's declared name, reported only when the
	// signature was asked: naming a signer on an unasked report would make it
	// look signed.
	Publisher string `json:"publisher,omitempty"`
	// PublicKeyFingerprint is the sha256 of the signing public key bytes,
	// reported only when the signature was asked. A digest names which key
	// answered without copying a value a reader may treat as authorization.
	PublicKeyFingerprint string `json:"publicKeyFingerprint,omitempty"`
	// KeyBinding is "bound" or "unbound", reported only when the caller
	// supplied trusted keys: a binding nobody asked about is not reported.
	KeyBinding string `json:"keyBinding,omitempty"`
	// RevocationAsked records whether a revocation list was supplied. The
	// answer itself stays in the signature evidence; the report does not copy it.
	RevocationAsked bool `json:"revocationAsked"`
}

// ProjectPackageTrustFacts reads the trust facts out of a signature evidence.
// A nil evidence is the record of an unasked question, which is not a pass.
func ProjectPackageTrustFacts(evidence *SignatureEvidence) PackageTrustFacts {
	facts := PackageTrustFacts{Signature: "not-asked"}
	if evidence == nil {
		return facts
	}
	facts.Signature = string(evidence.Status)
	facts.Publisher = evidence.Publisher
	facts.PublicKeyFingerprint = SignaturePublicKeyFingerprint(evidence.PublicKey)
	facts.RevocationAsked = evidence.RevocationAsked
	if evidence.KeyBinding != nil {
		facts.KeyBinding = string(evidence.KeyBinding.Status)
	}
	return facts
}

// SignaturePublicKeyFingerprint is the sha256 of the hex-encoded public key
// bytes. It returns the empty string when the evidence carries no usable key,
// so a missing key never appears as a fingerprint of nothing.
func SignaturePublicKeyFingerprint(hexKey string) string {
	raw, err := hex.DecodeString(hexKey)
	if err != nil || len(raw) == 0 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
