package targetgen

import (
	"bytes"
	"fmt"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
)

// Publish verifies the Target-specific correspondence between the selected
// Rules, their input record and the application before writing any file.
func (app Application) Publish(dir string, replace bool) (publish.Outcome, error) {
	if _, err := app.Emitted.ManifestFor(app.Input, Generation); err != nil {
		return publish.Outcome{}, fmt.Errorf("validate generated Rules before publishing: %w", err)
	}
	pins := app.Input.Rules
	if app.Input.Schema == record.InputRecordSchema {
		pins = []record.SourcePin{app.Input.Rule}
	}
	if len(app.Rules) != len(pins) {
		return publish.Outcome{}, fmt.Errorf("selected %d Rules, but the input record names %d", len(app.Rules), len(pins))
	}
	for i, pin := range pins {
		if pin.Subject.Kind != "semantic-validation" || pin.Subject.ID != app.Rules[i].ID {
			return publish.Outcome{}, fmt.Errorf("input record does not name the selected Rule %s: %s %s",
				app.Rules[i].ID, pin.Subject.Kind, pin.Subject.ID)
		}
	}

	caller, err := callerSource(app.Emitted, app.Rules)
	if err != nil {
		return publish.Outcome{}, err
	}
	expected := make(map[string][]byte, len(app.Emitted.Files)+1)
	expected["app.go"] = caller
	for _, file := range app.Emitted.Files {
		if _, exists := expected[file.Path]; exists {
			return publish.Outcome{}, fmt.Errorf("generated file path %s is repeated or reserved", file.Path)
		}
		expected[file.Path] = file.Content
	}
	if len(app.Files) != len(expected) {
		return publish.Outcome{}, fmt.Errorf("the application file set does not match its generated Rules and caller")
	}
	for _, file := range app.Files {
		content, ok := expected[file.Path]
		if !ok || !bytes.Equal(content, file.Content) {
			return publish.Outcome{}, fmt.Errorf("application file %s does not match the generated file set", file.Path)
		}
		delete(expected, file.Path)
	}
	return publish.Publish(dir, publish.Generation{
		Files: app.Files, Input: app.Input, Writer: Generation, Replace: replace,
	})
}
