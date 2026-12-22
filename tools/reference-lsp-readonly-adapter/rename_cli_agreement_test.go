package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

// 同じ合成入力に、CLI の適用（tei rename-plan -apply）と LSP の編集候補
// （planToWorkspaceEdit）を当てて比べる。LSP の編集候補は計画の写しであり、CLI が
// 書く前に行う適用前検証（一時コピーへ適用し、読込・検証・参照先の対応を確かめる）を
// 通ったものではない。この試験は、その差が実際にどこに出るかを固定する。
//
// Source は ASCII だけで書く: LSP の位置（行・文字）をバイト列へ戻す補助を単純にする。

var (
	cliOnce sync.Once
	cliPath string
	cliErr  error
)

// buildCLI builds the tei CLI once for this package's tests.
func buildCLI(t *testing.T) string {
	t.Helper()
	cliOnce.Do(func() {
		dir, err := os.MkdirTemp("", "tei-lsp-agree-")
		if err != nil {
			cliErr = err
			return
		}
		cliPath = filepath.Join(dir, "tei")
		if os.PathSeparator == '\\' {
			cliPath += ".exe"
		}
		if out, err := exec.Command("go", "build", "-o", cliPath, "tei/cmd/tei").CombinedOutput(); err != nil {
			cliErr = errors.New(err.Error() + "\n" + string(out))
		}
	})
	if cliErr != nil {
		t.Fatalf("build the CLI: %v", cliErr)
	}
	return cliPath
}

func runCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(buildCLI(t), args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return out.String(), code
}

// agreementWorkspace writes the shared synthetic Workspace. Order.<attr> is the
// subject; Invoice.quantityBilled is an unrelated definition that shares a word
// with it; the rule file names the attribute qualified; the comment is prose.
func agreementWorkspace(t *testing.T, attr string) (root, generated string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "ws")
	generated = filepath.Join(base, "generated")
	files := map[string]string{
		"tei.workspace.yaml":            "workspace: agree\nformatVersion: 1\nsources:\n  - semantic\n",
		"semantic/sales/order.tei":      "namespace sales\n\ndata Order {\n    attribute orderId type std.identifier\n    attribute " + attr + " type std.integer\n}\n",
		"semantic/sales/invoice.tei":    "namespace sales\n\n// how many were billed, not how many were ordered\ndata Invoice {\n    attribute invoiceId type std.identifier\n    attribute quantityBilled type std.integer\n}\n",
		"semantic/sales/validation.tei": "namespace sales\n\nvalidation sales.order." + segmentOf(attr) + "_positive positive {\n    attribute sales.order." + segmentOf(attr) + "\n}\n",
	}
	for rel, body := range files {
		write(t, filepath.Join(root, filepath.FromSlash(rel)), body)
	}
	write(t, filepath.Join(generated, "app", "main.go"), "package main\n")
	return root, generated
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// segmentOf is the identity segment of the fixtures' declared spellings.
func segmentOf(spelling string) string {
	switch spelling {
	case "orderedQty":
		return "ordered_qty"
	}
	return spelling
}

// treeBytes reads every regular file under dirs into one path -> content map.
func treeBytes(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[path] = string(data)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func treeDigest(t *testing.T, dirs ...string) string {
	t.Helper()
	files := treeBytes(t, dirs...)
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		h.Write([]byte(p + "\x00" + files[p] + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// lspEdits asks the adapter for a rename and converts the plan the way the
// editor-side apply does. It returns the per-file edits, the plan's
// completeness and the error of the conversion.
func lspEdits(t *testing.T, root, relFile, needle, newName string) (workspaceEditResult, bool, error) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relFile)))
	if err != nil {
		t.Fatal(err)
	}
	at := strings.Index(string(content), needle)
	if at < 0 {
		t.Fatalf("%q is not in %s", needle, relFile)
	}
	pos := bytePositionAt(content, at)
	s := &server{workspace: root, docs: map[string]*document{}}
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": fileURI(filepath.Join(root, filepath.FromSlash(relFile)))},
		"position":     map[string]any{"line": pos.Line, "character": pos.Character + 1},
		"newName":      newName,
	})
	plan, sources, err := s.computeRenamePlan(params)
	if err != nil {
		t.Fatalf("the adapter could not plan the rename: %v", err)
	}
	edit, convErr := planToWorkspaceEdit(plan, sources, s.renameOccurrenceView)
	return edit, plan.Complete, convErr
}

// applyEdits writes an LSP edit set into a copy of the Workspace and returns the
// copy's root. Positions are ASCII byte columns.
func applyEdits(t *testing.T, root string, edit workspaceEditResult) string {
	t.Helper()
	copyRoot := filepath.Join(t.TempDir(), "ws")
	for path, body := range treeBytes(t, root) {
		rel, _ := filepath.Rel(root, path)
		write(t, filepath.Join(copyRoot, rel), body)
	}
	for _, change := range edit.DocumentChanges {
		var rel string
		for path := range treeBytes(t, root) {
			if fileURI(path) == change.TextDocument.URI {
				rel, _ = filepath.Rel(root, path)
			}
		}
		if rel == "" {
			t.Fatalf("the edit names %s, which is not a file of the Workspace", change.TextDocument.URI)
		}
		target := filepath.Join(copyRoot, rel)
		data, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		offset := func(p lspPosition) int {
			line, at := 0, 0
			for line < p.Line {
				at += bytes.IndexByte(data[at:], '\n') + 1
				line++
			}
			return at + p.Character
		}
		edits := change.Edits
		for i := len(edits) - 1; i >= 0; i-- {
			start, end := offset(edits[i].Range.Start), offset(edits[i].Range.End)
			data = append(append(append([]byte{}, data[:start]...), edits[i].NewText...), data[end:]...)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return copyRoot
}

// 同じ入力を CLI と LSP に当てる。ID が変わる通常の改名では、CLI が書いた木と、LSP の
// 編集候補を当てた木がバイト単位で一致し、宣言・修飾付き参照・無関係な定義が意図どおりである。
// 解決先は、両方の木を再索引して確かめる（バイト一致や置換の有無だけにしない）。
func TestRenameAgreementWhenTheIdentityChanges(t *testing.T) {
	for _, c := range []struct{ newName, segment string }{
		{"orderedQty", "ordered_qty"}, {"OrderedQty", "ordered_qty"}, {"ordered_qty", "ordered_qty"},
		{"qty2", "qty2"}, {"orderQTY", "order_qty"}, {"amount", "amount"},
	} {
		t.Run(c.newName, func(t *testing.T) {
				root, generated := agreementWorkspace(t, "quantity")
				edit, complete, err := lspEdits(t, root, "semantic/sales/order.tei", "quantity", c.newName)
				if err != nil || !complete {
					t.Fatalf("the adapter offers no edit (complete=%v): %v", complete, err)
				}
				viaLSP := applyEdits(t, root, edit)

				out, code := runCLI(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-attribute", "-subject-id", "sales.order.quantity", "-new-name", c.newName, "-apply")
				if code != 0 {
					t.Fatalf("the CLI refused a plan the adapter offers: %s", out)
				}
				viaCLI := treeBytes(t, root)
				for path, want := range treeBytes(t, viaLSP) {
					rel, _ := filepath.Rel(viaLSP, path)
					if got := viaCLI[filepath.Join(root, rel)]; got != want {
						t.Errorf("%s differs between the CLI and the LSP edit:\nCLI:\n%s\nLSP:\n%s", rel, got, want)
					}
				}

				read := func(rel string) string { return viaCLI[filepath.Join(root, filepath.FromSlash(rel))] }
				if !strings.Contains(read("semantic/sales/order.tei"), "    attribute "+c.newName+" type std.integer\n") {
					t.Errorf("the declaration is not written as the new spelling:\n%s", read("semantic/sales/order.tei"))
				}
				rules := read("semantic/sales/validation.tei")
				if !strings.Contains(rules, "    attribute sales.order."+c.segment+"\n") {
					t.Errorf("the usage lost its qualifier or the identity form:\n%s", rules)
				}
				if !strings.Contains(rules, "validation sales.order.quantity_positive positive") {
					t.Errorf("a name that only shares the word was rewritten:\n%s", rules)
				}
				if want := "namespace sales\n\n// how many were billed, not how many were ordered\ndata Invoice {\n    attribute invoiceId type std.identifier\n    attribute quantityBilled type std.integer\n}\n"; read("semantic/sales/invoice.tei") != want {
					t.Errorf("the unrelated definition or its comment changed:\n%s", read("semantic/sales/invoice.tei"))
				}
				if got := treeBytes(t, generated); len(got) != 1 {
					t.Errorf("existing generated files changed: %v", got)
				}
				if out, code := runCLI(t, "validate", "-workspace", root); code != 0 {
					t.Errorf("the CLI result does not validate: %s", out)
				}
				assertResolvesTo(t, root, c.newName, c.segment)
				assertResolvesTo(t, viaLSP, c.newName, c.segment)
		})
	}
}

// assertResolvesTo re-indexes root: the renamed attribute has one declaration
// and one usage, both under its identity, and nothing is left under the old one.
func assertResolvesTo(t *testing.T, root, spelling, segment string) {
	t.Helper()
	index, err := (&server{workspace: root}).buildIndex()
	if err != nil {
		t.Fatalf("index %s: %v", root, err)
	}
	id := "sales.order." + segment
	var got []string
	for _, ref := range index.References {
		if ref.Subject.Kind != "semantic-attribute" {
			continue
		}
		if ref.Subject.ID == "sales.order.quantity" {
			t.Errorf("%s still has a place of the old subject", ref.ArtifactPath)
		}
		if ref.Subject.ID != id {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref.ArtifactPath)))
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, string(ref.Role)+" "+ref.ArtifactPath+" "+string(data[ref.Range.Start.Offset:ref.Range.End.Offset]))
	}
	sort.Strings(got)
	want := []string{
		"definition semantic/sales/order.tei " + spelling,
		"usage semantic/sales/validation.tei " + id,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s resolves to %q, want %q", id, got, want)
	}
}

// 宣言の綴りだけが変わり、SymbolToSegment 後の ID が同じになる改名。
//
// 実測（保留）: LSP の編集候補は宣言を書き換え、使用箇所には同じ綴りを書く編集（実質
// 無変更）を含む。CLI は書かずに拒否する（no_replacement。使用箇所に新しい綴りが無い）。
// 既存の文書（#3788 の 2026-12-01 コメント「改名の意図と生成名変更を分離する」と、
// plan/design/DSL_NEUTRAL_UNICODE_AUTHORING_AND_SAFE_AI_2026-11.md §9.2）は、これを
// 別の変更候補・別の診断として扱うが、適用を許すか拒むかは決めていない。そのため
// ここでは差を固定するだけで、どちらかに寄せない。許すと決めるときは、この試験と ApplyRename の
// 「新旧が同じ出現は書かない」を一緒に直す。
func TestRenameAgreementWhenOnlyTheSpellingChanges(t *testing.T) {
	root, generated := agreementWorkspace(t, "orderedQty")
	edit, complete, err := lspEdits(t, root, "semantic/sales/order.tei", "orderedQty", "OrderedQty")
	if err != nil || !complete {
		t.Fatalf("the adapter offers no edit (complete=%v): %v", complete, err)
	}
	noOps, real := 0, 0
	for _, change := range edit.DocumentChanges {
		for _, e := range change.Edits {
			if strings.HasSuffix(change.TextDocument.URI, "validation.tei") && e.NewText == "sales.order.ordered_qty" {
				noOps++
			}
			if strings.HasSuffix(change.TextDocument.URI, "order.tei") && e.NewText == "OrderedQty" {
				real++
			}
		}
	}
	if noOps != 1 || real != 1 {
		t.Fatalf("the LSP edit set is not (1 declaration edit, 1 no-op usage edit): %+v", edit)
	}

	before := treeDigest(t, root, generated)
	out, code := runCLI(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-attribute", "-subject-id", "sales.order.ordered_qty", "-new-name", "OrderedQty", "-apply")
	if code == 0 || strings.Contains(out, `"applied": true`) || !strings.Contains(out, "no_replacement") {
		t.Fatalf("the CLI no longer refuses a spelling-only rename the way this test records (exit %d): %s", code, out)
	}
	if treeDigest(t, root, generated) != before {
		t.Fatal("a refused rename changed the Source or an existing generated file")
	}
}

// 対照: 使用箇所が無ければ、CLI は綴りだけの変更を適用し、ID は変わらない。
func TestRenameCLIAppliesASpellingOnlyChangeWithoutUsages(t *testing.T) {
	root, _ := agreementWorkspace(t, "orderedQty")
	if err := os.Remove(filepath.Join(root, "semantic", "sales", "validation.tei")); err != nil {
		t.Fatal(err)
	}
	out, code := runCLI(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-attribute", "-subject-id", "sales.order.ordered_qty", "-new-name", "OrderedQty", "-apply")
	if code != 0 {
		t.Fatalf("the CLI refused (exit %d): %s", code, out)
	}
	index, err := (&server{workspace: root}).buildIndex()
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, ref := range index.References {
		if ref.Subject.ID != "sales.order.ordered_qty" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref.ArtifactPath)))
		if err != nil {
			t.Fatal(err)
		}
		if got := string(data[ref.Range.Start.Offset:ref.Range.End.Offset]); got != "OrderedQty" {
			t.Errorf("the declaration is %q", got)
		}
		found++
	}
	if found != 1 {
		t.Errorf("the subject has %d places, want the declaration only", found)
	}
	if out, code := runCLI(t, "validate", "-workspace", root); code != 0 {
		t.Errorf("the result does not validate: %s", out)
	}
}

// LSP の編集候補は、CLI の適用前検証を通ったものではない。data の改名は属性の identity も
// 動かすが、外の規則が属性を旧い identity で書いている。計画は完全なので LSP は編集を出す
// が、それを当てた木は検証に落ちる。CLI は書く前に止め、Source と既存生成物は変わらない。
func TestRenameLSPEditIsNotTheCLIPreApplyVerification(t *testing.T) {
	root, generated := agreementWorkspace(t, "quantity")
	edit, complete, err := lspEdits(t, root, "semantic/sales/order.tei", "Order", "Purchase")
	if err != nil || !complete {
		t.Fatalf("the adapter offers no edit (complete=%v): %v", complete, err)
	}
	if len(edit.DocumentChanges) == 0 {
		t.Fatal("the adapter offered an empty edit")
	}
	if out, code := runCLI(t, "validate", "-workspace", applyEdits(t, root, edit)); code == 0 {
		t.Fatalf("the LSP edit result validates, so this fixture no longer shows the difference: %s", out)
	}

	before := treeDigest(t, root, generated)
	out, code := runCLI(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-data", "-subject-id", "sales.order", "-new-name", "Purchase", "-apply")
	if code == 0 || strings.Contains(out, `"applied": true`) || !strings.Contains(out, "verification_failed") {
		t.Fatalf("the CLI did not stop at its verification (exit %d): %s", code, out)
	}
	if treeDigest(t, root, generated) != before {
		t.Fatal("a refused rename changed the Source or an existing generated file")
	}
}
