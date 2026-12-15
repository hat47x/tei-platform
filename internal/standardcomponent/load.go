package standardcomponent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// LoadComponentsFile reads one JSON array of Component declarations. Unknown
// fields are refused so a typo cannot silently become an ignored declaration,
// and content after the array is refused so a second declaration cannot hide
// behind the first. The file is read with the caller's path as given; this
// package does not resolve imports, versions or plugin selection.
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
	if err := requireEnd(decoder); err != nil {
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
	if err := requireEnd(decoder); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("the file declares no binding (null array)")
	}
	return out, nil
}

func requireEnd(decoder *json.Decoder) error {
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("the file must contain exactly one JSON array")
	}
	return nil
}
