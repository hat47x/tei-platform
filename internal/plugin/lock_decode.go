package plugin

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// LockEnvelopeSchemaVersion is the result envelope that `tei plugin-lock`
// writes around a Plugin Lock.
const LockEnvelopeSchemaVersion = "tei.cli.plugin-lock/v0"

// DecodeLock reads one Plugin Lock document. It accepts both the bare lock
// object (`{"formatVersion": 2, ...}`) and the LockEnvelopeSchemaVersion
// envelope (`{"schemaVersion": ..., "ok": true, "result": {...}}`), so every
// reader decodes and fingerprints the same lock whichever shape was stored.
//
// The shape is selected by the envelope markers `schemaVersion` or `result`,
// not by guessing a format version: a bare lock has neither, and an envelope
// carries its lock in `result`. A document with neither is decoded as a bare
// lock, so the "unsupported plugin lock format" message keeps naming the value
// it saw.
func DecodeLock(raw []byte) (Lock, error) {
	// Decode the top level once, both to choose the documented shape and to
	// refuse a second JSON document. json.Unmarshal rejects trailing values,
	// unlike a single Decoder.Decode call.
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return Lock{}, err
	}
	_, hasSchema := top["schemaVersion"]
	_, hasResult := top["result"]
	if !hasSchema && !hasResult {
		var lock Lock
		if err := json.Unmarshal(raw, &lock); err != nil {
			return Lock{}, err
		}
		return lock, nil
	}

	// The producer's envelope is transport metadata, not authority. Validate
	// it before unwrapping: a failed, wrong-version or wrong-mode envelope must
	// not silently become a successful lock (#6413). Unknown envelope fields
	// remain allowed for v0 additive compatibility; unknown fields of the lock
	// itself are refused by Lock.UnmarshalJSON.
	var envelope struct {
		SchemaVersion string          `json:"schemaVersion"`
		OK            bool            `json:"ok"`
		Mode          string          `json:"mode"`
		Result        json.RawMessage `json:"result"`
		Error         json.RawMessage `json:"error,omitempty"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Lock{}, fmt.Errorf("decode plugin-lock envelope: %w", err)
	}
	if envelope.SchemaVersion != LockEnvelopeSchemaVersion {
		return Lock{}, fmt.Errorf("plugin-lock envelope schemaVersion must be %s", LockEnvelopeSchemaVersion)
	}
	if !envelope.OK || !isJSONNull(envelope.Error) {
		return Lock{}, fmt.Errorf("plugin-lock envelope must be successful")
	}
	if envelope.Mode != "" && envelope.Mode != "environment" {
		return Lock{}, fmt.Errorf("plugin-lock envelope mode must be empty or environment")
	}
	if isJSONNull(envelope.Result) {
		return Lock{}, fmt.Errorf("plugin-lock envelope must contain a non-null result")
	}
	var lock Lock
	if err := json.Unmarshal(envelope.Result, &lock); err != nil {
		return Lock{}, fmt.Errorf("decode lock in result: %w", err)
	}
	return lock, nil
}

func isJSONNull(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null"))
}

// LockSHA256 returns the lowercase hexadecimal SHA-256 of the lock's
// canonical JSON. The canonical form is the Go encoding of the decoded Lock:
// fields in declaration order, no insignificant whitespace, and an absent or
// empty `environments`/`plugins` list written as `[]`. It therefore does not
// depend on the envelope, key order or formatting of the stored file. Array
// order is kept, because plugin order is part of what a lock pins.
func LockSHA256(lock Lock) (string, error) {
	if err := validatePluginLock(lock); err != nil {
		return "", err
	}
	canonical := lock
	canonical.Environments = make([]EnvironmentLock, len(lock.Environments))
	for i, environmentLock := range lock.Environments {
		if environmentLock.Plugins == nil {
			environmentLock.Plugins = []LockedPlugin{}
		}
		canonical.Environments[i] = environmentLock
	}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

type lockJSON Lock

// UnmarshalJSON refuses top-level fields that a supported lock format does not
// define. The format version is the extension point of a Plugin Lock: a field
// that this reader does not know would be dropped from every fingerprint, and a
// misspelt `generators` or `generationInputs` would silently leave a format 4
// lock without its generation pins. A lock whose format version is itself
// unsupported is decoded so that validation reports that version.
func (lock *Lock) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var decoded lockJSON
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	if supportedLockFormatVersion(decoded.FormatVersion) {
		seen := make(map[string]string, len(fields))
		for name := range fields {
			folded := strings.ToLower(name)
			switch folded {
			case "formatversion", "environments", "generators", "generationinputs":
			default:
				return invalidLock("plugin lock format %d has unknown top-level field %q", decoded.FormatVersion, name)
			}
			// encoding/json matches field names case-insensitively, so two
			// spellings of one field would leave the pinned value to key order.
			if other, ok := seen[folded]; ok {
				return invalidLock("plugin lock declares top-level field %q twice (%q and %q)", folded, other, name)
			}
			seen[folded] = name
		}
	}
	*lock = Lock(decoded)
	return nil
}
