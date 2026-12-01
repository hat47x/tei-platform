package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runReaIntakeProcess runs the real CLI so the refusal is observed at the
// argv/exit boundary, not only inside the helper.
func runReaIntakeProcess(t *testing.T, argv []string) (int, []byte) {
	t.Helper()
	binary := sharedCLIBinary(t)
	command := append([]string{"three-element", "rea-intake"}, argv...)
	cmd := exec.Command(binary, command...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run %v: %v", command, err)
		}
		code = exit.ExitCode()
	}
	if stderr.Len() > 0 {
		t.Fatalf("%v wrote stderr: %s", command, stderr.String())
	}
	return code, stdout.Bytes()
}

func reaIntakeEnvelope(t *testing.T, body []byte) (bool, string, string) {
	t.Helper()
	var report struct {
		OK    bool `json:"ok"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &report); err != nil {
		t.Fatalf("not one envelope: %v (%s)", err, body)
	}
	code, message := "", ""
	if report.Error != nil {
		code, message = report.Error.Code, report.Error.Message
	}
	return report.OK, code, message
}

func evidenceDigest(t *testing.T, path string) string {
	t.Helper()
	got, err := digestOfFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return got
}

// `-output` is a path to write. Pointing it at the evidence this command read
// used to truncate that file and still answer ok:true, destroying the one input
// that cannot be regenerated. The writer now refuses, and the evidence bytes
// must survive unchanged.
func TestReaIntakeRefusesToOverwriteTheEvidenceItRead(t *testing.T) {
	dir := t.TempDir()
	evidence := filepath.Join(dir, "evidence.json")
	if err := os.WriteFile(evidence, reaIntakeFixture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	before := evidenceDigest(t, evidence)

	code, out := runReaIntakeProcess(t, []string{
		"-evidence", evidence,
		"-model", filepath.Join("..", "..", "testdata", "three-element", "order-system", "model.json"),
		"-output", evidence,
	})
	if code == 0 {
		t.Fatalf("output naming the evidence succeeded: %s", out)
	}
	ok, failureCode, message := reaIntakeEnvelope(t, out)
	if ok || failureCode != "OUTPUT_WRITE_FAILED" {
		t.Fatalf("ok=%v code=%s want a refusal: %s", ok, failureCode, out)
	}
	if after := evidenceDigest(t, evidence); after != before {
		t.Fatalf("the evidence was overwritten: %s -> %s", before, after)
	}
	// The refusal must say why: naming the evidence as an input is what keeps
	// this distinct from the generic "a file is already there" refusal. A
	// message that only says the path exists cannot tell the caller they are
	// about to destroy their own input.
	if !strings.Contains(message, "is the evidence this command read") {
		t.Fatalf("the refusal does not name the evidence as this command's input: %s", message)
	}
	if strings.Contains(message, "already exists") {
		t.Fatalf("the refusal reads as a generic destination-exists error rather than an input clash: %s", message)
	}
}

// The same file reached through a different spelling is still the same file:
// cleaning and absolutising must happen before the comparison.
func TestReaIntakeRefusesASpelledDifferentlyEvidencePath(t *testing.T) {
	dir := t.TempDir()
	evidence := filepath.Join(dir, "evidence.json")
	if err := os.WriteFile(evidence, reaIntakeFixture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	before := evidenceDigest(t, evidence)

	cmd := exec.Command(sharedCLIBinary(t), "three-element", "rea-intake",
		"-evidence", "evidence.json", "-output", "./evidence.json",
		"-model", filepath.Join("..", "..", "testdata", "three-element", "order-system", "model.json"))
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run: %v", err)
		}
		code = exit.ExitCode()
	}
	if code == 0 {
		t.Fatalf("a differently spelled evidence path was overwritten: %s", stdout.String())
	}
	if after := evidenceDigest(t, evidence); after != before {
		t.Fatalf("the evidence was overwritten: %s -> %s", before, after)
	}
}

// An existing file that is NOT an input must not be clobbered either: the
// review packet is a derived record, and refusing keeps a previous run's
// packet readable.
func TestReaIntakeRefusesAnExistingOutputThatIsNotAnInput(t *testing.T) {
	dir := t.TempDir()
	evidence := filepath.Join(dir, "evidence.json")
	if err := os.WriteFile(evidence, reaIntakeFixture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "packet.json")
	if err := os.WriteFile(existing, []byte("previous run\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, out := runReaIntakeProcess(t, []string{
		"-evidence", evidence,
		"-model", filepath.Join("..", "..", "testdata", "three-element", "order-system", "model.json"),
		"-output", existing,
	})
	if code == 0 {
		t.Fatalf("an existing packet was overwritten: %s", out)
	}
	ok, failureCode, message := reaIntakeEnvelope(t, out)
	if ok || failureCode != "OUTPUT_WRITE_FAILED" {
		t.Fatalf("ok=%v code=%s want a refusal: %s", ok, failureCode, out)
	}
	if !strings.Contains(message, "already exists") {
		t.Fatalf("the refusal does not say the destination exists: %s", message)
	}
	kept, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("read the preserved packet: %v", err)
	}
	if string(kept) != "previous run\n" {
		t.Fatalf("the previous packet was modified: %q", kept)
	}
}

// A new path still writes, so the fix narrows the writer rather than disabling it.
func TestReaIntakeWritesAReviewPacketToANewPath(t *testing.T) {
	dir := t.TempDir()
	evidence := filepath.Join(dir, "evidence.json")
	if err := os.WriteFile(evidence, reaIntakeFixture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	packet := filepath.Join(dir, "packet.json")

	code, out := runReaIntakeProcess(t, []string{
		"-evidence", evidence,
		"-model", filepath.Join("..", "..", "testdata", "three-element", "order-system", "model.json"),
		"-output", packet,
	})
	if code != 0 {
		t.Fatalf("a new packet path was refused: %s", out)
	}
	written, err := os.ReadFile(packet)
	if err != nil {
		t.Fatalf("read the written packet: %v", err)
	}
	var shape struct {
		SchemaVersion string `json:"schemaVersion"`
	}
	if err := json.Unmarshal(written, &shape); err != nil {
		t.Fatalf("the packet is not one JSON document: %v", err)
	}
	if shape.SchemaVersion == "" {
		t.Fatal("the written packet carries no schemaVersion")
	}
}
