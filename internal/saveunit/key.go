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
	text := make([]string, len(parts))
	for i, part := range parts {
		name := string(part.Attribute)
		text[i] = name[strings.LastIndex(name, ".")+1:] + "=" + part.Value
	}
	return strings.Join(text, "/")
}
