//go:build tei_api_only && tei_order_only && !tei_repair_only

package main

import (
	"os/exec"
	"strings"
	"testing"
)

// #8529: the JSON API artifact must carry the display-text resolver as its own
// part, not as tei/internal/messageresolve (#6963 class b).
func TestAPIOnlyDisplayTextResolverIsNotATeiInternalDependency(t *testing.T) {
	output, err := exec.Command("go", "list", "-deps", "-tags", "tei_order_only,tei_api_only", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, output)
	}
	for _, pkg := range strings.Fields(string(output)) {
		if pkg == "tei/internal/messageresolve" {
			t.Errorf("API-only closure still contains %s", pkg)
		}
	}
}
