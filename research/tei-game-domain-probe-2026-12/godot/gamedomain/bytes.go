package beargame

import "bytes"

// bytesReader and trimSpace are small helpers so this package does not import
// bytes and strings only for one call each.
func bytesReader(data []byte) *bytes.Reader { return bytes.NewReader(data) }

func trimSpace(data []byte) []byte { return bytes.TrimSpace(data) }
