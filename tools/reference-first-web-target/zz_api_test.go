//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"regexp"
	"testing"

	"tei/internal/operations"
)

func TestZZProjection(t *testing.T) {
	root := shelfNoteWorkspace(t, "")
	api, err := operations.OperationAPIWorkspace(root, "order_entry", noteOperation)
	if err != nil {
		t.Fatal(err)
	}
	for name, schema := range api.Components.Schemas {
		raw, _ := json.Marshal(schema)
		t.Logf("%s %s", name, raw)
	}
	pattern := regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
	for _, v := range []string{"1.5", "-1.50", ".5", "5.", "+1", "-0", "007", "1e3", " 1 "} {
		_, refusal := operations.CheckInputValue("std.decimal", nil, false, v)
		t.Logf("decimal %q api=%v check=%v", v, pattern.MatchString(v), refusal == nil)
	}
	for _, v := range []string{"9:05", "09:05", "09:05:00", "09:05:00Z"} {
		_, refusal := operations.CheckInputValue("std.time", nil, false, v)
		t.Logf("time %q check=%v", v, refusal == nil)
	}
}
