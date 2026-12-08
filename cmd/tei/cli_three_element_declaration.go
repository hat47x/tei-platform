// Shared handling for the persistence declaration the row-reading subcommands can take.
package main

import (
	"fmt"
	"os"

	"tei/internal/database/persistence"
	"tei/internal/syntax"
	"tei/internal/threeelement"
	"tei/internal/threeelementpersist"
)

// resolveModelWithDeclaration returns the model to judge, with the mapping TEI's own
// `persist` declaration states applied when a declaration path is given.
//
// The declaration is parsed by TEI's own parser, so there is one implementation of that
// language. Everything the declaration states for this model is copied; an element it does
// not name stays unmapped, and a declaration naming a Data this model does not declare is
// returned so the caller can report it rather than drop it.
func resolveModelWithDeclaration(model threeelement.ThreeElementModel,
	persistPath string) (threeelement.ThreeElementModel, threeelementpersist.Applied, error) {

	if persistPath == "" {
		return model, threeelementpersist.Applied{Model: model}, nil
	}
	text, err := os.ReadFile(persistPath)
	if err != nil {
		return model, threeelementpersist.Applied{}, err
	}
	declaration, err := syntax.NewParser(string(text)).ParsePersistence()
	if err != nil {
		return model, threeelementpersist.Applied{}, fmt.Errorf("%s: %w", persistPath, err)
	}
	applied := threeelementpersist.ApplyPersistenceDeclarations(model,
		[]persistence.Mapping{declaration})
	return applied.Model, applied, nil
}
