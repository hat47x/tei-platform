package appgen

import (
	"path/filepath"
	"testing"
)

func TestBuildCachesArePrivateUnlessATestRunSharesThem(t *testing.T) {
	check := func(when, root string) {
		t.Helper()
		goCache, goModCache := buildCaches("generated")
		if goCache != filepath.Join(root, ".gocache") || goModCache != filepath.Join(root, ".gomodcache") {
			t.Fatalf("%s: caches are %s and %s, want them in %s", when, goCache, goModCache, root)
		}
	}
	check("by default", "generated")
	restore := ShareBuildCaches("shared")
	check("while shared", "shared")
	private := ShareBuildCaches("")
	check("while private again", "generated")
	private()
	check("after the private build", "shared")
	restore()
	check("after the run", "generated")
}
