package sharedacceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/plugin"
	pruntime "tei/internal/plugin/runtime"
)

func migrationCredentialCandidate(revision string) Candidate {
	candidate := environmentBindingCandidate(revision)
	candidate.ID = "cand-migration-credentials"
	candidate.Intent = "開発と本番の移行用資格情報の注入先を分ける"
	candidate.Evidence = []Evidence{{Source: "environments/development/environment.tei", Note: "既存のリソースと接続先の宣言"}}
	candidate.Delta = []Operation{
		{Op: opAddMigrationCredential, Placement: "environments/development/environment.tei", MigrationCredential: &MigrationCredentialSpec{
			Environment: "development", Instance: "sales_core.dev", Scope: "cli-migration",
			ResourceID: "development.sales_core.migration_credential", Variable: "TEI_DEV_MIGRATION_DSN",
		}},
		{Op: opAddMigrationCredential, Placement: "environments/production/environment.tei", MigrationCredential: &MigrationCredentialSpec{
			Environment: "production", Instance: "sales_core.prod", Scope: "cli-migration",
			ResourceID: "production.sales_core.migration_credential", Variable: "TEI_PROD_MIGRATION_DSN",
		}},
	}
	return candidate
}

func TestMigrationCredentialAcceptancePreservesTheHostPlans(t *testing.T) {
	root := scratchWorkspace(t)
	before, err := takeSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	candidate := migrationCredentialCandidate(before.revision)
	raw := mustJSON(t, candidate)
	ev, err := evaluate(root, raw)
	if err != nil || !ev.preview.Acceptable {
		t.Fatalf("preview: %v %v", err, allDiagnostics(ev.preview))
	}
	review := buildReviewProjection(ev)
	report := renderReviewProjection(review)
	for _, name := range []string{"TEI_DEV_MIGRATION_DSN", "TEI_PROD_MIGRATION_DSN", "実効権限は未評価"} {
		if !strings.Contains(report, name) {
			t.Fatalf("review omits %s", name)
		}
	}

	decision, err := Accept(root, raw, review.ReviewFingerprint)
	if err != nil || decision.Decision != "accepted" || len(decision.EnvironmentDiff) != 4 || len(decision.SourceEdits) != 2 {
		t.Fatalf("accept: %v %+v", err, decision)
	}
	record, found, err := LookupDecision(root, decision.CandidateFingerprint)
	if err != nil || !found || record.Decision.RecordPath == "" && decision.RecordPath == "" {
		t.Fatalf("the accepted change must have a Decision record: %v", err)
	}
	for _, check := range decision.Conformance {
		if !check.Passed {
			t.Fatalf("failed conformance check %+v", check)
		}
	}
	after, err := takeSnapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	lockData, err := os.ReadFile(filepath.Join(root, ".tei", "plugin-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	var lock plugin.Lock
	if err := json.Unmarshal(lockData, &lock); err != nil {
		t.Fatal(err)
	}
	for _, target := range []snapshot{before, after} {
		for _, env := range target.loaded.World.Environments {
			if len(env.PermissionGrants) == 0 {
				t.Fatal("reference fixture lost the host grants")
			}
		}
	}
	plans := func(s snapshot) map[string]pruntime.EnvironmentPlan {
		t.Helper()
		world := s.loaded.World
		catalog := plugin.Catalog{Plugins: world.Plugins, Bundles: world.Bundles}
		out := make(map[string]pruntime.EnvironmentPlan)
		for _, env := range world.Environments {
			plan, err := pruntime.BuildPlan(catalog, env, lock)
			if err != nil {
				t.Fatal(err)
			}
			out[string(env.ID)] = plan
		}
		return out
	}
	if !reflect.DeepEqual(plans(before), plans(after)) {
		t.Fatal("the accepted CLI injection changed a host plan")
	}
}

func TestMigrationCredentialAcceptanceRejectsAmbiguityAndStaleReview(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*Candidate)
	}{
		{"shared variable", func(c *Candidate) { c.Delta[1].MigrationCredential.Variable = c.Delta[0].MigrationCredential.Variable }},
		{"shared runtime scope", func(c *Candidate) { c.Delta[0].MigrationCredential.Scope = "database-credential" }},
		{"implicit variable", func(c *Candidate) { c.Delta[0].MigrationCredential.Variable = "PGPASSWORD" }},
		{"changed resource", func(c *Candidate) {
			c.Delta[0].MigrationCredential.ResourceID = "production.sales_core.migration_credential"
		}},
		{"stale review", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := scratchWorkspace(t)
			base := revisionOfDir(t, root)
			candidate := migrationCredentialCandidate(base)
			guard := ""
			if tt.change != nil {
				tt.change(&candidate)
			} else {
				ev, err := evaluate(root, mustJSON(t, candidate))
				if err != nil || !ev.preview.Acceptable {
					t.Fatalf("could not build the original review: %v", err)
				}
				guard = buildReviewProjection(ev).ReviewFingerprint
				candidate.Delta[1].MigrationCredential.Variable = "TEI_ANOTHER_PROD_MIGRATION_DSN"
			}
			decision, err := accept(root, mustJSON(t, candidate), acceptOptions{ExpectedReviewFingerprint: guard})
			if err != nil {
				t.Fatal(err)
			}
			if decision.Decision == "accepted" || decision.SourceChanged || revisionOfDir(t, root) != base {
				t.Fatalf("the invalid acceptance changed the source: %+v", decision)
			}
		})
	}
}

func TestMigrationCredentialAcceptanceRestoresFirstEnvironmentOnConflict(t *testing.T) {
	root := scratchWorkspace(t)
	candidate := migrationCredentialCandidate(revisionOfDir(t, root))
	raw := mustJSON(t, candidate)
	ev, err := evaluate(root, raw)
	if err != nil || !ev.preview.Acceptable {
		t.Fatalf("could not build the original review: %v", err)
	}
	before := treeDigest(t, root)
	const dev = "environments/development/environment.tei"
	const prod = "environments/production/environment.tei"
	beforeEachWriteHook = func(i int, edit SourceEdit) {
		if i != 1 || edit.Path != prod {
			return
		}
		path := filepath.Join(root, filepath.FromSlash(edit.Path))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { beforeEachWriteHook = nil }()
	decision, err := Accept(root, raw, buildReviewProjection(ev).ReviewFingerprint)
	if err != nil || decision.Decision != "refused" || decision.SourceChanged ||
		!hasCode(refusalCodes(decision), "SOURCE_CHANGED_DURING_ACCEPT") {
		t.Fatalf("accept: %v %+v", err, decision)
	}
	after := treeDigest(t, root)
	if after[dev] != before[dev] || after[prod] == before[prod] || decision.RecordPath != "" {
		t.Fatal("the first write was not restored or the concurrent change was overwritten")
	}
}
