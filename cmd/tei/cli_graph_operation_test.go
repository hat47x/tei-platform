package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The graph operations are the second answer `tei graph` gives: a walk from one
// subject rather than a view of the whole graph. These tests run them against the
// reference Workspace, so a layer that stops composing is caught here.

// runGraphOp invokes the walk path and returns the decoded envelope.
func runGraphOp(t *testing.T, args graphArgs) (map[string]any, string, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := graphCommand(&out, args)
	if err != nil {
		t.Fatalf("graph returned a process error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("graph did not write JSON: %v\n%s", err, out.String())
	}
	return decoded, out.String(), code
}

// referenceOpArgs is the common prefix: the reference Workspace and one subject
// the reference graph declares.
func referenceOpArgs(operation string) graphArgs {
	return graphArgs{
		Workspace: graphTestWorkspace,
		Operation: operation,
		From:      "sales.order.customer",
	}
}

// walkResult returns result.result as a map for the operations whose document is
// an object (neighborhood, reachable, paths).
func walkResult(t *testing.T, envelope map[string]any) map[string]any {
	t.Helper()
	result, ok := envelope["result"].(map[string]any)
	if !ok {
		t.Fatalf("result is not an object: %+v", envelope)
	}
	inner, ok := result["result"].(map[string]any)
	if !ok {
		t.Fatalf("result.result is not an object for operation %v: %+v", result["operation"], result)
	}
	return inner
}

func TestGraphDegreesCountsTheReferenceGraph(t *testing.T) {
	envelope, text, code := runGraphOp(t, referenceOpArgs("degrees"))
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	if result["operation"] != "degrees" {
		t.Fatalf("operation = %v", result["operation"])
	}
	degrees, ok := result["result"].([]any)
	if !ok || len(degrees) == 0 {
		t.Fatalf("no degrees were returned: %s", text)
	}
	// Every entry names its qualified key and both counts. A degree without a
	// key would be a number nobody can attribute to a subject.
	for _, raw := range degrees {
		degree, _ := raw.(map[string]any)
		key, ok := degree["key"].(map[string]any)
		if !ok || key["scope"] == nil || key["scope"] == "" {
			t.Fatalf("degree %+v has no qualified key", degree)
		}
		for _, field := range []string{"in", "out", "selfLoops"} {
			if _, exists := degree[field]; !exists {
				t.Fatalf("degree %+v is missing %q", degree, field)
			}
		}
	}
	// degrees takes no selector, so it must not echo one.
	if result["from"] != nil {
		t.Fatalf("degrees echoed a from selector: %v", result["from"])
	}
	// Nor a direction: the count is over both, so a direction field would claim
	// a walk the operation did not make.
	if result["direction"] != nil {
		t.Fatalf("degrees echoed a direction: %v", result["direction"])
	}
}

func TestGraphNeighborhoodSelectsFromASubject(t *testing.T) {
	args := referenceOpArgs("neighborhood")
	args.Direction = "outgoing"
	args.Depth = 1
	envelope, text, code := runGraphOp(t, args)
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, text)
	}
	result, _ := envelope["result"].(map[string]any)
	if result["from"] != "sales.order.customer" || result["depth"] != float64(1) {
		t.Fatalf("selectors = from %v depth %v", result["from"], result["depth"])
	}
	sub := walkResult(t, envelope)
	graph, _ := sub["graph"].(map[string]any)
	nodes, _ := graph["nodes"].([]any)
	edges, _ := graph["edges"].([]any)
	if len(nodes) == 0 {
		t.Fatalf("the walk selected no node: %s", text)
	}
	// The selection is induced: every drawn edge has both endpoints shown.
	ids := map[string]bool{}
	for _, raw := range nodes {
		node, _ := raw.(map[string]any)
		key, _ := node["key"].(map[string]any)
		subject, _ := key["subject"].(map[string]any)
		ids[subject["kind"].(string)+"/"+subject["id"].(string)] = true
	}
	for _, raw := range edges {
		edge, _ := raw.(map[string]any)
		from, _ := edge["from"].(map[string]any)
		fromSubject, _ := from["subject"].(map[string]any)
		if !ids[fromSubject["kind"].(string)+"/"+fromSubject["id"].(string)] {
			t.Fatalf("edge source is not among the selected nodes: %+v", edge)
		}
	}
	// A walk is not a view of the whole graph, and says so.
	limits, _ := result["authorityLimits"].([]any)
	found := false
	for _, raw := range limits {
		if raw == "walk-result-is-not-a-view-of-the-whole-graph" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the walk does not state that it is not a whole-graph view: %v", limits)
	}
}

func TestGraphReachableReportsCycles(t *testing.T) {
	args := referenceOpArgs("reachable")
	args.Direction = "both"
	envelope, text, code := runGraphOp(t, args)
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, text)
	}
	reachable := walkResult(t, envelope)
	graph, _ := reachable["graph"].(map[string]any)
	nodes, _ := graph["nodes"].([]any)
	if len(nodes) == 0 {
		t.Fatalf("the closure selected no node: %s", text)
	}
	// The reference graph has a cycle; the closure must say so rather than
	// leaving a reader to assume it was acyclic.
	if reachable["cyclic"] != true {
		t.Fatalf("cyclic = %v, want true for the reference graph", reachable["cyclic"])
	}
	cycles, _ := reachable["cycles"].([]any)
	if len(cycles) == 0 {
		t.Fatal("cyclic is true but no cycle is named")
	}
}

func TestGraphPathsFindsAndTruncates(t *testing.T) {
	args := graphArgs{
		Workspace: graphTestWorkspace,
		Operation: "paths",
		Direction: "both",
		From:      "sales.order.customer",
		To:        "sales.order",
		MaxDepth:  4,
		MaxPaths:  3,
	}
	envelope, text, code := runGraphOp(t, args)
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, text)
	}
	paths := walkResult(t, envelope)
	found, _ := paths["paths"].([]any)
	wasTruncated, _ := paths["truncated"].(bool)
	// Whether the reference graph has a path is data, not a contract; what the
	// command must not do is claim completeness when it cut the search short.
	if wasTruncated && len(found) == 0 {
		t.Fatal("a truncated search reported no path at all")
	}
	if !wasTruncated && len(found) > 3 {
		t.Fatalf("paths = %d, more than the requested max-paths 3", len(found))
	}
	// A path never repeats a node: that is what makes "simple" true.
	for _, raw := range found {
		path, _ := raw.(map[string]any)
		nodes, _ := path["nodes"].([]any)
		seen := map[string]bool{}
		for _, node := range nodes {
			key, _ := node.(map[string]any)
			subject, _ := key["subject"].(map[string]any)
			id, _ := subject["id"].(string)
			if seen[id] {
				t.Fatalf("path repeats %q: %+v", id, path)
			}
			seen[id] = true
		}
		// Edges connect consecutive nodes, so a path of n nodes has n-1 edges.
		edges, _ := path["edges"].([]any)
		if len(edges) != len(nodes)-1 && !(len(nodes) == 1 && len(edges) == 1) {
			t.Fatalf("path has %d nodes and %d edges", len(nodes), len(edges))
		}
	}
}

func TestGraphOperationRejectsBadArgumentsBeforeReading(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    graphArgs
		wantMsg string
	}{
		{
			name:    "unknown operation",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "spiral"},
			wantMsg: "degrees, neighborhood, reachable, paths",
		},
		{
			name:    "neighborhood without a root",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "neighborhood"},
			wantMsg: "requires -from",
		},
		{
			name:    "reachable without a root",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "reachable"},
			wantMsg: "requires -from",
		},
		{
			name:    "paths without a target",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "paths", From: "sales.order", MaxDepth: 1, MaxPaths: 1},
			wantMsg: "requires -from and -to",
		},
		{
			name:    "paths without limits",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "paths", From: "a", To: "b"},
			wantMsg: "positive -max-depth and -max-paths",
		},
		{
			name:    "negative depth",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "neighborhood", From: "a", Depth: -1},
			wantMsg: "non-negative -depth",
		},
		{
			name:    "unknown direction",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "degrees", Direction: "sideways"},
			wantMsg: "outgoing, incoming, both",
		},
		{
			// A degree counts both directions; echoing "incoming" back would
			// read as a directional count.
			name:    "degrees with a direction",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "degrees", Direction: "incoming"},
			wantMsg: "degrees counts both directions and takes no -direction",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope, text, code := runGraphOp(t, tc.args)
			if code != 2 {
				t.Fatalf("exit = %d, want 2: %s", code, text)
			}
			failure, _ := envelope["error"].(map[string]any)
			if failure["code"] != "INVALID_ARGUMENT" {
				t.Fatalf("error.code = %v: %s", failure["code"], text)
			}
			message, _ := failure["message"].(string)
			if !strings.Contains(message, tc.wantMsg) {
				t.Fatalf("message %q does not mention %q", message, tc.wantMsg)
			}
		})
	}
}

// An unknown subject is the caller's problem, not a broken Workspace: it must not
// come back as WORKSPACE_LOAD_FAILED, and it must not be guessed.
func TestGraphOperationRejectsAnUnknownSubject(t *testing.T) {
	args := referenceOpArgs("reachable")
	args.From = "definitely.not.a.subject"
	envelope, text, code := runGraphOp(t, args)
	if code != 2 {
		t.Fatalf("exit = %d, want 2: %s", code, text)
	}
	failure, _ := envelope["error"].(map[string]any)
	if failure["code"] != "INVALID_ARGUMENT" {
		t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
	}
	message, _ := failure["message"].(string)
	if !strings.Contains(message, "no subject with ID") {
		t.Fatalf("message %q does not name the missing subject", message)
	}
}

func TestGraphDeclaredOperationsAreReachable(t *testing.T) {
	// The advertised set and the reachable set must be the same set, or a
	// caller reads a name it cannot use.
	for _, name := range graphOperationNames() {
		if !validGraphOperation(name) {
			t.Fatalf("%q is advertised but not accepted", name)
		}
	}
	if len(GraphOperations) != 4 {
		t.Fatalf("operations = %v, want 4", graphOperationNames())
	}
	if validGraphOperation("spiral") {
		t.Fatal("validGraphOperation accepted an undeclared operation")
	}
	// Every declared operation actually runs against the reference Workspace.
	for _, name := range graphOperationNames() {
		args := referenceOpArgs(name)
		if name != "degrees" { // a degree count takes no direction
			args.Direction = "both"
		}
		if name == "paths" {
			args.To = "sales.order"
			args.MaxDepth = 3
			args.MaxPaths = 2
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 0 || envelope["ok"] != true {
			t.Fatalf("operation %q did not run: exit=%d %s", name, code, text)
		}
	}
}
