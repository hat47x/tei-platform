package reportmedia

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// fingerprintOfBytes computes the fingerprint of asset bytes, shared with the
// Source Index so both name the same bytes the same way.
func fingerprintOfBytes(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// readTemplateJSON reads the two arrays a template asset may state: the fields
// it shows and the fields it requires.
//
// Unknown keys are ignored rather than refused, so an asset can carry extra
// layout facts this reader does not need without the whole report failing. A
// key that is not an array of strings is refused: guessing which parts of a
// value are names would put invented names into the document.
func readTemplateJSON(asset string) (fields []string, required []string, err error) {
	fields, err = stringArrayOf(asset, "fields")
	if err != nil {
		return nil, nil, err
	}
	required, err = stringArrayOf(asset, "required")
	if err != nil {
		return nil, nil, err
	}
	return fields, required, nil
}

// stringArrayOf reads one key of a JSON object as an array of strings.
// A missing key is an empty list: an asset that states no fields still states
// something, namely that the layout is not field-driven.
func stringArrayOf(asset, key string) ([]string, error) {
	// The asset is a small JSON object read by hand rather than unmarshalled
	// into a struct, so a template asset with other layout facts is not a
	// reason for this file to know their names.
	trimmed := strings.TrimSpace(asset)
	needle := `"` + key + `"`
	at := strings.Index(trimmed, needle)
	if at < 0 {
		return nil, nil
	}
	after := trimmed[at+len(needle):]
	after = strings.TrimLeft(after, " \t\r\n")
	if !strings.HasPrefix(after, ":") {
		return nil, nil
	}
	after = strings.TrimLeft(after[1:], " \t\r\n")
	if !strings.HasPrefix(after, "[") {
		return nil, fmt.Errorf("the %s key is not an array", key)
	}
	end := strings.Index(after, "]")
	if end < 0 {
		return nil, fmt.Errorf("the %s array is not closed", key)
	}
	inner := after[1:end]
	var values []string
	decoder := json.NewDecoder(strings.NewReader(inner))
	decoder.UseNumber()
	var items []interface{}
	if strings.TrimSpace(inner) != "" {
		if err := json.Unmarshal([]byte("["+inner+"]"), &items); err != nil {
			return nil, fmt.Errorf("the %s array is not a list of names: %v", key, err)
		}
	}
	for _, item := range items {
		name, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("the %s array carries a value that is not a name", key)
		}
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("the %s array carries an empty name", key)
		}
		values = append(values, name)
	}
	_ = decoder
	return values, nil
}
