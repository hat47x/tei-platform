//go:build !tei_order_only && !tei_repair_only

package main

import (
	"strings"
	"testing"
)

func TestWriterContinuity(t *testing.T) {
	w := writerContinuity{serial: 2}
	if !w.notice(eventKey("sid", "one")) || w.allows(1, "editor", "one") || !w.allows(2, "viewer", "two") {
		t.Fatal("logout must affect its session only")
	}
	if !w.notice(eventKey("sub", "viewer")) || w.allows(2, "viewer", "two") {
		t.Fatal("revocation missed a login begun before disable")
	}
	w.serial++
	ticket := w.serial
	if !w.allows(ticket, "viewer", "three") {
		t.Fatal("fresh login remained retired")
	}
	seal := strings.Repeat("a", 64)
	if !w.notice("clock:6:"+seal) || !w.notice("clock:5:"+strings.Repeat("b", 64)) || w.generation != 6 || w.seal != seal {
		t.Fatal("clock regressed")
	}
	w.close()
	w.serial++
	if w.allows(ticket, "viewer", "three") || !w.allows(w.serial, "viewer", "four") || w.generation != 6 {
		t.Fatal("old ticket crossed a connection gap or clock was lost")
	}
	for _, bad := range []string{"", "clock:0:" + seal, "clock:9:x", "sid:", "other:event"} {
		if w.notice(bad) {
			t.Fatal("invalid event accepted")
		}
	}
}
