package targetgen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/checkout"
	"tei/internal/codegen/record"
	"tei/internal/targetgen"
)

// git runs one git command and fails the test when it does not work.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// copyFixtureIntoRepository copies a fixture into a new Git checkout and
// commits it, so the generation runs inside a real repository.
func copyFixtureIntoRepository(t *testing.T, name string) (root, commit string) {
	t.Helper()
	root = fixtureRoot(t, name)
	git(t, root, "init", "--quiet")
	git(t, root, "config", "user.name", "Test")
	git(t, root, "config", "user.email", "test@example.invalid")
	git(t, root, "add", ".")
	git(t, root, "commit", "--quiet", "-m", "the fixture")
	return root, git(t, root, "rev-parse", "HEAD")
}

// When the generation observes its checkout, the input record names the
// commit and the change that was not committed. The expected values come from
// the repository the test built, not from the record.
func TestGenerationRecordsTheObservedCheckout(t *testing.T) {
	root, commit := copyFixtureIntoRepository(t, "tei-md-rule")
	// One rule file is edited and left uncommitted.
	rulePath := filepath.Join(root, "semantic", "sales", "order-line-rules.tei.md")
	raw, err := os.ReadFile(rulePath)
	if err != nil {
		t.Fatal(err)
	}
	edited := append(append([]byte(nil), raw...), []byte("\n<!-- uncommitted -->\n")...)
	if err := os.WriteFile(rulePath, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:            root,
		Rules:           []string{"sales.order_line.quantity_positive"},
		ObserveCheckout: true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if app.Input.Commit != commit {
		t.Fatalf("the input record names commit %q, want %q", app.Input.Commit, commit)
	}
	if len(app.Input.Changes) != 1 {
		t.Fatalf("the input record names %d changes: %+v", len(app.Input.Changes), app.Input.Changes)
	}
	change := app.Input.Changes[0]
	if change.Path != "semantic/sales/order-line-rules.tei.md" || change.State != record.ChangeModified {
		t.Fatalf("the change is %+v", change)
	}
	// The digest is of the bytes on disk, which are the edited ones.
	if change.SHA256 != record.Fingerprint(edited) {
		t.Fatalf("the change digest is %q, want %q", change.SHA256, record.Fingerprint(edited))
	}
	// The record validates with the checkout fields filled.
	if err := app.Input.Validate(); err != nil {
		t.Fatalf("the record does not validate: %v", err)
	}
}

// A generation that does not observe its checkout leaves the record without
// a commit, and says so instead of inventing one.
func TestGenerationWithoutCheckoutObservation(t *testing.T) {
	root := fixtureRoot(t, "tei-md-rule")
	app, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive"},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if app.Input.Commit != "" || len(app.Input.Changes) != 0 {
		t.Fatalf("a generation that did not observe a checkout recorded one: %+v", app.Input)
	}
}

// The observation and the generator agree about a clean checkout: the record
// says the tree was clean, and the same observation gives the same record.
func TestGenerationRecordsACleanCheckout(t *testing.T) {
	root, commit := copyFixtureIntoRepository(t, "tei-md-rule")
	app, err := targetgen.Generate(targetgen.Options{
		Root:            root,
		Rules:           []string{"sales.order_line.quantity_positive"},
		ObserveCheckout: true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if app.Input.Commit != commit {
		t.Fatalf("the record names commit %q, want %q", app.Input.Commit, commit)
	}
	observation, err := checkout.Observe(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(observation.Changes) != 0 {
		t.Fatalf("a clean checkout reported changes: %+v", observation.Changes)
	}
	if len(app.Input.Changes) != 0 {
		t.Fatalf("a clean checkout recorded changes: %+v", app.Input.Changes)
	}
}
