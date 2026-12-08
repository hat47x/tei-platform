package main

import (
	"testing"
)

func TestCompletion(t *testing.T) {
	root := workspaceRoot(t)
	uri := workspaceFileURI(t, "semantic/sales/order.tei")
	s := &server{workspace: root, docs: map[string]*document{}}
	open := mustJSON(t, map[string]any{"textDocument": map[string]any{
		"uri": uri, "version": 1, "text": "sales.or",
	}})
	s.didOpen(open)

	result, err := s.completion(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 0, "character": 8},
	}))
	if err != nil {
		t.Fatalf("completion: %v", err)
	}
	items := result.([]completionItem)
	if len(items) == 0 {
		t.Fatal("completion returned no items")
	}
	found := false
	for _, item := range items {
		if item.Label == "sales.order" {
			found = true
		}
		if len(item.Label) < len("sales.or") || item.Label[:len("sales.or")] != "sales.or" {
			t.Fatalf("completion label %q does not start with prefix", item.Label)
		}
	}
	if !found {
		t.Fatal("completion did not contain sales.order")
	}
	if len(items) > 100 {
		t.Fatalf("completion returned %d items, cap is 100", len(items))
	}

	empty, err := s.completion(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 0, "character": 0},
	}))
	if err != nil {
		t.Fatalf("empty prefix completion: %v", err)
	}
	if got := len(empty.([]completionItem)); got != 0 {
		t.Fatalf("empty prefix returned %d items, want 0", got)
	}
}
