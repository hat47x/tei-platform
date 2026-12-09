package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// moduleRoot walks up from the test directory to the module root, which is where
// `go run ./tools/reference-infrastructure-composition serve` can be started.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod found above the test directory")
		}
		dir = parent
	}
}

// writeInvokeWorkspace writes a workspace with one selected process plugin whose
// declared runtime is this tool's serve mode.
func writeInvokeWorkspace(t *testing.T, pluginDeclaration, environmentDeclaration string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: invoke_probe\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n")
	write("plugins/probe.infra/1.0.0/plugin.tei", pluginDeclaration)
	write("environments/development/environment.tei", environmentDeclaration)
	return dir
}

const serveRuntimeDeclaration = `plugin probe.infra v1.0.0 {
    runtime process "go" args "run" "./tools/reference-infrastructure-composition" "serve" sandbox required
}
`

func writeRequest(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The transport reads the runtime from the declaration, starts it once and
// carries one request/response. This is the path that lets a TEI environment's
// selection actually run the group's process plugin.
func TestInvokeStartsTheDeclaredPluginAndCarriesDescribe(t *testing.T) {
	root := writeInvokeWorkspace(t, serveRuntimeDeclaration, "environment development {\n    plugin probe.infra ^1\n}\n")
	runtime, err := LoadPluginRuntime(root, "development", "probe.infra")
	if err != nil {
		t.Fatalf("load the declared runtime: %v", err)
	}
	if runtime.Command != "go" || len(runtime.Args) != 3 || runtime.Args[0] != "run" || runtime.Sandbox != "required" {
		t.Fatalf("runtime = %#v", runtime)
	}
	response, err := invokePlugin(runtime, []byte(`{"op":"describe"}`), moduleRoot(t))
	if err != nil {
		t.Fatalf("invoke describe: %v", err)
	}
	if !response.OK || response.Op != "describe" {
		t.Fatalf("response = %#v", response)
	}
	var group GroupDescription
	if err := json.Unmarshal(response.Result, &group); err != nil {
		t.Fatalf("describe result: %v", err)
	}
	if len(group.Generators) != 6 || len(group.Importers) != 6 || len(group.DiagramFormats) != 3 {
		t.Fatalf("described group: %d generators, %d importers, %d formats", len(group.Generators), len(group.Importers), len(group.DiagramFormats))
	}
}

// The plugin's own refusal is carried unchanged: the transport does not invent
// a result or a new error code.
func TestInvokeCarriesThePluginsRefusal(t *testing.T) {
	root := writeInvokeWorkspace(t, serveRuntimeDeclaration, "environment development {\n    plugin probe.infra ^1\n}\n")
	runtime, err := LoadPluginRuntime(root, "development", "probe.infra")
	if err != nil {
		t.Fatal(err)
	}
	response, err := invokePlugin(runtime, []byte(`{"op":"not-an-operation"}`), moduleRoot(t))
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if response.OK {
		t.Fatal("an unknown protocol op was accepted")
	}
	if response.Error == nil || response.Error.Code != "REQUEST_OP_UNKNOWN" {
		t.Fatalf("plugin refusal = %#v", response.Error)
	}
}

func TestLoadPluginRuntimeRefusals(t *testing.T) {
	cases := []struct {
		name        string
		declaration string
		environment string
		plugin      string
		code        string
	}{
		{
			name:        "not selected",
			declaration: serveRuntimeDeclaration,
			environment: "environment development {\n}\n",
			plugin:      "probe.infra",
			code:        "INVOKE_PLUGIN_NOT_SELECTED",
		},
		{
			name: "builtin runtime",
			declaration: `plugin probe.infra v1.0.0 {
    runtime builtin
}
`,
			environment: "environment development {\n    plugin probe.infra ^1\n}\n",
			plugin:      "probe.infra",
			code:        "INVOKE_RUNTIME_NOT_PROCESS",
		},
		{
			name: "process without sandbox",
			declaration: `plugin probe.infra v1.0.0 {
    runtime process "go" args "version"
}
`,
			environment: "environment development {\n    plugin probe.infra ^1\n}\n",
			plugin:      "probe.infra",
			code:        "INVOKE_SANDBOX_NOT_DECLARED",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := writeInvokeWorkspace(t, c.declaration, c.environment)
			_, err := LoadPluginRuntime(root, "development", c.plugin)
			refusal, ok := err.(*Refusal)
			if !ok || refusal.Code != c.code {
				t.Fatalf("refusal = %#v, want %s", err, c.code)
			}
		})
	}
}

// The CLI path is exercised end to end: flags resolve the declaration, one
// request is proxied, and the plugin's answer is carried in the envelope.
func TestRunInvokeCarriesOneRequest(t *testing.T) {
	root := writeInvokeWorkspace(t, serveRuntimeDeclaration, "environment development {\n    plugin probe.infra ^1\n}\n")
	requestPath := writeRequest(t, `{"op":"describe"}`)
	envelope := runInvoke([]string{
		"-workspace", root, "-environment", "development",
		"-plugin", "probe.infra", "-request", requestPath,
		"-workdir", moduleRoot(t),
	})
	if !envelope.OK {
		t.Fatalf("invoke was refused: %#v", envelope.Error)
	}
	result, ok := envelope.Result.(invokeResult)
	if !ok {
		t.Fatalf("invoke result is %T", envelope.Result)
	}
	if result.Plugin != "probe.infra" || result.Version != "1.0.0" {
		t.Fatalf("invoke result identity: %#v", result)
	}
	if !strings.Contains(string(result.Response), `"ok": true`) {
		t.Fatalf("response does not carry the plugin's answer: %s", result.Response)
	}
}

func TestRunInvokeNeedsAllFlags(t *testing.T) {
	envelope := runInvoke([]string{"-workspace", "x"})
	if envelope.OK {
		t.Fatal("an incomplete invocation was accepted")
	}
	refusal, ok := envelope.Error.(*Refusal)
	if !ok || refusal.Code != "INVALID_ARGUMENT" {
		t.Fatalf("refusal = %#v", envelope.Error)
	}
}
