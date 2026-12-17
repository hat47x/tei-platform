package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConformanceJSONRequiresOneValue(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		ok   bool
	}{
		{"single value", `{"name":"one"}`, true},
		{"trailing whitespace", "{\"name\":\"one\"}\n\t ", true},
		{"second object", `{"name":"one"} {"name":"two"}`, false},
		{"second null", `{"name":"one"} null`, false},
		{"broken suffix", `{"name":"one"} {`, false},
		{"unknown field", `{"unknown":1}`, false},
		{"empty input", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var row Example
			err := decodeConformanceJSON(strings.NewReader(tc.raw), &row)
			if (err == nil) != tc.ok {
				t.Fatalf("decode error = %v, want success %v", err, tc.ok)
			}
			if tc.ok && row.Name != "one" {
				t.Fatalf("row name = %q", row.Name)
			}
		})
	}
}

func TestCaseRejectsTrailingJSONBeforeAdapterCalls(t *testing.T) {
	for _, badPath := range []string{"case.json", "examples.json", "diagnostics.jsonl"} {
		t.Run(badPath, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{
				"case.json":         `{"schema":"tei.codegen.conformance-case/draft.1","generator":"snapshot-probe","checks":["execution"]}`,
				"design.json":       "design",
				"examples.json":     `{"schema":"tei.codegen.conformance-examples/draft.1","rows":[{"name":"one","expect":{"rule":"satisfied"}}]}`,
				"diagnostics.jsonl": `{"code":"FIRST","message":"first"}`,
			}
			files[badPath] += " null"
			for name, content := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			adapter := snapshotProbeAdapter{generate: func([]byte) (Output, error) {
				calls++
				return snapshotProbeOutput(), nil
			}}
			file, err := loadCaseFile(dir)
			if err == nil {
				_, err = checkCase(dir, file, adapter)
			}
			if err == nil || !strings.Contains(err.Error(), "unexpected additional JSON value") || calls != 0 {
				t.Fatalf("trailing value in %s: calls=%d, err=%v", badPath, calls, err)
			}
		})
	}
}
