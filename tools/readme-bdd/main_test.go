package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

var repositoryReadmes = []string{"README.md", "tools/reference-hash-id/README.md"}

func TestEveryReadmeWithBDDSectionIsRegistered(t *testing.T) {
	root := repoRoot(t)
	registered := map[string]bool{}
	for _, rel := range repositoryReadmes {
		registered[filepath.ToSlash(rel)] = true
	}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		has, err := hasBDDSection(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if !has {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !registered[rel] {
			t.Errorf("%s has a README-driven BDD section but is not in repositoryReadmes; add it so CI checks it", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range repositoryReadmes {
		has, err := hasBDDSection(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("registered README %s: %v", rel, err)
		}
		if !has {
			t.Errorf("registered README %s has no README-driven BDD section", rel)
		}
	}
}

func hasBDDSection(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.Split(text, "\n")
	_, inFence, err := scanFences(lines)
	if err != nil {
		return false, err
	}
	for i, line := range lines {
		if !inFence[i] && strings.TrimSpace(line) == sectionHeading {
			return true, nil
		}
	}
	return false, nil
}

func TestRepositoryReadmesPass(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range repositoryReadmes {
		rel := rel
		t.Run(rel, func(t *testing.T) {
			report, err := checkREADME(context.Background(), filepath.Join(root, rel), root, 300)
			if err != nil {
				t.Fatalf("check %s: %v", rel, err)
			}
			for _, c := range report.Cases {
				if c.Status != "PASS" {
					t.Errorf("%s %s: %s %v %s", rel, c.CaseID, c.Status, c.Failures, c.Error)
				}
			}
			if report.Summary.Total == 0 {
				t.Fatalf("%s has no cases", rel)
			}
		})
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
