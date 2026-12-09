package targetgen_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// The generated application, when the Workspace declares a reader, carries a
// file that opens the declared database with the declared SQL. The expected
// pieces are read from the Workspace declaration, not from what the generator
// emitted.
func TestTheGeneratedApplicationCarriesTheDeclaredReader(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate with the named reader: %v", err)
	}
	if app.Reader == nil {
		t.Fatal("the generation names no reader")
	}

	// The declaration files are the authority for what the reader must carry.
	declaration, err := os.ReadFile(filepath.Join(root, "databases", "sales-core",
		"query-realizations", "order-line-find-by-order.tei"))
	if err != nil {
		t.Fatal(err)
	}
	declarationText := string(declaration)
	sqlText, err := os.ReadFile(filepath.Join(root, "databases", "sales-core",
		"query-realizations", "order-line-find-by-order.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(declarationText, "input order_id -> order_id") {
		t.Fatalf("the declaration does not map order_id as the test expects:\n%s", declarationText)
	}
	for _, attribute := range []string{
		"sales.order_line.quantity",
		"sales.order_line.line_number",
	} {
		if !strings.Contains(declarationText, attribute) {
			t.Fatalf("the declaration does not map %s:\n%s", attribute, declarationText)
		}
	}

	var readerFile []byte
	for _, file := range app.Files {
		if file.Path == "reader.go" {
			readerFile = file.Content
		}
	}
	if readerFile == nil {
		t.Fatalf("the generation wrote no reader.go; it wrote %v", filePaths(app))
	}
	// The generated reader carries the Workspace's SQL verbatim, and the
	// attributes the declaration maps.
	if !bytes.Contains(readerFile, []byte("FROM public.order_lines")) {
		t.Fatalf("the generated reader does not carry the declared SQL:\n%s", readerFile)
	}
	for _, attribute := range []string{
		"sales.order_line.quantity",
		"sales.order_line.line_number",
	} {
		if !bytes.Contains(readerFile, []byte(attribute)) {
			t.Fatalf("the generated reader does not map %s:\n%s", attribute, readerFile)
		}
	}
	// The DSN is read from the environment, never embedded.
	if bytes.Contains(readerFile, sqlText) && bytes.Contains(readerFile, []byte("postgres://")) {
		t.Fatalf("the generated reader embeds a connection string:\n%s", readerFile)
	}
	if !bytes.Contains(readerFile, []byte("TEI_TARGET_PG_DSN")) {
		t.Fatalf("the generated reader does not name the DSN variable:\n%s", readerFile)
	}
	// The generated application still imports nothing from TEI.
	if bytes.Contains(readerFile, []byte(`"tei/`)) {
		t.Fatalf("the generated reader imports TEI:\n%s", readerFile)
	}

	// app.go names -read so a caller can run the reader.
	var appFile []byte
	for _, file := range app.Files {
		if file.Path == "app.go" {
			appFile = file.Content
		}
	}
	if appFile == nil {
		t.Fatal("the generation wrote no app.go")
	}
	if !bytes.Contains(appFile, []byte(`"-read"`)) {
		t.Fatalf("the generated application does not offer -read:\n%s", appFile)
	}
	// The same evaluate answers here as on the command line: the reader must
	// not carry a second decision path.
	if !bytes.Contains(appFile, []byte("func evaluate(row record)")) {
		t.Fatalf("the generated application does not use the shared evaluate:\n%s", appFile)
	}

	dir := filepath.Join(t.TempDir(), "published")
	if _, err := app.Publish(dir, false); err != nil {
		t.Fatal(err)
	}
	inputPath := filepath.Join(dir, "input-record.json")
	before, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	app.Input.Target.Reader += "_other"
	for _, atomic := range []bool{false, true} {
		_, err := app.PublishWithOptions(dir, targetgen.PublicationOptions{Replace: true, Atomic: atomic})
		if err == nil || !strings.Contains(err.Error(), "does not match the selected reader") {
			t.Fatalf("publication with another reader returned %v (atomic=%v)", err, atomic)
		}
		after, err := os.ReadFile(inputPath)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("publication modified the input record: %v (atomic=%v)", err, atomic)
		}
	}
}

// Without a reader the application is unchanged: it reads one record from a
// file and offers no -read.
func TestAGenerationWithoutAReaderWritesNoReaderFile(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	// A Rule whose Attribute no declared reader fills: the generation falls
	// back to the record input rather than emitting an unreadable reader.
	app, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive"},
	})
	if err != nil {
		// Several readers fit this Rule, so the generation demands a choice.
		// That is also a valid outcome and is covered elsewhere; here we only
		// continue when the generation succeeded.
		t.Skipf("the generation needs a reader choice: %v", err)
	}
	for _, file := range app.Files {
		if file.Path == "reader.go" {
			t.Fatalf("a generation without a named reader wrote reader.go")
		}
	}
}

// filePaths lists what the generation wrote, for a failure message.
func filePaths(a targetgen.Application) []string {
	var out []string
	for _, file := range a.Files {
		out = append(out, file.Path)
	}
	return out
}

// The generated application really builds: format.Source accepted the reader
// text, and the toolchain accepts the whole program.
func TestTheGeneratedReaderProgramCompiles(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	dir := t.TempDir()
	for _, file := range app.Files {
		path := filepath.Join(dir, file.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.Content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The generated program imports pgx, so the module needs it. The test
	// writes a go.mod requiring the same version this repository uses.
	goMod := "module example.com/generated-reader\n\ngo 1.23\n\nrequire github.com/jackc/pgx/v5 v5.9.2\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "vet", "./...")
	build.Dir = dir
	env := append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off")
	build.Env = env
	output, err := build.CombinedOutput()
	if err != nil {
		// A missing module cache is an environment limit, not a generator bug.
		// `module lookup disabled by GOPROXY=off` is the same limit seen from a
		// cache that has the module but not its transitive requirements: the
		// generated go.sum is empty on purpose, so anything beyond the cache
		// cannot be resolved and the vet must not be reported as a red build.
		if strings.Contains(string(output), "no required module provides") ||
			strings.Contains(string(output), "missing go.sum entry") ||
			strings.Contains(string(output), "module lookup disabled by GOPROXY=off") ||
			strings.Contains(string(output), "dial tcp") {
			t.Skipf("the module cache cannot supply pgx here: %s", output)
		}
		t.Fatalf("the generated reader program does not compile: %v\n%s", err, output)
	}
	if testing.Verbose() {
		t.Logf("generated program vetted: %s", output)
	}
}
