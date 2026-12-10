package main

import (
	"debug/buildinfo"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A distributed CLI must not depend on the source checkout or on another
// project's go.mod/go.sum two directories above its working directory.
func TestTargetReaderBuildDoesNotReadTheWorkingDirectoryModule(t *testing.T) {
	workspace, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	binary := sharedCLIBinary(t)
	root := t.TempDir()
	for _, tc := range []struct {
		name    string
		foreign bool
	}{
		{name: "no-module"},
		{name: "foreign-module", foreign: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := filepath.Join(root, tc.name)
			cwd := filepath.Join(project, "one", "two")
			if err := os.MkdirAll(cwd, 0o700); err != nil {
				t.Fatal(err)
			}
			if tc.foreign {
				if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example.com/unrelated\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(project, "go.sum"), []byte("unrelated checksums\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			dest := filepath.Join(project, "published")
			cmd := exec.Command(binary, "target", "-workspace", workspace, "-out", dest,
				"-rule", "sales.order_line.quantity_positive", "-reader", declarationReaderID,
				"-module", "example.com/generated-reader", "-build", "-no-checkout")
			cmd.Dir = cwd
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("build from %s: %v\n%s", tc.name, err, output)
			}
			info, err := buildinfo.ReadFile(filepath.Join(dest, "app"))
			if err != nil {
				// The published binary has a platform-dependent name.
				info, err = buildinfo.ReadFile(filepath.Join(dest, "app.exe"))
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, dep := range info.Deps {
				if dep.Path == "github.com/jackc/pgx/v5" && dep.Version == "v5.9.2" && dep.Replace == nil {
					return
				}
			}
			t.Fatal("generated reader does not use the expected PostgreSQL driver")
		})
	}
}
