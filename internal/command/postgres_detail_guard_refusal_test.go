package command

import (
	"context"
	"errors"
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
		// Without a digest the request is what lacks something. An executor with its
		// own Saver cannot compare one, whatever the request states.
		var config *saveunit.ConfigError
		if errors.As(err, &config) {
			t.Errorf("guard %q: a missing digest is a ConfigError: %v", guard, err)
		}
		if !refused {
			continue
		}
		_, err = PostgresDataExecutor{World: world, Store: &saveunit.PostgresStore{}, Saver: &saveunit.Saver{}}.
			Execute(context.Background(), Request{Application: "desk", Capability: "desk.approve", DetailDigest: "sha256:0"})
		if !errors.As(err, &config) || config.Code != "SAVE_DETAIL_DIGEST_UNSUPPORTED" {
			t.Errorf("guard %q with its own Saver: err=%v, want SAVE_DETAIL_DIGEST_UNSUPPORTED", guard, err)
		}
	}
}
