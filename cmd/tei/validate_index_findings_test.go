package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validateIndexManifest = "workspace: validate_index_findings_test\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"

func writeValidateIndexWorkspace(t *testing.T, indexBody string, extra map[string]string) string {
	t.Helper()
	files := map[string]string{
		// The index itself is a .tei.md, so `semantic` is a root the authoring
		// language reads and the index placed here is accepted.
		"semantic/sales/order.tei":    "namespace sales\n\ntype OrderId from std.identifier\n",
		"semantic/sales/index.tei.md": indexBody,
	}
	for name, content := range extra {
		files[name] = content
	}
	return writeProjectIndexWorkspace(t, files)
}

// TestValidateReportsABrokenIndexInsteadOfSayingOK pins the gate behaviour: an
// index that names a file the Workspace does not manage was reported by
// `tei project-index` while `tei validate` said `ok`. An author runs validate,
// so a broken index passed the gate an author actually uses.
func TestValidateReportsABrokenIndexInsteadOfSayingOK(t *testing.T) {
	index := "# 販売\n\n<!-- tei: feature sales -->\n| item | value |\n| --- | --- |\n" +
		"| title | 販売 |\n| summary | 販売。 |\n| entry | order.tei |\n| entry | no-such-file.tei |\n"
	root := writeValidateIndexWorkspace(t, index, nil)

	var out bytes.Buffer
	code, err := validateWorkspace(&out, root)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 1 {
		t.Fatalf("code=%d, want 1: %s", code, out.String())
	}
	for _, want := range []string{"INDEX_FEATURE_INDEX_ENTRY_MISSING", "no-such-file.tei"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("text output lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "ok\n") {
		t.Fatalf("text output still says ok:\n%s", out.String())
	}

	var jsonOut bytes.Buffer
	code, err = validateWorkspaceJSON(&jsonOut, root)
	if err != nil {
		t.Fatalf("json err=%v", err)
	}
	if code != 1 {
		t.Fatalf("json code=%d, want 1: %s", code, jsonOut.String())
	}
	var report struct {
		OK            bool `json:"ok"`
		IndexFindings []struct {
			Code     string `json:"code"`
			Severity string `json:"severity"`
			Path     string `json:"path"`
		} `json:"indexFindings"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &report); err != nil {
		t.Fatalf("decode: %v\n%s", err, jsonOut.String())
	}
	if report.OK {
		t.Fatalf("ok=true with an error-level index finding:\n%s", jsonOut.String())
	}
	if len(report.IndexFindings) != 1 || report.IndexFindings[0].Code != "FEATURE_INDEX_ENTRY_MISSING" ||
		report.IndexFindings[0].Severity != "error" {
		t.Fatalf("indexFindings=%+v", report.IndexFindings)
	}
	if report.IndexFindings[0].Path != "semantic/sales/index.tei.md" {
		t.Fatalf("finding path=%q, want the index that caused it", report.IndexFindings[0].Path)
	}
}

// TestValidateKeepsOKForAnIndexWarningSeparatesAdviceFromABrokenIndex: a
// duplicated entry is advice, not a broken map. It is reported, but it does not
// stop an author whose Workspace is otherwise valid.
func TestValidateKeepsOKForAnIndexWarning(t *testing.T) {
	index := "# 販売\n\n<!-- tei: feature sales -->\n| item | value |\n| --- | --- |\n" +
		"| title | 販売 |\n| summary | 販売。 |\n| entry | order.tei |\n| entry | order.tei |\n"
	root := writeValidateIndexWorkspace(t, index, nil)

	var out bytes.Buffer
	code, err := validateWorkspace(&out, root)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 0 {
		t.Fatalf("code=%d, want 0 for a warning: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "warning\tINDEX_FEATURE_INDEX_ENTRY_DUPLICATE") {
		t.Fatalf("text output does not report the warning:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "ok") {
		t.Fatalf("text output does not end in ok:\n%s", out.String())
	}

	var jsonOut bytes.Buffer
	code, err = validateWorkspaceJSON(&jsonOut, root)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, jsonOut.String())
	}
	if !strings.Contains(jsonOut.String(), `"ok":true`) {
		t.Fatalf("json does not keep ok:true:\n%s", jsonOut.String())
	}
}

// TestValidateIsSilentAboutAnUnindexedWorkspace keeps the optional index
// optional: a Workspace with no index must not gain a new finding from this
// wiring.
func TestValidateIsSilentAboutAnUnindexedWorkspace(t *testing.T) {
	root := writeValidateIndexWorkspace(t, "", nil)
	// Remove the index entirely: the helper always writes one so the other
	// cases can start from a declared map.
	if err := os.Remove(filepath.Join(root, "semantic", "sales", "index.tei.md")); err != nil {
		t.Fatalf("remove index: %v", err)
	}
	var jsonOut bytes.Buffer
	code, err := validateWorkspaceJSON(&jsonOut, root)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, jsonOut.String())
	}
	if strings.Contains(jsonOut.String(), "indexFindings") {
		t.Fatalf("an unindexed Workspace reported index findings:\n%s", jsonOut.String())
	}
}
