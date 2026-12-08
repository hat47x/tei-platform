package adoption

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/operations"
)

// quantities は Java 側へ渡す数量の列である。期待値は Java の出力から読まず、
// 下の expectedAnswer が業務規則（quantity > 0 であれば satisfied）から独立に計算する。
var quantities = []int{3, 1, 0, -2}

// expectedAnswer は明記された業務規則「数量は 0 より大きいこと」から期待値を計算する。
// 判定語彙は satisfied / not-satisfied / undecided の三値で、この規則は undecided を使わない。
func expectedAnswer(quantity int) string {
	if quantity > 0 {
		return "satisfied"
	}
	return "not-satisfied"
}

// findJava は javac/java の利用可否を確認する。無ければ例の併存確認は実行できないため、
// 呼び出し側は明確な理由付きでスキップする。
func findJava(t *testing.T) (javacPath, javaPath string) {
	t.Helper()
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac/java is not available: coexistence check requires a JDK")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("javac/java is not available: coexistence check requires a JDK")
	}
	if out, err := exec.Command(javac, "-version").CombinedOutput(); err != nil {
		t.Skipf("javac -version failed (%v): %s: coexistence check requires a working JDK", err, strings.TrimSpace(string(out)))
	}
	return javac, java
}

// javaSource はテスト対象の既存 Java ソースのパスを返す。テストはここへ一切書き込まない。
func javaSource(t *testing.T, name string) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("java", "src", "legacy"))
	if err != nil {
		t.Fatal(err)
	}
	if dirDir, err := filepath.EvalSymlinks(dir); err == nil {
		dir = dirDir
	}
	if st, err := os.Stat(filepath.Join(dir, name)); err != nil || st.IsDir() {
		t.Fatalf("legacy java source %s is missing", name)
	}
	return filepath.Join(dir, name)
}

// recordDigest は既存ソースのダイジェストをテストログへ残す。既存コードが
// 変わったことが、テストの失敗とは無関係に可視化されるようにするためである。
func recordDigest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	t.Logf("legacy source %s sha256:%s (%d bytes)", filepath.Base(path), digest, len(data))
	return digest
}

// TestLegacyJavaQuantityCheckAgreesWithStatedRule は、既存 Java コードの答えと、
// 明記された業務規則から Go 側で独立に計算した期待値が一致することを確かめる。
// これが設計書 §5.3 の併存方式の第5手順（両方の答えの一致確認）に相当する。
func TestLegacyJavaQuantityCheckAgreesWithStatedRule(t *testing.T) {
	javac, java := findJava(t)

	// 既存 Java ソースは読み取り専用であり、コンパイル出力は必ず一時ディレクトリへ出す。
	orderSrc := javaSource(t, "Order.java")
	checkSrc := javaSource(t, "QuantityCheck.java")
	mainSrc := javaSource(t, "Main.java")
	recordDigest(t, orderSrc)
	recordDigest(t, checkSrc)
	recordDigest(t, mainSrc)

	classes := t.TempDir()
	// ソースは UTF-8 で書かれている。Windows の javac は既定でプラットフォーム
	// 符号化方式（windows-31j など）を使うため、明示的に -encoding UTF-8 を渡す。
	compile := exec.Command(javac, "-encoding", "UTF-8", "-d", classes, orderSrc, checkSrc, mainSrc)
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("javac failed: %v\n%s", err, out)
	}

	// 既存コードを一行も変えずに、同一の検査を既存コード側でも実行する。
	args := make([]string, 0, len(quantities)+1)
	args = append(args, "-cp", classes, "legacy.Main")
	for _, quantity := range quantities {
		args = append(args, strconv.Itoa(quantity))
	}
	run := exec.Command(java, args...)
	var stdout, stderr strings.Builder
	run.Stdout = &stdout
	run.Stderr = &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("java run failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}

	// Java の各行 "<quantity> <answer>" を読み、Go 側で独立に計算した期待値と比べる。
	lines := strings.Split(strings.TrimRight(stdout.String(), "\r\n"), "\n")
	if len(lines) != len(quantities) {
		t.Fatalf("expected %d answer lines, got %d:\n%s", len(quantities), len(lines), stdout.String())
	}
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			t.Fatalf("malformed line %q (want \"<quantity> <answer>\")", line)
		}
		gotQuantity, err := strconv.Atoi(fields[0])
		if err != nil || gotQuantity != quantities[i] {
			t.Fatalf("line %d: quantity mismatch: got %q, want %d", i+1, fields[0], quantities[i])
		}
		want := expectedAnswer(quantities[i])
		if fields[1] != want {
			t.Fatalf("quantity %d: legacy java answered %q, stated business rule expects %q",
				quantities[i], fields[1], want)
		}
		t.Logf("quantity %d: java=%s expected(rule)=%s", quantities[i], fields[1], want)
	}

	// 数値でない引数は終了コード 2 であることも確かめる（Main の契約）。
	bad := exec.Command(java, "-cp", classes, "legacy.Main", "abc")
	badOut, badErr := bad.CombinedOutput()
	if badErr == nil {
		t.Fatalf("non-numeric argument was accepted:\n%s", badOut)
	}
	if exitErr, ok := badErr.(*exec.ExitError); !ok || exitErr.ExitCode() != 2 {
		t.Fatalf("non-numeric argument: want exit code 2, got %v\n%s", badErr, badOut)
	}
}

// TestTeiWorkspaceValidatesViaOperations は、隣に置いた TEI Workspace が
// 製品自身の operations.ValidateWorkspace を通ること（§5.3 の第4手順の一部）を、
// CLI を経由せずに確かめる。
func TestTeiWorkspaceValidatesViaOperations(t *testing.T) {
	root := findModuleRoot(t)
	workspaceDir := filepath.Join(root, "examples", "legacy-java-adoption", "tei")
	result, err := operations.ValidateWorkspace(workspaceDir)
	if err != nil {
		t.Fatalf("ValidateWorkspace failed: %v", err)
	}
	if result.HasErrors() {
		var messages strings.Builder
		if result.Direct != nil {
			fmt.Fprintf(&messages, "%s\n", result.Direct.Message)
		}
		for _, d := range result.Diagnostics {
			fmt.Fprintf(&messages, "%s\n", d.Diagnostic.Message)
		}
		for _, f := range result.SourceRootFindings {
			fmt.Fprintf(&messages, "%+v\n", f)
		}
		t.Fatalf("tei workspace reported errors:\n%s", messages.String())
	}
	t.Logf("tei workspace validates with no errors (workspace=%s)", workspaceDir)
}

// findModuleRoot は go.mod のあるリポジトリのルートを探す。例はモジュール内の
// 相対位置で動く必要があり、絶対パスを決め打ちしない。
func findModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found: test must run inside the tei module")
		}
		dir = parent
	}
}
