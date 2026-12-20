package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// 完全な改名計画を適用したとき、qualified ID の使用箇所が壊れない（回帰）。
//
// 旧い欠陥: 計画は宣言と使用箇所の全てへ「新しい名前だけ」を書いたため、
// `attribute sales.order.quantity` が `attribute orderedQty` になり Source が
// 壊れた。使用箇所は修飾子を保ち、最後の segment だけを新名の identity 形
// （orderedQty → ordered_qty）にする。ここでは camelCase だけでなく、他の綴りでも
// 同じ契約が成り立つことを対照にする。

const (
	rarOrder = "namespace sales\n\ndata Order {\n    attribute orderId type std.identifier\n    attribute quantity type std.integer\n}\n"
	// 語を共有するが別の項目（sales.invoice.quantity_billed）。改名の対象ではない。
	rarInvoice = "namespace sales\n\ndata Invoice {\n    attribute invoiceId type std.identifier\n    attribute quantityBilled type std.integer\n}\n"
	rarRules   = "namespace sales\n\nvalidation sales.order.quantity_positive positive {\n    attribute sales.order.quantity\n}\n\nvalidation sales.invoice.quantity_billed_positive positive {\n    attribute sales.invoice.quantity_billed\n}\n"
)

func rarWorkspace(t *testing.T, extra map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "ws")
	ciWrite(t, root, "tei.workspace.yaml", "workspace: rar\nformatVersion: 1\nsources:\n  - semantic\n")
	ciWrite(t, root, "semantic/sales/order.tei", rarOrder)
	ciWrite(t, root, "semantic/sales/invoice.tei", rarInvoice)
	ciWrite(t, root, "semantic/sales/validation.tei", rarRules)
	for rel, content := range extra {
		ciWrite(t, root, rel, content)
	}
	return root
}

type rarRefs map[string]int // "kind id role" -> places

func rarIndex(t *testing.T, root string) (sourceindex.Index, rarRefs) {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	refs := rarRefs{}
	for _, r := range index.References {
		refs[r.Subject.Kind+" "+r.Subject.ID+" "+string(r.Role)]++
	}
	return index, refs
}

// 使用箇所が指す先を、書かれた綴りではなく Source Index の主体で確かめる。
func TestRenameApplyKeepsQualifiedUsageForEverySpelling(t *testing.T) {
	cases := []struct{ newName, segment string }{
		{"orderedQty", "ordered_qty"},  // camelCase
		{"OrderedQty", "ordered_qty"},  // PascalCase
		{"ordered_qty", "ordered_qty"}, // snake_case
		{"qty2", "qty2"},               // 数字を含む
		{"orderQTY", "order_qty"},      // 連続大文字
		{"amount", "amount"},           // 単語1つ
	}
	for _, c := range cases {
		t.Run(c.newName, func(t *testing.T) {
			root := rarWorkspace(t, nil)
			_, before := rarIndex(t, root)
			r := ciTei(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-attribute", "-subject-id", "sales.order.quantity", "-new-name", c.newName, "-apply")
			if r.code != 0 {
				t.Fatalf("apply refused: %s", r.out)
			}
			read := func(rel string) string {
				b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			// 宣言は作者の綴り、使用箇所は修飾子つきの identity 形。
			if got, want := read("semantic/sales/order.tei"), strings.Replace(rarOrder, "attribute quantity ", "attribute "+c.newName+" ", 1); got != want {
				t.Fatalf("declaration file:\n%s\nwant:\n%s", got, want)
			}
			wantRules := strings.Replace(rarRules, "attribute sales.order.quantity\n", "attribute sales.order."+c.segment+"\n", 1)
			if got := read("semantic/sales/validation.tei"); got != wantRules {
				t.Fatalf("usage file:\n%s\nwant:\n%s", got, wantRules)
			}
			// 語を共有する別項目と、規則名 quantity_positive は動かない。
			if read("semantic/sales/invoice.tei") != rarInvoice {
				t.Fatal("the other record's attribute was touched")
			}
			if v := ciValidate(t, root); v.code != 0 {
				t.Fatalf("the renamed Source does not validate: %s", v.out)
			}
			// 明示参照の綴りを、索引が返した範囲のバイトで直接読む: 使用は新しい
			// 修飾名どおりで、その主体の宣言はちょうど1つ（改名した宣言）。
			idx, _ := rarIndex(t, root)
			newID := "sales.order." + c.segment
			decls, uses := 0, 0
			for _, r := range idx.References {
				if r.Subject.Kind != "semantic-attribute" || r.Subject.ID != newID {
					continue
				}
				b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.ArtifactPath)))
				text := string(b[r.Range.Start.Offset:r.Range.End.Offset])
				if r.Role == sourceindex.RoleDefinition {
					decls++
					if text != c.newName || r.ArtifactPath != "semantic/sales/order.tei" {
						t.Fatalf("declaration is %q in %s", text, r.ArtifactPath)
					}
					continue
				}
				uses++
				if text != newID || r.ArtifactPath != "semantic/sales/validation.tei" {
					t.Fatalf("usage is %q in %s, want %q in the rule file", text, r.ArtifactPath, newID)
				}
			}
			if decls != 1 || uses != 1 {
				t.Fatalf("%s has %d declaration(s) and %d usage(s)", newID, decls, uses)
			}
			// 明示参照が意図した定義を指す: 旧主体は消え、新主体が定義1・使用1を持つ。
			_, after := rarIndex(t, root)
			newKey := "semantic-attribute sales.order." + c.segment
			if after["semantic-attribute sales.order.quantity definition"] != 0 || after["semantic-attribute sales.order.quantity usage"] != 0 {
				t.Fatalf("the old subject still has places: %v", after)
			}
			if after[newKey+" definition"] != 1 || after[newKey+" usage"] != before["semantic-attribute sales.order.quantity usage"] {
				t.Fatalf("the new subject does not hold the declaration and its usage: %v", after)
			}
			for k, n := range before {
				if strings.HasPrefix(k, "semantic-attribute sales.order.quantity ") {
					continue
				}
				if after[k] != n {
					t.Fatalf("an unrelated subject changed: %s %d -> %d", k, n, after[k])
				}
			}
		})
	}
}

// 適用しない場合は、元のSourceと既存の生成物（Workspace の外）がバイト単位で不変。
func TestRenameApplyRefusalsLeaveSourceAndGeneratedFilesUnchanged(t *testing.T) {
	derived := map[string]string{"semantic/sales/extra.tei": "namespace sales\n\ndata Extra {\n    attribute extraId type std.identifier\n}\n"}
	cases := []struct {
		name    string
		extra   map[string]string
		patch   func(t *testing.T, root string)
		to      string
		subject string // "kind id"。空なら sales.order.quantity
	}{
		{name: "empty new name", to: " "},
		{name: "leading digit", to: "1qty"},
		{name: "qualified new name", to: "sales.order.amount"},
		{name: "contains space", to: "a b"},
		{name: "written-name collision", to: "orderId"},
		{name: "identity collision with another spelling", to: "orderedQty", extra: derived, patch: func(t *testing.T, root string) {
			ciPatch(t, root, "semantic/sales/extra.tei", "attribute extraId type std.identifier", "attribute extraId type std.identifier\n    attribute ordered_qty type std.integer")
			ciPatch(t, root, "semantic/sales/order.tei", "attribute quantity type std.integer", "attribute quantity type std.integer\n    attribute ordered_qty type std.integer")
		}},
		// 改名前から検証に落ちる Workspace は、改名が悪化させないことを示せないので適用しない。
		{name: "the Workspace already fails validation", to: "orderedQty", patch: func(t *testing.T, root string) {
			ciPatch(t, root, "semantic/sales/validation.tei", "validation sales.invoice.quantity_billed_positive positive {\n    attribute sales.invoice.quantity_billed", "validation sales.invoice.quantity_billed_positive positive {\n    attribute sales.invoice.missing_attr")
		}},
		// 宣言が修飾名の主体は、修飾子を保った新名だけを受ける。
		{name: "qualified subject given a bare new name", to: "x2", subject: "semantic-validation sales.order.quantity_positive"},
		{name: "qualified subject given a deeper path", to: "sales.order.deep.qty_positive", subject: "semantic-validation sales.order.quantity_positive"},
		// 計画は完全でも、適用結果が検証で落ちる: data を改名すると、外から属性を指す
		// 規則（sales.order.quantity）は追随しないので、書く前の検証が止める。
		{name: "verification stops a complete plan whose result fails validation", to: "Purchase", subject: "semantic-data sales.order"},
		// 別の定義が同じ綴り quantity で宣言されている: 現行は索引外の出現として不完全扱いにし、
		// 適用しない（どちらの定義か分類して進めるのは別件）。
		{name: "another definition is written with the same spelling", to: "orderedQty", extra: map[string]string{
			"semantic/sales/shipment.tei": "namespace sales\n\ndata Shipment {\n    attribute shipmentId type std.identifier\n    attribute quantity type std.integer\n}\n"}},
		// 説明文が修飾名を引いている: 索引外の出現があるので plan は不完全。
		{name: "prose quotes the qualified name", to: "orderedQty", patch: func(t *testing.T, root string) {
			ciPatch(t, root, "semantic/sales/order.tei", "data Order {", "// sales.order.quantity is counted in units.\ndata Order {")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := rarWorkspace(t, c.extra)
			if c.patch != nil {
				c.patch(t, root)
			}
			// 既存の生成物は Workspace の中（root のハッシュにも入る）と外の両方に置く。
			ciWrite(t, root, "generated/app/main.go", "package main\n")
			generated := filepath.Join(filepath.Dir(root), "generated")
			ciWrite(t, generated, "app/main.go", "package main\n")
			srcBefore, genBefore := ciTreeHash(t, root), ciTreeHash(t, generated)
			kind, id := "semantic-attribute", "sales.order.quantity"
			if c.subject != "" {
				kind, id, _ = strings.Cut(c.subject, " ")
			}
			r := ciTei(t, "rename-plan", "-workspace", root, "-subject-kind", kind, "-subject-id", id, "-new-name", c.to, "-apply")
			if r.code == 0 || strings.Contains(r.out, `"applied": true`) || strings.Contains(r.out, `"applied":true`) {
				t.Fatalf("a candidate that must not apply was applied (exit %d): %s", r.code, r.out)
			}
			if ciTreeHash(t, root) != srcBefore {
				t.Fatalf("the Source changed after a refusal: %s", r.out)
			}
			if ciTreeHash(t, generated) != genBefore {
				t.Fatal("the existing generated files changed after a refusal")
			}
		})
	}
}

// 計画が通っても、適用結果が検証で落ちるなら書かない（元Sourceは不変）。
// 使用箇所へ旧欠陥と同じ「新名だけ」を入れた計画を、適用前検証に通す。
func TestRenameApplyVerificationRefusesABrokenPlanBeforeWriting(t *testing.T) {
	root := rarWorkspace(t, nil)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := readRenameSources(root, index)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := sourceedit.PlanRename(sourceedit.RenamePlanInput{Sources: sources, Index: index},
		sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"}, "orderedQty")
	if err != nil || !plan.Complete {
		t.Fatalf("plan: %v complete=%v", err, plan.Complete)
	}
	// 健全な計画は検証を通る。
	if _, err := verifyRenameOnCopy(root, plan, loaded, index); err != nil {
		t.Fatalf("a correct plan failed verification: %v", err)
	}
	// 旧欠陥: 使用箇所が新名だけ。ApplyRename単体では書けてしまう形を、検証が止める。
	for i := range plan.Occurrences {
		if plan.Occurrences[i].Role != sourceindex.RoleDefinition {
			plan.Occurrences[i].Replacement = "orderedQty"
		}
	}
	srcBefore := ciTreeHash(t, root)
	if _, err := verifyRenameOnCopy(root, plan, loaded, index); err == nil || !strings.Contains(err.Error(), "verification_failed") {
		t.Fatalf("a plan that breaks the Source passed verification: %v", err)
	}
	if ciTreeHash(t, root) != srcBefore {
		t.Fatal("verification wrote into the Workspace")
	}
	// 検証に使う ApplyRename 自体も、置換のない計画は書かない。
	plan.Occurrences[0].Replacement = ""
	if err := sourceedit.ApplyRename(plan, root); err == nil {
		t.Fatal("a plan without replacements was applied")
	}
	if ciTreeHash(t, root) != srcBefore {
		t.Fatal("a refused apply wrote into the Workspace")
	}
}

// data の改名は、そこに書かれた属性の identity も動かす。外から属性を指す箇所が無ければ
// 適用でき、旧主体の子（属性）が消えて新しい子が同数現れる。
func TestRenameApplyOfDataMovesItsAttributesTogether(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	ciWrite(t, root, "tei.workspace.yaml", "workspace: rar\nformatVersion: 1\nsources:\n  - semantic\n")
	ciWrite(t, root, "semantic/sales/order.tei", rarOrder)
	_, before := rarIndex(t, root)
	r := ciTei(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-data", "-subject-id", "sales.order", "-new-name", "Purchase", "-apply")
	if r.code != 0 {
		t.Fatalf("apply refused: %s", r.out)
	}
	if v := ciValidate(t, root); v.code != 0 {
		t.Fatalf("the renamed Source does not validate: %s", v.out)
	}
	_, after := rarIndex(t, root)
	for k, n := range before {
		moved := strings.Replace(k, "sales.order", "sales.purchase", 1)
		if after[moved] != n {
			t.Fatalf("%s had %d place(s); %s has %d", k, n, moved, after[moved])
		}
	}
}

// 宣言が修飾名の主体（validation）は、修飾子を保った新名で適用でき、使用箇所を持たない。
func TestRenameApplyOfAQualifiedDeclarationKeepsTheNamespace(t *testing.T) {
	root := rarWorkspace(t, nil)
	r := ciTei(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-validation", "-subject-id", "sales.order.quantity_positive", "-new-name", "sales.order.qty_positive", "-apply")
	if r.code != 0 {
		t.Fatalf("apply refused: %s", r.out)
	}
	b, _ := os.ReadFile(filepath.Join(root, "semantic", "sales", "validation.tei"))
	if want := strings.Replace(rarRules, "validation sales.order.quantity_positive ", "validation sales.order.qty_positive ", 1); string(b) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", b, want)
	}
	if v := ciValidate(t, root); v.code != 0 {
		t.Fatalf("does not validate: %s", v.out)
	}
}

// Workspace 内の symlink/junction 等は、検証コピーの邪魔をしない（Source が通常ファイル
// なら適用でき、Source 自体が通常ファイルでなければ読込で失敗して拒否される）。
func TestRenameApplyIgnoresNonRegularFilesOutsideTheSource(t *testing.T) {
	root := rarWorkspace(t, nil)
	if err := os.Symlink(filepath.Join(root, "semantic"), filepath.Join(root, "alias")); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}
	r := ciTei(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-attribute", "-subject-id", "sales.order.quantity", "-new-name", "orderedQty", "-apply")
	if r.code != 0 {
		t.Fatalf("a link outside the Source blocked the rename: %s", r.out)
	}
}
