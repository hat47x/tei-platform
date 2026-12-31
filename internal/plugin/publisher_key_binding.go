package plugin

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"strings"
)

// KeyBindingSchemaVersion identifies the read-only projection produced by
// ProjectPublisherKeyBinding.
const KeyBindingSchemaVersion = "tei.plugin-key-binding/v0"

// Publisher key binding.
//
// The signature check answers whether a signature is valid for these bytes
// under the key it names. Whether that key belongs to a publisher the caller
// trusts is a DIFFERENT question, and this projection is where that question is
// answered — but only against the trust the caller itself supplies.
//
// The projection is deterministic and read-only: the same evidence and the same
// trusted key set always produce the same answer. It establishes nothing about
// the world: no key directory is consulted, no revocation is checked, and no
// plugin is installed. What the caller supplied is the whole of the trust the
// answer rests on, and the report says so.

// TrustedPublisherKey is one key the caller vouches for. Vouching is the
// caller's act, not the verifier's: this module has no way to know who is
// trustworthy, so it never pretends to.
type TrustedPublisherKey struct {
	// Publisher names the publisher the caller binds this key to.
	Publisher string `json:"publisher"`
	// PublicKey is the 32-byte ed25519 public key, hex encoded.
	PublicKey string `json:"publicKey"`
}

// KeyBindingStatus is the outcome of one binding attempt.
type KeyBindingStatus string

const (
	// KeyBindingBound means the caller vouched for the evidence's key under
	// the publisher name the evidence carries.
	KeyBindingBound KeyBindingStatus = "bound"
	// KeyBindingUnbound means the caller vouched for no entry with both the
	// evidence's publisher name and its key. An unbound key is not an error: it is an honest answer to a
	// question the caller asked about its own trust set.
	KeyBindingUnbound KeyBindingStatus = "unbound"
	// KeyBindingNotApplicable means there is nothing to bind: the caller
	// supplied no trusted keys, or the evidence carries no key (for example a
	// signature that was never checked).
	KeyBindingNotApplicable KeyBindingStatus = "not-applicable"
)

// PublisherKeyBindingReport is the read-only answer to "does the key that
// signed this package match what I trust for this publisher".
type PublisherKeyBindingReport struct {
	SchemaVersion string           `json:"schemaVersion"`
	Status        KeyBindingStatus `json:"status"`
	// Publisher is the sidecar's own publisher name, echoed so the caller can
	// join the binding to the signature it read.
	Publisher string `json:"publisher,omitempty"`
	// PublicKey is the sidecar's own key, echoed for the same reason.
	PublicKey string `json:"publicKey,omitempty"`
	// TrustedCount is the number of keys the caller vouched for. A caller that
	// vouched for zero keys gets not-applicable, never a binding.
	TrustedCount int `json:"trustedCount"`
	// BoundTo names the trusted entry the key matched, when one did.
	BoundTo *TrustedPublisherKey `json:"boundTo,omitempty"`
	// NotEstablished is the fixed ceiling of this projection. It is reported
	// with every result, including a bound one: a binding against the caller's
	// own supply is not a fact about who is trustworthy in the world, and it is
	// not a revocation check or an installation.
	NotEstablished []string `json:"notEstablished"`
}

// keyBindingNotEstablished is the fixed ceiling of this projection.
var keyBindingNotEstablished = []string{
	"trust-directory",
	"revocation",
	"install-or-enable",
}

// ProjectPublisherKeyBinding answers whether the signature evidence's key
// matches what the caller trusts, and for which publisher.
//
// The caller's trusted key set is the whole of the trust here: an empty set
// yields not-applicable rather than a binding, and a key the caller did not
// vouch for yields unbound rather than an error. The projection does not
// distinguish "the caller distrusts this key" from "the caller never heard of
// this key" — that distinction belongs to the caller's own policy, not to a
// read-only projection.
func ProjectPublisherKeyBinding(evidence SignatureEvidence, trusted []TrustedPublisherKey) PublisherKeyBindingReport {
	out := PublisherKeyBindingReport{
		SchemaVersion:  KeyBindingSchemaVersion,
		Status:         KeyBindingNotApplicable,
		Publisher:      evidence.Publisher,
		PublicKey:      evidence.PublicKey,
		TrustedCount:   len(trusted),
		NotEstablished: append([]string(nil), keyBindingNotEstablished...),
	}
	if evidence.PublicKey == "" || len(trusted) == 0 {
		return out
	}
	for i := range trusted {
		entry := trusted[i]
		// The sidecar's publisher name is not covered by the signature, so a
		// key trusted for one publisher must not bind under another's name.
		if entry.Publisher != "" && entry.Publisher == evidence.Publisher && samePublicKey(entry.PublicKey, evidence.PublicKey) {
			out.Status = KeyBindingBound
			out.BoundTo = &entry
			return out
		}
	}
	out.Status = KeyBindingUnbound
	return out
}

// samePublicKey reports whether two hex spellings name the same key bytes.
// Hex digits are read without regard to case everywhere a key is verified, so
// a comparison that honoured case would let a withdrawn key through (#7155).
func samePublicKey(a, b string) bool { return strings.EqualFold(a, b) }

// ParseTrustedPublisherKey parses a caller-supplied "publisher=hexkey" entry,
// the form a CLI flag takes. The key must be a valid ed25519 public key; a
// malformed key is refused rather than silently vouched for, because a trust
// set that holds an unusable key would make the binding answer unverifiable.
func ParseTrustedPublisherKey(entry string) (TrustedPublisherKey, error) {
	sep := -1
	for i := 0; i < len(entry); i++ {
		if entry[i] == '=' {
			sep = i
			break
		}
	}
	if sep <= 0 || sep == len(entry)-1 {
		return TrustedPublisherKey{}, fmt.Errorf("trusted key must be publisher=publickey, got %q", entry)
	}
	out := TrustedPublisherKey{
		Publisher: entry[:sep],
		PublicKey: entry[sep+1:],
	}
	raw, err := hex.DecodeString(out.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return TrustedPublisherKey{}, fmt.Errorf("trusted key for %s is not a 32-byte hex encoded ed25519 public key", out.Publisher)
	}
	return out, nil
}
