//go:build tei_api_only && tei_order_only && !tei_repair_only

package main

import (
	"os/exec"
	"strings"
	"testing"
)

// #8529: the JSON API artifact must carry the display-text resolver as its own
// part (a subpackage of this directory), not as tei/internal/messageresolve
// (#6963 class b). The positive half matters: "the internal package is absent"
// is also true when the artifact links no resolver at all, which would leave the
// display-text route without one.
func TestAPIOnlyDisplayTextResolverIsAnArtifactOwnPart(t *testing.T) {
	output, err := exec.Command("go", "list", "-deps", "-tags", "tei_order_only,tei_api_only", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, output)
	}
	const ownResolver = "tei/tools/reference-first-web-target/messageresolve"
	const leafTable = "tei/internal/messagedecl"
	const oldInternal = "tei/internal/messageresolve"
	var sawOwn, sawTable bool
	for _, pkg := range strings.Fields(string(output)) {
		switch pkg {
		case ownResolver:
			sawOwn = true
		case leafTable:
			sawTable = true
		case oldInternal:
			t.Errorf("API-only closure still contains %s", pkg)
		}
	}
	if !sawOwn {
		t.Errorf("API-only closure does not carry %s; the display-text route has no resolver of its own", ownResolver)
	}
	if !sawTable {
		t.Errorf("API-only closure does not contain %s; the resolver's leaf table is the loader's projection shape", leafTable)
	}
}
