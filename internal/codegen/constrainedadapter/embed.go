package constrainedadapter

import (
	_ "embed"
)

// Header is the adapter's public C header. A host that calls the generated
// rules through the adapter includes it beside the generated header.
//
// The C sources live under internal/stdpart, a directory the Go tool ignores.
// Keeping them out of this package's directory is what lets `go vet ./...` and
// the vulnerability scan load the package: a package directory holding a .c
// file is treated as cgo, and the scan refuses it without cgo enabled.
//
//go:embed internal/stdpart/adapter.h
var Header []byte

// Source is the adapter's C implementation.
//
//go:embed internal/stdpart/adapter.c
var Source []byte
