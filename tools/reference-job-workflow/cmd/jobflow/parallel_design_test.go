package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesignTextReportsExecutionMode(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	specPath, err := filepath.Abs(filepath.Join("..", "..", "example", "orders-etl.job.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"design", "-spec", specPath, "-base-dir", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("design code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "execution: mode=serial") {
		t.Fatalf("serial execution mode missing: %s", stdout.String())
	}

	dir := t.TempDir()
	parallelSpec := filepath.Join(dir, "parallel.json")
	body := `{"schemaVersion":"tei.reference.job-workflow/v0","id":"design-parallel","revision":"1","runKey":{"source":"fixed","value":"one"},"limits":{"maxParallel":3},"steps":[{"id":"a","kind":"command","program":"echo","args":["ok"]}]}`
	if err := os.WriteFile(parallelSpec, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"design", "-spec", parallelSpec}, &stdout, &stderr); code != 0 {
		t.Fatalf("parallel design code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "execution: mode=bounded-parallel maxParallel=3") {
		t.Fatalf("bounded execution mode missing: %s", stdout.String())
	}
}
