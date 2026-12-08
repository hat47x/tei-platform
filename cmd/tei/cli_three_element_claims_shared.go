package main

import (
	"flag"
	"io"
)

// threeElementClaimsFlagSet binds the optional merge and the declared scopes.
func threeElementClaimsFlagSet(mergePath *string, scopePaths *repeatedStrings) *flag.FlagSet {
	fs := flag.NewFlagSet("three-element claims", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(mergePath, "merge", "", "optional merge response whose conflicts an identity may not be writable under")
	fs.Var(scopePaths, "scope", "path to one actor's declared edit scope JSON; repeat for each actor")
	return fs
}
