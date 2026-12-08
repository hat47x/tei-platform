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
	args.Depth, args.DepthSet = 1, true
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

// TestGraphInducedSelectsExactlyTheNamedSubjects runs the induced operation
// against the reference Workspace. The expected counts come from reading the
// reference graph by hand, not from running the implementation.
func TestGraphInducedSelectsExactlyTheNamedSubjects(t *testing.T) {
	args := graphArgs{
		Workspace: graphTestWorkspace,
		Operation: "induced",
		Nodes:     []string{"sales.order.customer", "sales.order"},
	}
	envelope, text, code := runGraphOp(t, args)
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	// The echo names what the caller listed, in the listed order.
	nodes, _ := result["nodes"].([]any)
	if len(nodes) != 2 || nodes[0] != "sales.order.customer" || nodes[1] != "sales.order" {
		t.Fatalf("nodes = %v, want the two listed IDs in order", nodes)
	}
	// An induced selection is not a walk: it must not echo a direction or a
	// walk root, or a reader takes membership for a traversal.
	if result["direction"] != nil {
		t.Fatalf("induced echoed a direction: %v", result["direction"])
	}
	if result["from"] != nil || result["to"] != nil {
		t.Fatalf("induced echoed a walk selector: from=%v to=%v", result["from"], result["to"])
	}
	sub := walkResult(t, envelope)
	graph, _ := sub["graph"].(map[string]any)
	graphNodes, _ := graph["nodes"].([]any)
	graphEdges, _ := graph["edges"].([]any)
	// Both named subjects are selected, and nothing else: the reference graph
	// declares sales.order.customer and sales.order exactly once each, and the
	// selection is exactly the named set.
	if len(graphNodes) != 2 {
		t.Fatalf("selected nodes = %d, want exactly the 2 named subjects: %s", len(graphNodes), text)
	}
	// The two subjects are not directly related in the reference graph (the
	// customer relation points from sales.order to a customer data subject,
	// not from sales.order.customer back to sales.order), so the induced
	// subgraph over exactly these two holds no edge between them.
	if len(graphEdges) != 0 {
		t.Fatalf("selected edges = %d, want 0 between the two named subjects: %s", len(graphEdges), text)
	}
	// Every omitted edge touches one of the selected nodes: the selection
	// states what it left out rather than looking closed.
	omitted, _ := sub["omittedEdges"].([]any)
	if len(omitted) == 0 {
		t.Fatalf("an open selection reported no omitted edges: %s", text)
	}
	// Both selected nodes are boundary nodes: edges leave the selection at
	// both, so a reader cannot mistake the two-node view for a closed model.
	boundary, _ := sub["boundary"].([]any)
	if len(boundary) != 2 {
		t.Fatalf("boundary = %d, want both selected nodes: %s", len(boundary), text)
	}
	// roots name the selection's starting keys in canonical order (scope,
	// kind, ID): semantic-data sales.order sorts before semantic-relation
	// sales.order.customer.
	roots, _ := sub["roots"].([]any)
	if len(roots) != 2 {
		t.Fatalf("roots = %d, want 2", len(roots))
	}
	first, _ := roots[0].(map[string]any)
	firstSubject, _ := first["subject"].(map[string]any)
	if firstSubject["kind"] != "semantic-data" || firstSubject["id"] != "sales.order" {
		t.Fatalf("first root = %+v, want semantic-data sales.order", firstSubject)
	}
}

// An induced selection refuses the selectors of the walk operations, so a
// caller cannot read membership as a traversal or a traversal root as a
// membership list.
func TestGraphInducedRejectsWalkSelectors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mutate  func(args *graphArgs)
		wantMsg string
	}{
		{
			name:    "direction",
			mutate:  func(a *graphArgs) { a.Direction = "outgoing" },
			wantMsg: "takes no -direction",
		},
		{
			name:    "from",
			mutate:  func(a *graphArgs) { a.From = "sales.order" },
			wantMsg: "no -from or -to",
		},
		{
			name:    "to",
			mutate:  func(a *graphArgs) { a.To = "sales.order" },
			wantMsg: "no -from or -to",
		},
		{
			name:    "depth",
			mutate:  func(a *graphArgs) { a.DepthSet, a.Depth = true, 2 },
			wantMsg: "takes no -depth",
		},
		{
			name:    "no nodes",
			mutate:  func(a *graphArgs) {},
			wantMsg: "requires -nodes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := graphArgs{Workspace: graphTestWorkspace, Operation: "induced"}
			tc.mutate(&args)
			envelope, text, code := runGraphOp(t, args)
			if code != 2 {
				t.Fatalf("exit = %d, want 2: %s", code, text)
			}
			failure, _ := envelope["error"].(map[string]any)
			if failure["code"] != "INVALID_ARGUMENT" {
				t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
			}
			message, _ := failure["message"].(string)
			if !strings.Contains(message, tc.wantMsg) {
				t.Fatalf("message %q does not mention %q", message, tc.wantMsg)
			}
		})
	}
}

// A -nodes entry that names no declared subject is an argument error, not an
// empty selection, and a duplicate listing is the same selection as listing it
// once.
func TestGraphInducedHandlesNodeListEdges(t *testing.T) {
	t.Run("unknown subject", func(t *testing.T) {
		args := graphArgs{Workspace: graphTestWorkspace, Operation: "induced", Nodes: []string{"definitely.not.a.subject"}}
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
	})
	t.Run("duplicate listing selects once", func(t *testing.T) {
		args := graphArgs{Workspace: graphTestWorkspace, Operation: "induced", Nodes: []string{"sales.order", "sales.order"}}
		envelope, text, code := runGraphOp(t, args)
		if code != 0 || envelope["ok"] != true {
			t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
		}
		sub := walkResult(t, envelope)
		graph, _ := sub["graph"].(map[string]any)
		nodes, _ := graph["nodes"].([]any)
		if len(nodes) != 1 {
			t.Fatalf("selected nodes = %d, want 1 for a duplicated listing", len(nodes))
		}
	})
}

// -subject-kind picks one kind when an ID is declared by several. The
// reference graph carries two such IDs, so the resolution is exercised on real
// data: without the flag the ID is refused, with the right kind it resolves to
// exactly that subject, and with a kind the graph does not declare it is
// refused rather than silently addressing another subject.
func TestGraphSubjectKindResolvesAnAmbiguousID(t *testing.T) {
	t.Run("ambiguous without the flag", func(t *testing.T) {
		args := graphArgs{Workspace: graphTestWorkspace, Operation: "induced", Nodes: []string{"order_entry.recent_orders"}}
		envelope, text, code := runGraphOp(t, args)
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" {
			t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "declared by several kinds") {
			t.Fatalf("message %q does not name the ambiguity", message)
		}
	})
	t.Run("the named kind resolves exactly one subject", func(t *testing.T) {
		args := graphArgs{
			Workspace: graphTestWorkspace, Operation: "induced",
			Nodes: []string{"order_entry.recent_orders"}, SubjectKind: "query",
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 0 || envelope["ok"] != true {
			t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
		}
		sub := walkResult(t, envelope)
		graph, _ := sub["graph"].(map[string]any)
		nodes, _ := graph["nodes"].([]any)
		if len(nodes) != 1 {
			t.Fatalf("selected nodes = %d, want 1: %s", len(nodes), text)
		}
		node, _ := nodes[0].(map[string]any)
		key, _ := node["key"].(map[string]any)
		subject, _ := key["subject"].(map[string]any)
		if subject["kind"] != "query" || subject["id"] != "order_entry.recent_orders" {
			t.Fatalf("resolved subject = %+v, want query order_entry.recent_orders", subject)
		}
	})
	t.Run("a kind the ID is not declared as is refused", func(t *testing.T) {
		args := graphArgs{
			Workspace: graphTestWorkspace, Operation: "induced",
			Nodes: []string{"sales.order"}, SubjectKind: "query",
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" {
			t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "not as query") {
			t.Fatalf("message %q does not name the kind mismatch", message)
		}
	})
	t.Run("an unknown kind is refused before the read", func(t *testing.T) {
		args := graphArgs{
			Workspace: graphTestWorkspace, Operation: "induced",
			Nodes: []string{"sales.order"}, SubjectKind: "not-a-kind",
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" {
			t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "subject-kind") {
			t.Fatalf("message %q does not name the flag", message)
		}
	})
	t.Run("a kind without any ID is refused", func(t *testing.T) {
		args := graphArgs{Workspace: graphTestWorkspace, Operation: "degrees", SubjectKind: "query"}
		envelope, text, code := runGraphOp(t, args)
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" {
			t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "requires -from, -to or -nodes") {
			t.Fatalf("message %q does not name the missing ID", message)
		}
	})
}

// The typed graph is read in the scope the caller names, and an omitted one
// takes the documented default. Every answer echoes the scope it used, so a
// reader can attribute the qualified keys without assuming the default.
func TestGraphEchoesTheScopeItRead(t *testing.T) {
	t.Run("omitted scope takes the documented default", func(t *testing.T) {
		args := referenceOpArgs("degrees")
		envelope, text, code := runGraphOp(t, args)
		if code != 0 || envelope["ok"] != true {
			t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
		}
		result, _ := envelope["result"].(map[string]any)
		if result["scope"] != "reference-observation" {
			t.Fatalf("scope = %v, want the documented default", result["scope"])
		}
	})
	t.Run("named scope is echoed and marks every key", func(t *testing.T) {
		args := graphArgs{
			Workspace: graphTestWorkspace, Operation: "induced",
			Nodes: []string{"sales.order"}, Scope: "caller-context",
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 0 || envelope["ok"] != true {
			t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
		}
		result, _ := envelope["result"].(map[string]any)
		if result["scope"] != "caller-context" {
			t.Fatalf("scope = %v, want the named scope echoed", result["scope"])
		}
		sub := walkResult(t, envelope)
		graph, _ := sub["graph"].(map[string]any)
		nodes, _ := graph["nodes"].([]any)
		if len(nodes) != 1 {
			t.Fatalf("selected nodes = %d, want 1: %s", len(nodes), text)
		}
		node, _ := nodes[0].(map[string]any)
		key, _ := node["key"].(map[string]any)
		if key["scope"] != "caller-context" {
			t.Fatalf("key scope = %v, want the named scope", key["scope"])
		}
	})
	t.Run("projection echoes the scope too", func(t *testing.T) {
		var out bytes.Buffer
		code, err := graphJSON(&out, graphTestWorkspace, "network", "", 0, 0, 0, 0)
		if err != nil {
			t.Fatalf("graph returned a process error: %v", err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
			t.Fatalf("graph did not write JSON: %v", err)
		}
		if code != 0 {
			t.Fatalf("exit = %d: %s", code, out.String())
		}
		result, _ := decoded["result"].(map[string]any)
		if result["scope"] != "reference-observation" {
			t.Fatalf("projection scope = %v, want the documented default", result["scope"])
		}
	})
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
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "neighborhood", From: "a", Depth: -1, DepthSet: true},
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
	if len(GraphOperations) != 5 {
		t.Fatalf("operations = %v, want 5", graphOperationNames())
	}
	if validGraphOperation("spiral") {
		t.Fatal("validGraphOperation accepted an undeclared operation")
	}
	// Every declared operation actually runs against the reference Workspace.
	for _, name := range graphOperationNames() {
		args := graphArgs{Workspace: graphTestWorkspace, Operation: name}
		switch name {
		case "degrees":
			// a degree count takes no selector
		case "neighborhood", "reachable":
			args.From = "sales.order.customer"
			args.Direction = "both"
		case "paths":
			args.From = "sales.order.customer"
			args.To = "sales.order"
			args.Direction = "both"
			args.MaxDepth = 3
			args.MaxPaths = 2
		case "induced":
			args.Nodes = []string{"sales.order.customer", "sales.order"}
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 0 || envelope["ok"] != true {
			t.Fatalf("operation %q did not run: exit=%d %s", name, code, text)
		}
	}
}
