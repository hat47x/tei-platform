package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestBuildIdentityFromStampedBuildInfo(t *testing.T) {
	info := &debug.BuildInfo{
		GoVersion: "go1.26.9",
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"},
			{Key: "vcs.modified", Value: "true"},
			{Key: "-ldflags", Value: "-s -w"},
			{Key: "GOOS", Value: "linux"},
		},
	}
	identity := buildIdentity(info, true)
	if identity.SchemaVersion != "tei.cli.version/v0" || identity.Effect != "read-only" ||
		identity.Source != "build-info" ||
		identity.VCSRevision != "0123456789abcdef0123456789abcdef01234567" ||
		!identity.VCSModified || identity.GoVersion != "go1.26.9" {
		t.Fatalf("stamped identity lost: %+v", identity)
	}
	if len(identity.BuildSettings) != 1 || identity.BuildSettings[0] != "-ldflags=-s -w" {
		t.Fatalf("only build-affecting settings are kept: %+v", identity.BuildSettings)
	}
}

func TestBuildIdentityWithoutBuildInfoIsExplicitlyUnavailable(t *testing.T) {
	identity := buildIdentity(nil, false)
	if identity.Source != buildIdentityUnavailable || identity.VCSRevision != "" || identity.VCSModified ||
		identity.GoVersion != runtime.Version() || identity.GOOS != runtime.GOOS || identity.GOARCH != runtime.GOARCH {
		t.Fatalf("missing build info must be reported, not guessed: %+v", identity)
	}
}

// versionEnvelope is the shape `version -json` writes since #6961: the standard
// result envelope carries the build identity record in `result`.
type versionEnvelope struct {
	SchemaVersion string           `json:"schemaVersion"`
	OK            bool             `json:"ok"`
	Mode          string           `json:"mode"`
	Result        cliBuildIdentity `json:"result"`
	Error         *cliFailure      `json:"error"`
}

func decodeVersionEnvelope(t *testing.T, body []byte) versionEnvelope {
	t.Helper()
	var envelope versionEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("version -json is not one JSON envelope: %v: %q", err, body)
	}
	return envelope
}

func TestVersionCommandRejectsUnknownArguments(t *testing.T) {
	var out bytes.Buffer
	code, err := runVersionCommand([]string{"--verbose"}, &out)
	if code != 2 || err == nil || !strings.Contains(err.Error(), "--verbose") {
		t.Fatalf("unknown argument must fail with exit 2: code=%d err=%v", code, err)
	}
	if out.Len() != 0 {
		t.Fatalf("text version argument failure wrote to standard output: %q", out.String())
	}

	// -json decides the output form before the arguments are validated, so an
	// invalid argument after it still answers on standard output. Both orders
	// must select the same envelope.
	for _, args := range [][]string{
		{"-json", "-x"},
		{"-x", "-json"},
	} {
		var jsonOut bytes.Buffer
		code, err := runVersionCommand(args, &jsonOut)
		if code != 2 || err != nil {
			t.Fatalf("argv=%q: code=%d err=%v", args, code, err)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(jsonOut.Bytes(), &body); err != nil {
			t.Fatalf("argv=%q: argument failure is not one JSON document: %v: %q", args, err, jsonOut.String())
		}
		if _, ok := body["result"]; ok {
			t.Fatalf("argv=%q: a refused call wrote a result: %q", args, jsonOut.String())
		}
		envelope := decodeVersionEnvelope(t, jsonOut.Bytes())
		if envelope.SchemaVersion != versionResponseSchemaVersion || envelope.OK {
			t.Fatalf("argv=%q: failure envelope lost its version/ok: %+v", args, envelope)
		}
		if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument ||
			!strings.Contains(envelope.Error.Message, "-x") {
			t.Fatalf("argv=%q: failure envelope lost its code: %+v", args, envelope)
		}
	}
}

func TestVersionCommandTextAndJSON(t *testing.T) {
	var text bytes.Buffer
	if code, err := runVersionCommand(nil, &text); err != nil || code != 0 {
		t.Fatalf("text version: code=%d err=%v out=%q", code, err, text.String())
	}
	// The text form still reports the build identity record, whose own version
	// is v0. The v1 response version belongs to the -json envelope (#6961).
	if !strings.HasPrefix(text.String(), "tei tei.cli.version/v0 "+runtime.GOOS+"/"+runtime.GOARCH+" go=") ||
		!strings.Contains(text.String(), "revision=") {
		t.Fatalf("unexpected text identity: %q", text.String())
	}
	if strings.HasPrefix(strings.TrimSpace(text.String()), "{") {
		t.Fatalf("text form wrote JSON: %q", text.String())
	}

	var js bytes.Buffer
	if code, err := runVersionCommand([]string{"-json"}, &js); err != nil || code != 0 {
		t.Fatalf("json version: code=%d err=%v out=%q", code, err, js.String())
	}
	envelope := decodeVersionEnvelope(t, js.Bytes())
	// Spell the response version out here as well as comparing it to the
	// constant: tools/repository-plan-check requires a test to name every
	// tei.*/vN identifier a source file writes, so the v1 string cannot be
	// introduced by the constant alone.
	if envelope.SchemaVersion != "tei.cli.version/v1" || !envelope.OK || envelope.Error != nil {
		t.Fatalf("version -json did not answer with the success envelope: %+v", envelope)
	}
	if envelope.Mode != "" {
		t.Fatalf("version -json named a mode it does not switch: %q", envelope.Mode)
	}
	identity := envelope.Result
	if identity.SchemaVersion != "tei.cli.version/v0" || identity.GOOS != runtime.GOOS ||
		identity.GOARCH != runtime.GOARCH || identity.GoVersion != runtime.Version() ||
		(identity.Source != buildIdentityFromVCS && identity.Source != buildIdentityUnavailable) {
		t.Fatalf("unexpected JSON identity: %+v", identity)
	}
	// The identity fields must stay inside result: a reader that pinned the old
	// bare object must move one level down, not guess which level carries it.
	var top map[string]json.RawMessage
	if err := json.Unmarshal(js.Bytes(), &top); err != nil {
		t.Fatal(err)
	}
	if _, ok := top["goVersion"]; ok {
		t.Fatalf("the identity is still also at the top level: %q", js.String())
	}
}

// The identity must describe the executable, so it is checked through a real
// process build rather than the test binary.
func TestVersionCommandInBuiltProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	binary := sharedCLIBinary(t)
	run := func(args ...string) (string, string, int) {
		command := exec.Command(binary, args...)
		command.Env = append(os.Environ(), "GIT_DIR=")
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		code := 0
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatalf("run %v: %v", args, err)
		}
		return stdout.String(), stderr.String(), code
	}
	text, stderr, code := run("version")
	if code != 0 || stderr != "" || !strings.Contains(text, "tei.cli.version/v0") {
		t.Fatalf("version: exit=%d stdout=%q stderr=%q", code, text, stderr)
	}
	js, stderr, code := run("version", "-json")
	if code != 0 || stderr != "" {
		t.Fatalf("version -json: exit=%d stderr=%q out=%q", code, stderr, js)
	}
	envelope := decodeVersionEnvelope(t, []byte(js))
	if envelope.SchemaVersion != versionResponseSchemaVersion || !envelope.OK {
		t.Fatalf("version -json lost the response envelope: %+v (%q)", envelope, js)
	}
	if envelope.Result.GoVersion != runtime.Version() || envelope.Result.GOOS != runtime.GOOS {
		t.Fatalf("process identity disagrees with the toolchain that built it: %+v", envelope.Result)
	}
}
