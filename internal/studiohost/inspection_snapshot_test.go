package studiohost

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/sourceindex"
)

// The expected snapshot compares World and Source Index as one observation.
// It is a read-only freshness check, never an acceptance or write grant.
func TestInspectSubjectAtSnapshotRejectsMissingAndStaleEvidence(t *testing.T) {
	h, err := NewReadOnly([]string{filepath.Join("..", "..", "reference", "workspace")})
	if err != nil {
		t.Fatal(err)
	}
	catalog := h.CatalogWorkspace("workspace-1", "")
	if !catalog.OK || catalog.Value == nil || len(catalog.Value.Entries) == 0 {
		t.Fatalf("reference fixture lacks an inspectable subject: %+v", catalog)
	}
	subject := catalog.Value.Entries[0].Subject
	before := h.InspectSubject("workspace-1", subject.Kind, subject.ID)
	if !before.OK || before.Value == nil || before.Value.SnapshotFingerprint == "" {
		t.Fatalf("missing current inspection fingerprint: %+v", before)
	}
	unchanged := h.InspectSubjectAtSnapshot("workspace-1", subject.Kind,
		subject.ID, before.Value.SnapshotFingerprint)
	if !unchanged.OK || unchanged.Value == nil ||
		unchanged.Value.SnapshotFingerprint != before.Value.SnapshotFingerprint ||
		unchanged.Value.Effect != "read-only" {
		t.Fatalf("current snapshot was not read-only and accepted: %+v", unchanged)
	}
	missing := h.InspectSubjectAtSnapshot("workspace-1", subject.Kind, subject.ID, "")
	if missing.OK || missing.Failure == nil ||
		missing.Failure.Code != "SNAPSHOT_REQUIRED" ||
		missing.Failure.EffectUnknown {
		t.Fatalf("freshness precondition silently optional: %+v", missing)
	}
	staleToken := "sha256:" + strings.Repeat("0", 64)
	if staleToken == before.Value.SnapshotFingerprint {
		staleToken = "sha256:" + strings.Repeat("f", 64)
	}
	stale := h.InspectSubjectAtSnapshot("workspace-1", subject.Kind, subject.ID, staleToken)
	if stale.OK || stale.Failure == nil ||
		stale.Failure.Code != "STALE_SNAPSHOT" ||
		stale.Failure.Kind != "business_rejection" ||
		stale.Failure.Retryable != "not_retryable" || stale.Failure.EffectUnknown {
		t.Fatalf("stale Source/World snapshot not rejected as a zero-effect read: %+v", stale)
	}
	unlisted := h.InspectSubjectAtSnapshot("workspace-2", subject.Kind, subject.ID, "")
	if unlisted.OK || unlisted.Failure == nil ||
		unlisted.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
		t.Fatalf("allowlist was bypassed by snapshot check: %+v", unlisted)
	}
}

type snapshotInspectionService struct {
	result operations.SubjectInspection
	calls  *int
}

func (s snapshotInspectionService) Inspect(_ sourceindex.Subject) (operations.SubjectInspection, error) {
	(*s.calls)++
	return s.result, nil
}

// A Host-selected Inspector may cache its ordinary Inspect response. It must
// not claim a CURRENT snapshot by comparing one cached response to itself.
func TestSelectedInspectorWithoutCurrentReadRejectsSnapshot(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	baseline, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	catalog := baseline.CatalogWorkspace("workspace-1", "")
	if !catalog.OK || catalog.Value == nil || len(catalog.Value.Entries) == 0 {
		t.Fatalf("missing fixture subjects: %+v", catalog)
	}
	subject := catalog.Value.Entries[0].Subject
	observed := baseline.InspectSubject("workspace-1", subject.Kind, subject.ID)
	if !observed.OK || observed.Value == nil || observed.Value.SnapshotFingerprint == "" {
		t.Fatalf("missing fixture inspection: %+v", observed)
	}
	calls := 0
	selected, err := NewReadOnlyWithFactory([]string{root}, func(string) (RootServices, error) {
		return RootServices{Inspection: snapshotInspectionService{
			result: *observed.Value, calls: &calls,
		}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	unconditional := selected.InspectSubject("workspace-1", subject.Kind, subject.ID)
	if !unconditional.OK || unconditional.Value == nil || calls != 1 {
		t.Fatalf("ordinary selected Inspect changed: %+v calls=%d", unconditional, calls)
	}
	for _, expected := range []string{observed.Value.SnapshotFingerprint, "sha256:" + strings.Repeat("f", 64)} {
		atSnapshot := selected.InspectSubjectAtSnapshot("workspace-1", subject.Kind, subject.ID, expected)
		if atSnapshot.OK || atSnapshot.Value != nil || atSnapshot.Failure == nil ||
			atSnapshot.Failure.Code != "SNAPSHOT_UNSUPPORTED" ||
			atSnapshot.Failure.Kind != "business_rejection" ||
			atSnapshot.Failure.Retryable != "not_retryable" || atSnapshot.Failure.EffectUnknown {
			t.Fatalf("cached Inspector was used as a current Source read: %+v", atSnapshot)
		}
	}
	if calls != 1 {
		t.Fatalf("snapshot precondition fell back to cached ordinary Inspect: calls=%d", calls)
	}
}

// This test service actually re-reads the current authoritative workspace on
// each conditional call; the interface alone is not independent provenance.
type sourceResolvingInspectionService struct {
	root  string
	calls *int
}

func (s sourceResolvingInspectionService) Inspect(subject sourceindex.Subject) (operations.SubjectInspection, error) {
	(*s.calls)++
	return operations.InspectSubject(s.root, subject)
}

func (s sourceResolvingInspectionService) InspectAtSnapshot(subject sourceindex.Subject, expectedSnapshot string) (operations.SubjectInspection, error) {
	(*s.calls)++
	return operations.InspectSubjectWithOptions(s.root, subject,
		operations.InspectOptions{ExpectedFingerprint: expectedSnapshot})
}

type staleProjectionSnapshotService struct {
	snapshotInspectionService
}

func (s staleProjectionSnapshotService) InspectAtSnapshot(_ sourceindex.Subject, _ string) (operations.SubjectInspection, error) {
	(*s.calls)++
	return s.result, nil
}

// An opt-in interface alone does not authorize a Provider to return a
// projection for a different token. The Host still checks its result.
func TestSelectedSnapshotAwareInspectorRejectsWrongReturnedVersion(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	baseline, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	catalog := baseline.CatalogWorkspace("workspace-1", "")
	if !catalog.OK || catalog.Value == nil || len(catalog.Value.Entries) == 0 {
		t.Fatalf("missing fixture subjects: %+v", catalog)
	}
	subject := catalog.Value.Entries[0].Subject
	observed := baseline.InspectSubject("workspace-1", subject.Kind, subject.ID)
	if !observed.OK || observed.Value == nil {
		t.Fatalf("missing fixture inspection: %+v", observed)
	}
	calls := 0
	selected, err := NewReadOnlyWithFactory([]string{root}, func(string) (RootServices, error) {
		return RootServices{Inspection: staleProjectionSnapshotService{
			snapshotInspectionService{result: *observed.Value, calls: &calls},
		}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wrong := "sha256:" + strings.Repeat("0", 64)
	if wrong == observed.Value.SnapshotFingerprint {
		wrong = "sha256:" + strings.Repeat("f", 64)
	}
	result := selected.InspectSubjectAtSnapshot("workspace-1", subject.Kind, subject.ID, wrong)
	if result.OK || result.Value != nil || result.Failure == nil ||
		result.Failure.Code != "STALE_SNAPSHOT" ||
		result.Failure.Kind != "business_rejection" ||
		result.Failure.Retryable != "not_retryable" ||
		result.Failure.EffectUnknown || calls != 1 {
		t.Fatalf("selected Provider returned the wrong version as current: %+v calls=%d", result, calls)
	}
}
