package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseValidDocument(t *testing.T) {
	root := t.TempDir()
	path := writeTestReadme(t, root, "C1",
		mustCase(t, map[string]any{
			"format": caseFormat, "caseId": "C1-normal", "constraint": "C1", "kind": "normal",
			"argv":   []string{"go", "version"},
			"expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
		}),
		mustCase(t, map[string]any{
			"format": caseFormat, "caseId": "C1-error", "constraint": "C1", "kind": "error",
			"argv":   []string{"go", "version"},
			"expect": map[string]any{"exitCode": 0, "stdoutJSONSubset": map[string]any{"x": 1}},
		}),
	)
	doc, err := parseREADME(path, root, 60)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(doc.Cases) != 2 {
		t.Fatalf("cases = %d, want 2", len(doc.Cases))
	}
	if len(doc.Constraints) != 1 || doc.Constraints[0].ID != "C1" {
		t.Fatalf("constraints = %+v", doc.Constraints)
	}
	if doc.SectionLine != 3 {
		t.Errorf("section line = %d, want 3", doc.SectionLine)
	}
	if len(doc.SectionSHA256) != 64 {
		t.Errorf("section digest = %q", doc.SectionSHA256)
	}
	if doc.Cases[0].CwdAbs != root {
		t.Errorf("cwd = %q, want %q", doc.Cases[0].CwdAbs, root)
	}
}

func TestParseRejects(t *testing.T) {
	validMap := func() map[string]any {
		return map[string]any{
			"format": caseFormat, "caseId": "C1", "constraint": "C1", "kind": "normal",
			"argv":   []string{"go", "version"},
			"expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
		}
	}
	valid := mustCase(t, validMap())
	tests := []struct {
		name string
		body string
		want string
	}{
		{"missing section", "# Title\n\nno section\n", "節が無い"},
		{"no table", "## 振る舞い仕様（README駆動BDD）\n\n```tei-readme-bdd\n" + valid + "\n```\n", "制約表が無い"},
		{"zero cases", "## 振る舞い仕様（README駆動BDD）\n\n| 制約ID | 業務上の制約 | 独立Expectedの由来 |\n| --- | --- | --- |\n| C1 | x | y |\n", "0件"},
		{"malformed json", readmeWithBlocks(t, "C1", "{\"format\":"), "JSON"},
		{"unknown field", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["kindX"] = "x"
			return m
		}())), "unknown field"},
		{"duplicate caseId", readmeWithBlocks(t, "C1", valid, valid), "重複"},
		{"unknown constraint", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["constraint"] = "C2"
			return m
		}())), "制約表に無い"},
		{"cwd escape", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["cwd"] = "../outside"
			return m
		}())), "cwd"},
		{"path in argv", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["argv"] = []string{"./go", "version"}
			return m
		}())), "パス区切り"},
		{"only exit code", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["expect"] = map[string]any{"exitCode": 0}
			return m
		}())), "終了コードだけ"},
		{"exitCode and exitNonZero", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["expect"] = map[string]any{"exitCode": 0, "exitNonZero": true, "stdoutContains": []string{"x"}}
			return m
		}())), "同時"},
		{"bad kind", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["kind"] = "weird"
			return m
		}())), "kind"},
		{"empty contains", readmeWithBlocks(t, "C1", mustCase(t, func() map[string]any {
			m := validMap()
			m["expect"] = map[string]any{"exitCode": 0, "stdoutContains": []string{""}}
			return m
		}())), "空文字"},
		{"uncovered constraint", readmeWithTable(t, "C1", "C2", valid), "例が無い制約"},
		{"block outside section", "# Title\n\n```tei-readme-bdd\n" + valid + "\n```\n\n## 振る舞い仕様（README駆動BDD）\n\n| 制約ID | 業務上の制約 | 独立Expectedの由来 |\n| --- | --- | --- |\n| C1 | x | y |\n", "節の外"},
		{"duplicate section", "## 振る舞い仕様（README駆動BDD）\n\n## 振る舞い仕様（README駆動BDD）\n", "複数"},
		{"unclosed fence", "## 振る舞い仕様（README駆動BDD）\n\n```tei-readme-bdd\n" + valid + "\n", "閉じていない"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "README.md")
			if err := os.WriteFile(path, []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := parseREADME(path, root, 60)
			if err == nil {
				t.Fatalf("expected an error containing %q, got nil", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestRunPassesAndDetectsMismatch(t *testing.T) {
	root := t.TempDir()
	cases := []string{
		mustCase(t, map[string]any{
			"format": caseFormat, "caseId": "pass", "constraint": "C1", "kind": "normal",
			"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
		}),
		mustCase(t, map[string]any{
			"format": caseFormat, "caseId": "wrong-exit", "constraint": "C1", "kind": "error",
			"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 3, "stdoutContains": []string{"go version"}},
		}),
		mustCase(t, map[string]any{
			"format": caseFormat, "caseId": "wrong-output", "constraint": "C1", "kind": "error",
			"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"definitely-not-present"}},
		}),
		mustCase(t, map[string]any{
			"format": caseFormat, "caseId": "wrong-empty", "constraint": "C1", "kind": "error",
			"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutEmpty": true},
		}),
	}
	path := writeTestReadme(t, root, "C1", cases...)
	report, err := checkREADME(context.Background(), path, root, 60)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if report.Summary.Total != 4 || report.Summary.Passed != 1 || report.Summary.Failed != 3 || report.Summary.Errored != 0 {
		t.Fatalf("summary = %+v", report.Summary)
	}
	for _, c := range report.Cases {
		switch c.CaseID {
		case "pass":
			if c.Status != "PASS" {
				t.Errorf("pass case = %+v", c)
			}
		default:
			if c.Status != "FAIL" {
				t.Errorf("%s status = %s, want FAIL", c.CaseID, c.Status)
			}
			if len(c.Failures) == 0 {
				t.Errorf("%s has no failure detail", c.CaseID)
			}
		}
	}
}

func TestNonZeroExitPasses(t *testing.T) {
	root := t.TempDir()
	only := mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "unknown-go-command", "constraint": "C1", "kind": "error",
		"argv":   []string{"go", "definitely-not-a-go-command"},
		"expect": map[string]any{"exitNonZero": true, "stderrContains": []string{"unknown command"}},
	})
	path := writeTestReadme(t, root, "C1", only)
	report, err := checkREADME(context.Background(), path, root, 60)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if report.Summary.Passed != 1 {
		t.Fatalf("summary = %+v, case = %+v", report.Summary, report.Cases[0])
	}
}

func TestCheckerDoesNotRewriteReadme(t *testing.T) {
	root := t.TempDir()
	path := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "pass", "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	}))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report, err := checkREADME(context.Background(), path, root, 60)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("README was rewritten by the checker")
	}
	sum := sha256.Sum256(before)
	if report.SectionSHA256 == hex.EncodeToString(sum[:]) {
		t.Log("section digest equals whole-file digest (allowed only when the section is the whole file)")
	}
	if report.SectionSHA256 == "" {
		t.Fatal("section digest is empty")
	}
}

func TestUnreadableReadmeFailsClosed(t *testing.T) {
	root := t.TempDir()
	if _, err := parseREADME(filepath.Join(root, "missing.md"), root, 60); err == nil {
		t.Fatal("missing README must fail")
	}
}

func TestValidateJSONArrayContains(t *testing.T) {
	zero := 0
	base := Case{Format: caseFormat, CaseID: "c", Constraint: "C1", Kind: "normal", Argv: []string{"go", "version"}}
	for _, tc := range []struct {
		name string
		spec JSONArrayContains
		ok   bool
	}{
		{"valid", JSONArrayContains{Path: "operations", Match: map[string]any{"id": "x"}}, true},
		{"nested valid", JSONArrayContains{Path: "data.links", Match: map[string]any{"id": "x"}}, true},
		{"empty path", JSONArrayContains{Match: map[string]any{"id": "x"}}, false},
		{"empty segment", JSONArrayContains{Path: "data..links", Match: map[string]any{"id": "x"}}, false},
		{"wildcard", JSONArrayContains{Path: "operations[]", Match: map[string]any{"id": "x"}}, false},
		{"empty match", JSONArrayContains{Path: "operations", Match: map[string]any{}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			c.Expect = Expect{ExitCode: &zero, StdoutJSONArrayContains: []JSONArrayContains{tc.spec}}
			err := validateCase(c)
			if tc.ok && err != nil {
				t.Fatalf("valid case rejected: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("invalid case accepted")
			}
		})
	}
}

func TestReportJSONShape(t *testing.T) {
	root := t.TempDir()
	path := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "shape", "constraint": "C1", "kind": "normal",
		"argv":   []string{"go", "version"},
		"expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	}))
	report, err := checkREADME(context.Background(), path, root, 60)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if decoded["format"] != resultFormat {
		t.Errorf("format = %v, want %s", decoded["format"], resultFormat)
	}
	if decoded["authority"] == "" || decoded["sectionSha256"] == "" {
		t.Errorf("authority or section digest is empty: %v", decoded)
	}
	cases, ok := decoded["cases"].([]any)
	if !ok || len(cases) != 1 {
		t.Fatalf("cases = %v", decoded["cases"])
	}
	summary, ok := decoded["summary"].(map[string]any)
	if !ok || summary["total"] != float64(1) || summary["passed"] != float64(1) {
		t.Errorf("summary = %v", decoded["summary"])
	}
}

func TestJSONArrayContainsMatchesOneElement(t *testing.T) {
	for _, tc := range []struct {
		name     string
		spec     string
		stdout   string
		pass     bool
		contains string
	}{
		{"first match", `{"path":"operations","match":{"id":"create","effectRules":["a","extra"]}}`, `{"operations":[{"id":"list"},{"id":"create","effectRules":["a","extra"]}]}`, true, ""},
		{"extra element fields allowed", `{"path":"operations","match":{"id":"create"}}`, `{"operations":[{"id":"list"},{"id":"create","effectRules":["a"]}]}`, true, ""},
		{"nested path", `{"path":"data.links","match":{"data":"stock.movement","table":"public.stock_movements"}}`, `{"data":{"links":[{"data":"other","table":"x"},{"data":"stock.movement","table":"public.stock_movements","provider":{"selected":"postgres"}}]}}`, true, ""},
		{"no match", `{"path":"operations","match":{"id":"create"}}`, `{"operations":[{"id":"list"},{"id":"read"}]}`, false, "no element of 2"},
		{"not an array", `{"path":"operations","match":{"id":"create"}}`, `{"operations":{"id":"create"}}`, false, "expected an array"},
		{"missing path", `{"path":"rows","match":{"id":"create"}}`, `{"operations":[]}`, false, `"rows"`},
		{"empty array", `{"path":"operations","match":{"id":"create"}}`, `{"operations":[]}`, false, "array is empty"},
		{"exact number", `{"path":"operations","match":{"amount":9007199254740993}}`, `{"operations":[{"amount":9007199254740992}]}`, false, "expected 9007199254740993, actual 9007199254740992"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var expected Expect
			if err := decodeStrictJSON(`{"stdoutJSONArrayContains":[`+tc.spec+`]}`, &expected); err != nil {
				t.Fatal(err)
			}
			failures := compare(expected, Actual{}, tc.stdout, "", false, false)
			if (len(failures) == 0) != tc.pass {
				t.Fatalf("pass=%v, failures=%v", tc.pass, failures)
			}
			if !tc.pass && !strings.Contains(strings.Join(failures, "\n"), tc.contains) {
				t.Fatalf("failure does not contain %q: %v", tc.contains, failures)
			}
		})
	}
}

func TestMultiReportKeepsEmptyArraysNotNull(t *testing.T) {
	data, err := json.Marshal(multiReport{
		Format:    reportsFormat,
		Reports:   []Report{},
		Errors:    []readmeError{},
		Authority: authorityNote,
	})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"reports", "errors"} {
		if strings.TrimSpace(string(decoded[key])) != "[]" {
			t.Errorf("%s = %s, want [] (not null)", key, decoded[key])
		}
	}
}

func TestExpectationComesFromReadmeNotOutput(t *testing.T) {
	root := repoRoot(t)
	original, err := os.ReadFile(filepath.Join(root, "tools/reference-hash-id/README.md"))
	if err != nil {
		t.Fatal(err)
	}
	const good = `"hashIdText": "590268890628724110017033"`
	const bad = `"hashIdText": "000000000000000000000000"`
	mutated := strings.Replace(string(original), good, bad, 1)
	if mutated == string(original) {
		t.Fatal("the mutation did not change the README; the test would prove nothing")
	}
	path := filepath.Join(t.TempDir(), "README.md")
	if err := os.WriteFile(path, []byte(mutated), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := checkREADME(context.Background(), path, root, 300)
	if err != nil {
		t.Fatalf("check mutated README: %v", err)
	}
	if report.Summary.Failed != 1 || report.Summary.Passed != 2 {
		t.Fatalf("summary = %+v, want 1 failed and 2 passed", report.Summary)
	}
	var mutatedSectionReport *CaseResult
	for i := range report.Cases {
		if report.Cases[i].CaseID == "H1-pinned-document" {
			mutatedSectionReport = &report.Cases[i]
		}
	}
	if mutatedSectionReport == nil {
		t.Fatal("H1 case is missing")
	}
	if mutatedSectionReport.Status != "FAIL" {
		t.Fatalf("H1 status = %s, want FAIL", mutatedSectionReport.Status)
	}
	if len(mutatedSectionReport.Failures) == 0 || !strings.Contains(strings.Join(mutatedSectionReport.Failures, "\n"), "hashIdText") {
		t.Fatalf("the failure does not name the changed expectation: %v", mutatedSectionReport.Failures)
	}
}

func TestDiscoverReadmes(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	section := "## 振る舞い仕様（README駆動BDD）\n"
	write("README.md", section+"\ntext\n")
	write("sub/docs/README.md", section+"\ntext\n")
	write("docs/example.md", "```markdown\n"+section+"\n```\n")
	write("docs/plain.md", "# plain\n")
	write(".scratch/tmp.md", section+"\ntext\n")
	write("node_modules/pkg/README.md", section+"\ntext\n")

	paths, err := discoverReadmes(root)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(paths) != 2 {
		t.Fatalf("discovered %d paths, want 2: %v", len(paths), paths)
	}
	for _, path := range paths {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "docs/") || strings.HasPrefix(rel, ".scratch/") || strings.HasPrefix(rel, "node_modules/") {
			t.Errorf("unexpected discovery: %s", rel)
		}
	}
}

func TestDiscoverRequiresAtLeastOneSection(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# plain\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := discoverReadmes(root); err == nil {
		t.Fatal("discovery must fail when no section exists")
	}
}

// minDiscoveredCases is a floor, not a registry. A new README section or case
// raises the observed count and passes without editing this file. A change that
// removes cases, for example when a feature is replaced, must lower this
// number in the same change so that the reduction is explicit in review.
const minDiscoveredCases = 52

func validateDiscoveredCaseFloor(discovered int) error {
	if discovered >= minDiscoveredCases {
		return nil
	}
	return fmt.Errorf("discovered %d BDD cases, below the reviewed floor %d: a change that removes cases must lower minDiscoveredCases in the same change", discovered, minDiscoveredCases)
}

func TestDiscoveredRepositoryReadmesPass(t *testing.T) {
	root := repoRoot(t)
	paths, err := discoverReadmes(root)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	// This is a regression floor, not the discovery registry. New README
	// sections and cases are still discovered without editing this test.
	required := map[string][]string{
		"README.md":                                     {"R1-valid-workspace", "R2-missing-workspace"},
		"tools/reference-hash-id/README.md":             {"H1-pinned-document", "H2-wrong-source-pin", "H3-authority-none"},
		"tools/reference-planning-cpm/README.md":        {"P1-base-schedule", "P2-comparison-reported", "P3-cycle-is-not-zero"},
		"examples/stock-ledger/README.md":               {"S1-ledger-validates", "S2-record-operation-effects", "S3-on-hand-in-transaction", "S4-data-linkage-declared"},
		"examples/first-workspace/README.md":            {"W1-minimal-workspace-validates", "W2-source-location", "W3-world-normalized-meaning"},
		"ael/README.md":                                 {"A1-repository-clean", "A2-undeclared-package"},
		"examples/regulation-governance/README.md":      {"G1-exception-in-period-false", "G2-exception-all-true", "G3-regulation-does-not-apply", "G4-unknown-decision-is-refused", "G5-validate-declares-the-gap"},
		"examples/project-index/README.md":              {"I1-unindexed-is-not-a-failure", "I2-one-index-makes-one-unit", "I3-nested-reading-order-and-reference", "I4-unknown-feature-is-refused", "I5-customer-impact-source-location"},
		"tools/repository-workflow-inventory/README.md": {"V1-index-matches-workflows", "V2-index-says-it-is-generated"},
		"examples/first-plugin/README.md":               {"F1-development-resolves-one-provider", "F2-inventory-keeps-the-unverified-gaps", "F3-inventory-does-not-claim-invocation"},
		"docs/public-surface.md":                        {"E1-version-envelope", "E1-validate-envelope", "E1-version-refusal-envelope", "E2-commands-discovery", "E3-help-is-success", "E4-unknown-command-is-not-accepted"},
	}
	seen := map[string]map[string]bool{}
	for _, path := range paths {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		t.Run(rel, func(t *testing.T) {
			report, err := checkREADME(context.Background(), path, root, 300)
			if err != nil {
				t.Fatalf("check %s: %v", rel, err)
			}
			seen[rel] = map[string]bool{}
			for _, c := range report.Cases {
				seen[rel][c.CaseID] = true
				if c.Status == "NOT RUN" && len(c.Requires.Env) > 0 && c.NotRunReason != "" && !c.Executed {
					for _, id := range required[rel] {
						if c.CaseID == id {
							t.Errorf("existing BDD witness cannot be skipped: %s / %s", rel, id)
						}
					}
					continue
				}
				if c.Status != "PASS" {
					t.Errorf("%s %s: %s %v %s", rel, c.CaseID, c.Status, c.Failures, c.Error)
				}
			}
			if report.Summary.Total == 0 {
				t.Fatalf("%s has no cases", rel)
			}
		})
	}
	for path, cases := range required {
		for _, id := range cases {
			if !seen[path][id] {
				t.Errorf("existing BDD witness missing: %s / %s", path, id)
			}
		}
	}
	unlisted := 0
	for rel, cases := range seen {
		unlisted += len(cases)
		if named, ok := required[rel]; ok {
			unlisted -= len(named)
		}
	}
	discovered := 0
	for _, cases := range seen {
		discovered += len(cases)
	}
	if err := validateDiscoveredCaseFloor(discovered); err != nil {
		t.Error(err)
	}
	t.Logf("discovered %d BDD cases in %d documents; %d not named by the floor", discovered, len(seen), unlisted)
}

// The floor must fail on one removed case and pass at or above the count it
// was reviewed against. This is the removal half of a feature replacement.
func TestDiscoveredCaseFloorRejectsAReduction(t *testing.T) {
	for _, tt := range []struct {
		name       string
		discovered int
		wantFail   bool
	}{
		{"one case removed", minDiscoveredCases - 1, true},
		{"at the floor", minDiscoveredCases, false},
		{"above the floor", minDiscoveredCases + 1, false},
		{"no cases at all", 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDiscoveredCaseFloor(tt.discovered)
			if tt.wantFail != (err != nil) {
				t.Fatalf("discovered=%d err=%v", tt.discovered, err)
			}
			if err != nil && !strings.Contains(err.Error(), "lower minDiscoveredCases") {
				t.Fatalf("failure does not name the explicit update: %v", err)
			}
		})
	}
}

func TestDiscoverRefusesMarkdownSymlink(t *testing.T) {
	root := t.TempDir()
	section := "## 振る舞い仕様（README駆動BDD）\n"
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte(section), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte(section), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked.md")); err != nil {
		t.Skipf("cannot create symlink on this host: %v", err)
	}
	if paths, err := discoverReadmes(root); err == nil || !strings.Contains(err.Error(), "non-regular Markdown") || len(paths) != 0 {
		t.Fatalf("linked Markdown was not refused: paths=%v err=%v", paths, err)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(filepath.Dir(dir))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repository root %q has no go.mod: %v", root, err)
	}
	return root
}

func mustCase(t *testing.T, value map[string]any) string {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func readmeWithBlocks(t *testing.T, constraint string, blocks ...string) string {
	t.Helper()
	return readmeWithTable(t, constraint, "", blocks...)
}

func readmeWithTable(t *testing.T, constraint, extraConstraint string, blocks ...string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# Test\n\n## 振る舞い仕様（README駆動BDD）\n\n")
	b.WriteString("| 制約ID | 業務上の制約 | 独立Expectedの由来 |\n| --- | --- | --- |\n")
	b.WriteString("| " + constraint + " | 制約 | 由来 |\n")
	if extraConstraint != "" {
		b.WriteString("| " + extraConstraint + " | 制約 | 由来 |\n")
	}
	b.WriteString("\n")
	for _, block := range blocks {
		b.WriteString("```tei-readme-bdd\n" + block + "\n```\n\n")
	}
	return b.String()
}

func writeTestReadme(t *testing.T, root, constraint string, blocks ...string) string {
	t.Helper()
	path := filepath.Join(root, "README.md")
	if err := os.WriteFile(path, []byte(readmeWithBlocks(t, constraint, blocks...)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestJSONSubsetComparesExactNumbers(t *testing.T) {
	for _, tc := range []struct {
		name, expected, observed string
		pass                     bool
	}{
		{"adjacent large integers", "9007199254740993", "9007199254740992", false},
		{"same large integer", "9007199254740993", "9007199254740993", true},
		{"adjacent precise decimals", "0.123456789012345678901", "0.123456789012345678902", false},
		{"equivalent exponent", "1.000", "1e0", true},
		{"equivalent negative exponent", "-0.001", "-1e-3", true},
		{"equivalent signed zero", "-0", "0.000", true},
		{"number is not text", "1", `"1"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var expected Expect
			if err := decodeStrictJSON(`{"stdoutJSONSubset":{"rows":[{"amount":`+tc.expected+`}]}}`, &expected); err != nil {
				t.Fatal(err)
			}
			failures := compare(expected, Actual{}, `{"rows":[{"amount":`+tc.observed+`}]}`, "", false, false)
			if (len(failures) == 0) != tc.pass {
				t.Fatalf("pass=%v, failures=%v", tc.pass, failures)
			}
			if !tc.pass && !strings.Contains(strings.Join(failures, "\n"), "$.rows[0].amount") {
				t.Fatalf("failure does not identify the changed number: %v", failures)
			}
		})
	}
}

func TestExitNonZeroDoesNotAcceptMissingExitCode(t *testing.T) {
	expected := Expect{ExitNonZero: true}
	if failures := compare(expected, Actual{ExitCode: -1}, "", "", false, false); len(failures) == 0 {
		t.Fatal("abnormal termination must not satisfy an expected nonzero exit")
	}
	if failures := compare(expected, Actual{ExitCode: 2}, "", "", false, false); len(failures) != 0 {
		t.Fatalf("normal nonzero exit rejected: %v", failures)
	}
}

func TestCaseBoundsInheritedOutputPipe(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	parsed := ParsedCase{Case: Case{
		Argv:           []string{executable, "-test.run=^TestBDDProcessHelper$", "--", "parent"},
		TimeoutSeconds: 15,
	}, CwdAbs: dir}
	start := time.Now()
	result := runCase(context.Background(), parsed)
	if result.Status != "ERROR" || !strings.Contains(result.Error, "output pipes") {
		t.Fatalf("result=%+v", result)
	}
	if time.Since(start) >= 10*time.Second {
		t.Fatalf("output pipe remained blocked for %s", time.Since(start))
	}
}

func TestBDDProcessHelper(t *testing.T) {
	args := os.Args
	if len(args) < 2 || args[len(args)-2] != "--" {
		return
	}
	switch args[len(args)-1] {
	case "parent":
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		child := exec.Command(executable, "-test.run=^TestBDDProcessHelper$", "--", "child")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		if err := child.Process.Release(); err != nil {
			t.Fatal(err)
		}
	case "child":
		time.Sleep(12 * time.Second)
	}
}
