package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 移植したモデルの「変更影響」を、既存CLIだけでどこまで説明できるかの縦断試験。
// 合成Workspaceは examples/shop-catalog の写しに、表示名・同名の別項目・説明文を
// 足したもの。3操作（表示名／定義名／キー構成）を同じ項目に当て、期待と実測を
// 固定する。ここで固定するのは「現行CLIが今こう答える」であり、望ましい答えでは
// ない箇所（Observed...）は名前で区別してある。実装を直したらその試験が落ちる。
// 経緯と読み方: research/tei-change-impact-probe-2026-12/README.md

type ciRun struct {
	out  string
	code int
}

// ciTei runs the CLI as a process and keeps stdout and stderr together,
// because validate writes its findings to stderr and the findings are the answer.
func ciTei(t *testing.T, args ...string) ciRun {
	t.Helper()
	cmd := exec.Command(sharedCLIBinary(t), args...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run %q: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return ciRun{out: buf.String(), code: code}
}

func ciJSON(t *testing.T, r ciRun) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(r.out), &v); err != nil {
		t.Fatalf("not JSON (exit %d): %v\n%.400s", r.code, err, r.out)
	}
	return v
}

// ciPath walks a decoded JSON value by keys.
func ciPath(t *testing.T, v any, keys ...string) any {
	t.Helper()
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("no object at %q", k)
		}
		v = m[k]
	}
	return v
}

func ciCopyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// ciPatch replaces old with new exactly once; a fixture that drifted from the
// example fails loudly instead of testing something else.
func ciPatch(t *testing.T, root, rel, old, new string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), old); n != 1 {
		t.Fatalf("%s: %q occurs %d times, want 1", rel, old, n)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ciWrite(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ciTreeHash digests every file under root, so "the Source did not change" is a
// comparison and not an impression.
func ciTreeHash(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	var paths []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	sort.Strings(paths)
	for _, p := range paths {
		data, _ := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		h.Write([]byte(filepath.ToSlash(rel) + "\x00"))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ciBase builds the synthetic Workspace: shop-catalog plus display names, a
// different record (Quote) that shares the words name/price and points at
// Product, and prose that quotes the subject's qualified name.
func ciBase(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "base")
	ciCopyTree(t, filepath.Join("..", "..", "examples", "shop-catalog"), root)
	p := "semantic/shop/product.tei"
	ciPatch(t, root, p, "attribute productId type shop.product_id", `attribute productId type shop.product_id display "商品ID"`)
	ciPatch(t, root, p, "attribute code type std.code", `attribute code type std.code display "商品コード"`)
	ciPatch(t, root, p, "attribute name type std.text", `attribute name type std.text display "商品名"`)
	ciPatch(t, root, p, "attribute price type std.money", `attribute price type std.money display "価格"`)
	ciWrite(t, root, "semantic/shop/quote.tei", `namespace shop

// Quote is a price offered to one customer before an order exists. It is a
// different record from Product: it shares the words name and price with it
// and nothing else. A rename of shop.product.price must not move these.
data Quote {
    candidate-key QuoteKey {
        field shop.quote.quote_id
    }
    attribute quoteId type std.identifier
    attribute name type std.text
    attribute price type std.money
    relation product to shop.product one
}
`)
	return root
}

func ciCopy(t *testing.T, base string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "variant")
	ciCopyTree(t, base, dst)
	return dst
}

func ciValidate(t *testing.T, ws string) ciRun {
	t.Helper()
	return ciTei(t, "validate", "-workspace", ws)
}

func ciSchema(t *testing.T, ws string) string {
	t.Helper()
	r := ciTei(t, "desired-schema", "-workspace", ws, "-database", "shop_core", "-provider", "postgres")
	if r.code != 0 {
		t.Fatalf("desired-schema: %s", r.out)
	}
	return r.out
}

// ciGenPlan publishes the base generation once, then asks what a variant would
// change against it. -plan writes nothing, which the caller checks by hash.
type ciGen struct{ published string }

func ciPublish(t *testing.T, ws string) ciGen {
	t.Helper()
	out := filepath.Join(t.TempDir(), "gen")
	if r := ciTei(t, "target", "-workspace", ws, "-out", out, "-module", "example.com/shop"); r.code != 0 {
		t.Fatalf("target: %s", r.out)
	}
	return ciGen{published: out}
}

func (g ciGen) plan(t *testing.T, ws string) (diff map[string][]string, inputDigest string) {
	t.Helper()
	before := ciTreeHash(t, g.published)
	r := ciTei(t, "target", "-workspace", ws, "-out", g.published, "-module", "example.com/shop", "-plan")
	if r.code != 0 {
		t.Fatalf("target -plan: %s", r.out)
	}
	if ciTreeHash(t, g.published) != before {
		t.Fatal("target -plan changed the published generation")
	}
	res := ciPath(t, ciJSON(t, r), "result").(map[string]any)
	diff = map[string][]string{}
	for k, v := range res["diff"].(map[string]any) {
		for _, x := range v.([]any) {
			diff[k] = append(diff[k], x.(string))
		}
	}
	return diff, res["inputRecordDigest"].(string)
}

// ciEdges lists the typed edges the graph holds for one subject.
func ciEdges(t *testing.T, ws, kind, id string) []string {
	t.Helper()
	r := ciTei(t, "trace", "-workspace", ws, "-scope", "semantic", "-subject-kind", kind, "-subject-id", id, "-mode", "full")
	if r.code != 0 {
		t.Fatalf("trace %s: %s", id, r.out)
	}
	rows := ciPath(t, ciJSON(t, r), "result", "trace", "rows").([]any)
	var out []string
	for _, x := range rows {
		e := ciPath(t, x, "edge").(map[string]any)
		from := ciPath(t, e, "from", "subject", "id")
		to := ciPath(t, e, "to", "subject", "id")
		out = append(out, from.(string)+" -"+e["relation"].(string)+"-> "+to.(string))
	}
	sort.Strings(out)
	return out
}

func ciInspect(t *testing.T, ws, kind, id string) map[string]any {
	t.Helper()
	r := ciTei(t, "inspect", "-workspace", ws, "-subject-kind", kind, "-subject-id", id)
	return ciPath(t, ciJSON(t, r), "result", "canonical").(map[string]any)
}

// 対照1: 表示名だけの変更。
func TestChangeImpactDisplayNameOnly(t *testing.T) {
	base := ciBase(t)
	gen := ciPublish(t, base)
	variant := ciCopy(t, base)
	ciPatch(t, variant, "semantic/shop/product.tei", `display "商品名"`, `display "品名"`)

	beforeHash := ciTreeHash(t, variant)
	if got := ciValidate(t, variant); got.code != 0 {
		t.Fatalf("validate: %s", got.out)
	}

	// 期待: 表示上の差分は出る。
	if a, b := ciInspect(t, base, "semantic-attribute", "shop.product.name")["display"], ciInspect(t, variant, "semantic-attribute", "shop.product.name")["display"]; a == b || b != "品名" {
		t.Fatalf("the display change is not visible: %v -> %v", a, b)
	}
	// 期待: 業務キー・型付き参照先・物理スキーマは不変。
	if ciSchema(t, base) != ciSchema(t, variant) {
		t.Fatal("a display-only change moved the physical schema")
	}
	for _, s := range []struct{ kind, id string }{{"semantic-attribute", "shop.product.name"}, {"semantic-data", "shop.product"}} {
		if a, b := strings.Join(ciEdges(t, base, s.kind, s.id), "\n"), strings.Join(ciEdges(t, variant, s.kind, s.id), "\n"); a != b {
			t.Fatalf("typed edges of %s moved:\n%s\n--\n%s", s.id, a, b)
		}
	}
	for _, id := range []string{"shop.product.product_key"} {
		a, b := ciInspect(t, base, "semantic-candidate-key", id), ciInspect(t, variant, "semantic-candidate-key", id)
		if strings.Join(ciStrings(a["attributes"]), ",") != strings.Join(ciStrings(b["attributes"]), ",") {
			t.Fatalf("business key moved: %v -> %v", a, b)
		}
	}
	// 期待: 再生成は不要。実測: 公開済み生成との差は 0 件（全件 kept）。
	diff, digest := gen.plan(t, variant)
	if len(diff["added"])+len(diff["removed"])+len(diff["changed"]) != 0 {
		t.Fatalf("display-only change would regenerate: %v", diff)
	}
	// 実測: 入力記録の digest は動く（Source全体の版を含むため）。digest だけで
	// 「再生成要」と読むと過大判定になる。diff を見ること。
	_, baseDigest := gen.plan(t, base)
	if digest == baseDigest {
		t.Fatal("input record digest did not move; the over-report this report describes is gone")
	}
	if len(diff["kept"]) != 7 {
		t.Fatalf("kept = %v, want the 7 generated files", diff["kept"])
	}
	if ciTreeHash(t, variant) != beforeHash {
		t.Fatal("a read-only command changed the Source")
	}
}

func ciStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// 対照2: 参照される定義名の変更。
func TestChangeImpactRenameDefinition(t *testing.T) {
	base := ciBase(t)
	gen := ciPublish(t, base)
	before := ciTreeHash(t, base)

	plan := ciTei(t, "rename-plan", "-workspace", base, "-subject-kind", "semantic-attribute", "-subject-id", "shop.product.price", "-new-name", "listPrice")
	p := ciPath(t, ciJSON(t, plan), "result", "plan").(map[string]any)
	if ciTreeHash(t, base) != before {
		t.Fatal("rename-plan without -apply changed the Source")
	}
	occ := p["occurrences"].([]any)
	unc := p["uncovered"].([]any)

	// 実測: 索引が持つのは宣言1件だけ。明示参照（永続化・問い合わせ・規則）は
	// 索引外なので plan は complete=false になる。
	if len(occ) != 1 || p["complete"] != false || len(unc) != 15 {
		t.Fatalf("plan shape changed: occurrences=%d complete=%v uncovered=%d", len(occ), p["complete"], len(unc))
	}
	// 実測(未達): uncovered は種別を持たない。同じ配列に、追随すべき明示参照
	// （qualified ID）、SQL列名・表見出し、説明文、別項目 Quote.price が混ざる。
	spots := map[string]bool{}
	for _, u := range unc {
		m := u.(map[string]any)
		spots[m["artifactPath"].(string)+"|"+m["text"].(string)] = true
		if _, has := m["kind"]; has {
			t.Fatal("uncovered now carries a classification; update this test and the report")
		}
	}
	for _, want := range []string{
		"databases/shop-core/persistence/product.tei|shop.product.price", // 追随すべき明示参照
		"semantic/shop/catalog-rules.tei.md|shop.product.price",          // 追随すべき明示参照
		"applications/shop_catalog/queries/catalog.sql|price",            // 追随できない（物理列名）
		"semantic/shop/quote.tei|price",                                  // 別項目。誤って候補に入る
	} {
		if !spots[want] {
			t.Fatalf("uncovered does not list %s", want)
		}
	}

	// 期待: 不完全な plan は適用できない。原本は無変更。
	ap := ciTei(t, "rename-plan", "-workspace", base, "-subject-kind", "semantic-attribute", "-subject-id", "shop.product.price", "-new-name", "listPrice", "-apply")
	if ap.code == 0 || !strings.Contains(ap.out, "incomplete_plan") || ciTreeHash(t, base) != before {
		t.Fatalf("incomplete plan was not refused cleanly (exit %d): %s", ap.code, ap.out)
	}

	// 宣言だけ直すと、追随漏れを validate が検出する（型付き参照の取りこぼしは検出できる）。
	declOnly := ciCopy(t, base)
	ciPatch(t, declOnly, "semantic/shop/product.tei", "attribute price type", "attribute listPrice type")
	if r := ciValidate(t, declOnly); r.code == 0 || !strings.Contains(r.out, `has no item "price"`) {
		t.Fatalf("a dangling reference was not detected: %s", r.out)
	}

	// 人が「追随する明示参照だけ」を直した候補（原本は上で不変。ここは写し）。
	follow := ciCopy(t, base)
	ciPatch(t, follow, "semantic/shop/product.tei", "attribute price type", "attribute listPrice type")
	for _, rel := range []string{"databases/shop-core/persistence/product.tei", "applications/shop_catalog/queries/catalog.tei", "applications/shop_catalog/queries/product_detail.tei", "semantic/shop/catalog-rules.tei.md"} {
		data, _ := os.ReadFile(filepath.Join(follow, filepath.FromSlash(rel)))
		re := regexp.MustCompile(`shop\.product\.price\b`)
		fixed := re.ReplaceAllString(string(data), "shop.product.list_price")
		if err := os.WriteFile(filepath.Join(follow, filepath.FromSlash(rel)), []byte(fixed), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ciPatch(t, follow, "semantic/shop/catalog-rules.tei.md", "| price | stock |", "| listPrice | stock |") // 表見出しも型付き参照
	if r := ciValidate(t, follow); r.code != 0 {
		t.Fatalf("followed candidate does not validate: %s", r.out)
	}
	// 追随できない箇所（SQL列名・物理列）は意図して残してあり、物理スキーマは不変。
	if ciSchema(t, base) != ciSchema(t, follow) {
		t.Fatal("renaming the logical name moved the physical schema")
	}
	// 紛らわしい別項目は動かない。
	if q := ciInspect(t, follow, "semantic-attribute", "shop.quote.price"); q["symbol"] != "price" {
		t.Fatalf("Quote.price moved: %v", q)
	}
	// 生成物は規則ファイルが入れ替わる（再生成が要る）。
	diff, _ := gen.plan(t, follow)
	if len(diff["added"]) != 1 || len(diff["removed"]) != 1 || len(diff["changed"]) != 1 {
		t.Fatalf("generation diff = %v", diff)
	}
	// 実測(未達): 型付きグラフは問い合わせの結果列 → 属性の辺を持たない。
	edges := ciEdges(t, base, "semantic-attribute", "shop.product.price")
	if !strings.Contains(strings.Join(edges, "\n"), "shop.product.price_non_negative -attribute-> shop.product.price") {
		t.Fatalf("the rule edge is missing: %v", edges)
	}
	for _, e := range edges {
		if strings.Contains(e, "shop_catalog.") {
			t.Fatalf("query edges now exist (%s); update the report", e)
		}
	}
}

// 実測(欠陥): 完全な plan でも、-apply は qualified ID の使用箇所へ「新しい名前だけ」
// を書く。Source は壊れ、rename-plan 自体は検査しない（validate が初めて検出する）。
// 修正したらこの試験は落ちる。そのとき期待を「usage は qualified ID の新綴り」へ反転する。
func TestChangeImpactObservedDefectApplyWritesBareNameIntoUsage(t *testing.T) {
	root := t.TempDir()
	ciWrite(t, root, "tei.workspace.yaml", "workspace: mini\nformatVersion: 1\nsources:\n  - semantic\n")
	ciWrite(t, root, "semantic/sales/order.tei", "namespace sales\n\ndata Order {\n    attribute orderId type std.identifier\n    attribute quantity type std.integer\n}\n")
	ciWrite(t, root, "semantic/sales/validation.tei", "namespace sales\n\nvalidation sales.order.quantity_positive positive {\n    attribute sales.order.quantity\n}\n")
	r := ciTei(t, "rename-plan", "-workspace", root, "-subject-kind", "semantic-attribute", "-subject-id", "sales.order.quantity", "-new-name", "orderedQty", "-apply")
	if r.code != 0 {
		t.Fatalf("apply on a complete plan: %s", r.out)
	}
	data, _ := os.ReadFile(filepath.Join(root, "semantic", "sales", "validation.tei"))
	if !strings.Contains(string(data), "attribute orderedQty\n") {
		t.Fatalf("defect no longer reproduces: %s", data)
	}
	if v := ciValidate(t, root); v.code == 0 || !strings.Contains(v.out, "PARSE_ERROR") {
		t.Fatalf("the written Source does not fail with PARSE_ERROR; the defect changed: %s", v.out)
	}
}

// 対照3: 業務キーの構成変更。
func TestChangeImpactCandidateKeyComposition(t *testing.T) {
	base := ciBase(t)
	gen := ciPublish(t, base)

	// 3a: キーを {product_id} → {code} へ。persistence に code の unique が偶然ある。
	a := ciCopy(t, base)
	ciPatch(t, a, "semantic/shop/product.tei", "field shop.product.product_id", "field shop.product.code")
	if r := ciValidate(t, a); r.code != 0 || strings.TrimSpace(r.out) != "ok" {
		t.Fatalf("3a: %s", r.out)
	}
	if k := ciInspect(t, a, "semantic-candidate-key", "shop.product.product_key"); strings.Join(ciStrings(k["attributes"]), ",") != "shop.product.code" {
		t.Fatalf("3a: key not changed: %v", k)
	}
	// 実測(未達): 物理スキーマ・生成・型付きグラフのどれにも差が出ない。
	// キーが変わったことは inspect でしか読めず、影響先は示されない。
	if ciSchema(t, base) != ciSchema(t, a) {
		t.Fatal("3a: schema moved")
	}
	if diff, _ := gen.plan(t, a); len(diff["added"])+len(diff["removed"])+len(diff["changed"]) != 0 {
		t.Fatalf("3a: generation diff = %v", diff)
	}
	if strings.Join(ciEdges(t, base, "semantic-data", "shop.product"), "\n") != strings.Join(ciEdges(t, a, "semantic-data", "shop.product"), "\n") {
		t.Fatal("3a: typed edges moved")
	}
	if r := ciTei(t, "trace", "-workspace", a, "-scope", "semantic", "-subject-kind", "semantic-candidate-key", "-subject-id", "shop.product.product_key"); !strings.Contains(r.out, "UNSUPPORTED_SUBJECT_KIND") {
		t.Fatalf("3a: trace now supports candidate keys; update the report: %s", r.out)
	}

	// 3b: {code, category} の複合へ。保存側がキーを担保しないことは警告で出る。
	b := ciCopy(t, base)
	ciPatch(t, b, "semantic/shop/product.tei", "field shop.product.product_id", "field shop.product.code\n        field shop.product.category")
	if r := ciValidate(t, b); r.code != 0 || !strings.Contains(r.out, "CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE") {
		t.Fatalf("3b: %s", r.out)
	}
	if ciSchema(t, base) != ciSchema(t, b) {
		t.Fatal("3b: schema moved") // 変更案を出すのではなく、不整合を警告するだけ
	}
}
