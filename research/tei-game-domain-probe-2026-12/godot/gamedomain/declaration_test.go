package beargame_test

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/workspace"
	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// The tests above compare the probe's Go lists with upstream constants. That
// leaves a gap: the Workspace's own declarations could drift from the Go lists
// while every test still passed. This test closes it by loading the Workspace
// with the product loader and comparing the declared enumerations with upstream.
//
// It is the difference between "the probe's Go code knows six host kinds" and
// "the declaration a reader sees states six host kinds".
func TestWorkspaceDeclarationsMatchUpstream(t *testing.T) {
	root, ok := findUpstream()
	if !ok {
		t.Skipf("VS Bear Simulator checkout not reachable at %s; set VS_BEAR_REPO to compare the declarations", root)
	}
	loaded, err := workspace.Load(filepath.Join("..", "workspace"))
	if err != nil {
		t.Fatalf("the probe Workspace did not load: %v", err)
	}

	validator, err := os.ReadFile(filepath.Join(root, filepath.FromSlash("tools/dev/experiments/bot_cli_host.gd")))
	if err != nil {
		t.Fatalf("read upstream validator: %v", err)
	}
	scheduler, err := os.ReadFile(filepath.Join(root, filepath.FromSlash("tools/dev/experiments/bot_step_scheduler.gd")))
	if err != nil {
		t.Fatalf("read upstream scheduler: %v", err)
	}

	upstreamHosts, found := beargame.HostKindListIn(string(validator))
	if !found {
		t.Fatal("upstream validator no longer states a host kind list")
	}
	upstreamReasons, found := beargame.StopReasonListIn(string(scheduler))
	if !found {
		t.Fatal("upstream scheduler no longer states STOP_REASONS")
	}
	upstreamSchema, found := beargame.ScenarioSchemaIn(string(validator))
	if !found {
		t.Fatal("upstream validator no longer states SCENARIO_SCHEMA")
	}

	declared := declaredEnumerations(t, loaded)

	compareEnumeration(t, "bear.host_kind", declared["bear.host_kind"], upstreamHosts)
	compareEnumeration(t, "bear.stop_reason", declared["bear.stop_reason"], upstreamReasons)
	compareEnumeration(t, "bear.scenario_schema", declared["bear.scenario_schema"], []string{upstreamSchema})
}

// declaredEnumerations reads the value lists of the Workspace's code-typed
// aliases: type X from std.code values { ... }.
func declaredEnumerations(t *testing.T, loaded workspace.Result) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, namespace := range loaded.World.Semantics {
		for _, typ := range namespace.Types {
			if len(typ.Values) == 0 {
				continue
			}
			out[string(typ.ID)] = append([]string(nil), typ.Values...)
		}
	}
	if len(out) == 0 {
		t.Fatal("the Workspace declares no enumeration; the declarations were not read")
	}
	return out
}

func compareEnumeration(t *testing.T, id string, declared, upstream []string) {
	t.Helper()
	if declared == nil {
		t.Fatalf("the Workspace does not declare %s", id)
	}
	if len(declared) != len(upstream) {
		t.Fatalf("%s: the declaration states %d values %v; upstream states %d %v",
			id, len(declared), declared, len(upstream), upstream)
	}
	// Order matters here because both sides are written lists: a declaration
	// that holds the same values in another order is a different statement about
	// what the code checks, and drift is easier to see when the order is fixed.
	for i := range upstream {
		if declared[i] != upstream[i] {
			t.Fatalf("%s: the declaration states %v; upstream states %v", id, declared, upstream)
		}
	}
}
