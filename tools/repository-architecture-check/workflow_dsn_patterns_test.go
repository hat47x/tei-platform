package architecturecheck

import "regexp"

// Workflow/test scanning patterns shared by the DSN reachability checks. They
// lived in the retired repo-wide reachability test; the per-workflow rule is the
// one that stays, so the patterns belong beside it.

var dsnEnvRe = regexp.MustCompile(`TEI[A-Za-z0-9_]*_PG_DSN|POSTGRES_DSN`)

// dsnReadRe finds a test that actually reads the DSN. A test can mention the
// variable name without gating on it, which is why the skip reason decides.
var dsnReadRe = regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv)\("(TEI[A-Za-z0-9_]*_PG_DSN|POSTGRES_DSN)"\)`)

// goTestChunkRe captures one `go test` invocation, allowing shell line
// continuations.
var goTestChunkRe = regexp.MustCompile(`go test((?:[^\n\\]|\\\n)*)`)

// goTestTargetRe finds a package target in a `go test` chunk. The class takes the
// whole path: without "/" the target ./cmd/tei would be read as `cmd`.
var goTestTargetRe = regexp.MustCompile(`\./((?:[A-Za-z0-9_.\-]|\*|/)+)`)
