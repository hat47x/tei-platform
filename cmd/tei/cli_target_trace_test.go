package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// The -trace mode reads a generation that already exists. These tests fix what
// it reports and what it refuses; they do not need a database because the
// records and members are files.

// traceEnvelope is the envelope -trace writes.
type traceEnvelope struct {
	OK     bool              `json:"ok"`
	Mode   string            `json:"mode"`
	Result targetTraceResult `json:"result"`
	Error  *cliFailure       `json:"error"`
}

// runTraceCommand runs the shipped command in process and decodes the trace
// envelope.
func runTraceCommand(t *testing.T, args ...string) (int, traceEnvelope) {
	t.Helper()
	var buffer strings.Builder
	code, err := runTargetCommand(args, &buffer)
	var envelope traceEnvelope
	if decodeErr := json.Unmarshal([]byte(buffer.String()), &envelope); decodeErr != nil {
		t.Fatalf("the command did not answer a trace envelope: %v\n%s", decodeErr, buffer.String())
	}
	if err != nil {
		t.Fatalf("the command returned an error: %v", err)
	}
	return code, envelope
}

// publishGeneratedTraceGeneration generates one Rule into dir and publishes it,
// so the trace has a real record pair and real member bytes to read.
func publishGeneratedTraceGeneration(t *testing.T, dir string) {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "internal", "semantic", "validationgen", "testdata", "within"), root)
	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{"sales.order_line.quantity_within_limit"}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := app.PublishWithOptions(dir, targetgen.PublicationOptions{}); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

// TestTargetTraceReportsBothDirections reads a published generation and checks
// that a member leads to its Rule and that the Rule leads to its Source span.
func TestTargetTraceReportsBothDirections(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	publishGeneratedTraceGeneration(t, dir)

	code, envelope := runTraceCommand(t, "-out", dir, "-trace")
	if code != 0 || !envelope.OK || envelope.Mode != "trace" {
		t.Fatalf("trace: code=%d mode=%q error=%+v", code, envelope.Mode, envelope.Error)
	}
	if len(envelope.Result.Rules) != 1 {
		t.Fatalf("the trace reports %d rules, want the one that was generated: %+v", len(envelope.Result.Rules), envelope.Result.Rules)
	}
	rule := envelope.Result.Rules[0]
	if rule.ArtifactPath == "" || rule.Line == 0 || rule.Column == 0 {
		t.Fatalf("the Rule does not name its Source span: %+v", rule)
	}
	if len(rule.Members) != 1 {
		t.Fatalf("the Rule's members are %v, want exactly one", rule.Members)
	}
	// Reverse: the member the forward direction named carries the Rule's ID.
	for _, member := range envelope.Result.Members {
		if member.Path != rule.Members[0] {
			continue
		}
		found := false
		for _, subject := range member.Subjects {
			if subject == rule.ID {
				found = true
			}
		}
		if !found {
			t.Fatalf("member %s names %v, not the Rule %s", member.Path, member.Subjects, rule.ID)
		}
	}
	if envelope.Result.Boundary != targetTraceBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
	// The trace writes nothing: the published records are untouched.
	if _, err := os.Stat(filepath.Join(dir, "codegen-manifest.json")); err != nil {
		t.Fatalf("the trace removed the manifest: %v", err)
	}
}

// A generation directory without records is not a trace of nothing: the
// command refuses rather than reporting an empty trace.
func TestTargetTraceRefusesADirectoryWithoutAGeneration(t *testing.T) {
	dir := t.TempDir()
	code, envelope := runTraceCommand(t, "-out", dir, "-trace")
	if code != 1 || envelope.OK {
		t.Fatalf("code=%d ok=%t, want a refusal", code, envelope.OK)
	}
	if envelope.Error == nil || !strings.Contains(envelope.Error.Message, "no generation manifest") {
		t.Fatalf("error=%+v", envelope.Error)
	}
}

// A trace is a reading, not a generation: combining it with a generating flag
// is refused and the flag is named, so a caller does not have to guess which
// command answered.
func TestTargetTraceRefusesGeneratingFlags(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	publishGeneratedTraceGeneration(t, dir)
	for _, tc := range []struct{ name, flag string }{
		{"build", "-build"},
		{"plan", "-plan"},
		{"place", "-place"},
		{"module", "-module"},
		{"verify", "-verify"},
		{"no-checkout", "-no-checkout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"-out", dir, "-trace", tc.flag}
			if tc.flag == "-module" {
				args = append(args, "example.com/traced")
			}
			if tc.flag == "-verify" {
				args = append(args, filepath.Join(t.TempDir(), "cases.json"))
			}
			var buffer strings.Builder
			code, err := runTargetCommand(args, &buffer)
			if err != nil {
				t.Fatalf("the command returned an error: %v", err)
			}
			if code != 2 {
				t.Fatalf("code=%d, want 2 for a refused combination: %s", code, buffer.String())
			}
			if !strings.Contains(buffer.String(), tc.flag) {
				t.Fatalf("the refusal does not name %s: %s", tc.flag, buffer.String())
			}
		})
	}
}

// When the caller also names the Workspace, the recorded Source spans are checked
// against the bytes it holds. A file that changed after the generation is reported
// with a mismatch and a non-zero exit rather than presented as a trace of it.
func TestTargetTraceChecksTheSourceWhenAWorkspaceIsNamed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "internal", "semantic", "validationgen", "testdata", "within"), root)
	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{"sales.order_line.quantity_within_limit"}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := app.PublishWithOptions(dir, targetgen.PublicationOptions{}); err != nil {
		t.Fatalf("publish: %v", err)
	}

	code, envelope := runTraceCommand(t, "-out", dir, "-trace", "-workspace", root)
	if code != 0 || !envelope.OK || len(envelope.Result.Sources) != 1 {
		t.Fatalf("trace with a workspace: code=%d error=%+v result=%+v", code, envelope.Error, envelope.Result)
	}
	if !envelope.Result.Sources[0].Matches {
		t.Fatalf("the recorded Source does not match the Workspace: %+v", envelope.Result.Sources[0])
	}

	// Append to the Source file: the digest no longer matches, and the trace
	// says so instead of tying the member to the changed file.
	rule := envelope.Result.Rules[0]
	sourcePath := filepath.Join(root, filepath.FromSlash(rule.ArtifactPath))
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, append(raw, []byte("\n<!-- edited after generation -->\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, changed := runTraceCommand(t, "-out", dir, "-trace", "-workspace", root)
	if code != 1 || changed.OK {
		t.Fatalf("code=%d ok=%t, want a reported mismatch", code, changed.OK)
	}
	if changed.Result.Boundary != targetTraceMismatchBoundary {
		t.Fatalf("boundary=%q", changed.Result.Boundary)
	}
	if changed.Error == nil || !strings.Contains(changed.Error.Message, "not the file this Workspace holds") {
		t.Fatalf("error=%+v", changed.Error)
	}
	if len(changed.Result.Rules) != 1 {
		t.Fatalf("the mismatch report dropped the trace it read: %+v", changed.Result.Rules)
	}
}
