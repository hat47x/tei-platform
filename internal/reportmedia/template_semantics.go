package reportmedia

import (
	"fmt"
	"strings"
)

// The template semantics contract turns a layout asset's bytes into the rules
// the report carries: which fields it shows, in which order, and which of them
// the asset says are required.
//
// A template asset is bytes a caller supplies. On its own it says nothing about
// the report: a reader cannot tell from the name `a4-v1` which fields the
// layout shows or in what order. So the semantics are extracted from the asset
// and carried in the document, where a reader can read them without opening the
// asset.
//
// The extraction is deliberately small. It reads a JSON object whose keys are
// the field names the asset shows, in the order the array states them, and an
// optional `required` array naming the fields the asset will not print without.
// A format that cannot be read this way is refused rather than guessed at,
// because a report whose fields were inferred from an asset the writer did not
// understand is a report the reader was misled about.

// TemplateSemantics is what a layout asset says a report shows.
type TemplateSemantics struct {
	// Name is the name the Pattern declared for the asset.
	Name string `json:"name"`
	// Fingerprint is the fingerprint of the asset's bytes the semantics were
	// read from, so the semantics and the bytes cannot drift apart.
	Fingerprint string `json:"fingerprint"`
	// Fields lists the field names the asset shows, in the order the asset
	// states them.
	Fields []string `json:"fields,omitempty"`
	// Required lists the fields the asset will not print without.
	Required []string `json:"required,omitempty"`
}

// ErrUnsupportedTemplate reports a template asset whose bytes this reader
// cannot turn into semantics. It is returned instead of guessing, because a
// report whose fields were inferred from an unreadable asset is a report the
// reader was misled about.
var ErrUnsupportedTemplate = fmt.Errorf("report template semantics cannot be read")

// TemplateSemanticsOf reads the layout rules a JSON template asset states.
//
// The asset is a JSON object with an optional `fields` array (the field names
// the asset shows, in order) and an optional `required` array (the fields the
// asset will not print without). A field in `required` that `fields` does not
// show is refused: an asset that requires a field it never prints would make
// the report impossible to fill.
func TemplateSemanticsOf(asset TemplateAsset, content []byte) (TemplateSemantics, error) {
	if strings.TrimSpace(asset.Name) == "" {
		return TemplateSemantics{}, fmt.Errorf("%w: the asset names no template", ErrUnsupportedTemplate)
	}
	if asset.Fingerprint != "" && asset.Fingerprint != FingerprintOf(content) {
		return TemplateSemantics{}, fmt.Errorf("%w: the asset bytes do not match the fingerprint the workspace recorded", ErrUnsupportedTemplate)
	}
	trimmed := strings.TrimSpace(string(content))
	if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") {
		return TemplateSemantics{}, fmt.Errorf("%w: the template asset is not a JSON object", ErrUnsupportedTemplate)
	}
	fields, required, err := readTemplateJSON(trimmed)
	if err != nil {
		return TemplateSemantics{}, fmt.Errorf("%w: %v", ErrUnsupportedTemplate, err)
	}
	for _, name := range required {
		if !containsStringItem(fields, name) {
			return TemplateSemantics{}, fmt.Errorf(
				"%w: the asset requires %q but never shows it", ErrUnsupportedTemplate, name)
		}
	}
	return TemplateSemantics{
		Name:        asset.Name,
		Fingerprint: asset.Fingerprint,
		Fields:      fields,
		Required:    required,
	}, nil
}

// FingerprintOf computes the fingerprint of template asset bytes, so a caller
// that reads an asset can check it against the fingerprint the workspace
// recorded before trusting what it says.
func FingerprintOf(content []byte) string {
	return fingerprintOfBytes(content)
}

// containsStringItem reports whether the list carries the name.
func containsStringItem(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}
