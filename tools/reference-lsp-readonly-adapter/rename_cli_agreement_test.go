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
// （planToWorkspaceEdit）を当てて比べる。どちらも書いてよいかは同じ適用前検証
// （sourceedit.VerifyRename: 一時コピーへ適用し、読込・検証・参照先の対応を確かめる）で決め、
// LSP はその結果を applicable で答える。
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

// 宣言の綴りだけが変わり、SymbolToSegment 後の ID が同じになる改名は、使用箇所があると
// 両方の経路が同じ理由（no_replacement）で書かない。適用を許すかは既存の文書では決まって
// いない（別課題）。許すと決めるときは、この試験と ApplyRename の「新旧が同じ出現は書かない」を
// 一緒に直す。
func TestRenameAgreementWhenOnlyTheSpellingChanges(t *testing.T) {
	root, generated := agreementWorkspace(t, "orderedQty")
	assertBothRefuse(t, root, generated, "semantic-attribute", "sales.order.ordered_qty", "orderedQty", "OrderedQty", "no_replacement")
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

// assertBothRefuse asks both entries for a rename whose plan is complete but
// whose result is not safe: neither offers it for writing, both say why, and
// nothing on disk changes.
func assertBothRefuse(t *testing.T, root, generated, kind, id, needle, newName, reason string) {
	t.Helper()
	before := treeDigest(t, root, generated)
	result, err := renameAt(t, &server{workspace: root, docs: map[string]*document{}}, "semantic/sales/order.tei", needle, newName)
	if err != nil {
		t.Fatalf("the adapter could not plan the rename: %v", err)
	}
	if !result.Complete || result.Applicable || !strings.Contains(result.Refusal, reason) {
		t.Fatalf("complete=%v applicable=%v refusal=%q, want a complete plan refused for %s", result.Complete, result.Applicable, result.Refusal, reason)
	}
	out, code := runCLI(t, "rename-plan", "-workspace", root, "-subject-kind", kind, "-subject-id", id, "-new-name", newName, "-apply")
	if code == 0 || strings.Contains(out, `"applied": true`) || !strings.Contains(out, reason) {
		t.Fatalf("the CLI did not refuse for %s (exit %d): %s", reason, code, out)
	}
	if treeDigest(t, root, generated) != before {
		t.Fatal("a refused rename changed the Source or an existing generated file")
	}
}

// renameAt sends textDocument/rename for the first needle in relFile.
func renameAt(t *testing.T, s *server, relFile, needle, newName string) (renamePlanResult, error) {
	t.Helper()
	path := filepath.Join(s.workspace, filepath.FromSlash(relFile))
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pos := bytePositionAt(content, strings.Index(string(content), needle))
	answer, err := s.rename(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": fileURI(path)},
		"position":     map[string]any{"line": pos.Line, "character": pos.Character + 1},
		"newName":      newName,
	}))
	result, _ := answer.(renamePlanResult)
	return result, err
}

// 計画は完全でも結果が安全でない3件。以前は CLI だけが拒否し、LSP の計画は書けた。
func TestRenameUnsafeResultsAreRefusedByBothEntries(t *testing.T) {
	patch := func(t *testing.T, root, rel, old, new string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), old) {
			t.Fatalf("%s does not hold %q: %v", rel, old, err)
		}
		write(t, path, strings.Replace(string(data), old, new, 1))
	}
	t.Run("the identity is declared twice", func(t *testing.T) {
		root, generated := agreementWorkspace(t, "quantity")
		patch(t, root, "semantic/sales/order.tei", "    attribute quantity type std.integer\n", "    attribute quantity type std.integer\n    attribute Quantity type std.integer\n")
		assertBothRefuse(t, root, generated, "semantic-attribute", "sales.order.quantity", "quantity", "orderedQty", "DUPLICATE_SEMANTIC_ELEMENT")
	})
	t.Run("the Workspace already fails validation", func(t *testing.T) {
		root, generated := agreementWorkspace(t, "quantity")
		write(t, filepath.Join(root, "semantic", "sales", "broken.tei"), "namespace sales\n\nvalidation sales.order.missing_positive positive {\n    attribute sales.order.missing\n}\n")
		assertBothRefuse(t, root, generated, "semantic-attribute", "sales.order.quantity", "quantity", "orderedQty", "before the rename fails validation")
	})
	t.Run("a rule outside keeps the old identity of a renamed data", func(t *testing.T) {
		root, generated := agreementWorkspace(t, "quantity")
		assertBothRefuse(t, root, generated, "semantic-data", "sales.order", "Order", "Purchase", "renamed Source fails validation")
	})
}

// エディタの本文が保存済みと違う間、または BOM で桁が確定しない間は、計画を返さない。
// 同じ位置が別の識別子を指し得るためで、結果が検証を通ることは選んだ定義の保証にならない。
func TestRenameRefusesWhileTheEditorAndTheSavedSourceDisagree(t *testing.T) {
	const order, rules = "semantic/sales/order.tei", "semantic/sales/validation.tei"
	open := func(t *testing.T, s *server, rel string, edit func(string) string) {
		path := filepath.Join(s.workspace, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s.didOpen(mustJSON(t, map[string]any{"textDocument": map[string]any{"uri": fileURI(path), "languageId": "tei", "version": 2, "text": edit(string(data))}}))
	}
	keep := func(text string) string { return text }
	bom := func(t *testing.T, root, rel string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		write(t, path, "\xef\xbb\xbf"+string(data))
	}
	for _, c := range []struct {
		name, reason string
		arrange      func(t *testing.T, s *server)
	}{
		{"open and saved", "", func(t *testing.T, s *server) { open(t, s, order, keep); open(t, s, rules, keep) }},
		{"an unrelated open file with a byte order mark and mixed line ends", "", func(t *testing.T, s *server) {
			const invoice = "semantic/sales/invoice.tei"
			path := filepath.Join(s.workspace, filepath.FromSlash(invoice))
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			write(t, path, "\xef\xbb\xbf"+strings.Replace(string(text), "\n", "\r\n", 1))
			open(t, s, invoice, func(string) string { return string(text) })
		}},
		{"another identifier at the same place", "differs from the saved file", func(t *testing.T, s *server) {
			open(t, s, order, func(text string) string { return strings.Replace(text, "quantity", "altitude", 1) })
		}},
		{"an unsaved usage in another file", "differs from the saved file", func(t *testing.T, s *server) {
			open(t, s, order, keep)
			open(t, s, rules, func(text string) string { return text + "\n// draft\n" })
		}},
		{"a byte order mark in the file renamed from", "byte order mark", func(t *testing.T, s *server) { bom(t, s.workspace, order) }},
		{"a byte order mark in a file with a usage", "byte order mark", func(t *testing.T, s *server) { bom(t, s.workspace, rules) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _ := agreementWorkspace(t, "quantity")
			s := &server{workspace: root, docs: map[string]*document{}}
			c.arrange(t, s)
			before := treeDigest(t, root)
			result, err := renameAt(t, s, order, "quantity", "orderedQty")
			if c.reason == "" {
				if err != nil || !result.Applicable {
					t.Fatalf("a saved, valid rename is refused: %v %q", err, result.Refusal)
				}
			} else if err == nil || !strings.Contains(err.Error(), c.reason) {
				t.Fatalf("want a refusal for %q, got %+v, %v", c.reason, result, err)
			}
			if treeDigest(t, root) != before {
				t.Fatal("planning wrote into the Workspace")
			}
		})
	}
}

// 改名できない位置への答えは null の result である。result も error も無い応答は、実物の
// VS Code のクライアントが拒否する。
func TestRenameWhereNothingIsNamedAnswersAnExplicitNull(t *testing.T) {
	root, _ := agreementWorkspace(t, "quantity")
	s := &server{workspace: root, docs: map[string]*document{}}
	s.handle(rpcRequest{JSONRPC: "2.0", ID: []byte("0"), Method: "initialize", Params: []byte("{}")})
	for _, method := range []string{"textDocument/prepareRename", "textDocument/rename"} {
		response, _ := s.handle(rpcRequest{JSONRPC: "2.0", ID: []byte("1"), Method: method, Params: mustJSON(t, map[string]any{
			"textDocument": map[string]any{"uri": fileURI(filepath.Join(root, "semantic", "sales", "order.tei"))},
			"position":     map[string]any{"line": 1, "character": 0},
			"newName":      "other",
		})})
		if raw := string(mustJSON(t, response)); !strings.Contains(raw, `"result":null`) {
			t.Errorf("%s answers %s", method, raw)
		}
	}
}
