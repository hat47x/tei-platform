package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	dsl "tei/reference/tei-dsl-surface"
)

// TestDslCommandExplainVerifyAcceptsFreshBytes is the CLI path of the
// provenance check: a Workspace whose bytes have not changed verifies clean and
// says so in words a reviewer can act on.
func TestDslCommandExplainVerifyAcceptsFreshBytes(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is not present: %v", err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-workspace", root, "-namespace", "sales",
		"-explain", "-verify",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v\n%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "Provenance: every citation matches") {
		t.Fatalf("the CLI does not report a clean provenance:\n%s", out.String())
	}
}

// TestDslCommandExplainVerifyNeedsAWorkspace keeps -verify honest on the CLI:
// a -file packet's positions are the reader's own, so there is no citation to
// verify and the flag is refused rather than silently ignored.
func TestDslCommandExplainVerifyRefusesWorkspaceWithoutCitations(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "semantic"), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		"tei.workspace.yaml": "workspace: empty_review\nformatVersion: 1\nsources:\n  - semantic\n",
		"semantic/demo.tei":  "namespace demo\n",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{"-workspace", root, "-namespace", "demo", "-explain", "-verify"}, &out)
	if code != 2 || err == nil || !strings.Contains(err.Error(), "no indexed citations to verify") {
		t.Fatalf("code=%d err=%v stdout=%q", code, err, out.String())
	}
	if strings.Contains(out.String(), "every citation matches") {
		t.Fatal("verification claimed success without checking any citations")
	}
}

func TestDslCommandExplainVerifyNeedsAWorkspace(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")
	var out bytes.Buffer
	code, err := runDslCommand([]string{
		"-file", filepath.Join(root, "sales.demo.dsl"),
		"-explain", "-verify",
	}, &out)
	if code != 2 {
		t.Fatalf("code=%d want 2\n%s", code, out.String())
	}
	if err == nil || !strings.Contains(err.Error(), "positions come from the Source Index") {
		t.Fatalf("err=%v", err)
	}
}

// TestDslCommandVerifyAWrittenPacketFindsStaleCitations verifies the original
// packet against a later workspace revision, without modifying the packet.
func TestDslCommandVerifyAWrittenPacketFindsStaleCitations(t *testing.T) {
	root := t.TempDir()
	if err := copyWorkspaceForTest(referenceWorkspaceRoot(t), root); err != nil {
		t.Fatal(err)
	}
	bin := sharedCLIBinary(t)
	packet := filepath.Join(t.TempDir(), "packet.json")
	raw, err := exec.Command(bin, "dsl", "-workspace", root, "-namespace", "sales", "-explain", "-json").Output()
	if err != nil {
		t.Fatalf("capture explanation: %v", err)
	}
	if err := os.WriteFile(packet, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	verify := func() *exec.Cmd {
		return exec.Command(bin, "dsl", "-workspace", root, "-namespace", "sales", "-explain", "-verify", "-packet", packet, "-json")
	}
	if out, err := verify().CombinedOutput(); err != nil {
		t.Fatalf("verify original bytes: %v\n%s", err, out)
	}
	const artifact = "semantic/sales/validation.tei"
	path := filepath.Join(root, filepath.FromSlash(artifact))
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Change bytes without changing any declaration or cited identifier range.
	if err := os.WriteFile(path, append(source, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := verify().Output()
	if status, ok := err.(*exec.ExitError); !ok || status.ExitCode() != 1 {
		t.Fatalf("wanted stale verification exit 1: %v\n%s", err, out)
	}
	var findings []dsl.ProvenanceFinding
	if err := json.Unmarshal(out, &findings); err != nil {
		t.Fatalf("decode findings: %v\n%s", err, out)
	}
	found := false
	for _, finding := range findings {
		if finding.Code != "STALE_FINGERPRINT" || finding.ArtifactPath != artifact {
			t.Errorf("unexpected finding: %+v", finding)
		}
		if finding.SubjectKind == "semantic-validation" && finding.SubjectID == "sales.order_line.quantity_positive" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing finding for the quantity rule: %+v", findings)
	}
}

func TestDslCommandVerifyAWrittenPacketRefusesAbsoluteCitation(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is not present: %v", err)
	}
	// Write the packet from the reference Workspace.
	packetPath := filepath.Join(t.TempDir(), "packet.json")
	var writeOut bytes.Buffer
	code, err := runDslCommand([]string{
		"-workspace", root, "-namespace", "sales",
		"-explain", "-json",
	}, &writeOut)
	if err != nil || code != 0 {
		t.Fatalf("write packet: code=%d err=%v\n%s", code, err, writeOut.String())
	}
	if err := os.WriteFile(packetPath, writeOut.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	// The packet is verified against the Workspace it was written from, so it
	// verifies clean.
	var clean bytes.Buffer
	code, err = runDslCommand([]string{
		"-workspace", root, "-explain", "-verify", "-packet", packetPath,
	}, &clean)
	if err != nil || code != 0 {
		t.Fatalf("verify clean packet: code=%d err=%v\n%s", code, err, clean.String())
	}
	if !strings.Contains(clean.String(), "every citation matches") {
		t.Fatalf("clean verification does not say so:\n%s", clean.String())
	}
	// A packet whose citations name a path outside the Workspace is a finding,
	// not a licence to follow it. Rewriting the artifact path to an absolute one
	// is the honest way to build that state.
	stale := t.TempDir()
	stalePath := filepath.Join(stale, "packet.json")
	staleText := strings.ReplaceAll(writeOut.String(), `"semantic/sales/validation.tei"`, `"`+filepath.ToSlash(mustAbs(t, root, "tei.workspace.yaml"))+`"`)
	if err := os.WriteFile(stalePath, []byte(staleText), 0o600); err != nil {
		t.Fatal(err)
	}
	var staleOut bytes.Buffer
	code, err = runDslCommand([]string{
		"-workspace", root, "-explain", "-verify", "-packet", stalePath, "-json",
	}, &staleOut)
	if code != 1 {
		t.Fatalf("verify stale packet: code=%d want 1\n%s", code, staleOut.String())
	}
	var findings []dsl.ProvenanceFinding
	if err := json.Unmarshal(staleOut.Bytes(), &findings); err != nil {
		t.Fatalf("decode findings: %v\n%s", err, staleOut.String())
	}
	if len(findings) == 0 {
		t.Fatal("a packet citing a host path produced no finding")
	}
	for _, finding := range findings {
		if finding.Code != "UNREADABLE_ARTIFACT" {
			t.Fatalf("finding code=%q want UNREADABLE_ARTIFACT", finding.Code)
		}
		if !strings.Contains(finding.Message, "not workspace-relative") {
			t.Fatalf("finding message=%q", finding.Message)
		}
	}
}

// TestDslCommandVerifyAPacketNeedsAWorkspace keeps -packet honest: it is a
// packet whose citations are checked, and without a Workspace there are no
// bytes to check them against.
func TestDslCommandVerifyAPacketNeedsAWorkspace(t *testing.T) {
	packet := filepath.Join(t.TempDir(), "packet.json")
	if err := os.WriteFile(packet, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runDslCommand([]string{"-explain", "-verify", "-packet", packet}, &out)
	if code != 2 {
		t.Fatalf("code=%d want 2\n%s", code, out.String())
	}
	// The CLI refuses before it reaches the packet: a packet is verified
	// against a Workspace, so a command that names neither is refused for that
	// reason rather than for the packet.
	if err == nil || !strings.Contains(err.Error(), "-workspace") {
		t.Fatalf("err=%v", err)
	}
}

func TestDslCommandVerifyRefusesSavedPacketWithoutIndexedCitations(t *testing.T) {
	root := referenceWorkspaceRoot(t)
	for _, tc := range []struct{ name, packet string }{
		{"empty object", `{}`},
		{"reader positions", `{"citations":"reader","rules":[{"line":5,"col":1}]}`},
		{"index label without found references", `{"citations":"source-index","rules":[{"citation":{"found":false}}],"declarations":[{"citation":{"found":false}}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "packet.json")
			if err := os.WriteFile(path, []byte(tc.packet), 0o600); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			code, err := runDslCommand([]string{"-workspace", root, "-explain", "-verify", "-packet", path, "-json"}, &out)
			if code != 2 || err == nil || !strings.Contains(err.Error(), "no indexed citations to verify") || out.Len() != 0 {
				t.Fatalf("expected input refusal without a success packet: code=%d err=%v stdout=%q", code, err, out.String())
			}
		})
	}
}

func mustAbs(t *testing.T, parts ...string) string {
	t.Helper()
	absolute, err := filepath.Abs(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return absolute
}

// copyWorkspaceForTest copies a Workspace tree so a test can change the bytes
// the CLI reads without touching the reference copy.
func copyWorkspaceForTest(source, destination string) error {
	return filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}
