package architecturecheck

import "regexp"

// Command scanning patterns shared by the workflow checks. They live in a non
// test file because a check's helper (not only its _test.go files) reads
// workflows: `go build ./...` and govulncheck load the package without tests.

// goTestChunkRe captures one `go test` invocation, allowing shell line
// continuations.
var goTestChunkRe = regexp.MustCompile(`go test((?:[^\n\\]|\\\n)*)`)

// goTestTargetRe finds a package target in a `go test` chunk. The class takes the
// whole path: without "/" the target ./cmd/tei would be read as `cmd`.
var goTestTargetRe = regexp.MustCompile(`\./((?:[A-Za-z0-9_.\-]|\*|/)+)`)
