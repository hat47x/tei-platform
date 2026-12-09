package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
)

// The command is the entry a reader runs. These tests drive the same run
// function main uses, so the argument handling, the envelope and the exit codes
// are checked without building a separate binary.
func TestEvaluateCommandAnswersWithTheEnvelopeAndNoFailure(t *testing.T) {
	var output bytes.Buffer
	code := run([]string{
		"-workspace", filepath.Join("..", "..", "..", "..", "examples", "regulation-governance"),
		"-mode", "evaluate",
		"-input", filepath.Join("..", "..", "testdata", "packet.json"),
	}, &output, &bytes.Buffer{})
	if code != 0 {
		t.Fatalf("exit code %d; want 0: %s", code, output.String())
	}
	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
		OK            bool   `json:"ok"`
		Mode          string `json:"mode"`
		Result        struct {
			Mode   string `json:"mode"`
			Counts struct {
				ControlRequired int `json:"controlRequired"`
				Undecided       int `json:"undecided"`
			} `json:"counts"`
		} `json:"result"`
	}
	if err := json.Unmarshal(output.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || envelope.Mode != "evaluate" || envelope.Result.Mode != "evaluate" {
		t.Fatalf("envelope %+v; want a successful evaluate answer", envelope)
	}
	if envelope.Result.Counts.ControlRequired != 7 || envelope.Result.Counts.Undecided != 1 {
		t.Fatalf("counts %+v; want 7 control-required and 1 undecided", envelope.Result.Counts)
	}
}

// A packet the command cannot read is a failure, not an answer: the envelope is
// emitted with ok:false and the exit code is 2.
func TestCommandRefusesAnUnreadablePacketWithTheFailureEnvelope(t *testing.T) {
	var output bytes.Buffer
	code := run([]string{"-mode", "lifecycle", "-input", filepath.Join("testdata", "missing.json")}, &output, &bytes.Buffer{})
	if code != 2 {
		t.Fatalf("exit code %d; want 2: %s", code, output.String())
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(output.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "PACKET_UNREADABLE" {
		t.Fatalf("envelope %+v; want an unreadable-packet failure", envelope)
	}
}

// A mode that needs the model refuses to run without a Workspace: it does not
// fall back to a built-in answer.
func TestCommandRequiresAWorkspaceForTheModelModes(t *testing.T) {
	var output bytes.Buffer
	code := run([]string{"-mode", "evaluate", "-input", filepath.Join("..", "..", "testdata", "packet.json")}, &output, &bytes.Buffer{})
	if code != 2 {
		t.Fatalf("exit code %d; want 2: %s", code, output.String())
	}
	if !bytes.Contains(output.Bytes(), []byte("WORKSPACE_MISSING")) {
		t.Fatalf("output %s; want WORKSPACE_MISSING", output.String())
	}
}

// The workspace path accepted by the command is a directory: a file is a
// readable error, not a crash.
func TestCommandRefusesAWorkspaceThatIsNotThere(t *testing.T) {
	var output bytes.Buffer
	code := run([]string{
		"-workspace", filepath.Join("testdata", "not-a-workspace"),
		"-mode", "evaluate",
		"-input", filepath.Join("..", "..", "testdata", "packet.json"),
	}, &output, &bytes.Buffer{})
	if code != 2 {
		t.Fatalf("exit code %d; want 2: %s", code, output.String())
	}
	if !bytes.Contains(output.Bytes(), []byte("REGULATION_MODEL_LOAD_FAILED")) &&
		!bytes.Contains(output.Bytes(), []byte("REGULATION_MODEL_CONTRACT_MISSING")) {
		t.Fatalf("output %s; want a model load refusal", output.String())
	}
}
