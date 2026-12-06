package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// writeTemplateWorkspace builds a Workspace that declares a print template and
// carries the asset it names, so the resolution runs against real files rather
// than a fixture the test made up.
func writeTemplateWorkspace(t *testing.T, templateName string, assetFiles map[string]string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: template_test\nformatVersion: 1\nsources:\n  - semantic\n  - applications\n  - templates\n")
	write("semantic/sales.tei", "namespace sales\n\ndata Order {\n    attribute orderId type std.identifier\n}\n")
	write("applications/order-entry/application.tei", `application order_entry {
    uses semantic sales
}
`)
	declaration := ""
	if templateName != "" {
		declaration = "    print-template " + templateName + "\n"
	}
	write("applications/order-entry/patterns/order-record.tei",
		"pattern order_entry.order_record record {\n    data sales.order\n"+declaration+"}\n")
	for rel, body := range assetFiles {
		write(rel, body)
	}
	return root
}

// runViewAt runs `view` against a Workspace the test built.
func runViewAt(t *testing.T, root string, args ...string) ([]byte, int, string) {
	t.Helper()
	binary := buildCLIForLifecycle(t)
	command := exec.Command(binary, append([]string{"view", "-workspace", root}, args...)...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return stdout.Bytes(), code, stderr.String()
}

// A Pattern that declares a template the workspace carries gets that asset's
// identity in the rendered report, so the report says which layout asset it
// was rendered from.
func TestViewRecordsTheResolvedTemplateAsset(t *testing.T) {
	root := writeTemplateWorkspace(t, "a4v1", map[string]string{
		"templates/a4v1.json": `{"page":"A4"}`,
	})
	stdout, code, stderr := runViewAt(t, root,
		"-application", "order_entry", "-pattern", "order_entry.order_record", "-format", "xlsx")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	// The workbook is a compressed archive, so the sheet is read out of it
	// rather than searched in the raw bytes: a string inside a ZIP entry is
	// not visible in the archive's bytes.
	sheet := workbookSheetText(t, stdout)
	for _, want := range []string{"template", "a4v1", "templates/a4v1.json", "sha256:"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("the workbook does not carry %q:\n%s", want, sheet)
		}
	}
}

// A Pattern that declares a template the workspace does not carry says so. The
// report is still produced, but it says it used the default layout rather than
// letting the reader believe another asset was used.
func TestViewReportsAMissingTemplateAsset(t *testing.T) {
	root := writeTemplateWorkspace(t, "a4v9", nil)
	stdout, code, stderr := runViewAt(t, root,
		"-application", "order_entry", "-pattern", "order_entry.order_record", "-format", "xlsx")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	sheet := workbookSheetText(t, stdout)
	if !strings.Contains(sheet, "a4v9") {
		t.Fatalf("the workbook does not name the missing template:\n%s", sheet)
	}
	if !strings.Contains(sheet, "default layout") {
		t.Fatalf("the workbook does not say it used the default layout:\n%s", sheet)
	}
}

// A Pattern that declares no template names no asset and says nothing about
// one: the default layout is not a missing asset.
func TestViewWithNoDeclaredTemplateNamesNoAsset(t *testing.T) {
	root := writeTemplateWorkspace(t, "", nil)
	stdout, code, stderr := runViewAt(t, root,
		"-application", "order_entry", "-pattern", "order_entry.order_record", "-format", "xlsx")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	text := string(stdout)
	if strings.Contains(text, "default layout") {
		t.Fatalf("a report with no declared template mentions the default layout:\n%s", text)
	}
}
