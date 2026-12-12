package generatorselection

// 設計§12.5 規則3「実行中にSourceが変わったら拒否する」の、compiled Target 側の
// 証拠である。Go は stageVerifiedGoSources で検証済みbyteをビルドへ渡す。Java と
// C# も同じ規則で stageVerifiedCompiledSources を通すようになったので、その
// staging を直接試験する——検証後に候補ディレクトリのfileを書き換えても、
// ビルドが読むのは検証済みbyteだけであることを固定する。
//
// Select() の内部で書き込みを差し込むのは不可能なので、規則の担い手である
// staging 関数を直接呼ぶ。統合側では BuildEvidence.SourceDigest が
// manifest.SourceDigest（検証済みの値）として記録されることを既存試験が押さえる。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stageFixture writes the declared source with one byte content and returns the
// candidate directory. The caller then stages different verified bytes over it
// to model "the file changed after verification".
func stageFixture(t *testing.T, declared, onDisk, extension string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, declared), []byte(onDisk), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestJavaBuildStagesVerifiedBytesNotTheFileOnDiskは、検証後にfileが書き換わって
// いても、ビルドへ渡る宣言Sourceが検証済みbyteであることを固定する。
func TestJavaBuildStagesVerifiedBytesNotTheFileOnDisk(t *testing.T) {
	const declared = "Main.java"
	verified := "public final class Main { /* verified */ }\n"
	changed := "public final class Main { /* changed after verification */ }\n"
	dir := stageFixture(t, declared, changed, ".java")

	staged, inputs, err := stageVerifiedCompiledSources(dir, declared, []byte(verified), ".java")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staged)

	got, err := os.ReadFile(filepath.Join(staged, declared))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != verified {
		t.Fatalf("the build would read %q; the verified bytes were %q", string(got), verified)
	}
	if len(inputs) != 1 || inputs[0].Path != declared {
		t.Fatalf("staged inputs=%+v; the declared source must be recorded", inputs)
	}
	if inputs[0].Digest != digest([]byte(verified)) {
		t.Fatalf("input digest=%q; it must record the verified bytes, not the changed file", inputs[0].Digest)
	}
	if strings.Contains(string(got), "changed after verification") {
		t.Fatal("the changed file reached the staged build directory")
	}
}

// TestCSharpBuildStagesVerifiedBytesNotTheFileOnDiskは、C# 側の同じ規則である。
func TestCSharpBuildStagesVerifiedBytesNotTheFileOnDisk(t *testing.T) {
	const declared = "Program.cs"
	verified := "public static class Program { /* verified */ }\n"
	changed := "public static class Program { /* changed after verification */ }\n"
	dir := stageFixture(t, declared, changed, ".cs")

	staged, inputs, err := stageVerifiedCompiledSources(dir, declared, []byte(verified), ".cs")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staged)

	got, err := os.ReadFile(filepath.Join(staged, declared))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != verified {
		t.Fatalf("the build would read %q; the verified bytes were %q", string(got), verified)
	}
	if inputs[0].Digest != digest([]byte(verified)) {
		t.Fatalf("input digest=%q", inputs[0].Digest)
	}
}

// TestStagedCompiledSourcesKeepTheAuxiliaryFilesAndRecordThemは、補助fileを落とすと
// 候補の意味が変わるため、補助fileも staging へ入り、そのdigestが記録されることを
// 固定する。C# の失敗契約（TeiFailure.cs）のような補助fileが対象である。
func TestStagedCompiledSourcesKeepTheAuxiliaryFilesAndRecordThem(t *testing.T) {
	dir := t.TempDir()
	const declared = "Program.cs"
	const auxiliary = "TeiFailure.cs"
	verified := "public static class Program { /* verified */ }\n"
	if err := os.WriteFile(filepath.Join(dir, declared), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	auxContent := "public static class TeiFailureKind { }\n"
	if err := os.WriteFile(filepath.Join(dir, auxiliary), []byte(auxContent), 0o600); err != nil {
		t.Fatal(err)
	}

	staged, inputs, err := stageVerifiedCompiledSources(dir, declared, []byte(verified), ".cs")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staged)

	if _, err := os.Stat(filepath.Join(staged, auxiliary)); err != nil {
		t.Fatalf("the auxiliary file was dropped from the staged build: %v", err)
	}
	byPath := map[string]string{}
	for _, input := range inputs {
		byPath[input.Path] = input.Digest
	}
	if byPath[auxiliary] != digest([]byte(auxContent)) {
		t.Fatalf("auxiliary digest=%q; the auxiliary file must be recorded", byPath[auxiliary])
	}
	if byPath[declared] != digest([]byte(verified)) {
		t.Fatalf("declared digest=%q; it must be the verified bytes", byPath[declared])
	}
}

// TestStagedCompiledSourcesRefuseADeclaredSourceTheBuildNeverReadsは、宣言Sourceが
// ビルド対象の拡張子に無い候補を staging が拒否することを固定する。staging が
// 見ていないSourceのために成立を報告すると、別の候補の証拠になる。
func TestStagedCompiledSourcesRefuseADeclaredSourceTheBuildNeverReads(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Program.cs"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := stageVerifiedCompiledSources(dir, "Notes.java", []byte("verified"), ".cs"); err == nil {
		t.Fatal("a declared source the build never reads was staged as success")
	}
}
