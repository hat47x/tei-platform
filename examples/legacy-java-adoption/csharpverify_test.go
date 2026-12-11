package adoption

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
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

// copyDir は、srcの下のファイルをdstへ写す（再帰）。
func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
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

// TestCSharpTeiFailureAxesMatchTheJavaContract は、設計書 §5.4 の第3手順を確かめる：
// TeiFailure相当の失敗契約をC#へ写したとき、業務拒否と技術障害が別の軸で出り、
// Java側の TeiFailure.java.tmpl と同じ四軸・同じwire名・同じ二つの不変条件が
// 効くこと。
//
// ビルドと実行は、例の csharp/ を一時ディレクトリへ写したものの上で行う。
// dotnet build は bin/ と obj/ をプロジェクトの下へ書くので、リポジトリの
// checkout内で実行すると作業領域が汚れる（実測： External Coordination の
// clean-checkがexit 2で拒んだ）。一時copyの上なら checkoutは汚れない。
//
// 初回のSDK初期化とNuGetの復元には数分かかることがある（実測）。テレメトリは
// 無効化し、buildは復元を含めて1回で完結させる。
func TestCSharpTeiFailureAxesMatchTheJavaContract(t *testing.T) {
	dotnet := findDotnet(t)

	tempProject := t.TempDir()
	if err := copyDir("csharp", filepath.Join(tempProject, "verify")); err != nil {
		t.Fatalf("copy the C# project to the temp dir: %v", err)
	}

	build := exec.Command(dotnet, "build", filepath.Join(tempProject, "verify", "verify.csproj"))
	// 初回のSDK初期化とNuGetの問合せを静かにする（実測： 初回のrestore+buildは
	// 数分かかることがあり、telmetryの問合せが対話を求めないようにする）。
	build.Env = append(os.Environ(),
		"DOTNET_CLI_TELEMETRY_OPTOUT=1",
		"DOTNET_NOLOGO=1",
		"DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1",
	)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("dotnet build failed: %v\n%s\ncwd=%s", err, out, mustCwd(t))
	}

	// 実行は、生成された実行ファイルを直接呼ぶ。dotnet run は復元と再ビルドを
	// 挟むため、ネットワークに不安がある環境では応答しなくなることがある。
	// apphostの綴りはOSで違う（Windowsは .exe、Linuxは拡張子なし）ので、両方を
	// 試す。
	var apphost string
	for _, candidate := range []string{
		filepath.Join(tempProject, "verify", "bin", "Debug", "net8.0", "legacy-verify.exe"),
		filepath.Join(tempProject, "verify", "bin", "Debug", "net8.0", "legacy-verify"),
	} {
		if _, err := os.Stat(candidate); err == nil {
			apphost = candidate
			break
		}
	}
	if apphost == "" {
		t.Fatalf("the built apphost is missing under %s", filepath.Join(tempProject, "verify", "bin", "Debug", "net8.0"))
	}

	run := exec.Command(apphost)
	var stdout, stderr strings.Builder
	run.Stdout = &stdout
	run.Stderr = &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("the built apphost failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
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
