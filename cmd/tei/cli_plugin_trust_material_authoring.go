package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"tei/internal/plugin"
)

// pluginTrustDirectoryReport is the consumer-side result of building trust material:
// what was written, which entries were added, and what a caller must keep in mind.
type pluginTrustDirectoryReport struct {
	SchemaVersion string `json:"schemaVersion"`
	OutputPath    string `json:"outputPath"`
	OutputDigest  string `json:"outputDigest"`
	EntryCount    int    `json:"entryCount"`
	// Added names the pairs this run appended. A pair that was already present
	// is refused, so this list is exactly what changed.
	Added []string `json:"added"`
	// Written reports whether the file was created.
	Written bool `json:"written"`
	// NotEstablished is the fixed ceiling of this command: it writes down the
	// caller's own trust claims and decides nothing about who is trustworthy.
	NotEstablished []string `json:"notEstablished"`
}

// trustDirectoryAuthoringNotEstablished is reported with every result.
var trustDirectoryAuthoringNotEstablished = []string{
	"publisher-key-binding",
	"revocation",
	"trust-directory",
	"install-or-enable",
}

// pluginTrustDirectoryJSON serves `plugin-trust-directory`.
//
// It writes a canonical trust-directory document from the caller's own claims: an
// existing canonical directory (-from, optional) plus the pairs named by -entry.
// The bytes are produced by the same encoder the reader accepts, so a caller never
// writes the canonical serialization by hand — a hand-edited JSON file is refused
// as non-canonical by design, and that refusal is why this command exists.
//
// The command records the caller's claims. It does not decide who is
// trustworthy: that judgment is the caller's, and the directory is where it lives.
func pluginTrustDirectoryJSON(out io.Writer, fromPath string, entryArgs []string, outputPath, addedAt string, extraArgs int) (int, error) {
	if outputPath == "" {
		return resultInvalidArgument(out, "plugin-trust-directory", "plugin-trust-directory requires -out")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-trust-directory", "plugin-trust-directory does not accept positional arguments")
	}
	directory := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries:       []plugin.TrustDirectoryEntry{},
	}
	if fromPath != "" {
		fromBytes, readErr := os.ReadFile(fromPath)
		if readErr != nil {
			return resultInputLoadFailure(out, "plugin-trust-directory", readErr)
		}
		evidence, _ := plugin.ReadPluginTrustDirectory(fromBytes)
		if !evidence.Accepted {
			return emitResult(out, resultFailure("plugin-trust-directory", resultCodeInvalidArgument,
				trustDirectoryError(evidence)), 2)
		}
		// The existing entries are carried as written: their recorded addedAt is
		// the record the caller already holds, so this command does not rewrite it.
		var existing plugin.PluginTrustDirectory
		if err := json.Unmarshal(bytes.TrimSuffix(fromBytes, []byte("\n")), &existing); err != nil {
			return resultInvalidArgument(out, "plugin-trust-directory", "the trust directory cannot be decoded: "+err.Error())
		}
		directory.Entries = append(directory.Entries, existing.Entries...)
	}

	stamp := time.Now().UTC()
	if addedAt != "" {
		parsed, parseErr := time.Parse(time.RFC3339, addedAt)
		if parseErr != nil {
			return resultInvalidArgument(out, "plugin-trust-directory", "invalid -added-at: "+parseErr.Error())
		}
		stamp = parsed.UTC()
	}
	seen := map[string]bool{}
	for _, entry := range directory.Entries {
		seen[entry.Publisher+"="+strings.ToLower(entry.PublicKey)] = true
	}
	added := make([]string, 0, len(entryArgs))
	for _, arg := range entryArgs {
		parsed, parseErr := plugin.ParseTrustedPublisherKey(arg)
		if parseErr != nil {
			return resultInvalidArgument(out, "plugin-trust-directory", parseErr.Error())
		}
		pair := parsed.Publisher + "=" + parsed.PublicKey
		if seen[parsed.Publisher+"="+strings.ToLower(parsed.PublicKey)] {
			return resultInvalidArgument(out, "plugin-trust-directory",
				"the pair "+pair+" is already in the trust directory; adding it again would make the caller's intent two ways")
		}
		seen[parsed.Publisher+"="+strings.ToLower(parsed.PublicKey)] = true
		added = append(added, pair)
		directory.Entries = append(directory.Entries, plugin.TrustDirectoryEntry{
			Publisher: parsed.Publisher,
			PublicKey: parsed.PublicKey,
			AddedAt:   stamp.Format(time.RFC3339),
		})
	}

	document, encodeErr := plugin.EncodePluginTrustDirectory(directory)
	if encodeErr != nil {
		return emitResult(out, resultFailure("plugin-trust-directory", resultCodeInvalidArgument, encodeErr), 2)
	}
	// The command's own reader must accept what the command is about to write: a
	// writer that produced bytes its reader refuses would hand the consumer a
	// document that cannot be used.
	evidence, supply := plugin.ReadPluginTrustDirectory(document)
	if !evidence.Accepted {
		return emitResult(out, resultFailure("plugin-trust-directory", resultCodeInvalidArgument,
			trustDirectoryError(evidence)), 2)
	}
	if err := writeFileNoClobber(outputPath, document); err != nil {
		return resultInputLoadFailure(out, "plugin-trust-directory", err)
	}
	report := pluginTrustDirectoryReport{
		SchemaVersion:  resultSchemaVersion("plugin-trust-directory"),
		OutputPath:     outputPath,
		OutputDigest:   plugin.BuildOutputDigest(document),
		EntryCount:     len(supply),
		Added:          added,
		Written:        true,
		NotEstablished: append([]string(nil), trustDirectoryAuthoringNotEstablished...),
	}
	return emitResult(out, resultEnvelope("plugin-trust-directory", "", report), 0)
}

// pluginRevocationListReport is the consumer-side result of building a revocation
// list.
type pluginRevocationListReport struct {
	SchemaVersion string `json:"schemaVersion"`
	OutputPath    string `json:"outputPath"`
	OutputDigest  string `json:"outputDigest"`
	EntryCount    int    `json:"entryCount"`
	// Added lists the keys this run appended, so the caller sees exactly what
	// changed.
	Added   []string `json:"added"`
	Written bool     `json:"written"`
	// NotEstablished is the fixed ceiling of this command. It records withdrawals
	// the caller declared; it does not decide that a key is unusable now.
	NotEstablished []string `json:"notEstablished"`
}

// revocationListAuthoringNotEstablished is reported with every result.
var revocationListAuthoringNotEstablished = []string{
	"revocation-freshness",
	"trust-directory",
	"install-or-enable",
}

// pluginRevocationListJSON serves `plugin-revocation-list`.
//
// It writes a canonical revocation-list document from the caller's own
// declarations: an existing canonical list (-from, optional) plus the keys named
// by -revoked-key. Like the trust directory, the canonical bytes are produced here because
// a hand-edited JSON file is refused as non-canonical by design.
//
// A key may be given as bare hex or as publisher=hex; the publisher is a record,
// never a match input — a key's withdrawal attaches to the key.
func pluginRevocationListJSON(out io.Writer, fromPath string, keyArgs []string, outputPath, revokedAt string, extraArgs int) (int, error) {
	if outputPath == "" {
		return resultInvalidArgument(out, "plugin-revocation-list", "plugin-revocation-list requires -out")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-revocation-list", "plugin-revocation-list does not accept positional arguments")
	}
	list := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
		Entries:       []plugin.RevocationEntry{},
	}
	if fromPath != "" {
		fromBytes, readErr := os.ReadFile(fromPath)
		if readErr != nil {
			return resultInputLoadFailure(out, "plugin-revocation-list", readErr)
		}
		evidence, _ := plugin.ReadPluginRevocationList(fromBytes)
		if !evidence.Accepted {
			return emitResult(out, resultFailure("plugin-revocation-list", resultCodeInvalidArgument,
				revocationListError(evidence)), 2)
		}
		var existing plugin.PluginRevocationList
		if err := json.Unmarshal(bytes.TrimSuffix(fromBytes, []byte("\n")), &existing); err != nil {
			return resultInvalidArgument(out, "plugin-revocation-list", "the revocation list cannot be decoded: "+err.Error())
		}
		list.Entries = append(list.Entries, existing.Entries...)
	}

	stamp := time.Now().UTC()
	if revokedAt != "" {
		parsed, parseErr := time.Parse(time.RFC3339, revokedAt)
		if parseErr != nil {
			return resultInvalidArgument(out, "plugin-revocation-list", "invalid -revoked-at: "+parseErr.Error())
		}
		stamp = parsed.UTC()
	}
	seen := map[string]bool{}
	for _, entry := range list.Entries {
		seen[strings.ToLower(entry.PublicKey)] = true
	}
	added := make([]string, 0, len(keyArgs))
	for _, arg := range keyArgs {
		key, publisher, parseErr := parseRevocationKeyArgument(arg)
		if parseErr != nil {
			return resultInvalidArgument(out, "plugin-revocation-list", parseErr.Error())
		}
		if seen[strings.ToLower(key)] {
			return resultInvalidArgument(out, "plugin-revocation-list",
				"the key "+key+" is already in the revocation list; adding it again would make the caller's intent two ways")
		}
		seen[strings.ToLower(key)] = true
		added = append(added, key)
		list.Entries = append(list.Entries, plugin.RevocationEntry{
			PublicKey: key,
			Publisher: publisher,
			RevokedAt: stamp.Format(time.RFC3339),
		})
	}

	document, encodeErr := plugin.EncodePluginRevocationList(list)
	if encodeErr != nil {
		return emitResult(out, resultFailure("plugin-revocation-list", resultCodeInvalidArgument, encodeErr), 2)
	}
	evidence, supply := plugin.ReadPluginRevocationList(document)
	if !evidence.Accepted {
		return emitResult(out, resultFailure("plugin-revocation-list", resultCodeInvalidArgument,
			revocationListError(evidence)), 2)
	}
	if err := writeFileNoClobber(outputPath, document); err != nil {
		return resultInputLoadFailure(out, "plugin-revocation-list", err)
	}
	report := pluginRevocationListReport{
		SchemaVersion:  resultSchemaVersion("plugin-revocation-list"),
		OutputPath:     outputPath,
		OutputDigest:   plugin.BuildOutputDigest(document),
		EntryCount:     len(supply),
		Added:          added,
		Written:        true,
		NotEstablished: append([]string(nil), revocationListAuthoringNotEstablished...),
	}
	return emitResult(out, resultEnvelope("plugin-revocation-list", "", report), 0)
}

// parseRevocationKeyArgument accepts bare hex or publisher=hex and returns the
// key plus the publisher record (empty when none was given).
func parseRevocationKeyArgument(arg string) (string, string, error) {
	publisher := ""
	key := arg
	if sep := bytes.IndexByte([]byte(arg), '='); sep >= 0 {
		publisher = arg[:sep]
		key = arg[sep+1:]
		if publisher == "" {
			return "", "", fmt.Errorf("the publisher before '=' must not be empty: %q", arg)
		}
	}
	if len(key) == 0 {
		return "", "", fmt.Errorf("a revocation key must be hex or publisher=hex, got %q", arg)
	}
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return "", "", fmt.Errorf("%q is not a 32-byte hex encoded ed25519 public key", key)
	}
	return key, publisher, nil
}
