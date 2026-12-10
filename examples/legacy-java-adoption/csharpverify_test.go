package adoption

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// findDotnet は dotnet の利用可否を確認する。無ければ例のC#検収は実行できないため、
// 呼び出し側は明確な理由付きでスキップする（Java側の findJava と同じ形である）。
func findDotnet(t *testing.T) string {
	t.Helper()
	dotnet, err := exec.LookPath("dotnet")
	if err != nil {
		t.Skip("dotnet is not available: the C# acceptance requires a .NET SDK")
	}
	if out, err := exec.Command(dotnet, "--list-sdks").CombinedOutput(); err != nil {
		t.Skipf("dotnet --list-sdks failed (%v): %s: the C# acceptance requires a working .NET SDK", err, strings.TrimSpace(string(out)))
	}
	return dotnet
}

// TestCSharpTeiFailureAxesMatchTheJavaContract は、設計書 §5.4 の第3手順を確かめる：
// TeiFailure相当の失敗契約をC#へ写したとき、業務拒否と技術障害が別の軸で出り、
// Java側の TeiFailure.java.tmpl と同じ四軸・同じwire名・同じ二つの不変条件が
// 効くこと。C#のプロジェクトは既存ビルドの外に置かれているので、TEIを入れても
// 既存ビルドの入力は変わらない（§5.4 の第2手順）。
func TestCSharpTeiFailureAxesMatchTheJavaContract(t *testing.T) {
	dotnet := findDotnet(t)

	// dotnet build（TEIを入れる前の基準と同じコマンド。プロジェクトは自身の
	// ソースだけをコンパイルする）。
	build := exec.Command(dotnet, "build", "csharp/verify.csproj")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("dotnet build failed: %v\n%s\ncwd=%s", err, out, mustCwd(t))
	}

	run := exec.Command(dotnet, "run", "--project", "csharp")
	var stdout, stderr strings.Builder
	run.Stdout = &stdout
	run.Stderr = &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("dotnet run failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}

	// すべてのcaseが期待どおりであったこと（業務拒否と技術障害が別の軸で出ること、
	// 二つの不変条件が効くこと）、そしてwire名がJava側と同じであること。
	if !strings.Contains(stdout.String(), "ALL-CASES-OK") {
		t.Fatalf("the C# acceptance did not confirm every case:\n%s\n%s", stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"kind\":\"business_rejection\"") {
		t.Fatalf("the wire output does not carry the same names as the Java contract:\n%s", stdout.String())
	}
}

// mustCwd returns the test's working directory for failure diagnostics.
func mustCwd(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return d
}
