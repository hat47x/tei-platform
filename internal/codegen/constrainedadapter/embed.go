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

// Ros2OverlapAdapterHeader is the no-overlap delivery's public C header. A node
// that judges a no-overlap rule from the periods its messages carry includes it
// beside the adapter header, accumulates one period per message, and passes its
// reader to the check.
//
//go:embed internal/ros2/ros2_overlap_adapter.h
var Ros2OverlapAdapterHeader []byte

// Ros2OverlapAdapterSource is the no-overlap delivery's C implementation.
//
//go:embed internal/ros2/ros2_overlap_adapter.c
var Ros2OverlapAdapterSource []byte

// Ros2UniqueAdapterHeader is the relation-unique delivery's public C header. A
// node that judges a relation-unique rule from the keys its messages carry
// includes it beside the adapter header, accumulates one key per message, and
// passes its reader to the check.
//
//go:embed internal/ros2/ros2_unique_adapter.h
var Ros2UniqueAdapterHeader []byte

// Ros2UniqueAdapterSource is the relation-unique delivery's C implementation.
//
//go:embed internal/ros2/ros2_unique_adapter.c
var Ros2UniqueAdapterSource []byte
