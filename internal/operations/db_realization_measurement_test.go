package operations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/realization"
)

func measurementFixture(overrides func(*DBRealizationMeasurement)) DBRealizationMeasurement {
	measurement := DBRealizationMeasurement{
		SchemaVersion:   DBRealizationMeasurementSchemaVersion,
		Effect:          DBRealizationMeasurementEffect,
		Database:        "master_data",
		Contract:        "master_data.customer",
		Query:           "find_by_id",
		Provider:        environment.ProviderPostgres,
		Form:            realization.DBExecutionFormNativeSQL,
		DatasetDigest:   "sha256:dataset-one",
		WorkloadDigest:  "sha256:workload-one",
		ExpectedDigest:  "sha256:expected-one",
		SampleCount:     200,
		P50Microseconds: 850,
		P95Microseconds: 1400,
		MeasuredAt:      "2026-12-09T03:00:00Z",
		Host:            "ci-postgres-16",
		ProviderVersion: "postgres 16.4",
	}
	if overrides != nil {
		overrides(&measurement)
	}
	return measurement
}

func mustMeasurementJSON(t *testing.T, measurement DBRealizationMeasurement) []byte {
	t.Helper()
	encoded, err := json.Marshal(measurement)
	if err != nil {
		t.Fatalf("cannot encode a measurement fixture: %v", err)
	}
	return encoded
}

func TestAttachMeasurementToTheExactIdentity(t *testing.T) {
	world := dbRealizationPlanFixture()
	measurement := measurementFixture(nil)

	surface := DeriveDBRealizationPlansWithMeasurements(world, "", "", "", []DBRealizationMeasurement{measurement})
	if surface.Declarations.Measurements != 1 {
		t.Fatalf("measurement declaration count changed: %d", surface.Declarations.Measurements)
	}
	if len(surface.Plans) == 0 {
		t.Fatalf("no plan was derived")
	}
	var candidate *DBRealizationCandidate
	for i := range surface.Plans[0].Candidates {
		if surface.Plans[0].Candidates[i].Form == realization.DBExecutionFormNativeSQL {
			candidate = &surface.Plans[0].Candidates[i]
		}
	}
	if candidate == nil {
		t.Fatalf("the native SQL candidate is missing: %#v", surface.Plans[0].Candidates)
	}
	if candidate.Performance == nil || !candidate.Performance.Measured {
		t.Fatalf("a matching measurement was not attached: %#v", candidate.Performance)
	}
	if len(candidate.Performance.Measurements) != 1 {
		t.Fatalf("attached measurements changed: %#v", candidate.Performance.Measurements)
	}
	run := candidate.Performance.Measurements[0]
	if run.P50Microseconds != 850 || run.P95Microseconds != 1400 || run.DatasetDigest != "sha256:dataset-one" {
		t.Fatalf("attached measurement values changed: %#v", run)
	}
	if len(surface.UnmatchedMeasurements) != 0 {
		t.Fatalf("a matching measurement was reported unmatched: %#v", surface.UnmatchedMeasurements)
	}
}

func TestMeasurementDeclarationAttribution(t *testing.T) {
	if DBRealizationRevisionMeasurementSchemaVersion != "tei.db-realization.measurement/v1" {
		t.Fatal("versioned measurement schema changed")
	}
	world := dbRealizationPlanFixture()
	contract := world.Databases[0].Contracts[0].Queries[0]
	record := measurementFixture(func(m *DBRealizationMeasurement) {
		m.SchemaVersion = DBRealizationRevisionMeasurementSchemaVersion
		m.ContractSignature = realization.ContractSignature(contract)
		m.DeclarationFingerprint = DBSQLDeclarationFingerprint(world.ContractQuerySQLRealizations[0])
	})
	if _, err := ReadDBRealizationMeasurementsFromBytes([][]byte{mustMeasurementJSON(t, record)}); err != nil {
		t.Fatalf("v1 record was refused: %v", err)
	}
	for _, name := range []string{"same", "source", "mapping", "signature", "legacy"} {
		t.Run(name, func(t *testing.T) {
			w := dbRealizationPlanFixture()
			m := record
			want := "matched-declaration"
			switch name {
			case "source":
				w.ContractQuerySQLRealizations[0].Source += " /* changed */"
				want = "declaration-fingerprint-mismatch"
			case "mapping":
				w.ContractQuerySQLRealizations[0].Inputs[0].Parameter = "another_parameter"
				want = "declaration-fingerprint-mismatch"
			case "signature":
				w.Databases[0].Contracts[0].Queries[0].Inputs[0].Nullable = true
				want = "contract-signature-mismatch"
			case "legacy":
				m = measurementFixture(nil)
				want = "unverified-declaration"
			}
			surface := DeriveDBRealizationPlansWithMeasurements(w, "", "", "", []DBRealizationMeasurement{m})
			found := false
			for _, candidate := range surface.Plans[0].Candidates {
				if candidate.Form != realization.DBExecutionFormNativeSQL {
					continue
				}
				found = true
				if candidate.Performance == nil || !candidate.Performance.Measured || len(candidate.Performance.Measurements) != 1 {
					t.Fatalf("historical observation was lost: %#v", candidate)
				}
				run := candidate.Performance.Measurements[0]
				if run.DeclarationMatch != want || run.P50Microseconds != m.P50Microseconds {
					t.Fatalf("attribution = %#v, want %s", run, want)
				}
			}
			if !found {
				t.Fatal("native candidate was lost")
			}
		})
	}
	invalid := record
	invalid.DeclarationFingerprint = ""
	if err := ValidateDBRealizationMeasurement(invalid); err == nil {
		t.Fatal("v1 without fingerprint was accepted")
	}
	invalid = record
	invalid.SchemaVersion = DBRealizationMeasurementSchemaVersion
	if err := ValidateDBRealizationMeasurement(invalid); err == nil {
		t.Fatal("v0 carrying v1 attribution was accepted")
	}
}

func TestCallableMeasurementDeclarationIsNotLiveBodyEvidence(t *testing.T) {
	world := dbRealizationPlanFixture()
	decl := world.ContractQueryCallableRealizations[0]
	decl.AssetRevision = "declared-v1"
	world.ContractQueryCallableRealizations[0] = decl
	record := measurementFixture(func(m *DBRealizationMeasurement) {
		m.SchemaVersion = DBRealizationRevisionMeasurementSchemaVersion
		m.Form = decl.Form
		m.Callable = decl.Callable.Identity()
		m.ContractSignature = realization.ContractSignature(world.Databases[0].Contracts[0].Queries[0])
		m.DeclarationFingerprint = DBCallableDeclarationFingerprint(decl)
	})
	for _, changed := range []bool{false, true} {
		w := dbRealizationPlanFixture()
		w.ContractQueryCallableRealizations[0].AssetRevision = "declared-v1"
		want := "matched-declaration"
		if changed {
			w.ContractQueryCallableRealizations[0].Inputs[0].Parameter = "other_parameter"
			want = "declaration-fingerprint-mismatch"
		}
		surface := DeriveDBRealizationPlansWithMeasurements(w, "", "", "", []DBRealizationMeasurement{record})
		found := false
		for _, candidate := range surface.Plans[0].Candidates {
			if candidate.Form != realization.DBExecutionFormDatabaseFunction {
				continue
			}
			found = true
			if candidate.Performance == nil || len(candidate.Performance.Measurements) != 1 || candidate.Performance.Measurements[0].DeclarationMatch != want {
				t.Fatalf("callable attribution changed: %#v", candidate)
			}
		}
		if !found {
			t.Fatal("callable candidate missing")
		}
		if !strings.Contains(strings.Join(surface.AuthorityLimits, " "), "declaration-match-does-not-establish-live-database-body-or-dependency-revision") {
			t.Fatal("declaration match lacks its observation limit")
		}
	}
}

func TestAnUnmeasuredCandidateSaysWhy(t *testing.T) {
	surface := DeriveDBRealizationPlans(dbRealizationPlanFixture(), "", "", "")
	for _, candidate := range surface.Plans[0].Candidates {
		if candidate.Performance == nil {
			t.Fatalf("an unmeasured candidate has no performance state: %#v", candidate)
		}
		if candidate.Performance.Measured || candidate.Performance.Reason == "" {
			t.Fatalf("an unmeasured candidate does not say why: %#v", candidate.Performance)
		}
	}
}

func TestMeasurementsFromDifferentDatasetsAreKeptApart(t *testing.T) {
	world := dbRealizationPlanFixture()
	first := measurementFixture(nil)
	second := measurementFixture(func(m *DBRealizationMeasurement) {
		m.DatasetDigest = "sha256:dataset-two"
		m.WorkloadDigest = "sha256:workload-two"
		m.P50Microseconds = 2000
		m.P95Microseconds = 3000
	})

	surface := DeriveDBRealizationPlansWithMeasurements(world, "", "", "", []DBRealizationMeasurement{first, second})
	var candidate *DBRealizationCandidate
	for i := range surface.Plans[0].Candidates {
		if surface.Plans[0].Candidates[i].Form == realization.DBExecutionFormNativeSQL {
			candidate = &surface.Plans[0].Candidates[i]
		}
	}
	if candidate == nil || candidate.Performance == nil || len(candidate.Performance.Measurements) != 2 {
		t.Fatalf("two dataset measurements were merged or dropped: %#v", candidate)
	}
	// No average exists: the two records stay separate.
	if candidate.Performance.Measurements[0].P50Microseconds == candidate.Performance.Measurements[1].P50Microseconds {
		t.Fatalf("the two datasets were averaged into one number: %#v", candidate.Performance.Measurements)
	}
}

func TestAMeasurementForAnotherIdentityIsUnmatched(t *testing.T) {
	world := dbRealizationPlanFixture()
	mismatched := measurementFixture(func(m *DBRealizationMeasurement) {
		m.Provider = environment.ProviderSQLite
	})

	surface := DeriveDBRealizationPlansWithMeasurements(world, "", "", "", []DBRealizationMeasurement{mismatched})
	if len(surface.UnmatchedMeasurements) != 1 {
		t.Fatalf("a mismatched measurement was not reported: %#v", surface.UnmatchedMeasurements)
	}
	for _, plan := range surface.Plans {
		for _, candidate := range plan.Candidates {
			if candidate.Performance == nil || candidate.Performance.Measured {
				t.Fatalf("a mismatched measurement was attached: %#v", candidate.Performance)
			}
		}
	}
}

func TestACallableMeasurementMustNameTheCallableObject(t *testing.T) {
	world := dbRealizationPlanFixture()
	callable := realization.DBExecutionFormDatabaseFunction
	withCallable := measurementFixture(func(m *DBRealizationMeasurement) {
		m.Form = callable
		m.Callable = "customer_api.find_customer"
	})
	if err := ValidateDBRealizationMeasurement(withCallable); err != nil {
		t.Fatalf("a callable measurement with its object identity was refused: %v", err)
	}

	callableWorld := world
	callableWorld.ContractQueryCallableRealizations[0].Form = realization.DBExecutionFormDatabaseFunction
	callableWorld.ContractQueryCallableRealizations[0].Callable = realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"}
	surface := DeriveDBRealizationPlansWithMeasurements(callableWorld, "", "", "", []DBRealizationMeasurement{withCallable})
	if len(surface.UnmatchedMeasurements) != 0 {
		t.Fatalf("a callable measurement with its full identity was unmatched: %#v", surface.UnmatchedMeasurements)
	}

	withoutObject := measurementFixture(func(m *DBRealizationMeasurement) {
		m.Form = callable
	})
	if err := ValidateDBRealizationMeasurement(withoutObject); err == nil || !strings.Contains(err.Error(), "callable object") {
		t.Fatalf("a callable measurement without its object was accepted: %v", err)
	}
}

func TestReadMeasurementFilesFailsClosed(t *testing.T) {
	root := t.TempDir()
	write := func(name string, content string) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("cannot write %s: %v", name, err)
		}
		return path
	}
	valid := write("valid.json", `{
  "schemaVersion": "tei.db-realization.measurement/v0",
  "effect": "declared-observation",
  "database": "master_data",
  "contract": "master_data.customer",
  "query": "find_by_id",
  "provider": "postgres",
  "form": "native-sql",
  "datasetDigest": "sha256:d",
  "workloadDigest": "sha256:w",
  "expectedDigest": "sha256:e",
  "sampleCount": 200,
  "p50Microseconds": 850,
  "p95Microseconds": 1400,
  "measuredAt": "2026-12-09T03:00:00Z",
  "host": "ci-postgres-16"
}`)
	unknownField := write("unknown.json", `{
  "schemaVersion": "tei.db-realization.measurement/v0",
  "effect": "declared-observation",
  "database": "master_data",
  "contract": "master_data.customer",
  "query": "find_by_id",
  "provider": "postgres",
  "form": "native-sql",
  "datasetDigest": "sha256:d",
  "workloadDigest": "sha256:w",
  "expectedDigest": "sha256:e",
  "sampleCount": 200,
  "p50Microseconds": 850,
  "p95Microseconds": 1400,
  "measuredAt": "2026-12-09T03:00:00Z",
  "host": "ci-postgres-16",
  "unexpected": true
}`)
	missingExpected := write("missing-expected.json", `{
  "schemaVersion": "tei.db-realization.measurement/v0",
  "effect": "declared-observation",
  "database": "master_data",
  "contract": "master_data.customer",
  "query": "find_by_id",
  "provider": "postgres",
  "form": "native-sql",
  "datasetDigest": "sha256:d",
  "workloadDigest": "sha256:w",
  "sampleCount": 200,
  "p50Microseconds": 850,
  "p95Microseconds": 1400,
  "measuredAt": "2026-12-09T03:00:00Z",
  "host": "ci-postgres-16"
}`)
	inverted := write("inverted.json", `{
  "schemaVersion": "tei.db-realization.measurement/v0",
  "effect": "declared-observation",
  "database": "master_data",
  "contract": "master_data.customer",
  "query": "find_by_id",
  "provider": "postgres",
  "form": "native-sql",
  "datasetDigest": "sha256:d",
  "workloadDigest": "sha256:w",
  "expectedDigest": "sha256:e",
  "sampleCount": 200,
  "p50Microseconds": 2000,
  "p95Microseconds": 1000,
  "measuredAt": "2026-12-09T03:00:00Z",
  "host": "ci-postgres-16"
}`)

	measurements, err := ReadDBRealizationMeasurements([]string{valid})
	if err != nil {
		t.Fatalf("a valid measurement was refused: %v", err)
	}
	if len(measurements) != 1 || measurements[0].Query != core.LocalName("find_by_id") {
		t.Fatalf("the valid measurement changed: %#v", measurements)
	}

	for name, path := range map[string]string{
		"unknown field":    unknownField,
		"missing expected": missingExpected,
		"inverted p50/p95": inverted,
	} {
		if _, err := ReadDBRealizationMeasurements([]string{path}); err == nil {
			t.Fatalf("%s was accepted as a measurement", name)
		}
	}
	if _, err := ReadDBRealizationMeasurements([]string{filepath.Join(root, "absent.json")}); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Fatalf("an absent measurement file was accepted: %v", err)
	}
}

func TestMeasurementIntakeDistinguishesMissingFromZero(t *testing.T) {
	for _, version := range []string{DBRealizationMeasurementSchemaVersion, DBRealizationRevisionMeasurementSchemaVersion} {
		t.Run(version, func(t *testing.T) {
			record := measurementFixture(func(m *DBRealizationMeasurement) {
				m.SchemaVersion = version
				m.P50Microseconds, m.P95Microseconds = 0, 0
				if version == DBRealizationRevisionMeasurementSchemaVersion {
					m.ContractSignature = "sha256:" + strings.Repeat("a", 64)
					m.DeclarationFingerprint = "sha256:" + strings.Repeat("b", 64)
				}
			})
			valid := string(mustMeasurementJSON(t, record))
			for _, input := range []string{valid, valid + " \n\t"} {
				got, err := ReadDBRealizationMeasurementsFromBytes([][]byte{[]byte(input)})
				if err != nil || len(got) != 1 || got[0] != record {
					t.Fatalf("explicit zero record changed: %#v, %v", got, err)
				}
			}
			for _, tc := range []struct {
				name string
				body string
				want string
			}{
				{"missing p50", strings.Replace(valid, `"p50Microseconds":0,`, "", 1), "p50Microseconds"},
				{"missing p95", strings.Replace(valid, `"p95Microseconds":0,`, "", 1), "p95Microseconds"},
				{"null p50", strings.Replace(valid, `"p50Microseconds":0`, `"p50Microseconds":null`, 1), "p50Microseconds"},
				{"null p95", strings.Replace(valid, `"p95Microseconds":0`, `"p95Microseconds":null`, 1), "p95Microseconds"},
				{"null root", "null", "p50Microseconds"},
				{"second record", valid + valid, "exactly one JSON record"},
				{"invalid suffix", valid + "x", "exactly one JSON record"},
				{"unknown field", strings.TrimSuffix(valid, "}") + `,"unknown":0}`, "unknown field"},
				{"string percentile", strings.Replace(valid, `"p50Microseconds":0`, `"p50Microseconds":"0"`, 1), "valid measurement record"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if _, err := ReadDBRealizationMeasurementsFromBytes([][]byte{[]byte(tc.body)}); err == nil || !strings.Contains(err.Error(), tc.want) {
						t.Fatalf("intake error = %v, want %q", err, tc.want)
					}
				})
			}
		})
	}
}

func TestMeasurementIntakeKeepsDifferentConditionsApart(t *testing.T) {
	first := measurementFixture(func(m *DBRealizationMeasurement) {})
	second := measurementFixture(func(m *DBRealizationMeasurement) {
		m.DatasetDigest = "sha256:dataset-two"
		m.WorkloadDigest = "sha256:workload-two"
	})
	blobs := [][]byte{mustMeasurementJSON(t, first), mustMeasurementJSON(t, second)}
	records, err := ReadDBRealizationMeasurementsFromBytes(blobs)
	if err != nil {
		t.Fatalf("two datasets for one identity were refused: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	if records[0].DatasetDigest == records[1].DatasetDigest {
		t.Fatalf("the two conditions were not kept apart: %#v", records)
	}
}

func TestMeasurementIntakeRefusesIdenticalConditionsTwice(t *testing.T) {
	record := measurementFixture(func(m *DBRealizationMeasurement) {})
	blobs := [][]byte{mustMeasurementJSON(t, record), mustMeasurementJSON(t, record)}
	_, err := ReadDBRealizationMeasurementsFromBytes(blobs)
	if err == nil || !strings.Contains(err.Error(), "same dataset/workload/Expected") {
		t.Fatalf("an exact duplicate condition was accepted: %v", err)
	}
}
