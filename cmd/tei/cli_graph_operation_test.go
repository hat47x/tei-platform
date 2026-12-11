package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"tei/internal/modelref"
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
	if decoded["schemaVersion"] != "tei.cli.graph/v1" {
		t.Fatalf("walk schemaVersion = %v: %s", decoded["schemaVersion"], out.String())
	}
	return decoded, out.String(), code
}

// referenceOpArgs is the common prefix: the reference Workspace and one subject
// the reference graph declares.
func referenceOpArgs(operation string) graphArgs {
	args := graphArgs{Workspace: graphTestWorkspace, Operation: operation}
	if operation != "degrees" {
		args.SubjectKind, args.SubjectID = "semantic-relation", "sales.order.customer"
	}
	return args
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

// A degree counts resolved edges, but must also name every edge it left out.
// This isolates the shared answer path used by both Workspace and diagram reads.
func TestGraphDegreesReportsSkippedEdges(t *testing.T) {
	const scope = "degree-test"
	a := graphSubjectKey(scope, "data", "a")
	b := graphSubjectKey(scope, "data", "b")
	missing := graphSubjectKey(scope, "data", "missing")
	graph := modelref.Graph{
		Schema: "tei.modelref.v0",
		Nodes:  []modelref.Node{{Key: a}, {Key: b}},
		Edges: []modelref.Edge{
			{From: a, To: modelref.Ref{Scope: scope, Subject: b.Subject}, Relation: "reads"},
			{From: a, To: modelref.Ref{Scope: scope, Subject: missing.Subject}, Relation: "reads"},
		},
	}
	var out bytes.Buffer
	code, err := graphOperationAnswer(&out, graphArgs{Operation: "degrees"}, GraphOperationDegrees, "both", scope, graph)
	if err != nil || code != 0 {
		t.Fatalf("exit=%d err=%v: %s", code, err, out.String())
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			Result  []modelref.Degree      `json:"result"`
			Skipped []modelref.SkippedEdge `json:"skipped"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	degrees, skipped := envelope.Result.Result, envelope.Result.Skipped
	if !envelope.OK || len(degrees) != 2 || degrees[0].Key != a || degrees[0].Out != 1 ||
		degrees[0].In != 0 || degrees[1].Key != b || degrees[1].In != 1 || degrees[1].Out != 0 {
		t.Fatalf("unexpected degree counts: %s", out.String())
	}
	if len(skipped) != 1 || skipped[0].At != "edges/1" ||
		skipped[0].Issue != "missing-reference" || skipped[0].Edge.To.Subject != missing.Subject {
		t.Fatalf("missing skipped-edge evidence: %s", out.String())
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
		Nodes:     []string{"semantic-relation:sales.order.customer", "semantic-data:sales.order"},
	}
	envelope, text, code := runGraphOp(t, args)
	if code != 0 || envelope["ok"] != true {
		t.Fatalf("exit=%d ok=%v: %s", code, envelope["ok"], text)
	}
	result, _ := envelope["result"].(map[string]any)
	// The echo names what the caller listed, in the listed order.
	nodes, _ := result["nodes"].([]any)
	if len(nodes) != 2 || nodes[0] != "semantic-relation:sales.order.customer" || nodes[1] != "semantic-data:sales.order" {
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
			name:    "subject ID",
			mutate:  func(a *graphArgs) { a.SubjectID = "sales.order" },
			wantMsg: "no -subject-* or -to-subject-* flags",
		},
		{
			name:    "destination ID",
			mutate:  func(a *graphArgs) { a.ToSubjectID = "sales.order" },
			wantMsg: "no -subject-* or -to-subject-* flags",
		},
		{
			name:    "subject kind",
			mutate:  func(a *graphArgs) { a.SubjectKind = "semantic-data" },
			wantMsg: "no -subject-* or -to-subject-* flags",
		},
		{
			name:    "destination kind",
			mutate:  func(a *graphArgs) { a.ToSubjectKind = "semantic-data" },
			wantMsg: "no -subject-* or -to-subject-* flags",
		},
		{
			name:    "depth",
			mutate:  func(a *graphArgs) { a.DepthSet, a.Depth = true, 0 },
			wantMsg: "takes no -depth",
		},
		{
			name:    "no nodes",
			mutate:  func(a *graphArgs) {},
			wantMsg: "requires -nodes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := graphArgs{Workspace: "unreadable-workspace", Operation: "induced"}
			if tc.name != "no nodes" {
				args.Nodes = []string{"semantic-data:sales.order"}
			}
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

// A missing subject fails the selection. Listing the same subject twice still
// selects one node.
func TestGraphInducedHandlesNodeListEdges(t *testing.T) {
	t.Run("unknown subject", func(t *testing.T) {
		args := graphArgs{Workspace: graphTestWorkspace, Operation: "induced", Nodes: []string{"semantic-data:definitely.not.a.subject"}}
		envelope, text, code := runGraphOp(t, args)
		if code != 1 {
			t.Fatalf("exit = %d, want 1: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "SUBJECT_NOT_FOUND" {
			t.Fatalf("error.code = %v, want SUBJECT_NOT_FOUND: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "definitely.not.a.subject") {
			t.Fatalf("message %q does not name the missing subject", message)
		}
	})
	t.Run("duplicate listing selects once", func(t *testing.T) {
		args := graphArgs{Workspace: graphTestWorkspace, Operation: "induced", Nodes: []string{"semantic-data:sales.order", "semantic-data:sales.order"}}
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

// The reference graph declares the same ID under different kinds. A selector
// must identify one of those declarations explicitly.
func TestGraphSubjectKindResolvesAnAmbiguousID(t *testing.T) {
	t.Run("bare ID is refused before reading", func(t *testing.T) {
		args := graphArgs{Workspace: "unreadable-workspace", Operation: "induced", Nodes: []string{"order_entry.recent_orders"}}
		envelope, text, code := runGraphOp(t, args)
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" {
			t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "<kind>:<id>") {
			t.Fatalf("message %q does not explain the required selector", message)
		}
	})
	t.Run("the named kind resolves exactly one subject", func(t *testing.T) {
		args := graphArgs{
			Workspace: graphTestWorkspace, Operation: "induced",
			Nodes: []string{"query:order_entry.recent_orders"},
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
			Nodes: []string{"query:sales.order"},
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 1 {
			t.Fatalf("exit = %d, want 1: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "SUBJECT_NOT_FOUND" {
			t.Fatalf("error.code = %v, want SUBJECT_NOT_FOUND: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "sales.order") {
			t.Fatalf("message %q does not name the kind mismatch", message)
		}
	})
	t.Run("an unknown kind is refused before the read", func(t *testing.T) {
		args := graphArgs{
			Workspace: "unreadable-workspace", Operation: "induced",
			Nodes: []string{"not-a-kind:sales.order"},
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
		if !strings.Contains(message, "not-a-kind") {
			t.Fatalf("message %q does not name the flag", message)
		}
	})
	t.Run("a kind without any ID is refused", func(t *testing.T) {
		args := graphArgs{Workspace: "unreadable-workspace", Operation: "neighborhood", SubjectKind: "query"}
		envelope, text, code := runGraphOp(t, args)
		if code != 2 {
			t.Fatalf("exit = %d, want 2: %s", code, text)
		}
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" {
			t.Fatalf("error.code = %v, want INVALID_ARGUMENT: %s", failure["code"], text)
		}
		message, _ := failure["message"].(string)
		if !strings.Contains(message, "requires -subject-kind and -subject-id") {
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
			Nodes: []string{"semantic-data:sales.order"}, Scope: "caller-context",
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
		Workspace:   graphTestWorkspace,
		Operation:   "paths",
		Direction:   "both",
		SubjectKind: "semantic-relation", SubjectID: "sales.order.customer",
		ToSubjectKind: "semantic-data", ToSubjectID: "sales.order",
		MaxDepth: 4,
		MaxPaths: 3,
	}
	envelope, text, code := runGraphOp(t, args)
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, text)
	}
	result, _ := envelope["result"].(map[string]any)
	if result["from"] != "sales.order.customer" || result["to"] != "sales.order" {
		t.Fatalf("paths did not echo its endpoint IDs: %s", text)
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
			wantMsg: "requires -subject-kind and -subject-id",
		},
		{
			name:    "reachable without a root",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "reachable"},
			wantMsg: "requires -subject-kind and -subject-id",
		},
		{
			name:    "paths without a target",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "paths", SubjectKind: "semantic-data", SubjectID: "sales.order", MaxDepth: 1, MaxPaths: 1},
			wantMsg: "requires -to-subject-kind and -to-subject-id",
		},
		{
			name:    "paths without limits",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "paths", SubjectKind: "semantic-data", SubjectID: "a", ToSubjectKind: "semantic-data", ToSubjectID: "b"},
			wantMsg: "positive -max-depth and -max-paths",
		},
		{
			name:    "negative depth",
			args:    graphArgs{Workspace: graphTestWorkspace, Operation: "neighborhood", SubjectKind: "semantic-data", SubjectID: "a", Depth: -1, DepthSet: true},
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
			tc.args.Workspace = "unreadable-workspace"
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

// A named limit that does not belong to the operation must be rejected before
// loading the graph, even if its value is zero (the flag's default).
func TestGraphOperationRejectsUnusedLimits(t *testing.T) {
	for _, operation := range []string{"degrees", "neighborhood", "reachable", "paths", "induced"} {
		for _, limit := range []string{"depth", "max-depth", "max-paths"} {
			if operation == "neighborhood" && limit == "depth" ||
				operation == "paths" && limit != "depth" {
				continue
			}
			for _, value := range []int{0, 2} {
				args := graphArgs{Workspace: "unreadable-workspace", Operation: operation}
				switch operation {
				case "neighborhood", "reachable", "paths":
					args.SubjectKind, args.SubjectID = "semantic-data", "a"
				case "induced":
					args.Nodes = []string{"semantic-data:a"}
				}
				if operation == "paths" {
					args.ToSubjectKind, args.ToSubjectID = "semantic-data", "b"
					args.MaxDepth, args.MaxPaths = 1, 1
				}
				switch limit {
				case "depth":
					args.Depth, args.DepthSet = value, true
				case "max-depth":
					args.MaxDepth, args.MaxDepthSet = value, true
				case "max-paths":
					args.MaxPaths, args.MaxPathsSet = value, true
				}
				envelope, text, code := runGraphOp(t, args)
				failure, _ := envelope["error"].(map[string]any)
				if code != 2 || failure["code"] != "INVALID_ARGUMENT" ||
					!strings.Contains(text, "-"+limit) {
					t.Fatalf("%s with -%s %d: exit=%d: %s", operation, limit, value, code, text)
				}
			}
		}
	}
}

// Exercise the actual argument parser, not just a manually populated graphArgs.
// Explicit zero and omission must remain distinguishable at the CLI boundary.
func TestGraphCLIExplicitUnusedLimits(t *testing.T) {
	binary := sharedCLIBinary(t)
	for _, limit := range []string{"depth", "max-depth", "max-paths"} {
		t.Run(limit, func(t *testing.T) {
			cmd := exec.Command(binary, "graph", "-workspace", "unreadable-workspace",
				"-graph-op", "degrees", "-"+limit, "0")
			raw, err := cmd.Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Fatalf("want exit 2 for explicit -%s 0: err=%v output=%s", limit, err, raw)
			}
			var envelope struct {
				OK    bool `json:"ok"`
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(raw, &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.OK || envelope.Error.Code != "INVALID_ARGUMENT" ||
				!strings.Contains(envelope.Error.Message, "-"+limit) {
				t.Fatalf("unused limit was not named before reading: %s", raw)
			}
		})
	}
	// Omission is valid for degrees; the default depth is not an explicit flag.
	raw, err := exec.Command(binary, "graph", "-workspace", graphTestWorkspace,
		"-graph-op", "degrees").Output()
	if err != nil {
		t.Fatalf("degrees with omitted limits: err=%v output=%s", err, raw)
	}
	var envelope struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK {
		t.Fatalf("degrees with omitted limits: err=%v output=%s", err, raw)
	}
}

// An unknown subject is the caller's problem, not a broken Workspace: it must not
// come back as WORKSPACE_LOAD_FAILED, and it must not be guessed.
func TestGraphOperationRejectsAnUnknownSubject(t *testing.T) {
	args := referenceOpArgs("reachable")
	args.SubjectID = "definitely.not.a.subject"
	envelope, text, code := runGraphOp(t, args)
	if code != 1 {
		t.Fatalf("exit = %d, want 1: %s", code, text)
	}
	failure, _ := envelope["error"].(map[string]any)
	if failure["code"] != "SUBJECT_NOT_FOUND" {
		t.Fatalf("error.code = %v, want SUBJECT_NOT_FOUND: %s", failure["code"], text)
	}
	message, _ := failure["message"].(string)
	if !strings.Contains(message, "definitely.not.a.subject") {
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
			args.SubjectKind, args.SubjectID = "semantic-relation", "sales.order.customer"
			args.Direction = "both"
		case "paths":
			args.SubjectKind, args.SubjectID = "semantic-relation", "sales.order.customer"
			args.ToSubjectKind, args.ToSubjectID = "semantic-data", "sales.order"
			args.Direction = "both"
			args.MaxDepth = 3
			args.MaxPaths = 2
		case "induced":
			args.Nodes = []string{"semantic-relation:sales.order.customer", "semantic-data:sales.order"}
		}
		envelope, text, code := runGraphOp(t, args)
		if code != 0 || envelope["ok"] != true {
			t.Fatalf("operation %q did not run: exit=%d %s", name, code, text)
		}
	}
}
