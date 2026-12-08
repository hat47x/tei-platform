package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/codegen/record"
)

func TestWorkspaceOriginBindsSourceWithoutChangingGeneration(t *testing.T) {
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "decimal")
	workspaceDir := filepath.Join(root, "workspace")
	if err := os.CopyFS(workspaceDir, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}

	legacy := runWorkspaceReceipt(t, root, workspaceDir, "legacy")
	before := runWorkspaceReceipt(t, root, workspaceDir, "before", "-workspace-origin")
	if legacy.Schema != ReceiptSchema || legacy.WorkspaceOrigin != nil ||
		before.Schema != receiptWithOriginSchema || before.WorkspaceOrigin == nil ||
		len(before.WorkspaceOrigin.Rules) != 2 {
		t.Fatalf("unexpected format or source pins: legacy=%+v origin=%+v", legacy, before.WorkspaceOrigin)
	}

	sourcePath := filepath.Join(workspaceDir, "semantic", "rules.tei")
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	edited := append(bytes.Clone(raw), '\n')
	if err := os.WriteFile(sourcePath, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	after := runWorkspaceReceipt(t, root, workspaceDir, "after", "-workspace-origin")
	if !maps.Equal(legacy.Files, before.Files) || !maps.Equal(before.Files, after.Files) ||
		legacy.InputDigest != before.InputDigest || before.InputDigest != after.InputDigest {
		t.Fatal("recording origin or changing only whitespace changed the generation")
	}
	if after.WorkspaceOrigin == nil || len(after.WorkspaceOrigin.Rules) != 2 ||
		before.WorkspaceOrigin.SourceRevision == after.WorkspaceOrigin.SourceRevision ||
		before.WorkspaceOrigin.Workspace != after.WorkspaceOrigin.Workspace {
		t.Fatalf("unexpected Workspace observations: before=%+v after=%+v", before.WorkspaceOrigin, after.WorkspaceOrigin)
	}
	const ruleID = "sales.order_line.quantity_positive"
	for i, pin := range before.WorkspaceOrigin.Rules {
		if pin.Subject.ID != ruleID {
			continue
		}
		later := after.WorkspaceOrigin.Rules[i]
		if pin.ArtifactPath != "semantic/rules.tei" || pin.Digest != record.Fingerprint(raw) ||
			later.Subject != pin.Subject || later.Digest != record.Fingerprint(edited) {
			t.Fatalf("unexpected file pins: before=%+v after=%+v", pin, later)
		}
		return
	}
	t.Fatalf("source rule %s not recorded", ruleID)
}

func runWorkspaceReceipt(t *testing.T, root, workspaceDir, label string, options ...string) Receipt {
	t.Helper()
	artifact := filepath.Join(root, label+".json")
	args := append([]string{"-workspace", workspaceDir, "-out", filepath.Join(root, label), "-artifact-out", artifact}, options...)
	var stdout, stderr bytes.Buffer
	if exit := run(args, &stdout, &stderr); exit != 0 {
		t.Fatalf("generation returned %d: %s", exit, stderr.String())
	}
	raw, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	var receipt Receipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Version string `json:"schemaVersion"`
		Digest  string `json:"artifactDigest"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if receipt.Outcome != "generated" || len(receipt.Files) == 0 ||
		report.Digest != record.Fingerprint(raw) || report.Version != receipt.Schema {
		t.Fatalf("unexpected generation or report: %+v, %+v", receipt, report)
	}
	return receipt
}

func TestWorkspaceOriginIncludesNonRuleSourceBytes(t *testing.T) {
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "date")
	workspaceDir := filepath.Join(root, "workspace")
	if err := os.CopyFS(workspaceDir, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	before := runWorkspaceReceipt(t, root, workspaceDir, "before", "-workspace-origin")
	readBackSourceRevision(t, workspaceDir, before)

	const declaration = "semantic/rules.tei"
	file := filepath.Join(workspaceDir, filepath.FromSlash(declaration))
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	edited := append(bytes.Clone(raw), '\n')
	if err := os.WriteFile(file, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	after := runWorkspaceReceipt(t, root, workspaceDir, "after", "-workspace-origin")
	readBackSourceRevision(t, workspaceDir, after)
	if before.InputDigest != after.InputDigest || !maps.Equal(before.Files, after.Files) ||
		!reflect.DeepEqual(before.WorkspaceOrigin.Rules, after.WorkspaceOrigin.Rules) ||
		before.WorkspaceOrigin.Workspace != after.WorkspaceOrigin.Workspace {
		t.Fatal("a whitespace edit outside the rule changed the lowered input, output, rule pins or manifest")
	}
	original, current := before.WorkspaceOrigin.SourceArtifacts[1], after.WorkspaceOrigin.SourceArtifacts[1]
	if original.Path != declaration || current.Path != declaration ||
		original.Fingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) ||
		current.Fingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256(edited)) ||
		before.WorkspaceOrigin.SourceRevision == after.WorkspaceOrigin.SourceRevision {
		t.Fatalf("separate declaration edit did not change the recorded Source: before=%+v after=%+v", original, current)
	}
}

func readBackSourceRevision(t *testing.T, root string, receipt Receipt) {
	t.Helper()
	origin := receipt.WorkspaceOrigin
	paths := []string{"semantic/movement.tei.md", "semantic/rules.tei"}
	if origin == nil || len(origin.SourceArtifacts) != len(paths) {
		t.Fatalf("unexpected inventory: %+v", origin)
	}
	hash := sha256.New()
	for i, path := range paths {
		artifact := origin.SourceArtifacts[i]
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		fingerprint := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
		if artifact.Path != path || artifact.Fingerprint != fingerprint {
			t.Fatalf("inventory member %+v, want %s %s", artifact, path, fingerprint)
		}
		fmt.Fprintf(hash, "%s\x00%s\n", path, fingerprint)
	}
	if revision := fmt.Sprintf("sha256:%x", hash.Sum(nil)); revision != origin.SourceRevision {
		t.Fatalf("read-back Source revision %s, want %s", revision, origin.SourceRevision)
	}
}
