package runtime_test

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/environment"
	"tei/internal/plugin"
	pruntime "tei/internal/plugin/runtime"
)

func TestRuntimePlanRejectsAmbiguousLockedDefinition(t *testing.T) {
	a := plugin.Definition{
		ID: cid("tei.locked"), Version: "1.0.0",
		Runtime:  plugin.Runtime{Kind: plugin.RuntimeProcess, Command: "selected-worker", Args: []string{"--selected"}, Sandbox: plugin.SandboxRequired},
		Artifact: plugin.Artifact{Digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		Provides: []plugin.Capability{{Kind: plugin.CapabilityEditorIntelligence, ID: cid("editor.locked"), Features: []environment.Feature{environment.FeatureSQLAnalysis}}},
	}
	b := a
	b.Runtime.Command = "other-worker"
	b.Runtime.Args = []string{"--other"}
	b.Artifact.Digest = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	sameArtifact := b
	sameArtifact.Artifact = a.Artifact
	newer := a
	newer.Version = "1.1.0"
	unrelated := a
	unrelated.ID = cid("tei.unrelated")
	child := plugin.Definition{ID: cid("tei.child"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}}
	parent := a
	parent.Requires = []plugin.Requirement{{Plugin: child.ID, CompatibleMajor: 1}}
	bundle := plugin.Bundle{ID: cid("tei.bundle"), Version: "1.0.0", Plugins: []plugin.Requirement{{Plugin: a.ID, CompatibleMajor: 1}}}
	direct := environment.Environment{ID: cid("prod"), Plugins: []environment.ExtensionRequirement{{ID: a.ID, CompatibleMajor: 1}}}
	viaBundle := environment.Environment{ID: direct.ID, Bundles: []environment.ExtensionRequirement{{ID: bundle.ID, CompatibleMajor: 1}}}
	both := direct
	both.Bundles = viaBundle.Bundles
	for _, tc := range []struct {
		name                       string
		env                        environment.Environment
		original, candidates, want []plugin.Definition
		mutate                     string
	}{
		{"exact", direct, []plugin.Definition{a}, []plugin.Definition{a}, []plugin.Definition{a}, ""},
		{"changed-last", direct, []plugin.Definition{a}, []plugin.Definition{a, b}, nil, ""},
		{"changed-first", direct, []plugin.Definition{a}, []plugin.Definition{b, a}, nil, ""},
		{"identical-duplicate", direct, []plugin.Definition{a}, []plugin.Definition{a, a}, nil, ""},
		{"third-different-same-artifact", direct, []plugin.Definition{a}, []plugin.Definition{a, a, sameArtifact}, nil, ""},
		{"newer", direct, []plugin.Definition{a}, []plugin.Definition{newer, a}, []plugin.Definition{a}, ""},
		{"unrelated-duplicate", direct, []plugin.Definition{a}, []plugin.Definition{unrelated, a, unrelated}, []plugin.Definition{a}, ""},
		{"missing", direct, []plugin.Definition{a}, []plugin.Definition{newer}, nil, ""},
		{"bundle", viaBundle, []plugin.Definition{a}, []plugin.Definition{a}, []plugin.Definition{a}, ""},
		{"direct-and-bundle", both, []plugin.Definition{a}, []plugin.Definition{a}, []plugin.Definition{a}, ""},
		{"bundle-duplicate", viaBundle, []plugin.Definition{a}, []plugin.Definition{a, b}, nil, ""},
		{"transitive", direct, []plugin.Definition{parent, child}, []plugin.Definition{parent, child}, []plugin.Definition{child, parent}, ""},
		{"transitive-duplicate", direct, []plugin.Definition{parent, child}, []plugin.Definition{parent, child, child}, nil, ""},
		{"wrong-lock-order", direct, []plugin.Definition{parent, child}, []plugin.Definition{parent, child}, nil, "order"},
		{"duplicate-lock-pin", direct, []plugin.Definition{a}, []plugin.Definition{a}, nil, "duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := plugin.Catalog{Plugins: tc.original, Bundles: []plugin.Bundle{bundle}}
			lock, err := plugin.BuildLock(c, []environment.Environment{tc.env})
			if err != nil {
				t.Fatalf("fixture lock: %v", err)
			}
			switch tc.mutate {
			case "order":
				pins := lock.Environments[0].Plugins
				if len(pins) != 2 {
					t.Fatal("expected two original pins")
				}
				pins[0], pins[1] = pins[1], pins[0]
			case "duplicate":
				pins := lock.Environments[0].Plugins
				if len(pins) != 1 {
					t.Fatal("expected one original pin")
				}
				lock.Environments[0].Plugins = append(pins, pins[0])
			}
			c.Plugins = tc.candidates
			resolved, resolveErr := c.ResolveEnvironmentWithLock(tc.env, lock)
			plan, planErr := pruntime.BuildPlan(c, tc.env, lock)
			if tc.want == nil {
				if !plugin.IsLockMismatch(resolveErr) || !plugin.IsLockMismatch(planErr) || !reflect.DeepEqual(resolved, plugin.ResolvedSet{}) || !reflect.DeepEqual(plan, pruntime.EnvironmentPlan{}) {
					t.Fatalf("expected lock mismatch and empty results: resolved=%+v err=%v plan=%+v err=%v", resolved, resolveErr, plan, planErr)
				}
				var detail string
				switch tc.name {
				case "identical-duplicate", "transitive-duplicate":
					detail = "identical definition fingerprints"
				case "changed-last", "changed-first", "bundle-duplicate", "third-different-same-artifact":
					detail = "different definition fingerprints"
				}
				if detail != "" && (!strings.Contains(planErr.Error(), detail) || planErr.Error() != resolveErr.Error()) {
					t.Fatalf("want %q in both diagnostics, got %v / %v", detail, resolveErr, planErr)
				}
				return
			}
			if resolveErr != nil || planErr != nil {
				t.Fatalf("valid pinned selection rejected: %v / %v", resolveErr, planErr)
			}
			if len(resolved.Plugins) != len(tc.want) || len(plan.Plugins) != len(tc.want) {
				t.Fatalf("unexpected selection: %+v / %+v", resolved, plan)
			}
			for i, w := range tc.want {
				wantID := plugin.Identity{ID: w.ID, Version: w.Version}
				p := plan.Plugins[i]
				if resolved.Plugins[i] != wantID || p.Plugin != wantID || p.Command != w.Runtime.Command || !reflect.DeepEqual(p.Args, w.Runtime.Args) || p.Artifact != w.Artifact || p.SandboxPolicy != w.Runtime.Sandbox || p.DescriptorFingerprint != lock.Environments[0].Plugins[i].Fingerprint {
					t.Fatalf("plan did not consume pinned definition: got %+v want %+v", p, w)
				}
			}
			if len(resolved.Capabilities) != 1 || len(plan.Capabilities) != 1 || resolved.Capabilities[0].Capability.ID != cid("editor.locked") || plan.Capabilities[0].Capability.ID != cid("editor.locked") || plan.Capabilities[0].Boundary != pruntime.BoundaryProcess || len(plan.Capabilities[0].Permissions) != 0 {
				t.Fatalf("unexpected capability projection: %+v / %+v", resolved.Capabilities, plan.Capabilities)
			}
		})
	}
}
