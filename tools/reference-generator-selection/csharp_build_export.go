package generatorselection

// .NET/C# 候補のビルド入口を、選抜の外の消費者（artifact-store・target-profile）へ
// 公開する。理由は「同一byteの再現」である。
//
// 選抜は候補のBinaryDigestを csc -deterministic の出力から記録し、保存や実行の
// 消費者はそのdigestと照合する。照合が通るには、消費者側のコンパイルが選抜と
// 同じ呼出し（同じ参照pack・同じdefine・同じ出力名・同じruntimeconfig）である
// 必要がある。呼出しをコピーすると、片方の修正でもう片方が静かにずれるので、
// この入口を唯一の実装にする。

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// CSharpAssemblyFileName is the assembly name the selection compiles to and the
// consumers therefore have to reproduce. It is part of the build invocation,
// not a storage preference: changing it changes the assembly bytes.
const CSharpAssemblyFileName = "Candidate.dll"

// CSharpRuntimeConfigFileName is the host configuration written beside the assembly
// so `dotnet exec` can pick the runtime the compile resolved against.
const CSharpRuntimeConfigFileName = "Candidate.runtimeconfig.json"

// CSharpRuntime reports the dotnet CLI a C# artifact runs through. A consumer
// that finds it unavailable must report "runtime unavailable" rather than
// treating the artifact as stored or run.
func CSharpRuntime() (path, version string, available bool) {
	return findDotNet()
}

// CompileCSharpCandidate stages the verified candidate sources and compiles them
// with the same invocation the selection uses, then copies the assembly and
// its runtime configuration into outDir.
//
// verified is the source the caller checked against the selection receipt; the
// auxiliary *.cs files are read from candidateDir and recorded with their
// digests, exactly as the selection stages them. outDir receives
// CSharpAssemblyFileName and CSharpRuntimeConfigFileName, and the returned
// path is the assembly.
//
// Building from the verified bytes rather than from a re-read of candidateDir
// keeps the design's rule that a Source changed after verification is never
// compiled.
func CompileCSharpCandidate(ctx context.Context, candidateDir, declared string, verified []byte, outDir string) (string, error) {
	dotnetPath, _, available := findDotNet()
	if !available {
		return "", fmt.Errorf("runtime unavailable: dotnet was not found")
	}
	toolchain, err := locateCSharpToolchain(dotnetPath)
	if err != nil {
		return "", fmt.Errorf("runtime unavailable: the dotnet SDK toolchain is incomplete: %w", err)
	}
	staged, _, err := stageVerifiedCompiledSources(candidateDir, declared, verified, ".cs")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staged)
	if err := compileCSharpCandidate(ctx, dotnetPath, toolchain, staged); err != nil {
		return "", err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	assembly, err := os.ReadFile(filepath.Join(staged, CSharpAssemblyFileName))
	if err != nil {
		return "", fmt.Errorf("compiled assembly is unreadable: %w", err)
	}
	assemblyPath := filepath.Join(outDir, CSharpAssemblyFileName)
	if err := os.WriteFile(assemblyPath, assembly, 0o755); err != nil {
		return "", err
	}
	runtimeConfig := []byte(fmt.Sprintf(csharpRuntimeConfig, toolchain.tfm, toolchain.refPackVersion))
	if err := os.WriteFile(filepath.Join(outDir, CSharpRuntimeConfigFileName), runtimeConfig, 0o644); err != nil {
		return "", err
	}
	return assemblyPath, nil
}
