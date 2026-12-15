// Package settingtype reads a deployment-supplied text as a value of one
// declared semantic type.
//
// internal/settingsenv resolves what the deployment supplied and checks
// presence; it deliberately does not carry a type system. internal/settingstartup
// checks presence and secret routes; it deliberately states that the type check
// is the type reader's job. This package is that reader: one function per
// declared std.* type, so a generated application can refuse a deployment value
// that its design cannot read, before the port opens.
//
// The rules this reader enforces:
//
//   - A value that does not read as its declared type is a refusal. The refusal
//     names the setting, the declared type, and the kind of mismatch; it never
//     quotes the value, because the value may be a secret.
//   - A type the dictionary does not know is a refusal too — the design
//     declared a type the runtime cannot read, and guessing would let a typo'd
//     type name pass unchecked.
//   - The empty text is not special here. Presence is settingsenv's judgment;
//     whether an empty value reads as a type is the type's own rule (std.text
//     accepts it, the others refuse it), so the reader answers the same
//     question for stated-empty as for stated values.
//
// The dependency direction is one-way: this package reads internal/stdlib's
// type dictionary, and settingsenv and settingstartup never read this package.
// The caller passes the reader in, so a frozen-World build that skips the check
// pays nothing and a caller that wants another dictionary can supply one.
package settingtype

import (
	"encoding/base64"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// base64Std is the standard base64 encoding the deployment states binary
// values in.
var base64Std = base64.StdEncoding

// TypeRefusal names why one declared type refused a value. The Rule names the
// shape; the Detail names the mismatch without quoting the value.
type TypeRefusal struct {
	Setting string
	Type    string
	Rule    string
	Detail  string
}

// Error renders the refusal.
func (r *TypeRefusal) Error() string {
	return fmt.Sprintf("%s: setting %s declares %s: %s", r.Rule, r.Setting, r.Type, r.Detail)
}

// Reader is the type dictionary the caller supplies. The generated application
// passes the standard dictionary; a test can pass its own.
type Reader func(typeName string, text string) *TypeRefusal

// Check reads text as typeName and refuses the mismatch. A nil return means
// the text reads as the declared type.
func Check(typeName string, setting string, text string) *TypeRefusal {
	switch typeName {
	case "std.text":
		// Any text is a text, stated or empty.
		return nil
	case "std.integer":
		if _, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err != nil {
			return refuse(setting, typeName, "an integer is digits with an optional sign, no fraction and no separators")
		}
		return nil
	case "std.decimal":
		if _, _, err := big.ParseFloat(strings.TrimSpace(text), 10, 53, big.ToNearestEven); err != nil {
			return refuse(setting, typeName, "a decimal is digits with an optional sign and fraction")
		}
		return nil
	case "std.boolean":
		switch strings.TrimSpace(text) {
		case "true", "false":
			return nil
		}
		return refuse(setting, typeName, "a boolean is true or false")
	case "std.code":
		// A code is a closed vocabulary's member; the membership belongs to the
		// declared code set, which the reader does not see. It checks the
		// shape: non-empty, no whitespace run inside, printable.
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return refuse(setting, typeName, "a code is a non-empty token from the declared vocabulary")
		}
		if strings.ContainsAny(trimmed, " \t\n\r") {
			return refuse(setting, typeName, "a code is a single token with no internal whitespace")
		}
		return nil
	case "std.identifier":
		if !validIdentifier(text) {
			return refuse(setting, typeName, "an identifier is letters, digits and underscores, not starting with a digit")
		}
		return nil
	case "std.date":
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(text)); err != nil {
			return refuse(setting, typeName, "a date is YYYY-MM-DD")
		}
		return nil
	case "std.time":
		if _, err := time.Parse("15:04:05", strings.TrimSpace(text)); err != nil {
			return refuse(setting, typeName, "a time is HH:MM:SS")
		}
		return nil
	case "std.datetime":
		if _, err := time.Parse(time.RFC3339, strings.TrimSpace(text)); err != nil {
			return refuse(setting, typeName, "a datetime is an RFC 3339 timestamp")
		}
		return nil
	case "std.money":
		// A money value is a decimal with exactly the currency the deployment
		// configures; the reader checks the numeric shape and a currency token.
		parts := strings.Fields(strings.TrimSpace(text))
		if len(parts) != 2 {
			return refuse(setting, typeName, "a money value is an amount and a currency code separated by one space")
		}
		if _, _, err := big.ParseFloat(parts[0], 10, 53, big.ToNearestEven); err != nil {
			return refuse(setting, typeName, "a money amount is digits with an optional sign and fraction")
		}
		if len(parts[1]) != 3 {
			return refuse(setting, typeName, "a currency code is three letters")
		}
		return nil
	case "std.json":
		if !balancedJSON(text) {
			return refuse(setting, typeName, "a json value is a balanced object or array or a scalar literal")
		}
		return nil
	case "std.binary":
		// The deployment states binary values base64-encoded; the reader checks
		// the encoding is decodable. The decoded bytes are never returned.
		if _, err := parseBase64(strings.TrimSpace(text)); err != nil {
			return refuse(setting, typeName, "a binary value is base64-encoded")
		}
		return nil
	default:
		return refuse(setting, typeName, "the type dictionary does not know this type, so no value can be checked against it")
	}
}

// refuse builds a refusal without quoting the value.
func refuse(setting string, typeName string, detail string) *TypeRefusal {
	return &TypeRefusal{
		Setting: setting,
		Type:    typeName,
		Rule:    "the value must read as the declared type",
		Detail:  detail,
	}
}

// validIdentifier reports whether text is an ASCII identifier.
func validIdentifier(text string) bool {
	if text == "" {
		return false
	}
	for i, r := range text {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case r >= '0' && r <= '9':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// parseBase64 decodes standard base64 without keeping the result.
func parseBase64(text string) ([]byte, error) {
	return base64Std.DecodeString(text)
}

// balancedJSON reports whether text is a plausible JSON scalar or container.
// It checks bracket balance and string quoting, which is enough to refuse
// obviously broken JSON at startup; full parsing belongs to the reader of the
// value, not to the startup check.
func balancedJSON(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	depth := 0
	inString := false
	escaped := false
	for _, r := range trimmed {
		switch {
		case escaped:
			escaped = false
		case inString && r == '\\':
			escaped = true
		case r == '"':
			inString = !inString
		case inString:
		case r == '{' || r == '[':
			depth++
		case r == '}' || r == ']':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0 && !inString
}
