//go:build !studio_generated

package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// These tests fix what the opt-in write composition does and refuses. They are
// written from the statements in write_composition.go, not from its behaviour:
// the point is to say what a Host may compose, so a future change that quietly
// widens the surface fails here.
//
// The rule under test is one workspace only. The host's ExecutionService
// interface receives an application and a capability but no workspace root, so
// one composed service is shared by every allowed root. Building it from one
// workspace's World while another root is allowed would write through the wrong
// model.

func referenceWorkspace(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "standard-crud", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// TestNoDSNComposesNothing fixes the read-only default: without -write-dsn the
// Studio composes no write service, so a derived write answers
// EXECUTION_UNSERVICEABLE rather than appearing to have run.
func TestNoDSNComposesNothing(t *testing.T) {
	service, closer, err := composeWriteService(context.Background(), "", "", []string{referenceWorkspace(t)})
	if err != nil {
		t.Fatalf("an empty DSN is not an error: %v", err)
	}
	if service != nil {
		t.Fatal("an empty DSN must compose no write service")
	}
	if closer != nil {
		t.Fatal("an empty DSN must return no closer")
	}
}

// TestTwoWorkspacesAreRefused fixes the multi-root refusal: one shared service
// cannot honestly serve two models, so the Host refuses the configuration
// instead of writing through the wrong one.
func TestTwoWorkspacesAreRefused(t *testing.T) {
	_, _, err := composeWriteService(context.Background(),
		"postgres://example/never-dialled", "",
		[]string{referenceWorkspace(t), referenceWorkspace(t)})
	if err == nil {
		t.Fatal("two workspaces with a write DSN must be refused")
	}
	if !strings.Contains(err.Error(), "exactly one -workspace") {
		t.Fatalf("the refusal must name the rule: %v", err)
	}
}

// TestZeroWorkspacesAreRefused fixes the same rule from the other side: a write
// DSN with no workspace has no model to write through.
func TestZeroWorkspacesAreRefused(t *testing.T) {
	_, _, err := composeWriteService(context.Background(), "postgres://example/never-dialled", "", nil)
	if err == nil {
		t.Fatal("a write DSN with no workspace must be refused")
	}
	if !strings.Contains(err.Error(), "exactly one -workspace") {
		t.Fatalf("the refusal must name the rule: %v", err)
	}
}

// TestAnUnreachableDSNFailsAtComposition fixes that the connection is checked
// where the Host composes it, not when a user first presses a write button. The
// DSN here points at a port nothing listens on, so the Ping fails fast.
func TestAnUnreachableDSNFailsAtComposition(t *testing.T) {
	_, _, err := composeWriteService(context.Background(),
		"postgres://user:pass@127.0.0.1:1/never?sslmode=disable&connect_timeout=2", "",
		[]string{referenceWorkspace(t)})
	if err == nil {
		t.Fatal("an unreachable DSN must fail at composition")
	}
}
