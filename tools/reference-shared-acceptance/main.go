// Command reference-shared-acceptance is the command-line entry of Shared
// Acceptance. The boundary itself (decode → normalize → base revision →
// resolve → validate → policy → semantic diff → impact → accept / reject)
// lives in tools/sharedacceptance, so the Studio Host and this CLI call one
// implementation instead of the Studio shelling out to this command.
package main

import (
	"os"

	"tei/tools/sharedacceptance"
)

func main() {
	os.Exit(sharedacceptance.RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}
