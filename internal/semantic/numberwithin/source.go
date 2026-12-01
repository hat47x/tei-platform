// Package numberwithin implements the numeric comparison shared by the
// evaluator and standalone generated Go.
package numberwithin

import _ "embed"

//go:embed within.go
var source string

// GoSource returns the comparison as compilable Go for the standalone target.
func GoSource() string { return source }
