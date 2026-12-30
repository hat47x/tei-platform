package settingtype

import _ "embed"

// Source is this package's own reader file. A generated application cannot
// import TEI, so the generator carries this text instead of restating the rule.
//
//go:embed reader.go
var Source string
