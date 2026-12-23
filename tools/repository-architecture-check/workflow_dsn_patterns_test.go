package architecturecheck

import "regexp"

// Workflow/test scanning patterns shared by the DSN reachability checks. They
// lived in the retired repo-wide reachability test; the per-workflow rule is the
// one that stays, so the patterns belong beside it.

var dsnEnvRe = regexp.MustCompile(`TEI[A-Za-z0-9_]*_PG_DSN|POSTGRES_DSN`)

// dsnReadRe finds a test that actually reads the DSN. A test can mention the
// variable name without gating on it, which is why the skip reason decides.
var dsnReadRe = regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv)\("(TEI[A-Za-z0-9_]*_PG_DSN|POSTGRES_DSN)"\)`)
