package workspace

import (
	"fmt"

	"tei/internal/sourceindex"
	"tei/internal/standardcomponent"
	"tei/internal/syntax"
)

// ReadStandardDeclarations projects the standard business parts and their
// bindings for design consumers. Load has already checked the entire grammar
// and duplicate identities. Use only the bytes captured by that Load, never
// the current files or the caller-mutable Sources map. A startup consumer
// needs the World and settings, not an additional component/Binding model.
func ReadStandardDeclarations(r Result) ([]standardcomponent.Component, []standardcomponent.Binding, error) {
	components, err := readStandardSources(r.sourceSnapshot, r.standardComponentSources, func(src string) (standardcomponent.Component, error) {
		return syntax.ParseStandardComponent(src)
	})
	if err != nil {
		return nil, nil, err
	}
	bindings, err := readStandardSources(r.sourceSnapshot, r.standardBindingSources, func(src string) (standardcomponent.Binding, error) {
		return syntax.ParseStandardBinding(src)
	})
	if err != nil {
		return nil, nil, err
	}
	return components, bindings, nil
}

func readStandardSources[T any](snapshot map[string][]byte, files []string, parse func(string) (T, error)) ([]T, error) {
	var declarations []T
	for _, file := range files {
		path, err := sourceindex.NormalizeWorkspacePath(file)
		if err != nil {
			return nil, sourceErr(file, err)
		}
		src, ok := snapshot[path]
		if !ok {
			return nil, fmt.Errorf("missing loaded standard declaration source %q", file)
		}
		d, err := parse(string(src))
		if err != nil {
			return nil, sourceErr(file, err)
		}
		declarations = append(declarations, d)
	}
	return declarations, nil
}
