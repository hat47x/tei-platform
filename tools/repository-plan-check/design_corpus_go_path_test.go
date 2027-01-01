package plancheck

import (
	"os"
	"path/filepath"
	"testing"
)

// knownStaleDesignCitations is the number of Go source citations the design
// corpus carries that no update note acknowledges.
//
// It is zero: the 28 citations that existed when this check was added have each
// been acknowledged in their document with a dated note that names the missing
// path, so a reader who follows one is told before opening it that the file is
// gone. A new citation of a file that does not exist and is not named in that
// note now fails the build.
const knownStaleDesignCitations = 0

// The design corpus must not cite more Go source files that do not exist than it
// already did.
//
// This is the narrow half of the drift problem, and it is narrow on purpose. A
// design document states what the code does and cites the file that does it.
// When the file moves or is deleted, the document keeps pointing at a place
// nobody can open, and a later reader has no way to tell that the citation went
// stale. One reception document cited `internal/hook/reach.go` for a fact about
// outcome names while the file that actually held that check was
// `internal/hook/outcome_reach.go`.
//
// Prose that happens to carry a `.go` name without a source-tree prefix is not
// reported, and neither is a glob: the check reports citations of one file, not
// words and not families.
func TestDesignDocumentsCiteGoSourcePathsThatExist(t *testing.T) {
	root := repositoryRoot(t)
	problems, err := designCorpusGoPathProblems(root)
	if err != nil {
		t.Fatalf("check design corpus: %v", err)
	}
	if len(problems) > knownStaleDesignCitations {
		for _, problem := range problems {
			t.Error(problem)
		}
		t.Fatalf("stale citations=%d, was %d when this check was added: a new citation of a file that does not exist must be fixed, not accepted",
			len(problems), knownStaleDesignCitations)
	}
	if len(problems) < knownStaleDesignCitations {
		t.Logf("stale citations=%d, down from %d; lower knownStaleDesignCitations to %d so the fix cannot come back",
			len(problems), knownStaleDesignCitations, len(problems))
	}
}

// The check must report a citation that does not resolve, or it would pass on a
// tree full of stale references and say nothing.
func TestDesignCorpusGoPathCheckDetectsAMissingCitation(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan", "design"), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(root, "internal", "hook", "reads.go")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("package hook\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := "references `internal/hook/reads.go` (exists) and `internal/hook/gone.go` (does not)\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "design", "EXAMPLE.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := designCorpusGoPathProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("problems=%v, want exactly the missing citation", problems)
	}
	if !containsString(problems[0], "internal/hook/gone.go") {
		t.Fatalf("problem=%q, want the missing path named", problems[0])
	}
}

// A `.go` name without a source-tree prefix, and any code span that is not a Go
// path, are prose. The check must stay silent about them or it would report
// table names, DSL identifiers, and SQL columns as broken citations.
func TestDesignCorpusGoPathCheckIgnoresProse(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan", "design"), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "a DSL name `example.go` and a table `public.tei_orders` and a column `order.join_key`\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "design", "PROSE.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := designCorpusGoPathProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems=%v, want none: these are prose, not citations", problems)
	}
}

// A brace group names several real files at once. Each expansion is checked,
// so a stale name inside a brace still fails while the group itself does not
// become a false positive.
func TestDesignCorpusGoPathCheckExpandsBraceGroups(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan", "design"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"run.go", "sequence.go"} {
		path := filepath.Join(root, "internal", "hook", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package hook\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// `reach` does not exist; `run` and `sequence` do.
	doc := "the files are `internal/hook/{reach,sequence,run}.go`\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "design", "BRACE.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := designCorpusGoPathProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("problems=%v, want exactly the missing expansion", problems)
	}
	if !containsString(problems[0], "internal/hook/reach.go") {
		t.Fatalf("problem=%q, want the missing expansion named", problems[0])
	}
}

// A dated note acknowledges the specific missing paths it lists. It does not
// exempt unrelated new citations in the document.
func TestDesignCorpusGoPathCheckHonoursTheAcknowledgementNote(t *testing.T) {
	note := "\n\n> - `internal/hook/gone.go`\n\n" + staleCitationNoteMarker + "\n"
	for _, tc := range []struct {
		name string
		doc  string
		want string
	}{
		{"listed path", "cites `internal/hook/gone.go`" + note, ""},
		{"new unlisted path", "cites `internal/hook/gone.go` and `internal/hook/newgone.go`" + note, "internal/hook/newgone.go"},
		{"marker alone", "cites `internal/hook/newgone.go`\n\n" + staleCitationNoteMarker + "\n", "internal/hook/newgone.go"},
		{"unrelated list", "> - `internal/hook/newgone.go`\n\nother prose\n\n" + staleCitationNoteMarker + "\n", "internal/hook/newgone.go"},
		{"partial brace", "cites `internal/hook/{gone,newgone}.go`" + note, "internal/hook/newgone.go"},
		{"later citation", "cites `internal/hook/gone.go`" + note + "\nnew: `internal/hook/newgone.go`\n", "internal/hook/newgone.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "plan", "design"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "plan", "design", "NOTED.md"), []byte(tc.doc), 0o644); err != nil {
				t.Fatal(err)
			}
			problems, err := designCorpusGoPathProblems(root)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if len(problems) != 0 {
					t.Fatalf("problems=%v, want none", problems)
				}
			} else if len(problems) != 1 || !containsString(problems[0], tc.want) {
				t.Fatalf("problems=%v, want exactly %s", problems, tc.want)
			}
		})
	}
}

func containsString(value, want string) bool {
	for i := 0; i+len(want) <= len(value); i++ {
		if value[i:i+len(want)] == want {
			return true
		}
	}
	return false
}
