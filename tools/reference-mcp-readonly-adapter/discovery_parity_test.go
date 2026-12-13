package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestToolListAgreesWithTheCLICatalog runs the real CLI discovery document and
// compares it with the tools the adapter advertises. It fails if a tool names a
// command the CLI does not advertise, if the CLI records that operation as
// anything but read-only, or if the response schema the adapter writes differs
// from the one the CLI catalog declares.
func TestToolListAgreesWithTheCLICatalog(t *testing.T) {
	cliPath := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cliPath += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", cliPath, "../../cmd/tei").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	var stdout, stderr bytes.Buffer
	cli := exec.Command(cliPath, "commands")
	cli.Stdout, cli.Stderr = &stdout, &stderr
	if err := cli.Run(); err != nil {
		t.Fatalf("CLI commands: %v (%s)", err, stderr.String())
	}
	if stderr.Len() > 0 {
		t.Fatalf("CLI wrote stderr: %q", stderr.String())
	}

	var catalog struct {
		SchemaVersion string `json:"schemaVersion"`
		Scope         string `json:"scope"`
		Commands      []struct {
			Name          string   `json:"name"`
			Effect        string   `json:"effect"`
			SchemaVersion string   `json:"schemaVersion"`
			JSONContract  string   `json:"jsonContract"`
			WriteFlags    []string `json:"writeFlags"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &catalog); err != nil {
		t.Fatalf("CLI discovery is not JSON: %v (%q)", err, stdout.String())
	}
	if catalog.SchemaVersion != "tei.cli.discovery/v0" {
		t.Fatalf("discovery schemaVersion = %q", catalog.SchemaVersion)
	}
	type record struct {
		Effect        string
		SchemaVersion string
		JSONContract  string
		WriteFlags    []string
	}
	records := map[string]record{}
	for _, c := range catalog.Commands {
		records[c.Name] = record{c.Effect, c.SchemaVersion, c.JSONContract, c.WriteFlags}
	}

	tools := toolList()
	if len(tools) != len(mcpToolCLICommand) {
		t.Fatalf("adapter advertises %d tools, the mapping names %d", len(tools), len(mcpToolCLICommand))
	}
	for _, tool := range tools {
		command, ok := mcpToolCLICommand[tool.Name]
		if !ok {
			t.Fatalf("tool %q has no CLI command mapping", tool.Name)
		}
		record, ok := records[command]
		if !ok {
			t.Fatalf("tool %q maps to %q, which the CLI catalog does not advertise", tool.Name, command)
		}
		if record.Effect != "read-only" {
			t.Fatalf("%q is advertised as effect=%q; the adapter must expose read-only operations only", command, record.Effect)
		}
		if len(record.WriteFlags) > 0 {
			t.Fatalf("%q writes files via %v; the adapter must not expose a writing operation", command, record.WriteFlags)
		}
		if want := mcpToolCLIResponseSchema[tool.Name]; record.SchemaVersion != want {
			t.Fatalf("%q: CLI schemaVersion=%q, adapter pins %q", command, record.SchemaVersion, want)
		}
		if record.JSONContract != "enveloped" {
			t.Fatalf("%q: jsonContract=%q, the adapter answers an envelope", command, record.JSONContract)
		}
	}
}

// TestToolDescriptionsNameTheCLICommand stops a client from having to guess
// which CLI invocation the tool stands for. The CLI is named in backticks, the
// same way the adapter README does.
func TestToolDescriptionsNameTheCLICommand(t *testing.T) {
	for _, tool := range toolList() {
		command, ok := mcpToolCLICommand[tool.Name]
		if !ok {
			t.Fatalf("tool %q has no CLI command mapping", tool.Name)
		}
		if want := "tei " + command; !bytes.Contains([]byte(tool.Description), []byte(want)) {
			t.Fatalf("tool %q description does not name %q: %q", tool.Name, want, tool.Description)
		}
	}
}
