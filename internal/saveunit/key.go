package saveunit

import (
	"strconv"
	"strings"

	"tei/internal/core"
)

// KeyValue is one attribute of a row's identifying key and its value. The
// attribute's mapping gives the value its type.
type KeyValue struct {
	Attribute core.CanonicalID
	Value     string
}

// EncodeKey builds the identity string carried by EntityChange.Key and
// EntityKey.Key from attribute/value pairs. Each element is quoted, so a value
// holding "/", "=" or a quote cannot be read as another pair (#8563).
func EncodeKey(parts ...KeyValue) string {
	var b strings.Builder
	for _, part := range parts {
		b.WriteString(strconv.Quote(string(part.Attribute)))
		b.WriteString(strconv.Quote(part.Value))
	}
	return b.String()
}

func decodeKey(key string) ([]KeyValue, bool) {
	var out []KeyValue
	next := func() (string, bool) {
		quoted, err := strconv.QuotedPrefix(key)
		if err != nil {
			return "", false
		}
		key = key[len(quoted):]
		text, err := strconv.Unquote(quoted)
		return text, err == nil
	}
	for key != "" {
		attribute, ok := next()
		if !ok {
			return nil, false
		}
		value, ok := next()
		if !ok {
			return nil, false
		}
		out = append(out, KeyValue{Attribute: core.CanonicalID(attribute), Value: value})
	}
	return out, len(out) > 0
}

// KeyText is the form of a key for people to read ("order=ORD-1/line=1"). It is
// ambiguous when a value holds a delimiter, so it never identifies a row. A key
// that EncodeKey did not build is returned as it is.
func KeyText(key string) string {
	parts, ok := decodeKey(key)
	if !ok {
		return key
	}
	return joinKeyParts(parts, func(value string) string { return value })
}

// KeyResource is the form of a key that names one row in an authorization
// resource. A key whose values hold no "/" is named exactly as KeyText writes
// it, "%" included, so every grant given before keys were encoded still names
// the row it named. A key with a "/" in a value could not be saved then; it is
// named "escaped/" plus the same form with "%" and "/" inside a value written
// "%25" and "%2F". No earlier name starts with a segment without "=", so an
// earlier grant never reaches such a row, and no two rows share a name. ok is
// false for a key that EncodeKey did not build.
func KeyResource(key string) (resource string, ok bool) {
	parts, ok := decodeKey(key)
	if !ok {
		return "", false
	}
	for _, part := range parts {
		if strings.Contains(part.Value, "/") {
			return "escaped/" + joinKeyParts(parts, strings.NewReplacer("%", "%25", "/", "%2F").Replace), true
		}
	}
	return KeyText(key), true
}

func joinKeyParts(parts []KeyValue, spell func(string) string) string {
	text := make([]string, len(parts))
	for i, part := range parts {
		name := string(part.Attribute)
		text[i] = name[strings.LastIndex(name, ".")+1:] + "=" + spell(part.Value)
	}
	return strings.Join(text, "/")
}
