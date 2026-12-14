
// TestDslExitMappingUsesTheP0TwoConvention pins the adapter translation: a
// negative answer (false, undecided, refused) is exit 1, and a source/usage
// error is exit 2. The reference Shell keeps its own numeric outcomes.
func TestDslExitMappingUsesTheP0TwoConvention(t *testing.T) {
	for _, tc := range []struct {
		code int
		err  error
		want int
	}{
		{0, nil, 0},
		{1, nil, 1},
		{2, nil, 1},
		{3, nil, 1},
		{3, errors.New("unknown :command"), 2},
		{9, nil, 2},
	} {
		if got := dslExit(tc.code, tc.err); got != tc.want {
			t.Errorf("dslExit(%d,%v)=%d want %d", tc.code, tc.err, got, tc.want)
		}
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dsl "tei/reference/tei-dsl-surface"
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

func TestDslUsageListsJSONFlag(t *testing.T) {
	if !strings.Contains(dslUsageText(), "-json") {
		t.Fatalf("usage omits -json:\\n%s", dslUsageText())
	}
}

// D1's envelope (tei.cli.dsl/v0) is a proposal, not an implementation: the
// existing -json decision stays a bare object until the Owner chooses D1-B.
func TestDslDecideJSONStaysBareUntilD1(t *testing.T) {
	out := &bytes.Buffer{}
	code, err := runDslCommand([]string{
		"-file", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "sales.demo.dsl"),
		"-rows", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "rows.json"),
		"-decide", "sales.order_line.quantity_positive",
		"-json",
	}, out)
	if err != nil || code != 1 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	var decision map[string]any
	if err := json.Unmarshal(out.Bytes(), &decision); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if _, enveloped := decision["schema"]; enveloped {
		t.Fatalf("the D1 envelope was implemented without the Owner decision: %s", out.String())
	}
	if decision["rule"] != "sales.order_line.quantity_positive" || decision["state"] != "not-satisfied" {
		t.Fatalf("decision = %v", decision)
	}
}

func TestDslCommandDecideJSON(t *testing.T) {
	out := &bytes.Buffer{}
	code, err := runDslCommand([]string{
		"-file", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "sales.demo.dsl"),
		"-rows", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "rows.json"),
		"-decide", "sales.order_line.quantity_positive",
		"-json",
	}, out)
	if err != nil || code != 1 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	var decision struct {
		Rule     string `json:"rule"`
		State    string `json:"state"`
		Coverage string `json:"coverage"`
	}
	if err := json.Unmarshal(out.Bytes(), &decision); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if decision.Rule != "sales.order_line.quantity_positive" || decision.State != dsl.StateNotSatisfied || decision.Coverage != dsl.CoverageComplete {
		t.Fatalf("decision = %+v", decision)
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

// dsl is dispatched and advertised in the usage line, but it is deliberately
// outside the selected read-only discovery catalogue: the catalogue promises
// JSON contracts, and dsl is a text observation path. This test fixes the
// boundary so adding it to the catalogue is a deliberate change with its own
// contract.
func TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue(t *testing.T) {
	if !isAcceptedCommand("dsl") {
		t.Fatalf("dsl is not an accepted command")
	}
	if !strings.Contains(usageText(), "dsl") {
		t.Fatalf("usage line does not advertise dsl: %s", usageText())
	}
	for _, command := range commandCatalog().Commands {
		if command.Name == "dsl" {
			t.Fatalf("dsl is in the read-only discovery catalogue; its text output has no JSON contract")
		}
	}
}

// A Markdown source carries its example tables; the CLI attaches them as data
// and roles, and :check-examples checks them without a product Workspace.
func TestDslCommandChecksFileSourceExamples(t *testing.T) {
	script := filepath.Join(t.TempDir(), "script.txt")
	if err := os.WriteFile(script, []byte(":check-examples\n:quit\n"), 0o644); err != nil {
		t.Fatalf("script: %v", err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "examples", "order-examples.tei.md"),
		"-script", script,
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "ok 3 checks") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestDslCommandShowsExampleRoleFromFile(t *testing.T) {
	script := filepath.Join(t.TempDir(), "script.txt")
	if err := os.WriteFile(script, []byte(":show roles\n:quit\n"), 0o644); err != nil {
		t.Fatalf("script: %v", err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "examples", "order-examples.tei.md"),
		"-script", script,
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "sales.order_line\texample\trule:") {
		t.Fatalf("example role line missing:\n%s", out.String())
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
