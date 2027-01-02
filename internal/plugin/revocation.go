package plugin

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Publisher key revocation list.
//
// A signature can be valid and its key can be in the caller's trust directory,
// and the key can still be unusable: the publisher may have withdrawn it. The
// authoritative revocation lives in the world (the publisher declares it and
// it reaches the caller), and TEI's read-only boundary has no network, so a
// revocation lookup server is not something the check layer can host. The list
// is therefore a document the caller supplies — the same judgment the trust
// directory made.
//
// The match key is the PUBLIC KEY, not the publisher name: a key's revocation
// attaches to the key. A publisher rotating keys means the revocation hits the
// old key only, and a name is something the caller can spell differently.

// RevocationListSchemaVersion identifies the read-only revocation list document
// this profile writes and reads.
const RevocationListSchemaVersion = "tei.plugin-revocation-list/v0"

// RevocationListFormatVersion is the format version of the revocation list
// document.
const RevocationListFormatVersion = 1

// RevocationEntry is one key the list withdraws.
type RevocationEntry struct {
	// PublicKey is the 32-byte ed25519 public key, hex encoded. This is the
	// match key.
	PublicKey string `json:"publicKey"`
	// Publisher records the name the list carried when the key was withdrawn.
	// It is a record for the reader, not a match input.
	Publisher string `json:"publisher,omitempty"`
	// RevokedAt records when the withdrawal was recorded. It is a record for
	// the reader, not a verification input.
	RevokedAt string `json:"revokedAt,omitempty"`
}

// PluginRevocationList is the document form of the caller's withdrawn keys.
type PluginRevocationList struct {
	SchemaVersion string            `json:"schemaVersion"`
	FormatVersion int               `json:"formatVersion"`
	Entries       []RevocationEntry `json:"entries"`
}

// RevocationListFinding names one refusal in the revocation list's own closed
// vocabulary. It does not borrow the signature, binding or directory
// vocabularies: the list answers "is this withdrawal ledger readable", which is
// a different question from the others.
type RevocationListFinding struct {
	Code    string `json:"code"`
	Subject string `json:"subject,omitempty"`
	Message string `json:"message"`
}

const (
	// RevocationListCodeNotDecodable means the bytes are not a decodable list
	// document at all.
	RevocationListCodeNotDecodable = "REVOCATION_LIST_NOT_DECODABLE"
	// RevocationListCodeNotCanonical means the bytes are not the canonical
	// serialization of the document they decode to.
	RevocationListCodeNotCanonical = "REVOCATION_LIST_NOT_CANONICAL"
	// RevocationListCodeWrongSchema means the document carries a schema version
	// other than the one this profile reads.
	RevocationListCodeWrongSchema = "REVOCATION_LIST_SCHEMA_NOT_SUPPORTED"
	// RevocationListCodeWrongFormat means the document carries a format version
	// other than the one this profile reads.
	RevocationListCodeWrongFormat = "REVOCATION_LIST_FORMAT_NOT_SUPPORTED"
	// RevocationListCodeDuplicateEntry means the same key appears more than
	// once. A withdrawal ledger readable two ways makes the check's answer
	// unverifiable.
	RevocationListCodeDuplicateEntry = "REVOCATION_LIST_ENTRY_DUPLICATED"
	// RevocationListCodeBadKey means an entry's key is not a valid ed25519
	// public key. An unusable key in the list would make the refusal
	// unverifiable, so it is refused rather than recorded.
	RevocationListCodeBadKey = "REVOCATION_LIST_PUBLIC_KEY_INVALID"
)

// RevocationListEvidence is the read-only result of reading a list.
type RevocationListEvidence struct {
	Accepted   bool                    `json:"accepted"`
	EntryCount int                     `json:"entryCount"`
	Findings   []RevocationListFinding `json:"findings"`
	// NotEstablished is the fixed ceiling of this projection: a readable list
	// is not a fact about the world's current revocation state, and it is not
	// an installation.
	NotEstablished []string `json:"notEstablished"`
}

// revocationListNotEstablished is the fixed ceiling of this projection.
var revocationListNotEstablished = []string{
	"revocation-freshness",
	"install-or-enable",
}

// EncodePluginRevocationList writes the canonical list bytes: the JSON encoding
// Go's marshaler produces, plus one newline, the same trailing convention the
// package, sidecar and trust directory use.
func EncodePluginRevocationList(list PluginRevocationList) ([]byte, error) {
	out, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// ReadPluginRevocationList reads one list byte sequence into the withdrawn-key
// set the signature check consumes.
//
// The read is deterministic: the same bytes always produce the same withdrawn
// set or the same refusal. Duplicated keys, malformed keys and non-canonical
// bytes are refused rather than silently accepted, because a withdrawal ledger
// readable two ways, holding an unusable key, or hiding its edit history would
// make the refusal unverifiable.
func ReadPluginRevocationList(listBytes []byte) (RevocationListEvidence, []RevocationEntry) {
	out := RevocationListEvidence{
		Accepted:       false,
		Findings:       []RevocationListFinding{},
		NotEstablished: append([]string(nil), revocationListNotEstablished...),
	}
	if len(listBytes) == 0 {
		out.Findings = append(out.Findings, RevocationListFinding{
			Code:    RevocationListCodeNotDecodable,
			Message: "revocation list bytes are empty",
		})
		return out, nil
	}
	trimmed := bytes.TrimSuffix(listBytes, []byte("\n"))
	var list PluginRevocationList
	if err := json.Unmarshal(trimmed, &list); err != nil {
		out.Findings = append(out.Findings, RevocationListFinding{
			Code:    RevocationListCodeNotDecodable,
			Message: "revocation list cannot be decoded: " + err.Error(),
		})
		return out, nil
	}
	canonical, err := json.Marshal(list)
	if err != nil {
		out.Findings = append(out.Findings, RevocationListFinding{
			Code:    RevocationListCodeNotDecodable,
			Message: "revocation list cannot be re-encoded: " + err.Error(),
		})
		return out, nil
	}
	if !bytes.Equal(trimmed, canonical) {
		out.Findings = append(out.Findings, RevocationListFinding{
			Code:    RevocationListCodeNotCanonical,
			Message: "revocation list is not the canonical serialization of itself",
		})
		return out, nil
	}
	if list.SchemaVersion != RevocationListSchemaVersion {
		out.Findings = append(out.Findings, RevocationListFinding{
			Code:    RevocationListCodeWrongSchema,
			Subject: list.SchemaVersion,
			Message: fmt.Sprintf("revocation list schema %q is not the supported schema %q", list.SchemaVersion, RevocationListSchemaVersion),
		})
		return out, nil
	}
	if list.FormatVersion != RevocationListFormatVersion {
		out.Findings = append(out.Findings, RevocationListFinding{
			Code:    RevocationListCodeWrongFormat,
			Subject: fmt.Sprintf("%d", list.FormatVersion),
			Message: fmt.Sprintf("revocation list format %d is not the supported format %d", list.FormatVersion, RevocationListFormatVersion),
		})
		return out, nil
	}
	seen := map[string]bool{}
	withdrawn := make([]RevocationEntry, 0, len(list.Entries))
	duplicated, badKey := false, false
	for _, entry := range list.Entries {
		if raw, hexErr := hex.DecodeString(entry.PublicKey); hexErr != nil || len(raw) != ed25519.PublicKeySize {
			badKey = true
			out.Findings = append(out.Findings, RevocationListFinding{
				Code:    RevocationListCodeBadKey,
				Subject: entry.PublicKey,
				Message: fmt.Sprintf("revocation list key %q is not a 32-byte hex encoded ed25519 public key", entry.PublicKey),
			})
			continue
		}
		key := strings.ToLower(entry.PublicKey)
		if seen[key] {
			duplicated = true
			out.Findings = append(out.Findings, RevocationListFinding{
				Code:    RevocationListCodeDuplicateEntry,
				Subject: entry.PublicKey,
				Message: fmt.Sprintf("revocation list repeats the key %q", entry.PublicKey),
			})
			continue
		}
		seen[key] = true
		withdrawn = append(withdrawn, entry)
	}
	if duplicated || badKey {
		return out, nil
	}
	out.Accepted = true
	out.EntryCount = len(withdrawn)
	return out, withdrawn
}

// signatureRevoked codes the refusal the signature check returns when the
// signing key appears in a supplied revocation list. It lives in the signature
// vocabulary: the question "is this signature usable" is the signature check's
// question, and revocation is one of the ways the answer becomes no.
const signatureRevokedCode = "SIGNATURE_KEY_REVOKED"

// ApplyRevocation refuses the evidence when the signing key appears in the
// withdrawn set. Revocation is checked BEFORE binding: a withdrawn key is
// unusable, and a binding answer for an unusable key would be an answer the
// caller cannot act on. It returns whether the evidence was refused.
func ApplyRevocation(evidence *SignatureEvidence, withdrawn []RevocationEntry) bool {
	if len(withdrawn) == 0 || evidence.PublicKey == "" {
		return false
	}
	for _, entry := range withdrawn {
		if samePublicKey(entry.PublicKey, evidence.PublicKey) {
			evidence.Status = SignatureRefused
			evidence.Findings = append(evidence.Findings, SignatureFinding{
				Code:    signatureRevokedCode,
				Subject: evidence.Publisher,
				Message: "the signing key appears in the supplied revocation list, so the signature is unusable regardless of its validity",
			})
			return true
		}
	}
	return false
}
