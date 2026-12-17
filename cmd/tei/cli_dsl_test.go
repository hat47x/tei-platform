package main

import (
	"bytes"
	"encoding/json"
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

// TestDslCommandExplainsASource drives `tei dsl -explain` on the integration
// fixture. The expected substrings are written here: the packet must show the
// authored macro call (not the generated data) in the reader forms, the
// expansion that produced the generated data, and a rule with its selected
// implementation. Exit 0: the source is not refused.
func TestDslCommandExplainsASource(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join(root, "integration.demo.dsl"),
		"-explain",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	packet := out.String()
	if !strings.Contains(packet, "| 12 | 1 | `defline` |") {
		t.Errorf("the reader forms do not show the authored macro call:\n%s", packet)
	}
	if !strings.Contains(packet, "| 12 | 1 | `defline` | 0 | data Line |") {
		t.Errorf("the expansion trace does not tie line 12 to the generated data")
	}
	if !strings.Contains(packet, "`demo.ticket.qty_at_most`") || !strings.Contains(packet, "`tei.number.at-most`") {
		t.Errorf("the rule table lacks the rule or its implementation")
	}
}

// TestDslCommandExplainsARefusedSource keeps the review path for a refusal:
// the packet is written and the exit is 1, so a caller that captures stdout
// still receives the diagnostics with their positions.
func TestDslCommandExplainsARefusedSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.dsl")
	if err := os.WriteFile(path, []byte("namespace demo\n\ndata D\n  attribute a std.text bogus\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{"-file", path, "-explain"}, &out)
	if code != 1 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	packet := out.String()
	if !strings.Contains(packet, "## Diagnostics") || !strings.Contains(packet, "`E_ATTRIBUTE_MODIFIER`") || !strings.Contains(packet, "| 4 | 24 |") {
		t.Fatalf("packet lacks the refusal with its position:\n%s", packet)
	}
}

func TestDslExplainRejectsAnUnloadableWorkspace(t *testing.T) {
	var out bytes.Buffer
	root := filepath.Join(t.TempDir(), "missing")
	code, err := runDslCommand([]string{"-workspace", root, "-explain", "-json"}, &out)
	if code != 3 || err == nil || out.Len() != 0 {
		t.Fatalf("code=%d err=%v output=%s", code, err, &out)
	}
}

func TestDslExplainKeepsMarkdownReaderDiagnostic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.tei.md")
	src := "<!-- tei: data D in demo -->\n| attribute | type |\n| --- | --- |\n| a | string |\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{"-file", path, "-explain", "-json"}, &out)
	if code != 1 || err != nil {
		t.Fatalf("code=%d err=%v output=%s", code, err, &out)
	}
	var packet dsl.Explanation
	if err := json.Unmarshal(out.Bytes(), &packet); err != nil {
		t.Fatal(err)
	}
	if len(packet.Diagnostics) != 1 || len(packet.Rules) != 0 || packet.Digest != "" {
		t.Fatalf("unexpected refusal packet: %+v", packet)
	}
	d := packet.Diagnostics[0]
	if d.Code != "E_DATA_TABLE_PARSE" || d.File != path || d.Line != 4 || d.Col != 7 {
		t.Fatalf("unexpected diagnostic: %+v", d)
	}
	out.Reset()
	code, err = runDslCommand([]string{"-file", path}, &out)
	if code != 2 || err == nil || out.Len() != 0 {
		t.Fatalf("non-explain mode changed: code=%d err=%v output=%s", code, err, &out)
	}
}

// TestDslCommandExplainJSONWritesThePacket drives the JSON path: the same
// fields the Markdown shows, machine-readable.
func TestDslCommandExplainJSONWritesThePacket(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join(root, "integration.demo.dsl"),
		"-explain", "-json",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	var packet struct {
		Namespace  string `json:"namespace"`
		Digest     string `json:"digest"`
		Expansions []struct {
			Macro string `json:"macro"`
			Round int    `json:"round"`
		} `json:"expansions"`
		Rules []struct {
			ID             string   `json:"id"`
			Inputs         []string `json:"inputs"`
			OperatorInputs []struct {
				Name             string `json:"name"`
				Type             string `json:"type"`
				OfEachRow        bool   `json:"ofEachRow"`
				DeclaredAbsentAs string `json:"declaredAbsentAs"`
				Bound            bool   `json:"bound"`
				Binding          string `json:"binding"`
				BindingAbsentAs  string `json:"bindingAbsentAs"`
				IfPresent        bool   `json:"ifPresent"`
			} `json:"operatorInputs"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(out.Bytes(), &packet); err != nil {
		t.Fatalf("decode: %v out=%s", err, out.String())
	}
	if packet.Namespace != "demo" || !strings.HasPrefix(packet.Digest, "sha256:") {
		t.Fatalf("packet=%+v", packet)
	}
	if len(packet.Expansions) != 1 || packet.Expansions[0].Macro != "defline" {
		t.Fatalf("expansions=%+v", packet.Expansions)
	}
	for _, rule := range packet.Rules {
		if rule.ID != "demo.line.qty_at_most" {
			continue
		}
		if len(rule.Inputs) != 2 || rule.Inputs[0] != "value=demo.line.qty" || rule.Inputs[1] != "limit=demo.line.cap" {
			t.Fatalf("unexpected bindings: %+v", rule.Inputs)
		}
		inputs := rule.OperatorInputs
		if len(inputs) != 2 || inputs[0].Name != "value" || inputs[0].Type != "number" || !inputs[0].OfEachRow || !inputs[0].Bound || inputs[0].Binding != "demo.line.qty" ||
			inputs[1].Name != "limit" || inputs[1].Type != "number" || inputs[1].OfEachRow || !inputs[1].Bound || inputs[1].Binding != "demo.line.cap" {
			t.Fatalf("unexpected declared signature: %+v", inputs)
		}
		return
	}
	t.Fatal("row-scoped comparison is missing from the JSON explanation")
}
