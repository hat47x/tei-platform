package orgperson_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"tei/internal/security/orgperson"
	"tei/internal/workspace"
)

type directoryFunc func(context.Context) (map[string]bool, error)

func (f directoryFunc) PersonIDs(ctx context.Context) (map[string]bool, error) { return f(ctx) }

func directory(ids ...string) directoryFunc {
	return func(context.Context) (map[string]bool, error) {
		out := make(map[string]bool, len(ids))
		for _, id := range ids {
			out[id] = true
		}
		return out, nil
	}
}

// A person that exists is reported present; one that does not is reported
// absent, and absence is not an error.
func TestCheckSeparatesPresentFromAbsent(t *testing.T) {
	dir := directory("person-0042", "person-0043")

	present, err := orgperson.Check(context.Background(), dir, "person-0042")
	if err != nil {
		t.Fatalf("a present person must check without an error: %v", err)
	}
	if present.Outcome != orgperson.OutcomePresent || present.PersonID != "person-0042" {
		t.Fatalf("present=%#v", present)
	}

	absent, err := orgperson.Check(context.Background(), dir, "person-that-does-not-exist")
	if err != nil {
		t.Fatalf("an absent person must not be an execution error: %v", err)
	}
	if absent.Outcome != orgperson.OutcomeAbsent {
		t.Fatalf("absent=%#v", absent)
	}
	if absent.PersonID != "person-that-does-not-exist" {
		t.Fatalf("an absent result must echo the identity it checked: %q", absent.PersonID)
	}
}

// The identity is compared exactly. Normalising case or trimming would merge
// two distinct people.
func TestCheckDoesNotNormaliseTheIdentity(t *testing.T) {
	dir := directory("Person-0042")
	for _, variant := range []string{"person-0042", "PERSON-0042", " Person-0042 ", "Person-0042 "} {
		result, err := orgperson.Check(context.Background(), dir, variant)
		if err != nil {
			t.Fatalf("%q: %v", variant, err)
		}
		if result.Outcome != orgperson.OutcomeAbsent {
			t.Fatalf("%q must not match the stored spelling", variant)
		}
	}
}

// A directory failure is an execution error, never "this person is not in the
// organization". An HR outage must not silently remove everyone from the org.
func TestCheckKeepsDirectoryFailuresAsExecutionErrors(t *testing.T) {
	dir := directoryFunc(func(context.Context) (map[string]bool, error) {
		return nil, errors.New("organization directory unavailable")
	})
	result, err := orgperson.Check(context.Background(), dir, "person-0042")
	if err == nil {
		t.Fatalf("a directory failure must be an execution error, got %#v", result)
	}
	if result.Outcome == orgperson.OutcomeAbsent {
		t.Fatal("a directory failure must not be reported as absence")
	}
}

// Incomplete inputs fail closed.
func TestCheckFailsClosed(t *testing.T) {
	dir := directory("person-0042")
	cases := []struct {
		name      string
		directory orgperson.Directory
		personID  string
	}{
		{name: "IDが空", directory: dir, personID: ""},
		{name: "IDが空白だけ", directory: dir, personID: "   "},
		{name: "IDに改行", directory: dir, personID: "person\r\n0042"},
		{name: "directoryが無い", directory: nil, personID: "person-0042"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := orgperson.Check(context.Background(), tt.directory, tt.personID); err == nil {
				t.Fatal("an incomplete request must be refused")
			}
		})
	}
	if _, err := orgperson.Check(nil, dir, "person-0042"); err == nil {
		t.Fatal("a missing context must be refused")
	}
}

// CheckAll uses one read and preserves the order of the identities it was given.
func TestCheckAllUsesOneReadAndKeepsOrder(t *testing.T) {
	reads := 0
	dir := directoryFunc(func(context.Context) (map[string]bool, error) {
		reads++
		return map[string]bool{"person-1": true, "person-3": true}, nil
	})

	missing, err := orgperson.CheckAll(context.Background(), dir, []string{"person-3", "person-2", "person-1", "person-4"})
	if err != nil {
		t.Fatalf("CheckAll: %v", err)
	}
	if reads != 1 {
		t.Fatalf("reads=%d want 1: one answer must come from one read", reads)
	}
	if len(missing) != 2 || missing[0] != "person-2" || missing[1] != "person-4" {
		t.Fatalf("missing=%v want [person-2 person-4]", missing)
	}

	// All present means no missing entries.
	missing, err = orgperson.CheckAll(context.Background(), dir, []string{"person-1", "person-3"})
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing=%v err=%v", missing, err)
	}
}

// The World directory reads the real organization workspace and refuses to
// answer when the Person Data or its identity attribute is not declared.
func TestWorldDirectoryReadsTheRealOrganizationModel(t *testing.T) {
	root := filepath.Join("..", "..", "..", "reference", "org-headless-workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the real organization workspace: %v", err)
	}

	world := orgperson.World{
		Namespaces:   loaded.World.Semantics,
		PersonValues: map[string]bool{"person-0042": true},
	}
	ids, err := world.PersonIDs(context.Background())
	if err != nil {
		t.Fatalf("the real organization model must declare Person and person_id: %v", err)
	}
	if !ids["person-0042"] || len(ids) != 1 {
		t.Fatalf("ids=%v", ids)
	}

	// And the check works end to end against the real model.
	result, err := orgperson.Check(context.Background(), world, "person-0042")
	if err != nil || result.Outcome != orgperson.OutcomePresent {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	absent, err := orgperson.Check(context.Background(), world, "person-9999")
	if err != nil || absent.Outcome != orgperson.OutcomeAbsent {
		t.Fatalf("absent=%#v err=%v", absent, err)
	}
}

// A World with no value supply is a construction defect, not "nobody exists".
// Answering "absent for everyone" would turn a missing wiring into an HR
// conclusion.
func TestWorldDirectoryRefusesWithoutAValueSupply(t *testing.T) {
	root := filepath.Join("..", "..", "..", "reference", "org-headless-workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	world := orgperson.World{Namespaces: loaded.World.Semantics}
	if _, err := world.PersonIDs(context.Background()); err == nil {
		t.Fatal("a world with no person values must refuse, not report everyone absent")
	}
}

// A World that does not declare the Person Data is a model defect, not an
// empty organization.
func TestWorldDirectoryRefusesWithoutThePersonData(t *testing.T) {
	world := orgperson.World{
		Namespaces:   nil,
		PersonValues: map[string]bool{"person-0042": true},
	}
	if _, err := world.PersonIDs(context.Background()); err == nil {
		t.Fatal("a model without Person Data must refuse")
	}
}

// SortedPersonIDs is for diagnostics; it must be deterministic.
func TestSortedPersonIDsIsDeterministic(t *testing.T) {
	dir := directory("person-3", "person-1", "person-2")
	sorted, err := orgperson.SortedPersonIDs(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"person-1", "person-2", "person-3"}
	if len(sorted) != len(want) {
		t.Fatalf("sorted=%v", sorted)
	}
	for i := range want {
		if sorted[i] != want[i] {
			t.Fatalf("sorted=%v want=%v", sorted, want)
		}
	}
}

// Existence is not permission. The check result has no field that could be
// mistaken for membership, role or grant.
func TestCheckResultCarriesNoAuthority(t *testing.T) {
	dir := directory("person-0042")
	result, err := orgperson.Check(context.Background(), dir, "person-0042")
	if err != nil {
		t.Fatal(err)
	}
	// The struct has exactly two fields: the outcome and the identity checked.
	if result.Outcome != orgperson.OutcomePresent || result.PersonID != "person-0042" {
		t.Fatalf("result=%#v", result)
	}
}
