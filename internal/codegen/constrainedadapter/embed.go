package constrainedadapter

import (
	_ "embed"
)

// Header is the adapter's public C header. A host that calls the generated
// rules through the adapter includes it beside the generated header.
//
//go:embed adapter.h
var Header []byte

// Source is the adapter's C implementation.
//
//go:embed adapter.c
var Source []byte
