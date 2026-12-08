package main

import (
	"bytes"
	"os/exec"
	"testing"
)

// These tests run the built binary. They exist because the unit tests call
// adoptionPlanJSON directly, which cannot see the dispatch table: a command can
// be correct in isolation and still be unreachable, and `tei adoption-plan`
// really was unreachable from the real binary while every unit test passed. The
// isResultEnvelopeCommand router was intercepting it and answering
// `unsupported command adoption-plan`.

// TestAdoptionPlanReachesItsHandlerFromTheRealBinary is the regression guard.
// It asserts the command is dispatched, not merely implemented.
func TestAdoptionPlanReachesItsHandlerFromTheRealBinary(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)

	command := exec.Command(binary, "adoption-plan", "-workspace", root, "-observed", observed)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if err != nil {
		t.Fatalf("adoption-plan failed from the real binary: %v\nstdout=%s\nstderr=%s",
			err, stdout.String(), stderr.String())
	}
	body := stdout.String()
	if !bytes.Contains(stdout.Bytes(), []byte(`"schemaVersion": "tei.cli.adoption-plan/v0"`)) {
		t.Fatalf("stdout is not the adoption-plan envelope:\n%s", body)
	}
	// The router's refusal is what the bug looked like. Pin its absence so a
	// future router change that swallows the command fails here.
	if bytes.Contains(stdout.Bytes(), []byte("unsupported command")) {
		t.Fatalf("adoption-plan was answered by the generic router:\n%s", body)
	}
	if bytes.Contains(stdout.Bytes(), []byte(`"ok": false`)) {
		t.Fatalf("adoption-plan refused a valid call:\n%s\nstderr=%s", body, stderr.String())
	}
}

// TestAdoptionPlanRejectsArgumentsFromTheRealBinary keeps the argument path
// exercised through dispatch too: a missing flag must come back as the
// envelope's INVALID_ARGUMENT, not as stderr text from a shared guard.
func TestAdoptionPlanRejectsArgumentsFromTheRealBinary(t *testing.T) {
	binary := buildCLIForLifecycle(t)

	command := exec.Command(binary, "adoption-plan", "-workspace", "only-workspace")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if err == nil {
		t.Fatalf("adoption-plan accepted a call with no -observed:\n%s", stdout.String())
	}
	exit, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("unexpected error type: %v", err)
	}
	if exit.ExitCode() != 2 {
		t.Fatalf("exit code=%d, want 2\nstdout=%s\nstderr=%s", exit.ExitCode(), stdout.String(), stderr.String())
	}
	if stderr.Len() > 0 {
		t.Fatalf("argument failure wrote stderr, so it did not use the envelope: %q", stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte(`"code": "INVALID_ARGUMENT"`)) {
		t.Fatalf("argument failure is not INVALID_ARGUMENT:\n%s", stdout.String())
	}
}

// TestAdoptionPlanAspectIsAdvertisedAndAcceptedFromTheRealBinary pins that the
// aspects are reachable through dispatch, one call each.
func TestAdoptionPlanAspectIsAdvertisedAndAcceptedFromTheRealBinary(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)

	for _, aspect := range []string{"tables", "relations", "stages", "external-evidence", "model-candidate"} {
		args := []string{"adoption-plan",
			"-workspace", root, "-observed", observed, "-aspect", aspect}
		if aspect == "external-evidence" {
			// The attachment aspect reads one more file. It is added here so the
			// real FlagSet is exercised with it: a flag that only the unit test
			// passes would leave the command unreachable from the binary.
			args = append(args, "-candidate-set", writeCandidateSet(t, legacyAnalyzerCandidateSet()))
		}
		command := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		if err := command.Run(); err != nil {
			t.Fatalf("aspect %s failed: %v\nstdout=%s\nstderr=%s",
				aspect, err, stdout.String(), stderr.String())
		}
		if !bytes.Contains(stdout.Bytes(), []byte(`"mode": "`+aspect+`"`)) {
			t.Fatalf("aspect %s did not report its mode:\n%s", aspect, stdout.String())
		}
	}
}
