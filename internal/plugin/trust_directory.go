package plugin

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Publisher trust directory.
//
// The key-binding projection answers whether a signature's key matches the
// keys the caller vouched for. Where the caller keeps that supply is the
// caller's business — but a supply that lives in a document can be read,
// re-read and used for many verifications, so this type is the document form
// of the caller's trust set.
//
// The directory is NOT signed. Protecting it from tampering belongs to wherever
// the caller keeps it; signing it would recurse (who signs the ledger's key?).
// The binding report keeps trust-directory in its notEstablished for exactly
// this reason.

// TrustDirectorySchemaVersion identifies the read-only trust-directory document
// this profile writes and reads.
const TrustDirectorySchemaVersion = "tei.plugin-trust-directory/v0"

// TrustDirectoryFormatVersion is the format version of the trust-directory
// document.
const TrustDirectoryFormatVersion = 1

// TrustDirectoryEntry is one publisher-to-key binding the caller vouches for.
type TrustDirectoryEntry struct {
	// Publisher names the publisher the key belongs to, as the caller declares
	// the binding.
	Publisher string `json:"publisher"`
	// PublicKey is the 32-byte ed25519 public key, hex encoded.
	PublicKey string `json:"publicKey"`
	// AddedAt records when the entry was added. It is a record for the reader,
	// not a verification input: the binding's validity does not depend on the
	// time.
	AddedAt string `json:"addedAt,omitempty"`
}

// PluginTrustDirectory is the document form of the caller's trusted key set.
// Reading one returns the same []TrustedPublisherKey the binding projection
// already consumes, so the directory is a new SUPPLY SOURCE, not a new meaning.
type PluginTrustDirectory struct {
	SchemaVersion string                `json:"schemaVersion"`
	FormatVersion int                   `json:"formatVersion"`
	Entries       []TrustDirectoryEntry `json:"entries"`
}

// TrustDirectoryFinding names one refusal in the trust-directory's own closed
// vocabulary. It does not borrow the signature or binding vocabularies: the
// directory answers "is this ledger readable as a trust set", which is a
// different question from "does this signature verify" or "does this key bind".
type TrustDirectoryFinding struct {
	Code    string `json:"code"`
	Subject string `json:"subject,omitempty"`
	Message string `json:"message"`
}

const (
	// TrustDirectoryCodeNotDecodable means the bytes are not a decodable
	// directory document at all.
	TrustDirectoryCodeNotDecodable = "TRUST_DIRECTORY_NOT_DECODABLE"
	// TrustDirectoryCodeNotCanonical means the bytes are not the canonical
	// serialization of the document they decode to.
	TrustDirectoryCodeNotCanonical = "TRUST_DIRECTORY_NOT_CANONICAL"
	// TrustDirectoryCodeWrongSchema means the document carries a schema version
	// other than the one this profile reads.
	TrustDirectoryCodeWrongSchema = "TRUST_DIRECTORY_SCHEMA_NOT_SUPPORTED"
	// TrustDirectoryCodeWrongFormat means the document carries a format version
	// other than the one this profile reads.
	TrustDirectoryCodeWrongFormat = "TRUST_DIRECTORY_FORMAT_NOT_SUPPORTED"
	// TrustDirectoryCodeDuplicateEntry means the same publisher=publicKey pair
	// appears more than once. A ledger readable two ways makes the binding
	// answer unverifiable.
	TrustDirectoryCodeDuplicateEntry = "TRUST_DIRECTORY_ENTRY_DUPLICATED"
	// TrustDirectoryCodeBadKey means an entry's key is not a valid ed25519
	// public key. An unusable key in the trust set would make the binding
	// answer unverifiable, so it is refused rather than vouched for.
	TrustDirectoryCodeBadKey = "TRUST_DIRECTORY_PUBLIC_KEY_INVALID"
)

// TrustDirectoryEvidence is the read-only result of reading a directory. It
// carries the parsed supply when the bytes were accepted, and every refusal in
// the directory vocabulary when they were not.
type TrustDirectoryEvidence struct {
	Accepted   bool                    `json:"accepted"`
	EntryCount int                     `json:"entryCount"`
	Findings   []TrustDirectoryFinding `json:"findings"`
	// NotEstablished is the fixed ceiling of this projection: a readable
	// directory is not a fact about who is trustworthy in the world, and it is
	// not a revocation check or an installation.
	NotEstablished []string `json:"notEstablished"`
}

// trustDirectoryNotEstablished is the fixed ceiling of this projection.
var trustDirectoryNotEstablished = []string{
	"trust-directory",
	"revocation",
	"install-or-enable",
}

// trustDirectoryDocument is the canonical serialization form of the directory.
// Signatures are not involved, but canonicality still matters: two callers
// reading the same ledger must get the same supply, and a document whose bytes
// differ from its canonical form is a document whose edit history is hidden.
type trustDirectoryDocument struct {
	SchemaVersion string                `json:"schemaVersion"`
	FormatVersion int                   `json:"formatVersion"`
	Entries       []TrustDirectoryEntry `json:"entries"`
}

// EncodePluginTrustDirectory writes the canonical directory bytes: the JSON
// encoding Go's marshaler produces, plus one newline, the same trailing
// convention the package and the signature sidecar use.
func EncodePluginTrustDirectory(dir PluginTrustDirectory) ([]byte, error) {
	out, err := json.Marshal(dir)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// ReadPluginTrustDirectory reads one directory byte sequence into the supply
// the binding projection consumes.
//
// The read is deterministic: the same bytes always produce the same supply or
// the same refusal. Duplicated pairs, malformed keys and non-canonical bytes
// are refused rather than silently accepted, because a trust set that is
// readable two ways, holds an unusable key, or hides its edit history would
// make the binding answer unverifiable.
func ReadPluginTrustDirectory(directoryBytes []byte) (TrustDirectoryEvidence, []TrustedPublisherKey) {
	out := TrustDirectoryEvidence{
		Accepted:       false,
		Findings:       []TrustDirectoryFinding{},
		NotEstablished: append([]string(nil), trustDirectoryNotEstablished...),
	}
	if len(directoryBytes) == 0 {
		out.Findings = append(out.Findings, TrustDirectoryFinding{
			Code:    TrustDirectoryCodeNotDecodable,
			Message: "trust directory bytes are empty",
		})
		return out, nil
	}
	trimmed := bytes.TrimSuffix(directoryBytes, []byte("\n"))
	var dir PluginTrustDirectory
	if err := json.Unmarshal(trimmed, &dir); err != nil {
		out.Findings = append(out.Findings, TrustDirectoryFinding{
			Code:    TrustDirectoryCodeNotDecodable,
			Message: "trust directory cannot be decoded: " + err.Error(),
		})
		return out, nil
	}
	canonical, err := json.Marshal(dir)
	if err != nil {
		out.Findings = append(out.Findings, TrustDirectoryFinding{
			Code:    TrustDirectoryCodeNotDecodable,
			Message: "trust directory cannot be re-encoded: " + err.Error(),
		})
		return out, nil
	}
	if !bytes.Equal(trimmed, canonical) {
		out.Findings = append(out.Findings, TrustDirectoryFinding{
			Code:    TrustDirectoryCodeNotCanonical,
			Message: "trust directory is not the canonical serialization of itself",
		})
		return out, nil
	}
	if dir.SchemaVersion != TrustDirectorySchemaVersion {
		out.Findings = append(out.Findings, TrustDirectoryFinding{
			Code:    TrustDirectoryCodeWrongSchema,
			Subject: dir.SchemaVersion,
			Message: fmt.Sprintf("trust directory schema %q is not the supported schema %q", dir.SchemaVersion, TrustDirectorySchemaVersion),
		})
		return out, nil
	}
	if dir.FormatVersion != TrustDirectoryFormatVersion {
		out.Findings = append(out.Findings, TrustDirectoryFinding{
			Code:    TrustDirectoryCodeWrongFormat,
			Subject: fmt.Sprintf("%d", dir.FormatVersion),
			Message: fmt.Sprintf("trust directory format %d is not the supported format %d", dir.FormatVersion, TrustDirectoryFormatVersion),
		})
		return out, nil
	}
	seen := map[string]bool{}
	supply := make([]TrustedPublisherKey, 0, len(dir.Entries))
	duplicated := false
	for _, entry := range dir.Entries {
		key := entry.Publisher + "=" + strings.ToLower(entry.PublicKey)
		if seen[key] {
			duplicated = true
			out.Findings = append(out.Findings, TrustDirectoryFinding{
				Code:    TrustDirectoryCodeDuplicateEntry,
				Subject: key,
				Message: fmt.Sprintf("trust directory repeats the entry %q", key),
			})
			continue
		}
		seen[key] = true
		raw, hexErr := hex.DecodeString(entry.PublicKey)
		if hexErr != nil || len(raw) != ed25519.PublicKeySize {
			out.Findings = append(out.Findings, TrustDirectoryFinding{
				Code:    TrustDirectoryCodeBadKey,
				Subject: entry.Publisher,
				Message: fmt.Sprintf("the key for %s is not a 32-byte hex encoded ed25519 public key", entry.Publisher),
			})
			continue
		}
		supply = append(supply, TrustedPublisherKey{
			Publisher: entry.Publisher,
			PublicKey: entry.PublicKey,
		})
	}
	if duplicated || hasTrustFinding(out.Findings, TrustDirectoryCodeBadKey) {
		return out, nil
	}
	out.Accepted = true
	out.EntryCount = len(supply)
	return out, supply
}

func hasTrustFinding(findings []TrustDirectoryFinding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}
