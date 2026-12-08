// Shared handling for the persistence declarations the row-reading subcommands can take.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/syntax"
	"tei/internal/threeelement"
	"tei/internal/threeelementpersist"
)

// resolveModelWithDeclaration returns the model to judge, with the mapping TEI's own
// `persist` declarations state applied.
//
// A declaration may take the form of one file or a directory of them. The directory form
// exists because a declaration can reference another mapping (`references
// sales_core.customer`), and that mapping is usually in its own file; reading only one file
// left such a reference unresolvable.
//
// Every file is parsed by TEI's own parser, so there is one implementation of that
// language. A file that does not begin with `persist` is not a persistence declaration and
// is ignored; a file that begins with `persist` and does not parse is an error, because
// skipping it would silently drop a declaration the caller meant to be read.
func resolveModelWithDeclaration(model threeelement.ThreeElementModel,
	declarationPath string) (threeelement.ThreeElementModel, threeelementpersist.Applied, error) {

	if declarationPath == "" {
		return model, threeelementpersist.Applied{Model: model}, nil
	}
	mappings, err := readDeclarations(declarationPath)
	if err != nil {
		return model, threeelementpersist.Applied{}, err
	}
	if len(mappings) == 0 {
		return model, threeelementpersist.Applied{}, fmt.Errorf(
			"%s holds no `persist` declaration", declarationPath)
	}
	applied := threeelementpersist.ApplyPersistenceDeclarations(model, mappings)
	return applied.Model, applied, nil
}

// readDeclarations parses the declaration at path: one file, or every file in a directory.
//
// A directory is read in filename order, so two runs on the same directory apply the
// declarations in the same order.
func readDeclarations(path string) ([]persistence.Mapping, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return parseDeclarationFile(path)
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	out := make([]persistence.Mapping, 0, len(names))
	for _, name := range names {
		parsed, parseErr := parseDeclarationFile(filepath.Join(path, name))
		if parseErr != nil {
			return nil, parseErr
		}
		out = append(out, parsed...)
	}
	return out, nil
}

// parseDeclarationFile parses one file, returning nothing when the file is not a
// persistence declaration at all.
//
// "Not a persistence declaration" is decided by the first token, not by trying and
// discarding parse failures: a workspace's persistence directory also holds capability
// files, and treating their parse errors as declaration faults would report every run as
// broken. A file that DOES begin with `persist` must parse.
func parseDeclarationFile(path string) ([]persistence.Mapping, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(text))
	if !startsPersistence(trimmed) {
		return nil, nil
	}
	declaration, err := syntax.NewParser(trimmed).ParsePersistence()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return []persistence.Mapping{declaration}, nil
}

// startsPersistence reports whether the text begins with the `persist` keyword, which is
// how a persistence declaration is told apart from the other files a workspace holds.
func startsPersistence(text string) bool {
	if !strings.HasPrefix(text, "persist") {
		return false
	}
	// `persist` must be a whole word: `persistent` is not a declaration.
	return len(text) == len("persist") || text[len("persist")] == ' ' ||
		text[len("persist")] == '\n' || text[len("persist")] == '\r' ||
		text[len("persist")] == '\t'
}
