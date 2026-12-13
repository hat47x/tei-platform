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

// Ros2DateAdapterHeader is the date delivery's public C header. A node that
// judges a not-after rule from a message's date texts includes it beside the
// adapter header, and passes its reader to the date check.
//
//go:embed internal/ros2/ros2_date_adapter.h
var Ros2DateAdapterHeader []byte

// Ros2DateAdapterSource is the date delivery's C implementation.
//
//go:embed internal/ros2/ros2_date_adapter.c
var Ros2DateAdapterSource []byte

// Ros2PresenceAdapterHeader is the presence delivery's public C header. A node
// that judges a required-if rule from a message's fields includes it beside
// the adapter header, and passes its reader to the presence check.
//
//go:embed internal/ros2/ros2_presence_adapter.h
var Ros2PresenceAdapterHeader []byte

// Ros2PresenceAdapterSource is the presence delivery's C implementation.
//
//go:embed internal/ros2/ros2_presence_adapter.c
var Ros2PresenceAdapterSource []byte

// Ros2RelationAdapterHeader is the relation delivery's public C header. A node
// that judges a relation rule (no-overlap or relation-unique) from the rows its
// messages carry includes it beside the adapter header, accumulates one row per
// message, and passes its reader to the relation check.
//
//go:embed internal/ros2/ros2_relation_adapter.h
var Ros2RelationAdapterHeader []byte

// Ros2RelationAdapterSource is the relation delivery's C implementation.
//
//go:embed internal/ros2/ros2_relation_adapter.c
var Ros2RelationAdapterSource []byte
