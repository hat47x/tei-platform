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

// repeatedStrings collects a flag given more than once, preserving the order the
// caller wrote it in. Order is the input for the commands that use it (a list of
// scopes), so a map or a set would lose the only thing the command needs.
type repeatedStrings []string

func (r *repeatedStrings) String() string { return strings.Join(*r, ",") }

func (r *repeatedStrings) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("an empty path is not an input")
	}
	*r = append(*r, value)
	return nil
}

// decodeMergeResponse reads a merge document. It accepts both the CLI envelope
// (`result`) and the bare result, because a caller may have saved either; the
// choice is what is found, not a guess about which one it meant.
func decodeMergeResponse(path string) (threeelement.MergeResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return threeelement.MergeResult{}, err
	}
	var envelope struct {
		Result *threeelement.MergeResult `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Result != nil &&
		envelope.Result.SchemaVersion != "" {
		return *envelope.Result, nil
	}
	var bare threeelement.MergeResult
	if err := json.Unmarshal(raw, &bare); err != nil {
		return threeelement.MergeResult{}, err
	}
	if bare.SchemaVersion == "" {
		return threeelement.MergeResult{}, errors.New(path + " is neither a merge response nor a merge result")
	}
	return bare, nil
}

// threeElementClaimsFlagSet binds the optional merge and the declared scopes.
func threeElementClaimsFlagSet(mergePath *string, scopePaths *repeatedStrings) *flag.FlagSet {
	fs := flag.NewFlagSet("three-element claims", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(mergePath, "merge", "", "optional merge response whose conflicts an identity may not be writable under")
	fs.Var(scopePaths, "scope", "path to one actor's declared edit scope JSON; repeat for each actor")
	return fs
}
