package command

import (
	"context"
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// A declared detail guard the executor cannot satisfy is refused before the
// store is used: the empty store here would fail differently if it were reached.
func TestPostgresExecutorRefusesADetailGuardItCannotCompare(t *testing.T) {
	for guard, refused := range map[semantic.DetailGuardKind]bool{semantic.DetailGuardDigest: true, "": false} {
		world := ir.World{Semantics: []semantic.Namespace{{Capabilities: []semantic.Capability{{
			ID: "desk.approve", DetailGuard: guard,
			Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "desk.request"},
		}}}}}
		_, err := PostgresDataExecutor{World: world, Store: &saveunit.PostgresStore{}}.
			Execute(context.Background(), Request{Application: "desk", Capability: "desk.approve"})
		// Without the guard this bare world still fails, for another reason.
		if err == nil || strings.Contains(err.Error(), `detailGuard "digest"`) != refused {
			t.Errorf("guard %q: err=%v, want refused for the guard=%v", guard, err, refused)
		}
	}
}
