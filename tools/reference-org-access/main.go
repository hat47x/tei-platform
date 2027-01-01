package main

import (
	"flag"
	"io"
	"os"
)

func newFlagSet(stderr io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet("reference-org-access", flag.ContinueOnError)
	flags.SetOutput(stderr)
	return flags
}

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}
