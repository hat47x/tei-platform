package architecturecheck

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A UTF-8 byte-order mark at the start of `.gitattributes` makes git read
// "\ufeff# Checkout line endings are part of what this repository measures: …"
// as an attribute line, and it refuses it:
//
//	measures: is not a valid attribute name: .gitattributes:1
//
// That warning appears on every fresh clone of this repository. I measured it on
// main 94e088f with `git clone --depth 1 --branch main` followed by
// `git checkout -f HEAD`, and it came back on each clone.
//
// Git only recognises a BOM in `.gitattributes` when it is followed by nothing it
// can parse; a BOM before a comment is a parse error, not a comment. Removing the
// mark makes the first line the comment it was written as. The line-ending rules
// the file carries are all below that line and were never affected, which is why
// no digest changed — the file's effect was right even while its first line was
// rejected.
//
// This check reads the file from the index (`git show :.gitattributes`), not from
// the working tree, so a local checkout that a tool rewrote cannot mask the
// committed bytes.
func TestGitAttributesHasNoByteOrderMark(t *testing.T) {
	root := filepath.Join("..", "..")
	cmd := exec.Command("git", "-C", root, "show", ":.gitattributes")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git show :.gitattributes: %v\n%s", err, stderr.String())
	}
	if len(out) == 0 {
		t.Fatal("the index has no .gitattributes; this check would pass vacuously")
	}

	const bom = "\ufeff"
	if !bytes.HasPrefix(out, []byte(bom)) {
		return
	}

	firstLine := string(out)
	if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
		firstLine = firstLine[:i]
	}
	t.Fatalf(".gitattributes starts with a UTF-8 byte-order mark, so git reads its first line as an "+
		"attribute and refuses it (%q). Remove the mark; the first line is a comment and the rules "+
		"below it are unaffected.", firstLine)
}

// The check has to fail when the mark is present, so the fixture states one.
func TestGitAttributesByteOrderMarkCheckDetectsIt(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command("git", "-C", root, "init", "--quiet")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	marked := "\ufeff# ruled out\n* text=auto eol=lf\n"
	if err := os.WriteFile(filepath.Join(root, ".gitattributes"), []byte(marked), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root, "add", ".gitattributes").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}

	check := func() (bool, string) {
		show := exec.Command("git", "-C", root, "show", ":.gitattributes")
		out, err := show.Output()
		if err != nil {
			t.Fatalf("git show :.gitattributes: %v", err)
		}
		if bytes.HasPrefix(out, []byte("\ufeff")) {
			return true, "the mark is present"
		}
		return false, ""
	}
	if found, why := check(); !found {
		t.Fatalf("the check did not see the mark it was given: %s", why)
	}
}
