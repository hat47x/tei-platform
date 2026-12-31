package main

import (
	"bytes"
	"strings"
	"testing"
)

// An -input nothing reads is refused before the plan or the save (#8607). The
// hook reads the caller supplies by attribute name stay accepted.
func TestViewCommandRefusesAnInputNothingReads(t *testing.T) {
	root := referenceStoreWorkspace(t)
	for _, c := range []struct {
		name  string
		extra string
		code  int
	}{
		{"declared and hook read", "", 0},
		{"unknown name", "rid=1", 1},
		{"attribute no hook reads", "sales.order.unread=1", 1},
	} {
		for _, execute := range []bool{false, true} {
			args := []string{"-workspace", root, "-application", "order_entry", "-pattern", "order_entry.order_record",
				"-command", "sales.create_order", "-input", "order=ORD-1", "-input", "sales.order.order_id=ORD-1", "-format", "json"}
			if c.extra != "" {
				args = append(args, "-input", c.extra)
			}
			if execute {
				args = append(args, "-execute")
			}
			var out bytes.Buffer
			code, err := runViewCommand(args, &out)
			if err != nil || code != c.code {
				t.Fatalf("%s execute=%v: code=%d err=%v out=%s", c.name, execute, code, err, out.String())
			}
			if c.code != 0 && !strings.Contains(out.String(), "INVALID_COMMAND_INPUT") {
				t.Fatalf("%s execute=%v: out=%s", c.name, execute, out.String())
			}
		}
	}
}
