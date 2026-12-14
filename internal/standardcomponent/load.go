package standardcomponent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// LoadComponentsFile reads one JSON array of Component declarations. Unknown
// fields are refused so a typo cannot silently become an ignored declaration.
// The file is read with the caller's path as given; this package does not
// resolve imports, versions or plugin selection.
func LoadComponentsFile(path string) ([]Component, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var out []Component
	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("the file declares no component (null array)")
	}
	return out, nil
}

// LoadBindingsFile reads one JSON array of Binding declarations. It applies the
// same strictness as LoadComponentsFile.
func LoadBindingsFile(path string) ([]Binding, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var out []Binding
	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("the file declares no binding (null array)")
	}
	return out, nil
}
