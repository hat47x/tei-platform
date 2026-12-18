package jobflow

import (
	"path/filepath"
	"testing"
)

func TestArtifactDirPlaceholderIsSharedAcrossAttempts(t *testing.T) {
	root := filepath.Join("runs", "key")
	attemptOne := filepath.Join(root, "attempt-1")
	attemptTwo := filepath.Join(root, "attempt-2")
	first := artifactDirOf(attemptOne)
	second := artifactDirOf(attemptTwo)
	if first != filepath.Join(root, "artifacts") {
		t.Fatalf("artifact directory of %q is %q; want the run-scoped artifacts directory", attemptOne, first)
	}
	if first != second {
		t.Fatalf("attempts of one run key got different artifact directories: %q and %q", first, second)
	}
	if first == attemptOne || second == attemptTwo {
		t.Fatal("artifact directory must not be the attempt directory")
	}

	// A definition can template both directories. The attempt directory differs,
	// the artifact directory does not.
	spec := Spec{ID: "job", Revision: "1", RunKey: RunKeySpec{Value: "one"}}
	firstAttempt := spec.Expand("{{runDir}}/out.txt", "one", attemptOne, "/base", "step", 1, "1", "")
	secondAttempt := spec.Expand("{{runDir}}/out.txt", "one", attemptTwo, "/base", "step", 2, "1", "")
	if firstAttempt == secondAttempt {
		t.Fatalf("attempt directories did not differ: %q", firstAttempt)
	}
	firstArtifact := spec.Expand("{{artifactDir}}/out.txt", "one", attemptOne, "/base", "step", 1, "1", "")
	secondArtifact := spec.Expand("{{artifactDir}}/out.txt", "one", attemptTwo, "/base", "step", 2, "1", "")
	if firstArtifact != secondArtifact {
		t.Fatalf("artifact paths differ across attempts: %q and %q", firstArtifact, secondArtifact)
	}
	if firstArtifact == "" {
		t.Fatal("artifact path is empty")
	}
}

func TestSpecAcceptsArtifactDirPlaceholder(t *testing.T) {
	path := writeSpec(t, t.TempDir(), "artifact.json", minimalSpec(
		`{"id":"a","kind":"command","program":"go","args":["version"],"outputs":[{"name":"out","path":"{{artifactDir}}/out.txt"}]}`))
	if _, _, err := LoadSpec(path); err != nil {
		t.Fatalf("{{artifactDir}} was refused by the closed grammar: %v", err)
	}
}
