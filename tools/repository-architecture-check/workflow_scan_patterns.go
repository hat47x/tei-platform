package architecturecheck

import (
	"regexp"
	"strings"
)

// Command scanning patterns shared by the workflow checks. They live in a non
// test file because a check's helper (not only its _test.go files) reads
// workflows: `go build ./...` and govulncheck load the package without tests.

// goTestChunkRe captures one `go test` invocation, allowing shell line
// continuations.
var goTestChunkRe = regexp.MustCompile(`go test((?:[^\n\\]|\\\n)*)`)

// goTestTargetRe finds a package target in a `go test` chunk. The class takes the
// whole path: without "/" the target ./cmd/tei would be read as `cmd`.
var goTestTargetRe = regexp.MustCompile(`\./((?:[A-Za-z0-9_.\-]|\*|/)+)`)

// goTestChunks returns the `go test` invocations a workflow actually runs. A
// command that appears only inside a comment is not one of them: prose like
// "runs go test ./cmd/tei" would otherwise look like a package-wide run and
// hide a real reachability gap.
func goTestChunks(text string) []string {
	var out []string
	for _, match := range goTestChunkRe.FindAllStringSubmatchIndex(text, -1) {
		lineStart := strings.LastIndexByte(text[:match[0]], '\n') + 1
		if strings.HasPrefix(strings.TrimSpace(text[lineStart:match[0]]), "#") {
			continue
		}
		start, end := match[2], match[3]
		out = append(out, text[start:end])
	}
	return out
}
