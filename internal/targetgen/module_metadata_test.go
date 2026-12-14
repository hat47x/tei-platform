package targetgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The distributed generator embeds a derived copy. The root module files
// remain the only editable authority; the normal repository tests reject drift.
func TestEmbeddedModuleMetadataMatchesRoot(t *testing.T) {
	for _, tc := range []struct {
		name, embedded string
	}{
		{"go.mod", moduleDefinition},
		{"go.sum", moduleChecksums},
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", tc.name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.ReplaceAll(string(raw), "\r\n", "\n") != tc.embedded {
			t.Fatalf("%s changed; run go generate ./internal/targetgen and commit the generated metadata", tc.name)
		}
	}
}
