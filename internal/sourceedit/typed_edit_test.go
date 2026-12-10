package sourceedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// typedEditFixtureは、1つのSource fileと、その値spanを指す索引を用意する。
// `attribute intake.request.status type code` という1行の値span（`code`）を
// 編集対象にする。Issue #4533のP1が実際に編集した箇所と同じ形である。
func typedEditFixture(t *testing.T, value string) (string, sourceindex.Index, string, sourceindex.Range) {
	t.Helper()
	dir := t.TempDir()
	content := "// intake model\n\nnamespace intake {\n  data request {\n    attribute request.status type " + value + "\n  }\n}\n"
	path := filepath.Join(dir, "semantic", "intake", "request.tei")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	valueStart := strings.Index(content, "type "+value) + len("type ")
	valueEnd := valueStart + len(value)
	rng, err := sourceindex.RangeFromOffsets([]byte(content), valueStart, valueEnd)
	if err != nil {
		t.Fatal(err)
	}

	index := sourceindex.Index{
		Artifacts: []sourceindex.Artifact{
			{Path: "semantic/intake/request.tei", Fingerprint: sourceindex.Fingerprint([]byte(content))},
		},
		References: []sourceindex.Reference{{
			Subject:      sourceindex.Subject{Kind: "semantic-attribute-type", ID: "intake.request.status"},
			ArtifactPath: "semantic/intake/request.tei",
			Range:        rng,
			Role:         sourceindex.RoleDefinition,
		}},
	}
	return dir, index, value, rng
}

// countCallsはvalidateに渡された呼出しを数える。契約の適用順（書いてvalidateし、
// 落ちたら戻す）を確認するため。
func countingValidator(refuse map[string]bool) (ValidateWorkspace, *int) {
	calls := 0
	return func(root string) error {
		calls++
		if refuse[root] {
			return os.ErrPermission
		}
		return nil
	}, &calls
}

func fileBytes(t *testing.T, root, artifact string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(artifact)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// N4の修正: 存在しないSubjectへの参照0件は、AmbiguousではなくUNSUPPORTED。
// 試作はこれをAmbiguousに畳んでいて、Expectedと一致しなかった（Issue実測の不一致）。
func TestTypedEditUnsupportedWhenTheSubjectHasNoDefinition(t *testing.T) {
	root, index, _, _ := typedEditFixture(t, "code")
	plan := TypedEditPlan{
		Subject:           sourceindex.Subject{Kind: "semantic-attribute-type", ID: "intake.no_such_attribute"},
		ReviewFingerprint: index.Artifacts[0].Fingerprint,
		ProjectedValue:    "code",
		NewValue:          "text",
	}
	validate, _ := countingValidator(nil)
	result, err := JudgeAndApplyTypedEdit(index, root, plan, validate)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != EditStateUnsupported {
		t.Fatalf("state=%q; 参照0件はUNSUPPORTED（N4の正しいExpected）: %+v", result.State, result)
	}
	if result.Detail == "" {
		t.Fatal("detail is empty; a reader cannot tell what was unsupported")
	}
	// UNSUPPORTEDでは1 byteも書かない: 対象のSource fileは作られない。
	if _, err := os.Stat(filepath.Join(root, "semantic", "intake", "request2.tei")); !os.IsNotExist(err) {
		t.Fatal("UNSUPPORTED wrote a Source file into the workspace")
	}
}

// 2件以上の定義参照はAMBIGUOUS。候補が名指されて読めること。
func TestTypedEditAmbiguousNamesTheCandidates(t *testing.T) {
	root, index, value, rng := typedEditFixture(t, "code")
	// 同じSubjectの定義参照をもう1つ足す（2件解決）。
	index.References = append(index.References, sourceindex.Reference{
		Subject:      index.References[0].Subject,
		ArtifactPath: "semantic/intake/other.tei",
		Range:        rng,
		Role:         sourceindex.RoleDefinition,
	})
	plan := TypedEditPlan{
		Subject:           index.References[0].Subject,
		ReviewFingerprint: index.Artifacts[0].Fingerprint,
		ProjectedValue:    value,
		NewValue:          "text",
	}
	validate, _ := countingValidator(nil)
	result, err := JudgeAndApplyTypedEdit(index, root, plan, validate)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != EditStateAmbiguous {
		t.Fatalf("state=%q; 2件の定義参照はAMBIGUOUS: %+v", result.State, result)
	}
	if len(result.Candidates) != 2 {
		t.Fatalf("candidates=%d; 候補が名指されるはず: %+v", len(result.Candidates), result.Candidates)
	}
}

// N1: fingerprint不一致はSTALE。書かずに再投影を促す。
func TestTypedEditStaleWhenTheFingerprintMoved(t *testing.T) {
	root, index, value, _ := typedEditFixture(t, "code")
	plan := TypedEditPlan{
		Subject:           index.References[0].Subject,
		ReviewFingerprint: "sha256:stale",
		ProjectedValue:    value,
		NewValue:          "text",
	}
	validate, calls := countingValidator(nil)
	result, err := JudgeAndApplyTypedEdit(index, root, plan, validate)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != EditStateStale {
		t.Fatalf("state=%q; fingerprint不一致はSTALE（N1）: %+v", result.State, result)
	}
	if *calls != 0 {
		t.Fatalf("validate was called %d times; STALEは検査を走らせない", *calls)
	}
	if got := fileBytes(t, root, index.Artifacts[0].Path); string(got) != strings.Replace(string(got), "text", value, 1) && !strings.Contains(string(got), value) {
		t.Fatal("the Source bytes changed on STALE")
	}
}

// N5: spanの中身が投影値と違うのはSTALE。fingerprintが一致していても。
func TestTypedEditStaleWhenTheSpanValueMoved(t *testing.T) {
	root, index, _, _ := typedEditFixture(t, "code")
	plan := TypedEditPlan{
		Subject:           index.References[0].Subject,
		ReviewFingerprint: index.Artifacts[0].Fingerprint,
		ProjectedValue:    "code-but-not-really",
		NewValue:          "text",
	}
	validate, _ := countingValidator(nil)
	result, err := JudgeAndApplyTypedEdit(index, root, plan, validate)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != EditStateStale {
		t.Fatalf("state=%q; span値の不一致はSTALE（N5）: %+v", result.State, result)
	}
}

// N3: validateが拒否したらREJECTEDで、byteは元へ戻る。
func TestTypedEditRejectedRestoresTheBytes(t *testing.T) {
	root, index, value, _ := typedEditFixture(t, "code")
	plan := TypedEditPlan{
		Subject:           index.References[0].Subject,
		ReviewFingerprint: index.Artifacts[0].Fingerprint,
		ProjectedValue:    value,
		NewValue:          "text",
	}
	before := append([]byte(nil), fileBytes(t, root, index.Artifacts[0].Path)...)
	validate, calls := countingValidator(map[string]bool{root: true})
	result, err := JudgeAndApplyTypedEdit(index, root, plan, validate)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != EditStateRejected {
		t.Fatalf("state=%q; validateの拒否はREJECTED（N3）: %+v", result.State, result)
	}
	if *calls != 1 {
		t.Fatalf("validate was called %d times; 適用順は書込み→validate", *calls)
	}
	after := fileBytes(t, root, index.Artifacts[0].Path)
	if string(after) != string(before) {
		t.Fatal("REJECTED restored the bytes, but they differ")
	}
}

// P1の形: 正しい編集はAPPLIEDで、値spanだけが変わり、validateが走る。
func TestTypedEditAppliesTheValueAndRunsValidate(t *testing.T) {
	root, index, value, _ := typedEditFixture(t, "code")
	plan := TypedEditPlan{
		Subject:           index.References[0].Subject,
		ReviewFingerprint: index.Artifacts[0].Fingerprint,
		ProjectedValue:    value,
		NewValue:          "text",
	}
	validate, calls := countingValidator(nil)
	result, err := JudgeAndApplyTypedEdit(index, root, plan, validate)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != EditStateApplied {
		t.Fatalf("state=%q; 正しい編集はAPPLIED: %+v", result.State, result)
	}
	if *calls != 1 {
		t.Fatalf("validate was called %d times; APPLIEDは検査を1回走らせる", *calls)
	}
	after := fileBytes(t, root, index.Artifacts[0].Path)
	if !strings.Contains(string(after), "type text") {
		t.Fatalf("the edited value is not in the Source: %s", after)
	}
	if strings.Contains(string(after), "type "+value+"\n") {
		t.Fatalf("the old value is still there: %s", after)
	}
	// 無関係なbyte（コメント、空白）は保存される。
	if !strings.Contains(string(after), "// intake model") {
		t.Fatal("the comment before the edit was not preserved")
	}
	if result.AppliedArtifact != index.Artifacts[0].Path {
		t.Fatalf("appliedArtifact=%q", result.AppliedArtifact)
	}
}
