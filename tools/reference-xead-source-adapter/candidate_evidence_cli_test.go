package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/internal/rmtevidence"
)

func TestRMTSelectedNodeCLIIsReplayableAndRedacted(t *testing.T) {
	dir := t.TempDir()
	source := []byte(`<System FormatVersion="1.2"><Table ID="fictional_item_xyz"/><NovelConstruct Detail="fictional-value"/></System>`)
	input := filepath.Join(dir, "sample.xead")
	contractPath := filepath.Join(dir, "contract.json")
	if err := os.WriteFile(input, source, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(contractPath, classificationContractFixture(), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(extra ...string) ([]byte, error) {
		args := append([]string{"run", ".", "-format", "xead", "-input", input, "-contract", contractPath}, extra...)
		return exec.Command("go", args...).CombinedOutput()
	}
	output, err := run("-candidate-evidence-node", "2")
	if err != nil {
		t.Fatalf("CLI: %s: %v", output, err)
	}
	var value map[string]any
	if err := json.Unmarshal(output, &value); err != nil {
		t.Fatal(err)
	}
	if value["schema"] != rmtevidence.Schema {
		t.Fatalf("not typed Evidence: %s", output)
	}
	verified, err := rmtevidence.Decode(output)
	if err != nil {
		t.Fatal(err)
	}
	observed, err := Observe(FormatXead, source)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyTranscriptionCandidateEvidence(FormatXead, observed, classificationContractFixture(), verified); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"fictional_item_xyz", "NovelConstruct", "fictional-value", "/System[1]", "localCandidates"} {
		if strings.Contains(string(output), item) {
			t.Fatalf("source values leaked in Evidence: %s", item)
		}
	}
	output, err = run("-candidate-evidence-node", "3")
	if err != nil {
		t.Fatalf("CLI unknown node: %s: %v", output, err)
	}
	unknown, err := rmtevidence.Decode(output)
	if err != nil {
		t.Fatal(err)
	}
	if unknown.MappingStatus != rmtevidence.MappingUnmapped || unknown.SourceConstructKnown || unknown.SourceConstruct != "" {
		t.Fatalf("unrecognized node claimed known construct: %+v", unknown)
	}
	if strings.Contains(string(output), "NovelConstruct") {
		t.Fatal("unknown node name leaked")
	}
}

func TestRMTSelectedNodeCLIRejectsUnsupportedMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sample.xead")
	if err := os.WriteFile(input, []byte(`<System FormatVersion="1.2"><Table ID="one"/></System>`), 0o600); err != nil {
		t.Fatal(err)
	}
	contractPath := filepath.Join(dir, "contract.json")
	if err := os.WriteFile(contractPath, classificationContractFixture(), 0o600); err != nil {
		t.Fatal(err)
	}
	base := []string{"run", ".", "-format", "xead", "-input", input}
	cases := []struct {
		name string
		args []string
	}{
		{"missing contract", []string{"-candidate-evidence-node", "2"}},
		{"zero ordinal", []string{"-contract", contractPath, "-candidate-evidence-node", "0"}},
		{"negative ordinal", []string{"-contract", contractPath, "-candidate-evidence-node", "-1"}},
		{"out of range", []string{"-contract", contractPath, "-candidate-evidence-node", "400"}},
		{"conflicting local mode", []string{"-contract", contractPath, "-candidate-evidence-node", "2", "-local-candidates"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append(append([]string{}, base...), tc.args...)
			output, err := exec.Command("go", args...).CombinedOutput()
			if err == nil {
				t.Fatalf("invalid node evidence CLI mode accepted: %s", output)
			}
		})
	}
}

// Without a contract there is nothing to classify against. Printing only the
// receipt would hide that the requested candidates are missing.
func TestLocalCandidatesCLIRequiresContract(t *testing.T) {
	input := filepath.Join(t.TempDir(), "sample.xead")
	if err := os.WriteFile(input, []byte(`<System FormatVersion="1.2"><Table ID="one"/></System>`), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("go", "run", ".", "-format", "xead", "-input", input, "-local-candidates").CombinedOutput()
	if err == nil {
		t.Fatalf("-local-candidates without -contract was ignored: %s", output)
	}
	if !strings.Contains(string(output), "-local-candidates requires -contract") {
		t.Fatalf("the error does not name the missing flag: %s", output)
	}
}

// Accepting a change does not compare its evidence with the current design
// Source or contract. A person checks saved evidence with this command.
func TestVerifyCandidateEvidenceCLI(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	design := `<System FormatVersion="1.2"><Table ID="fictional_item_xyz"/></System>`
	contract := string(classificationContractFixture())
	input := write("design.xead", design)
	contractPath := write("contract.json", contract)
	command := filepath.Join(dir, "adapter.exe")
	if output, err := exec.Command("go", "build", "-o", command, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %s: %v", output, err)
	}
	run := func(input, contract string, extra ...string) (string, string, int) {
		args := []string{"-format", "xead", "-input", input}
		if contract != "" {
			args = append(args, "-contract", contract)
		}
		cmd := exec.Command(command, append(args, extra...)...)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
	}

	evidence, stderr, code := run(input, contractPath, "-candidate-evidence-node", "2")
	if code != 0 {
		t.Fatalf("make evidence: code=%d stderr=%s", code, stderr)
	}
	saved := write("evidence.json", evidence)
	if output, stderr, code := run(input, contractPath, "-verify-candidate-evidence", saved); code != 0 || output != evidence {
		t.Fatalf("current evidence: code=%d stderr=%s stdout=%s", code, stderr, output)
	}

	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(evidence)); err != nil {
		t.Fatal(err)
	}
	if output, stderr, code := run(input, contractPath, "-verify-candidate-evidence", write("compact.json", compact.String())); code != 0 || output != evidence {
		t.Fatalf("other white space: code=%d stderr=%s stdout=%s", code, stderr, output)
	}

	changedContract := strings.Replace(contract, `"extension":"`, `"extension":"changed.`, 1)
	if changedContract == contract {
		t.Fatal("the contract fixture has no extension to change")
	}
	tampered := strings.Replace(evidence, `"sourceConstruct": "Table"`, `"sourceConstruct": "Function"`, 1)
	if tampered == evidence {
		t.Fatal("the evidence has no construct to change")
	}
	for _, tc := range []struct {
		name, input, contract string
		extra                 []string
		reason                string
	}{
		{"changed design Source", write("changed.xead", strings.Replace(design, "xyz", "abc", 1)), contractPath, []string{"-verify-candidate-evidence", saved}, "different source artifact"},
		{"changed contract", input, write("changed.json", changedContract), []string{"-verify-candidate-evidence", saved}, "different mapping contract"},
		{"edited evidence", input, contractPath, []string{"-verify-candidate-evidence", write("tampered.json", tampered)}, "fingerprint"},
		// The JSON decoder keeps the last of two members, so a reader could see
		// another value first.
		{"repeated member", input, contractPath, []string{"-verify-candidate-evidence", write("repeated.json", strings.Replace(evidence, "{", `{"sourceConstruct": "Function",`, 1))}, "not the saved output"},
		{"repeated member in other case", input, contractPath, []string{"-verify-candidate-evidence", write("case.json", strings.Replace(evidence, "{", `{"SourceConstruct": "Function",`, 1))}, "not the saved output"},
		{"escaped text", input, contractPath, []string{"-verify-candidate-evidence", write("escaped.json", strings.Replace(evidence, `"Table"`, `"T\u0061ble"`, 1))}, "not the saved output"},
		{"byte order mark", input, contractPath, []string{"-verify-candidate-evidence", write("bom.json", "\ufeff"+evidence)}, "JSON"},
		{"not evidence", input, contractPath, []string{"-verify-candidate-evidence", write("other.json", "{}")}, "RMT transcription Evidence"},
		{"missing file", input, contractPath, []string{"-verify-candidate-evidence", filepath.Join(dir, "absent.json")}, "absent.json"},
		{"empty path", input, contractPath, []string{"-verify-candidate-evidence", ""}, "-verify-candidate-evidence requires"},
		{"no contract", input, "", []string{"-verify-candidate-evidence", saved}, "-verify-candidate-evidence requires"},
		{"with a node", input, contractPath, []string{"-verify-candidate-evidence", saved, "-candidate-evidence-node", "2"}, "cannot be combined"},
		{"with local candidates", input, contractPath, []string{"-verify-candidate-evidence", saved, "-local-candidates"}, "cannot be combined"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, stderr, code := run(tc.input, tc.contract, tc.extra...)
			if code != 2 || output != "" || !strings.Contains(stderr, tc.reason) {
				t.Fatalf("code=%d stdout=%s stderr=%s, want code 2 and %q", code, output, stderr, tc.reason)
			}
			if strings.Contains(stderr, "fictional_item") {
				t.Fatalf("the reason holds a Source value: %s", stderr)
			}
		})
	}
}
