package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecideRecordInvalidDateIsAnErrorNotUndecided(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.json")
	if err := os.WriteFile(path, []byte(`{
		"governance.exception.valid_from":"2026-04-01",
		"governance.exception.valid_to":"2026-06-30",
		"governance.exception.approved_on":"2026-03-15",
		"governance.exception.approved_by":"suzuki",
		"governance.exception.requested_by":"sato",
		"governance.exception.evaluated_on":"2026-02-30"
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	code, _ := runDecideCommandLine([]string{
		"-workspace", filepath.Join("..", "..", "examples", "regulation-governance"),
		"-operator", "governance.exception_coverage",
		"-record", path,
		"-values", "exception_scope_matches=true",
		"-format", "json",
	}, &out)
	var report struct {
		OK    bool `json:"ok"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(out.String()), &report); err != nil {
		t.Fatalf("invalid response: %v: %s", err, out.String())
	}
	if code != 2 || report.OK || report.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d out=%s, want invalid argument and exit 2", code, out.String())
	}
	if !strings.Contains(report.Error.Message, "governance.exception.evaluated_on") || !strings.Contains(report.Error.Message, "exception_") {
		t.Fatalf("error does not identify the failed attribute and derived input: %s", out.String())
	}
}
