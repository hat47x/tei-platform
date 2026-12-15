package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func TestSourceIndexMarkdownRuleSubjectIsReadOnly(t *testing.T) {
	root := writeRenameWorkspace(t)
	addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"), "languages:\n  - tei.authoring/v1\n")
	const path = "semantic/sales/check.tei.md"
	const id = "sales.order.quantity"
	const doc = "```tei\nnamespace sales\n\nrule sales.order.extra:\n  " + id + " is positive\n```\n"
	writeWorkspaceFile(t, root, path, doc)
	subject := sourceindex.Subject{Kind: "semantic-attribute", ID: id}
	before := map[string]string{}
	for _, path := range []string{"semantic/sales/order.tei", "semantic/sales/validation.tei", path, "tei.workspace.yaml"} {
		before[path] = readRenameFile(t, root, path)
	}
	raw, _, err := buildSourceIndexInspection(root, subject.Kind, subject.ID)
	if err != nil {
		t.Fatal(err)
	}
	trace := raw.(sourceIndexSubjectValue).SubjectSources
	typed, err := operations.TraceSubjectSources(root, subject)
	if err != nil || !reflect.DeepEqual(typed, trace) {
		t.Fatalf("typed trace disagrees with CLI: %+v, %+v, %v", typed, trace, err)
	}
	if len(trace.References) != 3 || len(trace.Artifacts) != 3 {
		t.Fatalf("want the declaration, native use and Markdown use: %+v", trace)
	}
	use := trace.References[1]
	at := strings.Index(doc, id)
	if use.ArtifactPath != path || use.Role != sourceindex.RoleUsage || use.Range.Start.Offset != at || use.Range.End.Offset != at+len(id) {
		t.Fatalf("wrong Markdown usage: %+v", use)
	}

	// The sole uneditable occurrence is the token above, not incidental prose.
	out, code := runRenamePlan(t, root, subject.Kind, id, "amount", false)
	var result struct {
		Result struct{ Plan sourceedit.RenamePlan }
	}
	if code != 0 || json.Unmarshal([]byte(out), &result) != nil {
		t.Fatalf("rename-plan: %d %s", code, out)
	}
	plan := result.Result.Plan
	if plan.Complete || len(plan.Occurrences) != 2 || len(plan.Uncovered) != 1 ||
		plan.Uncovered[0].ArtifactPath != path || plan.Uncovered[0].Start != at || plan.Uncovered[0].End != at+len(id) {
		t.Fatalf("navigation granted edit coverage: %+v", plan)
	}
	out, code = runRenamePlan(t, root, subject.Kind, id, "amount", true)
	if code != 1 || !strings.Contains(out, "RENAME_APPLY_REFUSED") {
		t.Fatalf("rename-plan -apply: %d %s", code, out)
	}
	for file, want := range before {
		if readRenameFile(t, root, file) != want {
			t.Fatalf("changed %s", file)
		}
	}
}

func TestSourceIndexFollowsRewrittenMarkdownRuleSubject(t *testing.T) {
	const id = "sales.order_line.unit_price"
	const path = "semantic/sales/unit-price.tei.md"
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	for _, step := range []struct {
		name string
		line int
	}{
		{"unit-price.tei.md", 9},
		{"rewrite-unit-price.tei.md", 15},
	} {
		body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "edit", step.name))
		if err != nil {
			t.Fatal(err)
		}
		if step.name == "unit-price.tei.md" {
			applyDestinationEdit(t, root, string(body))
		} else {
			const app = "applications/order-entry/application.tei"
			writeWorkspaceFile(t, root, app, strings.Replace(readRenameFile(t, root, app), id+"_positive", id+"_non_negative", 1))
			addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"), "implementations:\n  - operator: sales.non_negative\n    use: tei.number.non-negative\n")
		}
		for _, prefix := range []string{"", "同じ文字 " + id + "\n```text\n  " + id + " is positive\n```\n"} {
			doc := prefix + string(body)
			if prefix != "" {
				doc = strings.ReplaceAll(doc, "\n", "\r\n")
			}
			writeWorkspaceFile(t, root, path, doc)
			raw, _, err := buildSourceIndexInspection(root, "semantic-attribute", id)
			if err != nil {
				t.Fatal(err)
			}
			trace := raw.(sourceIndexSubjectValue)
			if len(trace.References) != 2 || trace.References[0].Role != sourceindex.RoleDefinition ||
				len(trace.Artifacts) != 2 || trace.Artifacts[1].Path != path ||
				trace.Artifacts[1].Fingerprint != sourceindex.Fingerprint([]byte(doc)) {
				t.Fatalf("%s: wrong evidence: %+v", step.name, trace)
			}
			use := trace.References[1]
			r := use.Range
			if use.Role != sourceindex.RoleUsage || use.ArtifactPath != path ||
				r.Start.Line != step.line+strings.Count(prefix, "\n") || r.Start.Column != 3 ||
				r.Validate([]byte(doc)) != nil || doc[r.Start.Offset:r.End.Offset] != id {
				t.Fatalf("%s: wrong subject token: %+v", step.name, use)
			}
		}
	}
}

func TestSourceIndexMarkdownRuleSubjectStaysWithItsLoad(t *testing.T) {
	root := writeRenameWorkspace(t)
	const manifest = "tei.workspace.yaml"
	writeWorkspaceFile(t, root, manifest, readRenameFile(t, root, manifest)+"languages:\n  - tei.rule-authoring/v0\n")
	const path = "semantic/sales/check.tei.md"
	const id = "sales.order.quantity"
	const doc = "```tei\nnamespace sales\n\nrule sales.order.extra:\n  " + id + " is positive\n```\n"
	subject := sourceindex.Subject{Kind: "semantic-attribute", ID: id}
	load := func(doc string) (workspace.Result, sourceindex.Index) {
		t.Helper()
		writeWorkspaceFile(t, root, path, doc)
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		idx, err := workspace.BuildSourceIndexFromLoad(root, loaded)
		if err != nil {
			t.Fatal(err)
		}
		return loaded, idx
	}
	old, before := load(doc)
	_, after := load("説明 " + id + "\n" + doc)
	trace, err := operations.InspectSubjectSourcesFromLoad(old, before, subject)
	if err != nil || len(trace.References) != 3 || trace.References[1].Range.Start.Offset != strings.Index(doc, id) {
		t.Fatalf("old load reread changed bytes: %+v, %v", trace, err)
	}
	if len(before.ReferencesFor(subject)) != 2 {
		t.Fatal("navigation mutated the recorded index")
	}
	_, err = operations.InspectSubjectSourcesFromLoad(old, after, subject)
	var stale *operations.InspectionError
	if !errors.As(err, &stale) || stale.Code != operations.InspectionStaleSnapshot {
		t.Fatalf("mixed revisions: got %v, want STALE_SNAPSHOT", err)
	}

	// A later version removes the Markdown rule and moves the native source.
	// The attribute itself still exists in both versions.
	if err := os.Remove(filepath.Join(root, path)); err != nil {
		t.Fatal(err)
	}
	const native = "semantic/sales/order.tei"
	writeWorkspaceFile(t, root, native, "\n"+readRenameFile(t, root, native))
	without, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	withoutIndex, err := workspace.BuildSourceIndexFromLoad(root, without)
	if err != nil {
		t.Fatal(err)
	}
	clean, err := operations.InspectSubjectSourcesFromLoad(without, withoutIndex, subject)
	if err != nil || len(clean.References) != 2 {
		t.Fatalf("same version without Markdown: %+v, %v", clean, err)
	}
	for _, mixed := range []struct {
		name   string
		loaded workspace.Result
		index  sourceindex.Index
	}{
		{"without rule load, with rule index", without, before},
		{"with rule load, without rule index", old, withoutIndex},
	} {
		t.Run(mixed.name, func(t *testing.T) {
			_, err := operations.InspectSubjectSourcesFromLoad(mixed.loaded, mixed.index, subject)
			var stale *operations.InspectionError
			if !errors.As(err, &stale) || stale.Code != operations.InspectionStaleSnapshot {
				t.Fatalf("mixed revisions: got %v, want STALE_SNAPSHOT", err)
			}
		})
	}
}
