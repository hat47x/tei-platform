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
		mappings, storages, err := parseDeclarationFile(path)
		if err != nil {
			return nil, err
		}
		if len(storages) > 0 {
			return nil, fmt.Errorf(
				"%s holds only relation-storage declarations; pass the directory so the "+
					"mapping they name is read too", path)
		}
		return mappings, nil
	}

	// Subdirectories are read too, in path order, because a workspace's database
	// directory keeps its declarations in subdirectories (persistence/,
	// relation-storage/) — the layout the workspace loader reads. One -persist
	// of that directory must carry both halves of one mapping: the persist block
	// and the relation storage that attaches to it.
	paths := []string{}
	walkErr := filepath.WalkDir(path, func(current string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		paths = append(paths, current)
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	sort.Strings(paths)

	mappings := map[string]persistence.Mapping{}
	order := []string{}
	storages := map[string][]persistence.RelationStorageMapping{}

	for _, name := range paths {
		fileMappings, fileStorages, parseErr := parseDeclarationFile(name)
		if parseErr != nil {
			return nil, parseErr
		}
		for _, mapping := range fileMappings {
			id := strings.TrimSpace(string(mapping.ID))
			if _, seen := mappings[id]; !seen {
				order = append(order, id)
			}
			mappings[id] = mapping
		}
		for mappingID, storage := range fileStorages {
			storages[mappingID] = append(storages[mappingID], storage...)
		}
	}

	// A storage names the mapping whose table holds it, so it is attached after every file
	// has been read; the two declarations are usually in different files.
	for mappingID, attached := range storages {
		mapping, ok := mappings[mappingID]
		if !ok {
			return nil, fmt.Errorf(
				"relation-storage names mapping %q, which no `persist` declaration in %s declares",
				mappingID, path)
		}
		mapping.RelationStorage = append(mapping.RelationStorage, attached...)
		mappings[mappingID] = mapping
	}

	out := make([]persistence.Mapping, 0, len(order))
	for _, id := range order {
		out = append(out, mappings[id])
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
func parseDeclarationFile(path string) ([]persistence.Mapping,
	map[string][]persistence.RelationStorageMapping, error) {

	text, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	trimmed := strings.TrimSpace(string(text))

	if startsKeyword(trimmed, "relation-storage") {
		authoring, parseErr := syntax.NewParser(trimmed).ParseRelationStorage()
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", path, parseErr)
		}
		mappingID := strings.TrimSpace(string(authoring.Mapping))
		return nil, map[string][]persistence.RelationStorageMapping{
			mappingID: {authoring.Storage},
		}, nil
	}

	if !startsPersistence(trimmed) {
		return nil, nil, nil
	}
	declaration, parseErr := syntax.NewParser(trimmed).ParsePersistence()
	if parseErr != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, parseErr)
	}
	return []persistence.Mapping{declaration}, nil, nil
}

// startsKeyword reports whether the text begins with the given keyword as a whole word.
func startsKeyword(text, keyword string) bool {
	if !strings.HasPrefix(text, keyword) {
		return false
	}
	if len(text) == len(keyword) {
		return true
	}
	switch text[len(keyword)] {
	case ' ', '\n', '\r', '\t':
		return true
	}
	return false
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
