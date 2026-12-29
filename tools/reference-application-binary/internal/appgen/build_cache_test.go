package appgen

import (
	"os"
	"path/filepath"
	"testing"
)

// A build keeps its caches under sourceDir, or under the directory the caller
// names in SharedBuildCacheEnv, and leaves nothing in the temporary directory.
func TestBuildModuleKeepsItsCacheWhereItsCallerSays(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	root := t.TempDir()
	module := func(body string) string {
		dir := t.TempDir()
		for name, text := range map[string]string{"go.mod": "module m\n\ngo 1.26.10\n", "main.go": body} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	there := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	tmp := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tmp)
	}

	for _, shared := range []string{"", root} {
		t.Setenv(SharedBuildCacheEnv, shared)
		for body, fails := range map[string]bool{"package main\n\nfunc main() {}\n": false, "package main\n\nfunc main() { x }\n": true} {
			dir := module(body)
			if _, err := BuildModule(dir, out, ""); (err != nil) != fails {
				t.Fatalf("shared %q, want failure %v: %v", shared, fails, err)
			}
			for _, cache := range []string{"gocache", "gomodcache"} {
				own := there(filepath.Join(dir, "."+cache))
				if own != (shared == "") {
					t.Fatalf("shared %q: .%s under sourceDir is %v", shared, cache, own)
				}
				if shared != "" && !there(filepath.Join(shared, cache)) {
					t.Fatalf("no %s under %s", cache, shared)
				}
			}
		}
	}
	// A relative directory is refused before anything is created: neither the
	// named directory in the working directory nor any cache under the source.
	t.Chdir(t.TempDir())
	t.Setenv(SharedBuildCacheEnv, "cache")
	relativeModule := module("package main\n\nfunc main() {}\n")
	if _, err := BuildModule(relativeModule, out, ""); err == nil || there("cache") {
		t.Fatalf("relative shared directory: error %v, created %v", err, there("cache"))
	}
	for _, cache := range []string{".gocache", ".gotmp", ".gomodcache"} {
		if there(filepath.Join(relativeModule, cache)) {
			t.Fatalf("relative shared directory created %s under the source dir", cache)
		}
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("left in the temporary directory: %v", left)
	}
}
