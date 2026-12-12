package generatorselection

// 生成したGoの実行物を試験が直接起動する箇所がある。Windowsは拡張子の無いfileを
// 実行しないため、`go build -o <name>` に渡す名前へ実行物の接尾辞を付けないと、
// Linuxでは通る試験がWindowsでは "executable file not found" で落ちる。
// 同じ理由でほかの参照ツールの試験も同じ接尾辞を使っている（既存の前例に合わせる）。

import (
	"runtime"
	"strings"
)

// exeSuffix returns the executable suffix for the running platform.
func exeSuffix() string {
	if strings.EqualFold(runtime.GOOS, "windows") {
		return ".exe"
	}
	return ""
}
