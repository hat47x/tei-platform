package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/releaseplan"
)

// The expected values below are written from the staged migration design, not
// by running the command and recording what it printed: a nullable column is
// expand, dropping a column is contract, and adding a unique constraint to a
// table that already holds violating rows needs those rows written.

func writeSnapshotFile(t *testing.T, dir, name string, snapshot physical.SchemaSnapshot) string {
	t.Helper()
	path := filepath.Join(dir, name)
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

// changeClassFixture is the pair of snapshots the command judges: the actual
// database has orders with only order_id; the desired database adds a nullable
// note column, drops the legacy column, and adds a unique constraint on
// external_id.
type changeClassFixture struct {
	desired physical.SchemaSnapshot
	actual  physical.SchemaSnapshot
}

func newChangeClassFixture() changeClassFixture {
	actualTable := physical.Table{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "order_id", PhysicalType: "pg_catalog.int8", Nullable: false},
			{Name: "external_id", PhysicalType: "pg_catalog.varchar", Nullable: true},
			{Name: "legacy", PhysicalType: "pg_catalog.text", Nullable: true},
		},
		PrimaryKey: []string{"order_id"},
	}
	desiredTable := physical.Table{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "order_id", PhysicalType: "pg_catalog.int8", Nullable: false},
			{Name: "external_id", PhysicalType: "pg_catalog.varchar", Nullable: true},
			{Name: "note", PhysicalType: "pg_catalog.text", Nullable: true},
		},
		PrimaryKey: []string{"order_id"},
		UniqueConstraints: []physical.UniqueConstraint{
			{Name: "orders_external_id_key", Columns: []string{"external_id"}},
		},
	}
	return changeClassFixture{
		desired: physical.SchemaSnapshot{Database: core.MustCanonicalID("sales_core"), Tables: []physical.Table{desiredTable}},
		actual:  physical.SchemaSnapshot{Database: core.MustCanonicalID("sales_core"), Tables: []physical.Table{actualTable}},
	}
}

func TestChangeClassificationJudgesTheSnapshotPair(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	fixture := newChangeClassFixture()
	desiredPath := writeSnapshotFile(t, dir, "desired.json", fixture.desired)
	actualPath := writeSnapshotFile(t, dir, "actual.json", fixture.actual)

	out, err := exec.Command(binary, "change-classification",
		"-desired", desiredPath, "-actual", actualPath).Output()
	if err != nil {
		t.Fatalf("change-classification failed: %v", err)
	}
	var response struct {
		SchemaVersion   string `json:"schemaVersion"`
		DiffFingerprint string `json:"diffFingerprint"`
		Effect          string `json:"effect"`
		Database        string `json:"database"`
		Assessments     []struct {
			Class           string `json:"class"`
			DataMigration   string `json:"dataMigration"`
			Destructiveness string `json:"destructiveness"`
			Reason          string `json:"reason"`
			Change          struct {
				Kind  string `json:"kind"`
				Table string `json:"table"`
			} `json:"change"`
		} `json:"assessments"`
		UndeterminedCount  int `json:"undeterminedCount"`
		DataMigrationCount int `json:"dataMigrationCount"`
		FactSources        struct {
			ObservedConstraintData bool `json:"observedConstraintData"`
		} `json:"factSources"`
		Limits struct {
			Judged    []string `json:"judged"`
			NotJudged []string `json:"notJudged"`
		} `json:"limits"`
	}
	if err := json.Unmarshal(out, &response); err != nil {
		t.Fatalf("decode response: %v\n%s", err, out)
	}

	if response.SchemaVersion != "tei.cli.change-classification/v0" {
		t.Fatalf("schemaVersion=%q", response.SchemaVersion)
	}
	if response.Database != "sales_core" {
		t.Fatalf("database=%q", response.Database)
	}
	if !strings.HasPrefix(response.DiffFingerprint, "sha256:") {
		t.Fatalf("diffFingerprint=%q", response.DiffFingerprint)
	}
	if response.FactSources.ObservedConstraintData {
		t.Fatal("no -observation was given, so no existing rows were counted")
	}
	// The command says what it does not establish, in the response itself.
	if len(response.Limits.NotJudged) == 0 || len(response.Limits.Judged) == 0 {
		t.Fatalf("limits=%#v", response.Limits)
	}
	if !strings.Contains(response.Effect, "read-only") {
		t.Fatalf("effect=%q", response.Effect)
	}

	// Expected from the design, per change kind.
	want := map[string]struct {
		class           releaseplan.ChangeClassification
		data            string
		destructiveness string
	}{
		"add-column":            {releaseplan.ChangeClassExpand, "not-required", "keeps-stored-values"},
		"drop-column":           {releaseplan.ChangeClassContract, "not-required", "loses-stored-values"},
		"add-unique-constraint": {releaseplan.ChangeClassContract, "undetermined", "keeps-stored-values"},
	}
	got := map[string]struct{ class, data, destructiveness string }{}
	for _, assessment := range response.Assessments {
		got[assessment.Change.Kind] = struct{ class, data, destructiveness string }{
			class: string(assessment.Class), data: assessment.DataMigration, destructiveness: assessment.Destructiveness,
		}
		if assessment.Reason == "" {
			t.Errorf("%s has no reason: %#v", assessment.Change.Kind, assessment)
		}
	}
	for kind, expected := range want {
		actual, ok := got[kind]
		if !ok {
			t.Fatalf("%s was not judged; got %v", kind, got)
		}
		if actual.class != string(expected.class) {
			t.Errorf("%s class=%q, want %q", kind, actual.class, expected.class)
		}
		if actual.data != expected.data {
			t.Errorf("%s dataMigration=%q, want %q", kind, actual.data, expected.data)
		}
		if actual.destructiveness != expected.destructiveness {
			t.Errorf("%s destructiveness=%q, want %q", kind, actual.destructiveness, expected.destructiveness)
		}
	}
	// Without an observation the constraint's data question is unanswered, so
	// the report says so rather than counting it as needing nothing.
	if response.DataMigrationCount != 1 {
		t.Fatalf("dataMigrationCount=%d, want 1 (the unobserved unique constraint)", response.DataMigrationCount)
	}
	if response.UndeterminedCount != 0 {
		t.Fatalf("undeterminedCount=%d: the classes are all known even when one data question is not", response.UndeterminedCount)
	}
}

func TestChangeClassificationWithoutObservationDoesNotAssumeEmptyTables(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	fixture := newChangeClassFixture()
	out, err := exec.Command(binary, "change-classification",
		"-desired", writeSnapshotFile(t, dir, "desired.json", fixture.desired),
		"-actual", writeSnapshotFile(t, dir, "actual.json", fixture.actual)).Output()
	if err != nil {
		t.Fatalf("change-classification failed: %v", err)
	}
	var response struct {
		Assessments []struct {
			DataMigration     string `json:"dataMigration"`
			ObservedRowsKnown bool   `json:"observedRowsKnown"`
		} `json:"assessments"`
	}
	if err := json.Unmarshal(out, &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, assessment := range response.Assessments {
		if assessment.ObservedRowsKnown {
			t.Fatalf("an unobserved run claimed a known row count: %#v", assessment)
		}
	}
}

func TestChangeClassificationReadsAnObservation(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	fixture := newChangeClassFixture()

	observation := postgres.SchemaObservation{
		Snapshot: fixture.actual,
		ConstraintData: []postgres.ConstraintDataCheck{{
			Kind: "unique-constraint", Table: "public.orders", Columns: []string{"external_id"},
			Observed: true, DuplicateRows: 4,
		}},
	}
	observationPath := filepath.Join(dir, "observation.json")
	raw, err := json.Marshal(observation)
	if err != nil {
		t.Fatalf("marshal observation: %v", err)
	}
	if err := os.WriteFile(observationPath, raw, 0o600); err != nil {
		t.Fatalf("write observation: %v", err)
	}

	out, err := exec.Command(binary, "change-classification",
		"-desired", writeSnapshotFile(t, dir, "desired.json", fixture.desired),
		"-actual", writeSnapshotFile(t, dir, "actual.json", fixture.actual),
		"-observation", observationPath).Output()
	if err != nil {
		t.Fatalf("change-classification failed: %v", err)
	}
	var response struct {
		Assessments []struct {
			Class             string `json:"class"`
			DataMigration     string `json:"dataMigration"`
			ObservedRows      int64  `json:"observedRows"`
			ObservedRowsKnown bool   `json:"observedRowsKnown"`
			Change            struct {
				Kind string `json:"kind"`
			} `json:"change"`
		} `json:"assessments"`
		DataMigrationCount int `json:"dataMigrationCount"`
		FactSources        struct {
			ObservedConstraintData bool `json:"observedConstraintData"`
		} `json:"factSources"`
	}
	if err := json.Unmarshal(out, &response); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if !response.FactSources.ObservedConstraintData {
		t.Fatal("the response does not say existing rows were counted")
	}
	if response.DataMigrationCount != 1 {
		t.Fatalf("dataMigrationCount=%d", response.DataMigrationCount)
	}
	var found bool
	for _, assessment := range response.Assessments {
		if assessment.Change.Kind != "add-unique-constraint" {
			continue
		}
		found = true
		if assessment.DataMigration != "required" {
			t.Fatalf("dataMigration=%q; 4 duplicate rows must require a write", assessment.DataMigration)
		}
		if !assessment.ObservedRowsKnown || assessment.ObservedRows != 4 {
			t.Fatalf("observedRows=%d known=%v", assessment.ObservedRows, assessment.ObservedRowsKnown)
		}
		// The class does not change with the data: a satisfied or unsatisfied
		// constraint still narrows what an old writer may write.
		if assessment.Class != string(releaseplan.ChangeClassContract) {
			t.Fatalf("class=%q", assessment.Class)
		}
	}
	if !found {
		t.Fatalf("the unique constraint was not judged: %#v", response.Assessments)
	}
}

// TestChangeClassificationKeepsTheObservedOldKey pins that the command carries
// the old key of a primary-key replacement from the observation file to the
// judgement: counts taken for another old key do not answer this change.
func TestChangeClassificationKeepsTheObservedOldKey(t *testing.T) {
	binary := sharedCLIBinary(t)
	keyed := func(key ...string) physical.SchemaSnapshot {
		return physical.SchemaSnapshot{Database: core.MustCanonicalID("sales_core"), Tables: []physical.Table{{
			Schema: "public", Name: "order_lines", Kind: physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "order_no", PhysicalType: "pg_catalog.int8"},
				{Name: "other_no", PhysicalType: "pg_catalog.int8"},
				{Name: "line_no", PhysicalType: "pg_catalog.int8"},
			},
			PrimaryKey: key,
		}}}
	}
	actual, desired := keyed("order_no", "line_no"), keyed("line_no")
	observed := func(duplicates int64, before ...string) postgres.ConstraintDataCheck {
		return postgres.ConstraintDataCheck{
			Kind: postgres.ConstraintDataPrimaryKeyReplace, Table: "public.order_lines",
			Columns: []string{"line_no"}, BeforeColumns: before,
			Observed: true, DuplicateRows: duplicates,
		}
	}
	for name, tc := range map[string]struct {
		checks []postgres.ConstraintDataCheck
		want   string
	}{
		"same old key, clean":      {[]postgres.ConstraintDataCheck{observed(0, "order_no", "line_no")}, "not-required"},
		"same old key, duplicates": {[]postgres.ConstraintDataCheck{observed(2, "order_no", "line_no")}, "required"},
		"another old key":          {[]postgres.ConstraintDataCheck{observed(0, "other_no", "line_no")}, "undetermined"},
		"old key not stated":       {[]postgres.ConstraintDataCheck{observed(0)}, "undetermined"},
		"both observations": {[]postgres.ConstraintDataCheck{
			observed(2, "order_no", "line_no"), observed(0, "other_no", "line_no"),
		}, "required"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			raw, err := json.Marshal(postgres.SchemaObservation{Snapshot: actual, ConstraintData: tc.checks})
			if err != nil {
				t.Fatal(err)
			}
			observationPath := filepath.Join(dir, "observation.json")
			if err := os.WriteFile(observationPath, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(binary, "change-classification",
				"-desired", writeSnapshotFile(t, dir, "desired.json", desired),
				"-actual", writeSnapshotFile(t, dir, "actual.json", actual),
				"-observation", observationPath).Output()
			if err != nil {
				t.Fatalf("change-classification failed: %v", err)
			}
			var response struct {
				Assessments []struct {
					DataMigration string `json:"dataMigration"`
				} `json:"assessments"`
			}
			if err := json.Unmarshal(out, &response); err != nil {
				t.Fatalf("decode: %v\n%s", err, out)
			}
			if len(response.Assessments) != 1 || response.Assessments[0].DataMigration != tc.want {
				t.Fatalf("assessments=%#v, want one %q", response.Assessments, tc.want)
			}
		})
	}
}

// TestChangeClassificationDoesNotTrustAZeroCountedBeforeATypeChange pins the
// same rule through the command: varchar(7) 'AB' and 'AB ' are two values, and
// one value once the column is char(7), so the zero counted before does not
// answer the new key.
func TestChangeClassificationDoesNotTrustAZeroCountedBeforeATypeChange(t *testing.T) {
	binary := sharedCLIBinary(t)
	keyed := func(codeType, key string) physical.SchemaSnapshot {
		return physical.SchemaSnapshot{Database: core.MustCanonicalID("sales_core"), Tables: []physical.Table{{
			Schema: "public", Name: "codes", Kind: physical.TableKindTable,
			Columns:    []physical.Column{{Name: "id", PhysicalType: "pg_catalog.int8"}, {Name: "code", PhysicalType: codeType}},
			PrimaryKey: []string{key},
		}}}
	}
	actual := keyed("pg_catalog.varchar(7)", "id")
	raw, err := json.Marshal(postgres.SchemaObservation{Snapshot: actual, ConstraintData: []postgres.ConstraintDataCheck{{
		Kind: postgres.ConstraintDataPrimaryKeyReplace, Table: "public.codes",
		Columns: []string{"code"}, BeforeColumns: []string{"id"}, Observed: true,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	for codeType, want := range map[string]string{"pg_catalog.varchar(7)": "not-required", "pg_catalog.bpchar(7)": "undetermined"} {
		t.Run(codeType, func(t *testing.T) {
			dir := t.TempDir()
			observationPath := filepath.Join(dir, "observation.json")
			if err := os.WriteFile(observationPath, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(binary, "change-classification",
				"-desired", writeSnapshotFile(t, dir, "desired.json", keyed(codeType, "code")),
				"-actual", writeSnapshotFile(t, dir, "actual.json", actual),
				"-observation", observationPath).Output()
			if err != nil {
				t.Fatalf("change-classification failed: %v", err)
			}
			var response struct {
				Assessments []struct {
					DataMigration string `json:"dataMigration"`
					Change        struct {
						Kind string `json:"kind"`
					} `json:"change"`
				} `json:"assessments"`
			}
			if err := json.Unmarshal(out, &response); err != nil {
				t.Fatalf("decode: %v\n%s", err, out)
			}
			found := false
			for _, assessment := range response.Assessments {
				if assessment.Change.Kind == "change-primary-key" {
					found = true
					if assessment.DataMigration != want {
						t.Errorf("dataMigration=%q want %q", assessment.DataMigration, want)
					}
				}
			}
			if !found {
				t.Fatalf("the key change was not judged: %s", out)
			}
		})
	}
}

// TestChangeClassificationKeepsTheReferencedColumns pins that rows counted
// against one referenced column do not answer a foreign key to another.
func TestChangeClassificationKeepsTheReferencedColumns(t *testing.T) {
	binary := sharedCLIBinary(t)
	schema := func(references ...string) physical.SchemaSnapshot {
		child := physical.Table{Schema: "public", Name: "items", Kind: physical.TableKindTable,
			Columns: []physical.Column{{Name: "code", PhysicalType: "pg_catalog.int8"}}}
		for _, column := range references {
			child.ForeignKeys = append(child.ForeignKeys, physical.ForeignKey{Name: "items_" + column + "_fk", Columns: []string{"code"},
				ReferencedSchema: "public", ReferencedTable: "codes", ReferencedColumns: []string{column}})
		}
		return physical.SchemaSnapshot{Database: core.MustCanonicalID("sales_core"), Tables: []physical.Table{child, {
			Schema: "public", Name: "codes", Kind: physical.TableKindTable,
			Columns: []physical.Column{{Name: "a", PhysicalType: "pg_catalog.int8"}, {Name: "b", PhysicalType: "pg_catalog.int8"}},
		}}}
	}
	missing := func(column string, rows int64) postgres.ConstraintDataCheck {
		return postgres.ConstraintDataCheck{Kind: postgres.ConstraintDataForeignKey, Table: "public.items", Columns: []string{"code"},
			ReferencedTable: "public.codes", ReferencedColumns: []string{column}, Observed: true, MissingReferenceRows: rows}
	}
	for name, tc := range map[string]struct {
		references []string
		checks     []postgres.ConstraintDataCheck
		want       map[string]string
	}{
		"only the other column counted": {[]string{"a"}, []postgres.ConstraintDataCheck{missing("b", 0)}, map[string]string{"a": "undetermined"}},
		"the same column counted":       {[]string{"a"}, []postgres.ConstraintDataCheck{missing("a", 0)}, map[string]string{"a": "not-required"}},
		"both keys, both counted":       {[]string{"a", "b"}, []postgres.ConstraintDataCheck{missing("a", 5), missing("b", 0)}, map[string]string{"a": "required", "b": "not-required"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			raw, err := json.Marshal(postgres.SchemaObservation{Snapshot: schema(), ConstraintData: tc.checks})
			if err != nil {
				t.Fatal(err)
			}
			observationPath := filepath.Join(dir, "observation.json")
			if err := os.WriteFile(observationPath, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(binary, "change-classification",
				"-desired", writeSnapshotFile(t, dir, "desired.json", schema(tc.references...)),
				"-actual", writeSnapshotFile(t, dir, "actual.json", schema()),
				"-observation", observationPath).Output()
			if err != nil {
				t.Fatalf("change-classification failed: %v", err)
			}
			var response struct {
				Assessments []struct {
					DataMigration string `json:"dataMigration"`
					Change        struct {
						ForeignKey *physical.ForeignKey `json:"foreignKey"`
					} `json:"change"`
				} `json:"assessments"`
			}
			if err := json.Unmarshal(out, &response); err != nil {
				t.Fatalf("decode: %v\n%s", err, out)
			}
			got := map[string]string{}
			for _, assessment := range response.Assessments {
				if key := assessment.Change.ForeignKey; key != nil {
					got[key.ReferencedColumns[0]] = assessment.DataMigration
				}
			}
			if len(got) != len(tc.want) {
				t.Fatalf("judged %v, want %v", got, tc.want)
			}
			for column, want := range tc.want {
				if got[column] != want {
					t.Errorf("foreign key to %s: dataMigration=%q want %q", column, got[column], want)
				}
			}
		})
	}
}

func TestChangeClassificationRefusesForeignObservationDatabase(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	fixture := newChangeClassFixture()

	other := fixture.actual
	other.Database = core.MustCanonicalID("other_core")
	observation := postgres.SchemaObservation{Snapshot: other}
	observationPath := filepath.Join(dir, "observation.json")
	raw, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(observationPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	cmd := exec.Command(binary, "change-classification",
		"-desired", writeSnapshotFile(t, dir, "desired.json", fixture.desired),
		"-actual", writeSnapshotFile(t, dir, "actual.json", fixture.actual),
		"-observation", observationPath)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		t.Fatalf("an observation of another database was accepted: %s", out)
	}
	if !strings.Contains(stderr.String(), "other_core") || !strings.Contains(stderr.String(), "sales_core") {
		t.Fatalf("the refusal does not name both databases: %s", stderr.String())
	}
}

func TestChangeClassificationRequiresBothSnapshots(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	fixture := newChangeClassFixture()
	desiredPath := writeSnapshotFile(t, dir, "desired.json", fixture.desired)

	for _, args := range [][]string{
		{"change-classification"},
		{"change-classification", "-desired", desiredPath},
		{"change-classification", "-actual", desiredPath},
	} {
		var stderr bytes.Buffer
		cmd := exec.Command(binary, args...)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err == nil {
			t.Fatalf("%v was accepted: %s", args, out)
		}
		if !strings.Contains(stderr.String(), "-desired and -actual are required") {
			t.Fatalf("%v refusal=%q", args, stderr.String())
		}
		if strings.TrimSpace(string(out)) != "" {
			t.Fatalf("%v printed output before refusing: %s", args, out)
		}
	}
}

// TestChangeClassificationIsDeterministic pins that the same files produce the
// same bytes, fingerprint included: an answer that a reviewer records must be
// reproducible.
func TestChangeClassificationIsDeterministic(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	fixture := newChangeClassFixture()
	desiredPath := writeSnapshotFile(t, dir, "desired.json", fixture.desired)
	actualPath := writeSnapshotFile(t, dir, "actual.json", fixture.actual)

	run := func() []byte {
		out, err := exec.Command(binary, "change-classification", "-desired", desiredPath, "-actual", actualPath).Output()
		if err != nil {
			t.Fatalf("change-classification failed: %v", err)
		}
		return out
	}
	first, second := run(), run()
	if !bytes.Equal(first, second) {
		t.Fatalf("two runs differ:\n%s\n---\n%s", first, second)
	}
}

func sliceContainsString(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

func TestChangeClassificationIsNotInTheDiscoveryCatalogue(t *testing.T) {
	// It is dispatched but unadvertised, like schema-diff: the catalogue is the
	// initial read-only discovery surface, not every command. This test pins
	// the choice so a later edit cannot silently change which contract applies.
	for _, record := range commandCatalog().Commands {
		if record.Name == "change-classification" {
			t.Fatalf("change-classification was added to the discovery catalogue without deciding its contract")
		}
	}
	if !sliceContainsString(acceptedCommands, "change-classification") {
		t.Fatal("change-classification is not in acceptedCommands, so the CLI rejects it as unknown")
	}
}
