package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementClaims checks whether several actors' declared edit scopes
// overlap.
//
// A claim is made before writing, so two actors can see the overlap while it is
// still avoidable. The command reports; it does not reserve, block, or authorize
// anything, and a writer that does not consult it is not excluded.
func runThreeElementClaims(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		var mergePath string
		var scopePaths repeatedStrings
		printHelp(out, threeElementClaimsFlagSet(&mergePath, &scopePaths), "three-element claims")
		return 0, nil
	}
	var mergePath string
	var scopePaths repeatedStrings
	fs := threeElementClaimsFlagSet(&mergePath, &scopePaths)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element claims")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if len(scopePaths) == 0 {
		return failThreeElement(resultCodeInvalidArgument, "three-element claims requires at least one -scope", 2, out)
	}

	scopes := make([]threeelement.EditScope, 0, len(scopePaths))
	for _, path := range scopePaths {
		scope, err := decodeEditScope(path)
		if err != nil {
			return failThreeElement(threeElementCodeScopeLoadFailed, err.Error(), 2, out)
		}
		scopes = append(scopes, scope)
	}

	// The merge is optional: without it only actor-against-actor overlap is
	// checked, and the report says so by carrying no conflicted claims.
	var conflicted []threeelement.MergeConflict
	if strings.TrimSpace(mergePath) != "" {
		merge, err := decodeMergeResponse(mergePath)
		if err != nil {
			return failThreeElement(threeElementCodeMergeLoadFailed, err.Error(), 2, out)
		}
		conflicted = merge.Conflicts
	}

	report, err := threeelement.CheckClaims(scopes, conflicted)
	if err != nil {
		return failThreeElement(threeElementCodeClaimCheckFailed, err.Error(), 2, out)
	}
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.claims/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeProjectionProducedOnly,
		Result:        report,
	}
	return writeThreeElementResponse(out, response, 0)
}

// decodeEditScope reads one actor's declared scope.
func decodeEditScope(path string) (threeelement.EditScope, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return threeelement.EditScope{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	var scope threeelement.EditScope
	if err := decoder.Decode(&scope); err != nil {
		return threeelement.EditScope{}, err
	}
	return scope, nil
}
