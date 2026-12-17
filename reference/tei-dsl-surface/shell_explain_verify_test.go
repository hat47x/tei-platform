package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// loadReferenceWorkspace loads the reference Workspace the Shell would load,
// skipping the test when it is not present in this environment. The root is
// returned beside it so a verify test can read the artifacts it cites.
func loadReferenceWorkspace(t *testing.T) (*Workspace, string) {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is not present: %v", err)
	}
	ws, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Skipf("the reference Workspace is not loadable here: %v", err)
	}
	if ws.SourceIndex == nil {
		t.Skip("the reference Workspace carries no Source Index")
	}
	return ws, root
}

// TestShellExplainVerifyAcceptsFreshBytes is the happy path: a packet read from
// a Workspace whose bytes have not changed verifies clean.
func TestShellExplainVerifyAcceptsFreshBytes(t *testing.T) {
	ws, root := loadReferenceWorkspace(t)
	shell := &Shell{Workspace: ws, Out: &bytes.Buffer{}, Root: root}
	exit, err := shell.Execute(":explain -verify")
	if err != nil || exit != ShellOK {
		t.Fatalf("exit=%v err=%v", exit, err)
	}
	if !strings.Contains(shell.Out.(*bytes.Buffer).String(), "Provenance: every citation matches") {
		t.Fatalf("the packet does not report a clean provenance:\n%s", shell.Out.(*bytes.Buffer).String())
	}
}

// TestShellExplainVerifyReportsAStaleArtifact is the guard: once an artifact the
// packet cites changes, the verification reports it and refuses, rather than
// leaving a reviewer to trust a packet that no longer describes the file.
func TestShellExplainVerifyReportsAStaleArtifact(t *testing.T) {
	// Work on a copy so the reference Workspace's bytes are not changed.
	// The loaded view is only used for its index, so it is loaded from the copy.
	_, root := loadReferenceWorkspace(t)
	copied := t.TempDir()
	if err := copyDir(root, copied); err != nil {
		t.Fatal(err)
	}
	copyWorkspace, err := LoadWorkspace(copied, "sales")
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(copied, "semantic", "sales", "validation.tei")
	current, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	changed := string(current) + "\n// an edit the packet did not see\n"
	if err := os.WriteFile(target, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	shell := &Shell{Workspace: copyWorkspace, Out: &bytes.Buffer{}, Root: copied}
	exit, err := shell.Execute(":explain -verify")
	if exit != ShellError {
		t.Fatalf("exit=%v want ShellError", exit)
	}
	if err == nil || !strings.Contains(err.Error(), "no longer match the bytes") {
		t.Fatalf("err=%v", err)
	}
	packet := shell.Out.(*bytes.Buffer).String()
	if !strings.Contains(packet, "## Provenance findings") || !strings.Contains(packet, "STALE_FINGERPRINT") {
		t.Fatalf("the packet does not report the finding:\n%s", packet)
	}
}

// TestShellExplainVerifyNeedsAnIndexedPacket keeps -verify honest: a reader
// path has no index citation, so verification is refused rather than run
// against positions that were never cited.
func TestShellExplainVerifyNeedsAnIndexedPacket(t *testing.T) {
	source := "namespace demo\n\ndata D\n  attribute a std.decimal\n"
	shell := &Shell{Workspace: explainTestWorkspace(t, source), Out: &bytes.Buffer{}}
	exit, err := shell.Execute(":explain -verify")
	if exit != ShellError {
		t.Fatalf("exit=%v want ShellError", exit)
	}
	if err == nil || !strings.Contains(err.Error(), "positions come from the Source Index") {
		t.Fatalf("err=%v", err)
	}
}

func TestShellExplainVerifyRefusesAnEmptyIndex(t *testing.T) {
	ws := explainTestWorkspace(t, "namespace demo\n")
	ws.SourceIndex = &sourceindex.Index{}
	var out bytes.Buffer
	shell := &Shell{Workspace: ws, Out: &out, Root: t.TempDir()}
	exit, err := shell.Execute(":explain -verify")
	if exit != ShellError || err == nil || !strings.Contains(err.Error(), "no indexed citations to verify") {
		t.Fatalf("exit=%v err=%v", exit, err)
	}
	if strings.Contains(out.String(), "every citation matches") {
		t.Fatal("verification claimed success without checking any citations")
	}
}

// TestShellExplainVerifyNeedsARoot keeps a wrong-root read from being guessed:
// with no root on the Shell and none on the Workspace, verification refuses
// instead of scanning the working directory and reporting every citation stale.
func TestShellExplainVerifyNeedsARoot(t *testing.T) {
	ws, _ := loadReferenceWorkspace(t)
	// The Workspace records its own root, so the fallback under test is the
	// empty one: a Workspace neither loaded from a directory nor paired with a
	// Shell root. Clearing it is the only way to reach this branch.
	ws.Root = ""
	shell := &Shell{Workspace: ws, Out: &bytes.Buffer{}}
	exit, err := shell.Execute(":explain -verify")
	if exit != ShellError {
		t.Fatalf("exit=%v want ShellError", exit)
	}
	if err == nil || !strings.Contains(err.Error(), "Workspace directory") {
		t.Fatalf("err=%v", err)
	}
}

// TestShellExplainVerifyRefusesAPathEscapingTheRoot covers the traversal guard:
// a citation naming a path outside the Workspace is refused, not followed. The
// Workspace's own files are readable, so a refusal is only due to the escaping
// path — an unreadable artifact would also be reported, so the assertion names
// both: the escaping path's own citation is refused, not read from the host.
func TestShellExplainVerifyRefusesAPathEscapingTheRoot(t *testing.T) {
	ws, root := loadReferenceWorkspace(t)
	// An artifact whose recorded path escapes the root, replacing the artifact
	// the packet's rule is cited from: VerifyProvenance walks the packet's
	// citations, so the escaping path must be a citation the packet actually
	// shows. Rewriting the artifact's path is the honest way in: the packet
	// then names the escaping path, and the reader must refuse it.
	escaping := escapingArtifact(t)
	for i := range ws.SourceIndex.Artifacts {
		if ws.SourceIndex.Artifacts[i].Path == "semantic/sales/validation.tei" {
			ws.SourceIndex.Artifacts[i] = escaping
		}
	}
	for i := range ws.SourceIndex.References {
		if ws.SourceIndex.References[i].ArtifactPath == "semantic/sales/validation.tei" {
			ws.SourceIndex.References[i].ArtifactPath = escaping.Path
		}
	}
	shell := &Shell{Workspace: ws, Out: &bytes.Buffer{}, Root: root}
	exit, err := shell.Execute(":explain -verify")
	if exit != ShellError {
		t.Fatalf("exit=%v want ShellError", exit)
	}
	packet := shell.Out.(*bytes.Buffer).String()
	if !strings.Contains(packet, "is not workspace-relative") {
		t.Fatalf("the escaping path was not refused:\n%s", packet)
	}
	// The refusal is attributed to the subjects whose citations named it, so a
	// reviewer can tell which declarations moved rather than seeing a bare
	// "unreadable" for the whole packet.
	if !strings.Contains(packet, "`semantic-validation:sales.order_line.quantity_positive`") {
		t.Fatalf("the escaping citation is not attributed to a subject:\n%s", packet)
	}
	if err == nil {
		t.Fatal("a packet with a refused artifact path reported success")
	}
}

// explainTestWorkspace lowers one source so a Shell has something to explain
// on a reader path.
func explainTestWorkspace(t *testing.T, source string) *Workspace {
	t.Helper()
	forms, err := Read([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	expanded, _, diags := ExpandWithProvenance(forms)
	if len(diags) > 0 {
		t.Fatal(diags[0].Error())
	}
	ws, err := Lower(expanded)
	if err != nil {
		t.Fatal(err)
	}
	ws.AuthoredForms = forms
	return ws
}

// escapingArtifact is an artifact whose recorded path escapes the workspace
// root: exactly the shape a citation must never be able to make a reader
// follow. The path is absolute, which the verify reader refuses.
func escapingArtifact(t *testing.T) sourceindex.Artifact {
	t.Helper()
	absolute, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace", "tei.workspace.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return sourceindex.Artifact{Path: absolute, Fingerprint: "sha256:stale"}
}

// copyDir copies a directory tree so a test can change the bytes it reads
// without touching the reference Workspace.
func copyDir(source, destination string) error {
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
