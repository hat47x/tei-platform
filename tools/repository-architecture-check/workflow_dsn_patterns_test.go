package architecturecheck

import "regexp"

// Workflow/test scanning patterns shared by the DSN reachability checks. They
// lived in the retired repo-wide reachability test; the per-workflow rule is the
// one that stays, so the patterns belong beside it.

// dsnNamePattern is the shape of a PostgreSQL DSN variable name. Both spellings
// are in use: TEI_..._PG_DSN and TEI_..._POSTGRES_DSN.
// TEI_ODR_DSN is listed by name: it was published in a README before this check covered it.
const dsnNamePattern = `TEI[A-Za-z0-9_]*_(?:PG|POSTGRES)_DSN|POSTGRES_DSN|TEI_ODR_DSN`

// dsnEnvRe finds the DSN variables a workflow names: job env, step env and
// `export` lines all carry the name.
var dsnEnvRe = regexp.MustCompile(dsnNamePattern)

// dsnReadRe finds a function that actually reads the DSN. A test can mention the
// variable name without gating on it, which is why the skip reason decides.
var dsnReadRe = regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv)\("(` + dsnNamePattern + `)"\)`)

// dsnConstRe finds a constant that holds a DSN variable name, either on a
// `const` line or as a line of a const block.
var dsnConstRe = regexp.MustCompile(`(?m)^(?:const[ \t]+|\t)([A-Za-z_][A-Za-z0-9_]*)(?:[ \t]+string)?[ \t]*=[ \t]*"(` + dsnNamePattern + `)"`)

// dsnConstReadRe finds an environment read through a name; it counts only when
// dsnConstRe found that name in the same directory.
var dsnConstReadRe = regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv)\(([A-Za-z_][A-Za-z0-9_]*)\)`)

// topFuncNameRe finds the name of a top-level function. A method does not match.
var topFuncNameRe = regexp.MustCompile(`^func ([A-Za-z_][A-Za-z0-9_]*)[(\[]`)

// plainCallRe finds a call by name. A match right after "." is a method or
// another package's function, which the caller of this pattern drops.
var plainCallRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*\(`)
