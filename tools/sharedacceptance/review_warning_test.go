package sharedacceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// Changing required creates a warning on a nullable column. The second
// mapping already disagrees with its semantic width before this change.
func TestStudioRequiredCandidateReviewSeparatesWarningsFromRefusals(t *testing.T) {
	for _, tc := range []struct {
		name       string
		key        string
		acceptable bool
	}{
		{"warnings only", "schema_version", true},
		{"warnings and an error", "missing", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := requiredAuthoringWorkspace(t)
			writeFile(t, filepath.Join(root, "tei.workspace.yaml"),
				"workspace: studio_reader\nformatVersion: 1\nsources:\n  - semantic\n  - databases\nlanguages:\n  - tei.authoring/v1\n")
			writeFile(t, filepath.Join(root, "semantic/studio/code.tei"),
				"namespace studio\n\ndata Code {\n    attribute token type std.text max-length 3\n}\n")
			db := filepath.Join(root, "databases/studio-core")
			writeFile(t, filepath.Join(db, "database.tei"),
				"database studio_core {\n    kind relational\n    ownership managed-here\n    uses semantic studio\n}\n")
			writeFile(t, filepath.Join(db, "persistence/response.tei"), `persist studio_core.response {
    database studio_core
    semantic studio.inspection_response
    table public.responses
    column studio.inspection_response.schema_version -> schema_version storage varchar required
    column studio.inspection_response.snapshot_fingerprint -> fingerprint storage varchar optional
    primary-key studio.inspection_response.`+tc.key+"\n}\n")
			writeFile(t, filepath.Join(db, "persistence/code.tei"), `persist studio_core.code {
    database studio_core
    semantic studio.code
    table public.codes
    column studio.code.token -> token storage varchar(2) required
    primary-key studio.code.token
}
`)
			before := treeDigest(t, root)
			yes := true
			raw := mustJSON(t, requiredCandidate(revisionOfDir(t, root), &yes))
			review, err := Review(root, raw)
			if err != nil || review.Preview.Acceptable != tc.acceptable {
				t.Fatalf("review: %v, diagnostics: %+v", err, allDiagnostics(review.Preview))
			}
			assertTreeUnchanged(t, before, treeDigest(t, root))
			const required = "REQUIRED_NOT_CARRIED_BY_STORAGE"
			const width = "VARCHAR_WIDTH_CORRESPONDENCE"
			a3 := reviewSection(t, review.Projection, "A3")
			for _, code := range []string{required, width} {
				if !sectionContains(a3, "warning: "+code) || strings.Count(review.Text, code) != 1 {
					t.Fatalf("expected one warning %s before Accept: %+v", code, a3)
				}
			}
			if !strings.Contains(a3.Note, "validate warning:") || !strings.Contains(a3.Note, "保存を妨げない警告") ||
				!strings.Contains(a3.Summary, "error ") || !strings.Contains(a3.Summary, "warning 2件") {
				t.Fatalf("A3 must separate warning from refusal: note=%q summary=%q", a3.Note, a3.Summary)
			}
			warnings := review.Preview.ValidationWarnings
			const existing = "変更前から存在する警告"
			if len(warnings) != 2 || warnings[0].Code != required || warnings[1].Code != width ||
				strings.Contains(warnings[0].Message, existing) || !strings.Contains(warnings[1].Message, existing) ||
				!strings.Contains(warnings[0].Message, "allows NULL") || !strings.Contains(warnings[1].Message, "varchar(2)") ||
				!strings.Contains(warnings[1].Message, "max-length 3") || warnings[1].Subject != "persistence-mapping:studio_core.code" {
				t.Fatalf("new and pre-existing warnings are not distinguished: %+v", warnings)
			}
			decision, err := Accept(root, raw, review.Projection.ReviewFingerprint)
			if err != nil || decision.SourceChanged != tc.acceptable {
				t.Fatalf("accept: %v, decision: %+v", err, decision)
			}
			if !tc.acceptable {
				if decision.Decision != "refused" || len(decision.Refusals) != 1 || decision.Refusals[0].Code != "PERSISTENCE_PRIMARY_KEY_UNMAPPED_ATTRIBUTE" {
					t.Fatalf("only the unmapped key should block saving: %+v", decision.Refusals)
				}
				assertTreeUnchanged(t, before, treeDigest(t, root))
				return
			}
			if decision.Decision != "accepted" || len(decision.Refusals) != 0 || !inspectedRequired(t, root) {
				t.Fatalf("warning stopped a valid edit: %+v", decision)
			}
			after := treeDigest(t, root)
			for path, hash := range before {
				if path != authoringRequiredFile && after[path] != hash {
					t.Fatalf("saving required changed %s", path)
				}
			}
		})
	}
}

// A stale candidate stops at base-revision, so validate never runs: it must
// not carry ValidationWarnings from a still-born evaluation. Accepting it
// refuses and leaves the Source untouched.
func TestStaleCandidateDoesNotReportValidationWarnings(t *testing.T) {
	root, _ := requiredAuthoringWorkspace(t)
	writeFile(t, filepath.Join(root, "tei.workspace.yaml"),
		"workspace: studio_reader\nformatVersion: 1\nsources:\n  - semantic\n  - databases\nlanguages:\n  - tei.authoring/v1\n")
	writeFile(t, filepath.Join(root, "semantic/studio/code.tei"),
		"namespace studio\n\ndata Code {\n    attribute token type std.text max-length 3\n}\n")
	db := filepath.Join(root, "databases/studio-core")
	writeFile(t, filepath.Join(db, "database.tei"),
		"database studio_core {\n    kind relational\n    ownership managed-here\n    uses semantic studio\n}\n")
	writeFile(t, filepath.Join(db, "persistence/response.tei"), `persist studio_core.response {
    database studio_core
    semantic studio.inspection_response
    table public.responses
    column studio.inspection_response.schema_version -> schema_version storage varchar required
    column studio.inspection_response.snapshot_fingerprint -> fingerprint storage varchar optional
    primary-key studio.inspection_response.schema_version
}
`)
	writeFile(t, filepath.Join(db, "persistence/code.tei"), `persist studio_core.code {
    database studio_core
    semantic studio.code
    table public.codes
    column studio.code.token -> token storage varchar(2) required
    primary-key studio.code.token
}
`)
	before := treeDigest(t, root)
	yes := true
	raw := mustJSON(t, requiredCandidate(revisionOfDir(t, root), &yes))
	review, err := Review(root, raw)
	if err != nil || !review.Preview.Acceptable || len(review.Preview.ValidationWarnings) != 2 {
		t.Fatalf("review: %v warnings=%+v", err, review.Preview.ValidationWarnings)
	}
	decision, err := Accept(root, raw, review.Projection.ReviewFingerprint)
	if err != nil || decision.Decision != "accepted" || !decision.SourceChanged {
		t.Fatalf("accepting the warning-only candidate: %v %+v", err, decision)
	}
	after := treeDigest(t, root)
	if after[authoringRequiredFile] == before[authoringRequiredFile] {
		t.Fatal("the accepted candidate did not advance the source revision")
	}

	stale, err := Review(root, raw)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Preview.Acceptable || stale.Preview.Stale == nil || len(stale.Preview.ValidationWarnings) != 0 {
		t.Fatalf("stale candidate must stop before validate: acceptable=%v stale=%v warnings=%+v",
			stale.Preview.Acceptable, stale.Preview.Stale != nil, stale.Preview.ValidationWarnings)
	}
	staleDecision, err := Accept(root, raw, stale.Projection.ReviewFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if staleDecision.Decision != "refused" || staleDecision.SourceChanged {
		t.Fatalf("stale decision=%+v", staleDecision)
	}
	assertTreeUnchanged(t, after, treeDigest(t, root))
}
