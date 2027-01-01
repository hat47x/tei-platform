package detaildigest

import _ "embed"

// Source is this package's own definition file. A generated application cannot
// import TEI, so the generator carries this text instead of restating the rule.
//
//go:embed detaildigest.go
var Source string
