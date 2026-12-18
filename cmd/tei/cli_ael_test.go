package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/ael"
)

// writeAELFixture writes a repository with a declaration and returns its root.
func writeAELFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":         "module tei\n\ngo 1.26.0\n",
		"core/core.go":   "package core\n",
		"loose/loose.go": "package loose\n\nimport \"tei/core\"\n\nvar _ = core.Value\n",
		"ael/tei.ael.json": `{
		  "version": "tei.ael/v0",
		  "name": "fixture",
		  "components": [{"id": "core-component", "layer": "base", "paths": ["core"]}],
		  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]}
		}`,
	}
	for relative, content := range files {
		full := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("create fixture dir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", relative, err)
		}
	}
	return root
}

// TestAELCheckReportsViolation fixes the command contract: a repository whose
// package no component owns exits 1, and its JSON report says violations rather
// than hiding the finding behind a zero exit.
func TestAELCheckReportsViolation(t *testing.T) {
	root := writeAELFixture(t)
	var out bytes.Buffer
	code, err := runAELCheckCommand([]string{"-root", root}, &out)
	if err != nil {
		t.Fatalf("ael check: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (violations)", code)
	}
	var report ael.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out.String())
	}
	if report.Kind != ael.CheckKind || report.Status != "violations" || report.Summary.Errors == 0 {
		t.Fatalf("report = %s status=%s errors=%d", report.Kind, report.Status, report.Summary.Errors)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == "AEL_PACKAGE_NOT_IN_COMPONENT" && finding.Package == "tei/loose" {
			found = true
		}
	}
	if !found {
		t.Fatalf("report does not name tei/loose: %+v", report.Findings)
	}
	if report.Declaration.Path != "ael/tei.ael.json" {
		t.Fatalf("declaration path = %q, want ael/tei.ael.json", report.Declaration.Path)
	}
	if !strings.HasPrefix(report.Declaration.Digest, "sha256:") {
		t.Fatalf("declaration digest = %q, want a sha256 digest", report.Declaration.Digest)
	}
}

// TestAELCheckTextNamesLocation fixes the human rendering, which is what a
// developer reads before opening the file.
func TestAELCheckTextNamesLocation(t *testing.T) {
	root := writeAELFixture(t)
	var out bytes.Buffer
	code, err := runAELCheckCommand([]string{"-root", root, "-format", "text"}, &out)
	if err != nil {
		t.Fatalf("ael check: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	text := out.String()
	for _, wanted := range []string{"status: violations", "AEL_PACKAGE_NOT_IN_COMPONENT", "loose"} {
		if !strings.Contains(text, wanted) {
			t.Fatalf("text report does not contain %q:\n%s", wanted, text)
		}
	}
}

// TestAELCheckTextNamesTheNestedModulesItDidNotScan separates "clean" from
// "read": a count alone does not say which trees the scan skipped, and a
// declaration can own a path that contains another module. The rendering must
// name the skipped directories, and must not invent the line when there are
// none.
func TestAELCheckTextNamesTheNestedModulesItDidNotScan(t *testing.T) {
	var out bytes.Buffer
	writeAELCheckText(&out, ael.Report{
		Kind:        ael.CheckKind,
		Root:        "fixture",
		Module:      "tei",
		Declaration: ael.DeclarationRef{Path: "ael/fixture.json", Digest: "sha256:00", Name: "fixture"},
		Scope: ael.ScanScope{
			Roots:         []string{"."},
			NestedModules: []string{"cmd/studio", "tools/plugin-registry"},
		},
		Status:   "clean",
		Findings: []ael.Finding{},
	})
	text := out.String()
	if !strings.Contains(text, "nested-modules-not-scanned: cmd/studio, tools/plugin-registry") {
		t.Fatalf("text report does not name the skipped nested modules:\n%s", text)
	}

	// The other half of the distinction: a declaration that opted a nested
	// module in must say so, so a reader can see what the result covers.
	out.Reset()
	writeAELCheckText(&out, ael.Report{
		Kind:        ael.CheckKind,
		Root:        "fixture",
		Module:      "tei",
		Declaration: ael.DeclarationRef{Path: "ael/fixture.json", Digest: "sha256:00", Name: "fixture"},
		Scope: ael.ScanScope{
			Roots:             []string{"."},
			ReadNestedModules: []string{"plugin/extra"},
			NestedModules:     []string{"fixtures"},
		},
		Status:   "clean",
		Findings: []ael.Finding{},
	})
	text = out.String()
	if !strings.Contains(text, "nested-modules-read: plugin/extra") {
		t.Fatalf("text report does not name the nested modules it read:\n%s", text)
	}

	out.Reset()
	writeAELCheckText(&out, ael.Report{
		Kind:        ael.CheckKind,
		Root:        "fixture",
		Module:      "tei",
		Declaration: ael.DeclarationRef{Path: "ael/fixture.json", Digest: "sha256:00", Name: "fixture"},
		Scope:       ael.ScanScope{Roots: []string{"."}},
		Status:      "clean",
		Findings:    []ael.Finding{},
	})
	if strings.Contains(out.String(), "nested-modules-not-scanned") {
		t.Fatalf("text report invented a skipped-module line with none:\n%s", out.String())
	}
}

// TestAELVerifyReportsFailure fixes the verify contract: a declared command
// whose exit code contradicts the declaration exits 1 and names the failure.
func TestAELVerifyReportsFailure(t *testing.T) {
	root := writeAELFixture(t)
	declaration := `{
	  "version": "tei.ael/v0",
	  "name": "verify-fixture",
	  "roots": ["core"],
	  "components": [{"id": "core-component", "layer": "base", "paths": ["core"]}],
	  "dependencies": {"layers": [{"id": "base", "mayDependOn": []}]},
	  "verifications": [
	    {"id": "wrong", "kind": "command", "command": "go", "args": ["version"], "expectExitCode": 1}
	  ]
	}`
	path := filepath.Join(root, "verify.ael.json")
	if err := os.WriteFile(path, []byte(declaration), 0o644); err != nil {
		t.Fatalf("write declaration: %v", err)
	}
	var out bytes.Buffer
	code, err := runAELVerifyCommand([]string{"-root", root, "-declaration", path, "-format", "json"}, &out)
	if err != nil {
		t.Fatalf("ael verify: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	var report ael.VerifyReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out.String())
	}
	if report.Kind != ael.VerifyKind || report.Status != ael.VerifyFailed || report.Summary.Failed != 1 {
		t.Fatalf("report = %+v, want one failed verification", report)
	}
}

// TestAELVerifyTextNamesTheJudgedRepository fixes the human rendering of
// verify: a reader must be able to see which module and scan scope the executed
// conditions were exercised against. The skipped/read nested-module lines are
// part of that scope.
func TestAELVerifyTextNamesTheJudgedRepository(t *testing.T) {
	var out bytes.Buffer
	writeAELVerifyText(&out, ael.VerifyReport{
		Kind:   ael.VerifyKind,
		Root:   "fixture",
		Module: "example.com/acme-orders",
		Declaration: ael.DeclarationRef{
			Path: "ael/fixture.json", Digest: "sha256:00", Name: "fixture",
		},
		Scope: ael.ScanScope{
			Roots:             []string{"."},
			Files:             42,
			NestedModules:     []string{"fixtures"},
			ReadNestedModules: []string{"plugin/extra"},
		},
		Summary: ael.VerifySummary{Total: 1, Passed: 1},
		Status:  ael.VerifyPassed,
		Results: []ael.VerificationRun{},
	})
	text := out.String()
	for _, wanted := range []string{
		"module=example.com/acme-orders",
		"scope: roots=. files=42",
		"nested-modules-not-scanned: fixtures",
		"nested-modules-read: plugin/extra",
		"verifications=1 passed=1",
	} {
		if !strings.Contains(text, wanted) {
			t.Fatalf("verify text does not contain %q:\n%s", wanted, text)
		}
	}
}

// TestAELIsAdvertisedInTheReadOnlyCatalogue fixes the discovery contract: the
// command that checks the repository's own architecture is discoverable by the
// same `tei commands` document every other read-only command uses.
func TestAELIsAdvertisedInTheReadOnlyCatalogue(t *testing.T) {
	var record cliCommandRecord
	found := false
	for _, candidate := range commandCatalog().Commands {
		if candidate.Name == "ael" {
			record, found = candidate, true
			break
		}
	}
	if !found {
		t.Fatal("ael is not advertised by tei commands")
	}
	if record.Effect != "read-only" || record.JSONContract != "plain" {
		t.Fatalf("ael record = effect %q contract %q, want read-only/plain", record.Effect, record.JSONContract)
	}
	if record.SchemaVersion != "tei.cli.ael/v0" {
		t.Fatalf("ael schemaVersion = %q, want tei.cli.ael/v0", record.SchemaVersion)
	}
	if len(record.OptionalFlags) != 5 {
		t.Fatalf("ael optional flags = %v, want the five check/verify flags", record.OptionalFlags)
	}
	if !strings.HasPrefix(record.Output, "json") {
		t.Fatalf("ael output = %q, want it to start with json", record.Output)
	}
}

// TestAELRejectsAnUnknownFlagAsJSON holds the machine-readable refusal the
// discovery contract promises for an unusable argument.
func TestAELRejectsAnUnknownFlagAsJSON(t *testing.T) {
	var out bytes.Buffer
	code, err := runAELCommand([]string{"-no-such-flag-defined-anywhere"}, &out)
	if err != nil {
		t.Fatalf("ael refusal returned an err: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	var refusal struct {
		SchemaVersion string `json:"schemaVersion"`
		OK            bool   `json:"ok"`
		Error         struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &refusal); err != nil {
		t.Fatalf("refusal is not JSON: %v\n%s", err, out.String())
	}
	if refusal.SchemaVersion != "tei.cli.ael/v0" || refusal.OK || refusal.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("refusal = %+v", refusal)
	}
}

// TestAELCheckRefusesUnusableInput keeps argument and declaration failures at
// exit 2: a check that could not read its declaration did not check anything.
func TestAELCheckRefusesUnusableInput(t *testing.T) {
	root := writeAELFixture(t)
	cases := []struct {
		name string
		args []string
	}{
		{"unknown format", []string{"-root", root, "-format", "yaml"}},
		{"unknown severity", []string{"-root", root, "-fail-on", "info"}},
		{"positional", []string{"-root", root, "extra"}},
		{"missing declaration", []string{"-root", root, "-declaration", filepath.Join(root, "missing.json")}},
		{"no subcommand", []string{"-root", root}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if tc.name == "no subcommand" {
				code, _ := runAELCommand(nil, &out)
				if code != 2 {
					t.Fatalf("exit code = %d, want 2", code)
				}
				return
			}
			code, err := runAELCheckCommand(tc.args, &out)
			if err == nil || code != 2 {
				t.Fatalf("code=%d err=%v, want exit 2 with an error", code, err)
			}
		})
	}
}

// TestAELCheckFiresOnThisRepository is the anti-vacuity guard. A check whose
// rules have drifted into meaninglessness would report clean forever, which is
// the failure mode this repository cares about most (a green check that proves
// nothing). The test takes the repository's own declaration, breaks one rule
// that the repository actually satisfies, and demands the check notice.
//
// The broken rule is chosen to be one the repository relies on today:
// removing the domain→reference allowed edge must surface the
// AEL_FORBIDDEN_DEPENDENCY that edge was written to permit.
func TestAELCheckFiresOnThisRepository(t *testing.T) {
	declarationPath := filepath.Join("..", "..", "ael", "tei.ael.json")
	raw, err := os.ReadFile(declarationPath)
	if err != nil {
		t.Fatalf("read repository declaration: %v", err)
	}
	var declaration map[string]any
	if err := json.Unmarshal(raw, &declaration); err != nil {
		t.Fatalf("decode repository declaration: %v", err)
	}
	dependencies, ok := declaration["dependencies"].(map[string]any)
	if !ok {
		t.Fatalf("declaration has no dependencies object: %T", declaration["dependencies"])
	}
	edges, _ := dependencies["allowedEdges"].([]any)
	if len(edges) == 0 {
		t.Fatal("repository declaration declares no allowed edges, so this guard has nothing to break")
	}
	dependencies["allowedEdges"] = []any{}
	edited, err := json.MarshalIndent(declaration, "", "  ")
	if err != nil {
		t.Fatalf("encode edited declaration: %v", err)
	}
	edited = append(edited, byte('\n'))

	broken := filepath.Join(t.TempDir(), "tei.ael.json")
	if err := os.WriteFile(broken, edited, 0o644); err != nil {
		t.Fatalf("write edited declaration: %v", err)
	}

	// The unbroken declaration must stay clean: otherwise this test compares two
	// failures and proves nothing about the gate.
	var cleanOut bytes.Buffer
	code, err := runAELCheckCommand([]string{"-root", "../..", "-declaration", declarationPath}, &cleanOut)
	if err != nil {
		t.Fatalf("clean run: %v", err)
	}
	if code != 0 {
		t.Fatalf("clean run exit=%d out=%s, want 0 (the repository satisfies its own declaration)", code, cleanOut.String())
	}

	var brokenOut bytes.Buffer
	code, err = runAELCheckCommand([]string{"-root", "../..", "-declaration", broken}, &brokenOut)
	if err != nil {
		t.Fatalf("broken run: %v", err)
	}
	if code != 1 {
		t.Fatalf("broken run exit=%d out=%s, want 1 (removing an allowed edge must surface the edge it permitted)", code, brokenOut.String())
	}
	var report ael.Report
	if err := json.Unmarshal(brokenOut.Bytes(), &report); err != nil {
		t.Fatalf("broken report is not JSON: %v\n%s", err, brokenOut.String())
	}
	if report.Status != "violations" || report.Summary.Errors == 0 {
		t.Fatalf("broken report status=%s errors=%d, want violations with errors", report.Status, report.Summary.Errors)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == "AEL_FORBIDDEN_DEPENDENCY" {
			found = true
			if finding.Package == "" || finding.File == "" {
				t.Fatalf("forbidden dependency finding names no package or file: %+v", finding)
			}
		}
	}
	if !found {
		t.Fatalf("broken report has no AEL_FORBIDDEN_DEPENDENCY: %+v", report.Findings)
	}
}

// TestAELCheckAppliesToAnotherRepositorysGoModule fixes the user-facing
// contract for generality: the same declaration format checks a repository whose
// go.mod declares a module other than "tei", and a differently named declaration
// file is usable through -declaration. The fixture is forbidden once and
// permitted once, and the forbidden case must name the exact finding code,
// file and line, so an import misclassified as external cannot satisfy it.
func TestAELCheckAppliesToAnotherRepositorysGoModule(t *testing.T) {
	const module = "example.com/customer-app"
	root := t.TempDir()
	files := map[string]string{
		"go.mod":            "module " + module + "\n\ngo 1.26.0\n",
		"svc/svc.go":        "package svc\n",
		"shared/shared.go":  "package shared\n\nfunc Value() int { return 1 }\n",
		"svc/use_shared.go": "package svc\n\nimport \"" + module + "/shared\"\n\nvar _ = shared.Value\n",
	}
	for relative, content := range files {
		full := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("create fixture dir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", relative, err)
		}
	}
	declaration := filepath.Join(root, "config", "architecture.ael.json")
	strict := `{
	  "version": "tei.ael/v0",
	  "name": "customer",
	  "roots": ["."],
	  "components": [
	    {"id": "svc", "layer": "low", "paths": ["svc"]},
	    {"id": "shared", "layer": "high", "paths": ["shared"]}
	  ],
	  "dependencies": {"layers": [{"id": "low", "mayDependOn": []}, {"id": "high", "mayDependOn": []}]}
	}`
	permitted := `{
	  "version": "tei.ael/v0",
	  "name": "customer",
	  "roots": ["."],
	  "components": [
	    {"id": "svc", "layer": "low", "paths": ["svc"]},
	    {"id": "shared", "layer": "high", "paths": ["shared"]}
	  ],
	  "dependencies": {
	    "layers": [{"id": "low", "mayDependOn": []}, {"id": "high", "mayDependOn": []}],
	    "allowedEdges": [{"from": "svc", "to": "shared", "reason": "declared customer edge"}]
	  }
	}`
	if err := os.MkdirAll(filepath.Dir(declaration), 0o755); err != nil {
		t.Fatalf("create declaration dir: %v", err)
	}
	if err := os.WriteFile(declaration, []byte(strict), 0o644); err != nil {
		t.Fatalf("write strict declaration: %v", err)
	}

	var strictOut bytes.Buffer
	code, err := runAELCheckCommand([]string{"-root", root, "-declaration", declaration}, &strictOut)
	if err != nil {
		t.Fatalf("check a foreign Go module: %v", err)
	}
	if code != 1 {
		t.Fatalf("strict exit=%d out=%s, want 1 for the forbidden import", code, strictOut.String())
	}
	var report ael.Report
	if err := json.Unmarshal(strictOut.Bytes(), &report); err != nil {
		t.Fatalf("strict report is not JSON: %v\n%s", err, strictOut.String())
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == "AEL_FORBIDDEN_DEPENDENCY" && finding.File == "svc/use_shared.go" && finding.Line == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("strict report does not name the forbidden import: %+v", report.Findings)
	}
	if report.Module != module {
		t.Fatalf("strict report module = %q, want %q so the judged repository is auditable", report.Module, module)
	}

	if err := os.WriteFile(declaration, []byte(permitted), 0o644); err != nil {
		t.Fatalf("write permitting declaration: %v", err)
	}
	var permittedOut bytes.Buffer
	code, err = runAELCheckCommand([]string{"-root", root, "-declaration", declaration}, &permittedOut)
	if err != nil {
		t.Fatalf("check the permitted declaration: %v", err)
	}
	if code != 0 {
		t.Fatalf("permitted exit=%d out=%s, want 0 once the edge is declared", code, permittedOut.String())
	}
	if err := json.Unmarshal(permittedOut.Bytes(), &report); err != nil {
		t.Fatalf("permitted report is not JSON: %v\n%s", err, permittedOut.String())
	}
	if report.Status != "clean" || report.Summary.Packages != 2 {
		t.Fatalf("permitted report status=%s packages=%d, want clean over both packages", report.Status, report.Summary.Packages)
	}
}

// TestAELCheckRefusesTheWrongRepositoryForAPinnedDeclaration fixes the exit
// contract for the guard the declaration gained: TEI's own declaration pins
// module "tei", so pointing -root at another repository must be an unusable
// declaration (exit 2 with no report), not a clean report about the wrong tree.
// verify runs the same Scan, so this is also the boundary that keeps a declared
// command from executing in a repository the caller did not mean.
func TestAELCheckRefusesTheWrongRepositoryForAPinnedDeclaration(t *testing.T) {
	const other = "example.com/not-tei"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+other+"\n\ngo 1.26.0\n"), 0o644); err != nil {
		t.Fatalf("write fixture go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "probe.go"), []byte("package probe\n"), 0o644); err != nil {
		t.Fatalf("write fixture source: %v", err)
	}

	var out bytes.Buffer
	code, err := runAELCheckCommand([]string{
		"-root", root,
		"-declaration", filepath.Join("..", "..", "ael", "tei.ael.json"),
	}, &out)
	if code != 2 || err == nil {
		t.Fatalf("wrong repository: code=%d err=%v, want exit 2 with a refusal", code, err)
	}
	if !strings.Contains(err.Error(), `"tei"`) || !strings.Contains(err.Error(), other) {
		t.Fatalf("refusal does not name both the pinned and the found module: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a refused check wrote a report: %s", out.String())
	}
}
