package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
)

func TestTargetRecordsSameLoadAuthoringBindingSeparatelyFromGenerator(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("executable pin requires Linux procfs")
	}
	binary := sharedCLIBinary(t)
	w := t.TempDir()
	if err := os.CopyFS(w, os.DirFS(filepath.Join("..", "..", "internal", "workspace", "testdata", "tei-md-rule"))); err != nil {
		t.Fatal(err)
	}
	out, code := runCLIProcess(t, binary, "plugin-lock", "-workspace", w, "-out", filepath.Join(w, filepath.FromSlash(defaultWorkspaceLockPath)), "-pin-generator", "go")
	if code != 0 {
		t.Fatalf("pin: %d %s", code, out)
	}
	pinDigest, err := digestOfFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	target := func(workspace, rule string) (record.Manifest, record.InputRecord) {
		t.Helper()
		dest := filepath.Join(t.TempDir(), "generated")
		out, code := runCLIProcess(t, binary, "target", "-workspace", workspace, "-target", "go", "-rule", rule, "-out", dest, "-no-checkout", "-atomic")
		if code != 0 {
			t.Fatalf("target: %d %s", code, out)
		}
		m, r, exists, err := publish.ReadPrevious(dest)
		if err != nil || !exists {
			t.Fatalf("read generation: %v", err)
		}
		var e targetEnvelope
		if err := json.Unmarshal(out, &e); err != nil || e.Result.InputRecordDigest != m.Input {
			t.Fatalf("target result does not name written input: %v", err)
		}
		return m, r
	}
	const rule = "sales.order_line.quantity_positive"
	firstM, first := target(w, rule)
	wp := filepath.Join(w, "tei.workspace.yaml")
	raw, err := os.ReadFile(wp)
	if err != nil {
		t.Fatal(err)
	}
	rawNext := strings.Replace(string(raw), "tei.rule-authoring/v0", "tei.authoring/v1", 1)
	if rawNext == string(raw) {
		t.Fatal("original contract not found")
	}
	if err := os.WriteFile(wp, []byte(rawNext), 0600); err != nil {
		t.Fatal(err)
	}
	secondM, second := target(w, rule)
	if !reflect.DeepEqual(firstM.Files, secondM.Files) || !reflect.DeepEqual(first.Rules, second.Rules) ||
		first.SourceRevision != second.SourceRevision || firstM.Input == secondM.Input {
		t.Fatal("switch must change the record, but not emitted Go or selected Rule")
	}
	const path = "semantic/sales/order-line-rules.tei.md"
	for _, c := range []struct {
		input               record.InputRecord
		lang, impl, version string
	}{
		{first, "tei.rule-authoring", "tei.builtin.rule-authoring-markdown", "v0"},
		{second, "tei.authoring", "tei.builtin.authoring-markdown", "v1"},
	} {
		// Contract/implementation observation is not a Reader binary fingerprint.
		exact := `{"languageId":"` + c.lang + `","contractVersion":"` + c.version + `","implementationId":"` + c.impl + `"}`
		want := []record.ExternalInput{
			{ID: "authoring-binding:" + c.lang + ":" + c.impl + ":" + path, Version: c.version, Digest: record.Fingerprint([]byte(exact))},
			{ID: "generator-executable:tei.targetgen/go-application/v0/linux/" + runtime.GOARCH, Version: "1.0.0", Digest: pinDigest},
		}
		if !reflect.DeepEqual(c.input.ExternalInputs, want) || c.input.Target.Reader != "" {
			t.Fatalf("wrong authoring/executable evidence: %+v", c.input)
		}
	}
	_, native := target(referenceWorkspacePath(), rule)
	for _, input := range native.ExternalInputs {
		if strings.HasPrefix(input.ID, "authoring-binding:") {
			t.Fatalf("unrelated Markdown attributed to native Rule: %+v", input)
		}
	}
}
