package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/database/schematosemantic"
)

// writeLegacySQLiteDatabase creates the legacy system's database and returns
// its path. The tables and the foreign key come from SQLite's own catalog.
func writeLegacySQLiteDatabase(t *testing.T) string {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE orders (
			order_id INTEGER PRIMARY KEY,
			customer_id INTEGER NOT NULL REFERENCES customers(customer_id),
			total NUMERIC
		);
	`); err != nil {
		t.Fatal(err)
	}
	return dsn
}

// TestDBIntrospectFromASavedSnapshotMatchesTheLiveProjection fixes the reason
// the saved-snapshot input exists: the adoption plan is computed from a saved
// snapshot, so the model candidate has to be computable from the SAME
// snapshot. Otherwise the plan and the model it points at describe two
// different moments of the database.
//
// The expectation is taken from the live read: the projection of the saved
// snapshot must carry the same model as the projection of the database the
// snapshot came from. The provenance is the one thing that must DIFFER — a
// projection of a file is not a live introspection, and naming it one would be
// a false claim about the moment the model describes.
func TestDBIntrospectFromASavedSnapshotMatchesTheLiveProjection(t *testing.T) {
	dsn := writeLegacySQLiteDatabase(t)

	// The live projection, the snapshot that read produced saved as a file, and
	// the projection of that file. The content fingerprint covers capturedAt,
	// which has one-second resolution, so reads that straddle a second boundary
	// differ only by the clock. Read again until the live read and the snapshot
	// agree on capturedAt; a fingerprint mismatch with the same capturedAt is a
	// real failure.
	var liveResult, savedResult schematosemantic.ProjectionResult
	for attempt := 0; ; attempt++ {
		var live bytes.Buffer
		if err := runDBIntrospect(context.Background(), "sqlite", dsn, &live, true, false); err != nil {
			t.Fatalf("live db-introspect: %v", err)
		}
		liveResult = schematosemantic.ProjectionResult{}
		if err := json.Unmarshal(live.Bytes(), &liveResult); err != nil {
			t.Fatalf("the live projection is not JSON: %v", err)
		}
		if liveResult.Provenance.Source != "live-introspection" {
			t.Fatalf("the live projection says source=%q", liveResult.Provenance.Source)
		}

		var snapshot bytes.Buffer
		if err := runDBIntrospect(context.Background(), "sqlite", dsn, &snapshot, false, false); err != nil {
			t.Fatalf("db-introspect: %v", err)
		}
		snapshotPath := filepath.Join(t.TempDir(), "observed.json")
		if err := os.WriteFile(snapshotPath, snapshot.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}

		var saved bytes.Buffer
		if err := runDBIntrospectSnapshot(snapshotPath, &saved, true, false); err != nil {
			t.Fatalf("db-introspect -observed: %v", err)
		}
		savedResult = schematosemantic.ProjectionResult{}
		if err := json.Unmarshal(saved.Bytes(), &savedResult); err != nil {
			t.Fatalf("the saved-snapshot projection is not JSON: %v", err)
		}
		if liveResult.Provenance.CapturedAt == savedResult.Provenance.CapturedAt {
			break
		}
		if attempt == 9 {
			t.Fatalf("capturedAt never matched across reads: live=%q saved=%q",
				liveResult.Provenance.CapturedAt, savedResult.Provenance.CapturedAt)
		}
	}

	// The same model.
	liveModel, err := json.Marshal(liveResult.Namespace)
	if err != nil {
		t.Fatal(err)
	}
	savedModel, err := json.Marshal(savedResult.Namespace)
	if err != nil {
		t.Fatal(err)
	}
	if string(liveModel) != string(savedModel) {
		t.Fatalf("the saved snapshot projects a different model:\nlive=%s\nsaved=%s", liveModel, savedModel)
	}
	if len(savedResult.Namespace.Data) != 2 {
		t.Fatalf("data count=%d, want 2", len(savedResult.Namespace.Data))
	}
	// The provenance names the observation, and the content fingerprint is the
	// snapshot's own.
	if savedResult.Provenance.Source != schematosemantic.SavedSnapshotSource {
		t.Fatalf("the saved-snapshot projection says source=%q, want %q",
			savedResult.Provenance.Source, schematosemantic.SavedSnapshotSource)
	}
	if savedResult.Provenance.ContentFingerprint != liveResult.Provenance.ContentFingerprint {
		t.Fatalf("content fingerprint=%q, want the live one %q",
			savedResult.Provenance.ContentFingerprint, liveResult.Provenance.ContentFingerprint)
	}
}

// TestDBIntrospectFromASavedSnapshotRendersSourceThatLoads fixes the other
// half: the saved snapshot produces the same source text a live read produces,
// and that text is loadable as a Workspace.
func TestDBIntrospectFromASavedSnapshotRendersSourceThatLoads(t *testing.T) {
	dsn := writeLegacySQLiteDatabase(t)

	var snapshot bytes.Buffer
	if err := runDBIntrospect(context.Background(), "sqlite", dsn, &snapshot, false, false); err != nil {
		t.Fatalf("db-introspect: %v", err)
	}
	snapshotPath := filepath.Join(t.TempDir(), "observed.json")
	if err := os.WriteFile(snapshotPath, snapshot.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	var rendered bytes.Buffer
	if err := runDBIntrospectSnapshot(snapshotPath, &rendered, true, true); err != nil {
		t.Fatalf("db-introspect -observed -semantic-source: %v", err)
	}
	text := rendered.String()
	if !strings.Contains(text, "relation ") {
		t.Fatalf("the rendered source states no relation, so the test proves nothing:\n%s", text)
	}
	// The source says where it came from, and it is not a live introspection.
	if !strings.Contains(text, schematosemantic.SavedSnapshotSource) {
		t.Fatalf("the rendered source does not name the saved snapshot it came from:\n%s", text)
	}
	if strings.Contains(text, "live-introspection") {
		t.Fatalf("the rendered source claims a live introspection it did not make:\n%s", text)
	}

	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: snapshot_source\nformatVersion: 1\nsources:\n  - semantic\n")
	if err := os.MkdirAll(filepath.Join(root, "semantic"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "projected.tei"), rendered.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	// The workspace loader does not check a relation's keys; the validation
	// layer does. So the source is judged by what `tei validate` answers, not
	// by whether it loaded.
	var report bytes.Buffer
	code, err := validateWorkspace(&report, root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if code != 0 {
		t.Fatalf("tei validate refused the source rendered from a saved snapshot (exit %d):\n%s\n\n%s",
			code, report.String(), text)
	}
}

// TestDBIntrospectRefusesAmbiguousInputs keeps the two inputs exclusive and
// keeps the command from answering with something the caller did not ask for.
func TestDBIntrospectRefusesAmbiguousInputs(t *testing.T) {
	dsn := writeLegacySQLiteDatabase(t)
	snapshotPath := filepath.Join(t.TempDir(), "observed.json")
	if err := os.WriteFile(snapshotPath, []byte(`{"database":"legacy","tables":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	absent := filepath.Join(t.TempDir(), "absent.json")

	cases := []struct {
		name string
		run  func() error
		want string
	}{
		{
			name: "a snapshot without a projection",
			run: func() error {
				return runDBIntrospectSnapshot(snapshotPath, &bytes.Buffer{}, false, false)
			},
			want: "-semantic",
		},
		{
			name: "a snapshot that is not there",
			run: func() error {
				return runDBIntrospectSnapshot(absent, &bytes.Buffer{}, true, false)
			},
			want: "read schema snapshot",
		},
		{
			name: "a snapshot that is not JSON",
			run: func() error {
				broken := filepath.Join(t.TempDir(), "broken.json")
				if err := os.WriteFile(broken, []byte("{"), 0o644); err != nil {
					t.Fatal(err)
				}
				return runDBIntrospectSnapshot(broken, &bytes.Buffer{}, true, false)
			},
			want: "decode schema snapshot",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if err == nil {
				t.Fatal("the call was accepted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want it to name %q", err, tc.want)
			}
		})
	}

	// The exclusive inputs are a property of the command, so they are checked
	// through the real binary: a unit test of the handler cannot see which
	// inputs the command accepted.
	binary := sharedCLIBinary(t)
	both := exec.Command(binary, "db-introspect",
		"-observed", snapshotPath, "-provider", "sqlite", "-dsn", dsn, "-semantic")
	var stdout, stderr bytes.Buffer
	both.Stdout, both.Stderr = &stdout, &stderr
	err := both.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Fatalf("a connection and a snapshot together exited %v, want 2; stderr=%q", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "not both") {
		t.Fatalf("the refusal does not say the inputs are exclusive: %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("the refusal wrote to stdout: %q", stdout.String())
	}
}
