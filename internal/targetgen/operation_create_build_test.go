package targetgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The create route is cut out of the update's template, so a change to the
// update can leave it referring to what was cut away. Build both together.
func TestGeneratedCreateAndUpdateRoutesCompile(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string][]byte{
		"go.mod":     []byte("module generated\n\ngo 1.22\n"),
		"main.go":    []byte("package main\n\nimport \"net/http\"\n\nvar serveRoutes = func(*http.ServeMux) {}\n\nfunc main() {}\n"),
		"create.go":  operationSource(Operation{Create: true, Route: "/create"}),
		"update.go":  suffixOperationSource(string(operationSource(Operation{Route: "/update", Writer: "w"})), "2"),
		"guarded.go": suffixOperationSource(string(operationSource(Operation{Route: "/guarded", DetailRelation: "d"})), "3"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), source, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	build := exec.Command("go", "vet", "./...")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated routes do not build: %v\n%s", err, out)
	}
}
