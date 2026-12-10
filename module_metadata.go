// Package tei supplies the module metadata of the source used to build TEI.
package tei

import _ "embed"

//go:embed go.mod
var moduleDefinition string

//go:embed go.sum
var moduleChecksums string

// ModuleMetadata returns the Go module definition and checksums embedded at
// build time. A generated application must not read these from the user's
// working directory or depend on a separate checkout of TEI.
func ModuleMetadata() (definition, checksums string) {
	return moduleDefinition, moduleChecksums
}
