package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The product CLI exposes the read-only DSL reference through `tei dsl`. The
// command's exit codes are the Shell's: 0 satisfied/all matched, 1
// not-satisfied, 2 undecided, 3 refused.
func TestDslCommandDecidesWithTheShellExitCodes(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join(root, "sales.demo.dsl"),
		"-rows", filepath.Join(root, "rows.json"),
		"-decide", "sales.order_line.quantity_positive",
	}, &out)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if code != 1 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out.String(), "not-satisfied") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestDslCommandProjects(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join(root, "sales.order.dsl"),
		"-project-native",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "namespace sales") || !strings.Contains(out.String(), "data OrderLine") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestDslCommandChecksAProductWorkspaceExample(t *testing.T) {
	workspace := filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement")
	script := filepath.Join(t.TempDir(), "script.txt")
	if err := os.WriteFile(script, []byte(":check-examples\n:quit\n"), 0o644); err != nil {
		t.Fatalf("script: %v", err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-workspace", workspace,
		"-namespace", "cases",
		"-script", script,
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "ok 4 checks") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestDslCommandProjectsExamples(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "examples")
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join(root, "order-examples.tei.md"),
		"-project-examples",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "<!-- tei: example of sales.order_line -->") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestDslCommandRefusesBadArguments(t *testing.T) {
	var out bytes.Buffer
	if code, err := runDslCommand([]string{"-nope"}, &out); err == nil || code != 2 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if code, err := runDslCommand(nil, &out); err == nil || code != 2 {
		t.Fatalf("code=%d err=%v", code, err)
	}
}
