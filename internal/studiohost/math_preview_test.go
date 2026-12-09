package studiohost

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func TestSavedMathPreviewUsesAllowedRootAndFreshRead(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "workspace", "testdata", "tei-md-rule"))); err != nil {
		t.Fatal(err)
	}
	const path = "semantic/sales/order-line-rules.tei.md"
	filename := filepath.Join(root, filepath.FromSlash(path))
	old, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	authored := append([]byte("\ufeff見積🧪\r\n\\(x^2\\)\r\n\r\n"), old...)
	if err := os.WriteFile(filename, authored, 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	request := workspace.ExplicitMathPreviewUTF16Request{
		Path:                    path,
		EditorSourceFingerprint: sourceindex.Fingerprint(authored),
		StartUTF16:              7,
		EndUTF16:                14,
	}
	got := h.ReadSavedMathPreview("workspace-1", request)
	if !got.OK || got.Value == nil || got.Failure != nil || got.WorkspaceID != "workspace-1" {
		t.Fatalf("saved preview refused: %+v", got.Failure)
	}
	if got.Value.TeX != "x^2" || got.Value.SourceRange.Start.Offset != 15 ||
		got.Value.SourceRange.End.Offset != 22 || got.Value.Path != path {
		t.Fatalf("wrong source selection: %+v", got.Value)
	}
	assertRefused := func(result MathPreviewResponse, code string) {
		t.Helper()
		if result.OK || result.WorkspaceID != "" || result.Value != nil || result.Failure == nil ||
			result.Failure.Code != code || result.Failure.EffectUnknown {
			t.Fatalf("expected %s without a preview or write effect: %+v", code, result)
		}
	}
	assertRefused(h.ReadSavedMathPreview("workspace-2", request), "WORKSPACE_NOT_ALLOWED")
	outside := request
	outside.Path = "../outside.tei.md"
	assertRefused(h.ReadSavedMathPreview("workspace-1", outside), "MATH_PREVIEW_UNAVAILABLE")
	readBack, err := os.ReadFile(filename)
	if err != nil || !bytes.Equal(readBack, authored) {
		t.Fatalf("preview changed saved source: %v", err)
	}
	changed := append(bytes.Clone(authored), []byte("\n説明追加。\n")...)
	if err := os.WriteFile(filename, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	assertRefused(h.ReadSavedMathPreview("workspace-1", request), "MATH_PREVIEW_UNAVAILABLE")
	request.EditorSourceFingerprint = sourceindex.Fingerprint(changed)
	updated := h.ReadSavedMathPreview("workspace-1", request)
	if !updated.OK || updated.Value == nil || updated.Value.TeX != got.Value.TeX ||
		updated.Value.Occurrence == got.Value.Occurrence {
		t.Fatalf("fresh source was not independently read: %+v", updated)
	}

	// Identical local bytes do not authorize a bypass of a selected service.
	calls := 0
	selected, err := NewReadOnlyWithFactory([]string{root}, func(string) (RootServices, error) {
		calls++
		return RootServices{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	assertRefused(selected.ReadSavedMathPreview("workspace-1", request), "MATH_PREVIEW_UNSUPPORTED")
	if calls != 0 {
		t.Fatal("a selected service was invoked without a math preview contract")
	}
}

func TestSavedMathPreviewRejectsReplacedRoot(t *testing.T) {
	root, replacement := rootReplacementPair(t)
	h, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	replaceWorkspaceRoot(t, root, replacement)
	got := h.ReadSavedMathPreview("workspace-1", workspace.ExplicitMathPreviewUTF16Request{})
	if got.OK || got.Value != nil || got.Failure == nil ||
		got.Failure.Code != "WORKSPACE_ROOT_CHANGED" {
		t.Fatalf("replaced root was not refused: %+v", got)
	}
}

// A document fingerprint and occurrence identify content, not the Workspace
// the host read it from. Two allowed roots can contain identical bytes.
func TestSavedMathPreviewKeepsWorkspaceScopeSeparateFromOccurrence(t *testing.T) {
	const path = "semantic/sales/order-line-rules.tei.md"
	roots := []string{t.TempDir(), t.TempDir()}
	var authored []byte
	for _, root := range roots {
		if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "workspace", "testdata", "tei-md-rule"))); err != nil {
			t.Fatal(err)
		}
		filename := filepath.Join(root, filepath.FromSlash(path))
		old, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		authored = append([]byte("\\(x^2\\)\n\n"), old...)
		if err := os.WriteFile(filename, authored, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	host, err := NewReadOnly(roots)
	if err != nil {
		t.Fatal(err)
	}
	request := workspace.ExplicitMathPreviewUTF16Request{
		Path:                    path,
		EditorSourceFingerprint: sourceindex.Fingerprint(authored),
		StartUTF16:              0,
		EndUTF16:                7,
	}
	a := host.ReadSavedMathPreview("workspace-1", request)
	b := host.ReadSavedMathPreview("workspace-2", request)
	if !a.OK || !b.OK || a.Value == nil || b.Value == nil {
		t.Fatalf("both allowed roots must support the selection: %+v / %+v", a, b)
	}
	if a.Value.Occurrence != b.Value.Occurrence ||
		a.Value.SourceFingerprint != b.Value.SourceFingerprint ||
		a.WorkspaceID != "workspace-1" || b.WorkspaceID != "workspace-2" {
		t.Fatalf("content identity must not replace workspace scope: %+v / %+v", a, b)
	}
	denied := host.ReadSavedMathPreview("workspace-3", request)
	if denied.OK || denied.Value != nil || denied.WorkspaceID != "" ||
		denied.Failure == nil || denied.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
		t.Fatalf("matching bytes cannot qualify an unallowed root: %+v", denied)
	}
}
