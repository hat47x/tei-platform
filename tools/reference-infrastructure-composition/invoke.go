package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"

	"tei/internal/plugin"
	"tei/internal/workspace"
)

// pluginRuntime is the declared way to start one selected plugin's process.
// It is read from the workspace's plugin declaration, not from a tool constant.
type pluginRuntime struct {
	PluginID string   `json:"plugin"`
	Version  string   `json:"version"`
	Command  string   `json:"command"`
	Args     []string `json:"args,omitempty"`
	Sandbox  string   `json:"sandbox,omitempty"`
}

// LoadPluginRuntime resolves one plugin from one environment and returns its
// declared process runtime. It uses TEI's resolver for selection and TEI's
// workspace loader for the declaration; the tool does not name a binary itself.
//
// The runtime sandbox policy is a declaration. This reference transport can
// check that the declaration requires a sandbox, but it cannot apply or verify
// one: the host that starts the process owns that. That is why a declaration
// without `sandbox required` is refused rather than run unconfined.
func LoadPluginRuntime(root, environmentID, pluginID string) (pluginRuntime, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return pluginRuntime{}, refuse("INVOKE_WORKSPACE_UNREADABLE", "load workspace %s: %v", root, err)
	}
	found := -1
	for i := range loaded.World.Environments {
		if string(loaded.World.Environments[i].ID) == environmentID {
			found = i
			break
		}
	}
	if found < 0 {
		return pluginRuntime{}, refuse("INVOKE_ENVIRONMENT_UNKNOWN", "workspace %s has no environment %q", root, environmentID)
	}
	selected := loaded.World.Environments[found]
	resolved, err := (plugin.Catalog{Plugins: loaded.World.Plugins, Bundles: loaded.World.Bundles}).ResolveEnvironment(selected)
	if err != nil {
		return pluginRuntime{}, refuse("INVOKE_RESOLVE_FAILED", "resolve environment %s: %v", environmentID, err)
	}
	var identity *plugin.Identity
	for i := range resolved.Plugins {
		if string(resolved.Plugins[i].ID) == pluginID {
			identity = &resolved.Plugins[i]
			break
		}
	}
	if identity == nil {
		return pluginRuntime{}, refuse("INVOKE_PLUGIN_NOT_SELECTED",
			"environment %s does not select plugin %s", environmentID, pluginID)
	}
	var definition *plugin.Definition
	for i := range loaded.World.Plugins {
		if string(loaded.World.Plugins[i].ID) == pluginID && loaded.World.Plugins[i].Version == identity.Version {
			definition = &loaded.World.Plugins[i]
			break
		}
	}
	if definition == nil {
		return pluginRuntime{}, refuse("INVOKE_DEFINITION_UNREADABLE",
			"resolved plugin %s@%s has no definition in the loaded workspace", pluginID, identity.Version)
	}
	runtime := definition.Runtime
	if runtime.Kind != plugin.RuntimeProcess {
		return pluginRuntime{}, refuse("INVOKE_RUNTIME_NOT_PROCESS",
			"plugin %s is declared with runtime %q; this reference transport starts only process runtimes", pluginID, runtime.Kind)
	}
	if runtime.Sandbox != plugin.SandboxRequired {
		return pluginRuntime{}, refuse("INVOKE_SANDBOX_NOT_DECLARED",
			"plugin %s is a process runtime without `sandbox required`; this transport refuses to start an unconfined process", pluginID)
	}
	if strings.TrimSpace(runtime.Command) == "" {
		return pluginRuntime{}, refuse("INVOKE_COMMAND_EMPTY", "plugin %s declares an empty process command", pluginID)
	}
	return pluginRuntime{
		PluginID: pluginID,
		Version:  identity.Version,
		Command:  runtime.Command,
		Args:     runtime.Args,
		Sandbox:  string(runtime.Sandbox),
	}, nil
}

// pluginResponse is the response line shape the group's serve mode emits. The
// transport carries the plugin's own ok/error unchanged.
type pluginResponse struct {
	OK         bool                `json:"ok"`
	Op         string              `json:"op"`
	Result     json.RawMessage     `json:"result,omitempty"`
	Error      *Refusal            `json:"error,omitempty"`
	Capability *capabilityDispatch `json:"capability,omitempty"`
}

// invokePlugin starts the declared process once, sends one compact JSON request
// on stdin, decodes one JSON response from stdout, and waits for the process to
// end. The response is multi-line JSON; the protocol's host side therefore
// decodes a JSON value, not one text line. No retry is attempted: a
// non-zero exit or an unreadable response is reported as a transport refusal,
// because the transport has no way to know whether the plugin acted.
func invokePlugin(runtime pluginRuntime, request []byte, workdir string) (pluginResponse, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, request); err != nil {
		return pluginResponse{}, refuse("INVOKE_REQUEST_UNREADABLE", "compact the request JSON: %v", err)
	}
	cmd := exec.Command(runtime.Command, runtime.Args...)
	if workdir != "" {
		cmd.Dir = workdir
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return pluginResponse{}, refuse("INVOKE_START_FAILED", "open the plugin stdin: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return pluginResponse{}, refuse("INVOKE_START_FAILED", "open the plugin stdout: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return pluginResponse{}, refuse("INVOKE_START_FAILED", "start plugin %s: %v", runtime.PluginID, err)
	}
	if _, err := stdin.Write(append(compact.Bytes(), '\n')); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return pluginResponse{}, refuse("INVOKE_REQUEST_WRITE_FAILED", "write the request to plugin %s: %v", runtime.PluginID, err)
	}
	_ = stdin.Close()
	var response pluginResponse
	decoder := json.NewDecoder(stdout)
	if err := decoder.Decode(&response); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return pluginResponse{}, refuse("INVOKE_RESPONSE_UNREADABLE",
			"decode plugin %s response: %v (stderr: %s)", runtime.PluginID, err, firstLine(stderr.String()))
	}
	if err := cmd.Wait(); err != nil {
		return pluginResponse{}, refuse("INVOKE_EXIT_FAILED",
			"plugin %s exited with an error after answering: %v (stderr: %s)", runtime.PluginID, err, firstLine(stderr.String()))
	}
	return response, nil
}

// firstLine shortens a child's stderr for one refusal message.
func firstLine(s string) string {
	line := strings.TrimSpace(s)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	if line == "" {
		return "(empty)"
	}
	if len(line) > 200 {
		line = line[:200] + "..."
	}
	return line
}

// invokeResult is the CLI result of one transport call.
type invokeResult struct {
	Plugin           string              `json:"plugin"`
	Version          string              `json:"version"`
	Runtime          pluginRuntime       `json:"runtime"`
	Response         json.RawMessage     `json:"response"`
	Capability       *capabilityDispatch `json:"capability,omitempty"`
	CapabilityEchoed bool                `json:"capabilityEchoed,omitempty"`
}

// runInvoke starts the selected plugin's declared runtime and proxies one
// protocol request to it. It does not interpret the plugin's result.
func runInvoke(args []string) envelope {
	if len(args) == 0 {
		return failEnvelope("invoke", refuse("INVALID_ARGUMENT", "invoke needs -workspace, -environment, -plugin and -request"))
	}
	workspaceRoot, environmentID, pluginID, requestPath, workdir, err := parseInvokeFlags(args)
	if err != nil {
		return failEnvelope("invoke", err)
	}
	runtime, err := LoadPluginRuntime(workspaceRoot, environmentID, pluginID)
	if err != nil {
		return failEnvelope("invoke", err)
	}
	raw, _, err := readSource(requestPath)
	if err != nil {
		return failEnvelope("invoke", refuse("INVOKE_REQUEST_UNREADABLE", "%v", err))
	}
	var probe map[string]any
	if err := json.Unmarshal(raw, &probe); err != nil || probe == nil {
		return failEnvelope("invoke", refuse("INVOKE_REQUEST_UNREADABLE", "the request is not a JSON object"))
	}
	// A selected group unit carries the projected identity as reference
	// dispatch metadata. The host derives it; the plugin echoes it; the host
	// compares the echo. This is identity transport, not runtime authority.
	dispatch := capabilityDispatch{}
	capabilityProjected := false
	isGroupUnit := false
	for _, unit := range groupUnits() {
		if id, ok := groupPlugin(unit.Group); ok && id == pluginID {
			isGroupUnit = true
			break
		}
	}
	set, projectErr := ProjectCapabilityCandidates(workspaceRoot, environmentID)
	if projectErr != nil {
		if isGroupUnit {
			return failEnvelope("invoke", projectErr)
		}
	} else {
		requestOperation, _ := probe["op"].(string)
		for _, candidate := range set.Candidates {
			if candidate.Provider.PluginID != pluginID {
				continue
			}
			// describe is protocol discovery, not a projected unit operation;
			// every other op must be one the candidate declares.
			if requestOperation != "describe" && !contains(candidate.Operations, requestOperation) {
				return failEnvelope("invoke", refuse("CAPABILITY_OPERATION_NOT_PROJECTED",
					"operation %q is not one the projected unit %s declares (%v)",
					requestOperation, candidate.ContractID, candidate.Operations))
			}
			projectedDispatch, merged, prepareErr := prepareCapabilityDispatch(candidate, requestOperation, raw)
			if prepareErr != nil {
				return failEnvelope("invoke", prepareErr)
			}
			dispatch = projectedDispatch
			raw = merged
			capabilityProjected = true
			break
		}
	}
	response, err := invokePlugin(runtime, raw, workdir)
	if err != nil {
		return failEnvelope("invoke", err)
	}
	if capabilityProjected {
		if err := verifyCapabilityDispatchEcho(dispatch, response.Capability); err != nil {
			return failEnvelope("invoke", err)
		}
	}
	responseRaw, err := canonicalJSON(response)
	if err != nil {
		return failEnvelope("invoke", refuse("INVOKE_RESPONSE_UNREADABLE", "%v", err))
	}
	if !response.OK {
		// The plugin's own refusal is carried as the error: no new code is
		// invented for it here.
		var carrier struct {
			Error *Refusal `json:"error"`
		}
		if decodeErr := json.Unmarshal(responseRaw, &carrier); decodeErr == nil && carrier.Error != nil {
			return envelope{SchemaVersion: cliSchemaVersion, OK: false, Command: "invoke", Error: carrier.Error}
		}
		return failEnvelope("invoke", refuse("INVOKE_PLUGIN_REFUSED", "plugin %s refused the request without a code", pluginID))
	}
	result := invokeResult{
		Plugin: pluginID, Version: runtime.Version, Runtime: runtime, Response: responseRaw,
	}
	if capabilityProjected {
		result.Capability = &dispatch
		result.CapabilityEchoed = true
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "invoke", Result: result}
}

// parseInvokeFlags reads the four required flags without a shared flag set so a
// malformed invocation keeps its own refusal code.
func parseInvokeFlags(args []string) (workspaceRoot, environmentID, pluginID, requestPath, workdir string, err error) {
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if i+1 >= len(args) {
			return "", "", "", "", "", refuse("INVALID_ARGUMENT", "flag %s has no value", flag)
		}
		value := args[i+1]
		i++
		switch flag {
		case "-workspace":
			workspaceRoot = value
		case "-environment":
			environmentID = value
		case "-plugin":
			pluginID = value
		case "-request":
			requestPath = value
		case "-workdir":
			workdir = value
		default:
			return "", "", "", "", "", refuse("INVALID_ARGUMENT", "unknown flag %s", flag)
		}
	}
	if workspaceRoot == "" || environmentID == "" || pluginID == "" || requestPath == "" {
		return "", "", "", "", "", refuse("INVALID_ARGUMENT", "invoke needs -workspace, -environment, -plugin and -request")
	}
	return workspaceRoot, environmentID, pluginID, requestPath, workdir, nil
}
