package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestDBRealizationPlanCommandAttachesAMeasurementByItsFullIdentity checks the
// -measurement input end to end: a declared observation is read, attached to the
// candidate with the same target/provider/form, and reported without averaging.
// The expected numbers are the ones written in the measurement file.
func TestDBRealizationPlanCommandAttachesAMeasurementByItsFullIdentity(t *testing.T) {
	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), `database master_data {
    kind relational
    ownership external-observed
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "customer.tei"), `contract master_data.customer v1.0 {
    query find_by_id {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id.tei"), `contract-query-sql-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    sql postgres {
        SELECT customer_id FROM customer WHERE customer_id = :customer_id
    }
    input id -> customer_id
    result {
        column customer_id -> customer.customer.customer_id
    }
}
`)
	measurementPath := filepath.Join(root, "measurement.json")
	writeDBRealizationFixture(t, measurementPath, `{
  "schemaVersion": "tei.db-realization.measurement/v0",
  "effect": "declared-observation",
  "database": "master_data",
  "contract": "master_data.customer",
  "query": "find_by_id",
  "provider": "postgres",
  "form": "native-sql",
  "datasetDigest": "sha256:dataset-one",
  "workloadDigest": "sha256:workload-one",
  "expectedDigest": "sha256:expected-one",
  "sampleCount": 200,
  "p50Microseconds": 850,
  "p95Microseconds": 1400,
  "measuredAt": "2026-12-09T03:00:00Z",
  "host": "ci-postgres-16"
}`)

	outPath := filepath.Join(root, "plan.json")
	if err := runDBRealizationPlanCommand(root, "", "", "", []string{measurementPath}, outPath); err != nil {
		t.Fatalf("db-realization-plan with a measurement failed: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the projection file was not written: %v", err)
	}
	var surface struct {
		Declarations struct {
			Measurements int `json:"measurements"`
		} `json:"declarations"`
		Plans []struct {
			Status     string `json:"status"`
			Candidates []struct {
				Form        string `json:"form"`
				Performance *struct {
					Measured     bool `json:"measured"`
					Measurements []struct {
						DatasetDigest   string `json:"datasetDigest"`
						P50Microseconds int64  `json:"p50Microseconds"`
						P95Microseconds int64  `json:"p95Microseconds"`
					} `json:"measurements"`
					Reason string `json:"reason"`
				} `json:"performance"`
			} `json:"candidates"`
		} `json:"plans"`
		UnmatchedMeasurements []any    `json:"unmatchedMeasurements"`
		AuthorityLimits       []string `json:"authorityLimits"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the projection is not valid JSON: %v", err)
	}
	if surface.Declarations.Measurements != 1 {
		t.Fatalf("measurement declaration count changed: %d", surface.Declarations.Measurements)
	}
	if len(surface.UnmatchedMeasurements) != 0 {
		t.Fatalf("the matching measurement was reported unmatched: %#v", surface.UnmatchedMeasurements)
	}
	if len(surface.Plans) != 1 || len(surface.Plans[0].Candidates) != 1 {
		t.Fatalf("expected one plan with one candidate: %#v", surface.Plans)
	}
	candidate := surface.Plans[0].Candidates[0]
	if candidate.Form != "native-sql" || candidate.Performance == nil || !candidate.Performance.Measured {
		t.Fatalf("the measurement was not attached to the native SQL candidate: %#v", candidate)
	}
	if len(candidate.Performance.Measurements) != 1 {
		t.Fatalf("attached measurements changed: %#v", candidate.Performance.Measurements)
	}
	run := candidate.Performance.Measurements[0]
	if run.DatasetDigest != "sha256:dataset-one" || run.P50Microseconds != 850 || run.P95Microseconds != 1400 {
		t.Fatalf("attached measurement numbers changed: %#v", run)
	}
	var stated bool
	for _, limit := range surface.AuthorityLimits {
		if limit == "a-measurement-record-is-a-declared-observation-not-a-verification-by-this-projection" {
			stated = true
		}
	}
	if !stated {
		t.Fatalf("the plan does not state what a measurement record is: %#v", surface.AuthorityLimits)
	}
}

func TestDBRealizationPlanCommandRefusesAnInvalidMeasurement(t *testing.T) {
	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), `database master_data {
    kind relational
    ownership external-observed
}
`)
	// Keep the schema-version negative independent of percentile presence.
	// The valid-version negatives exercise the new intake through the CLI.
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"unsupported version", `{"schemaVersion":"wrong","p50Microseconds":0,"p95Microseconds":0}`, "schemaVersion"},
		{"missing percentile", `{"schemaVersion":"tei.db-realization.measurement/v0","p95Microseconds":0}`, "p50Microseconds"},
		{"null percentile", `{"schemaVersion":"tei.db-realization.measurement/v0","p50Microseconds":0,"p95Microseconds":null}`, "p95Microseconds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			badPath := filepath.Join(dir, "measurement.json")
			outPath := filepath.Join(dir, "plan.json")
			writeDBRealizationFixture(t, badPath, tc.body)

			err := runDBRealizationPlanCommand(root, "", "", "", []string{badPath}, outPath)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("measurement rejection = %v, want %q", err, tc.want)
			}
			if _, err := os.Stat(outPath); !os.IsNotExist(err) {
				t.Fatalf("invalid measurement produced a plan or an unexpected file error: %v", err)
			}
		})
	}
}

// Digests are free text: a separator inside one must not merge two conditions at
// intake ("|") or give two comparison groups one identity ("/").
func TestDBRealizationPlanCommandKeepsConditionsApartWhateverTheDigestsContain(t *testing.T) {
	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), "database master_data {\n    kind relational\n    ownership external-observed\n}\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "customer.tei"), "contract master_data.customer v1.0 {\n    query find_by_id {\n        input id type customer.customer_id\n        result customer.customer zero-or-one\n    }\n}\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id.tei"), "contract-query-sql-realization {\n    database master_data\n    contract master_data.customer\n    query find_by_id\n    sql postgres {\n        SELECT customer_id FROM customer WHERE customer_id = :customer_id\n    }\n    input id -> customer_id\n    result {\n        column customer_id -> customer.customer.customer_id\n    }\n}\n")
	var paths []string
	for i, pair := range [][2]string{{"a/b", "c"}, {"a", "b/c"}, {"a|b", "c"}, {"a", "b|c"}} {
		path := filepath.Join(root, fmt.Sprintf("m%d.json", i))
		writeDBRealizationFixture(t, path, fmt.Sprintf(`{"schemaVersion":"tei.db-realization.measurement/v0","effect":"declared-observation","database":"master_data","contract":"master_data.customer","query":"find_by_id","provider":"postgres","form":"native-sql","datasetDigest":%q,"workloadDigest":%q,"expectedDigest":"e","sampleCount":1,"p50Microseconds":1,"p95Microseconds":1,"measuredAt":"2026-12-09T03:00:00Z","host":"h"}`, pair[0], pair[1]))
		paths = append(paths, path)
	}
	identities := func() []string {
		out := filepath.Join(root, "plan.json")
		if err := runDBRealizationPlanCommand(root, "", "", "", paths, out); err != nil {
			t.Fatal(err)
		}
		encoded, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		var surface struct {
			Comparisons []struct {
				Identity string `json:"identity"`
			} `json:"comparisons"`
		}
		if err := json.Unmarshal(encoded, &surface); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, comparison := range surface.Comparisons {
			got = append(got, comparison.Identity)
		}
		return got
	}
	forward := identities()
	slices.Reverse(paths)
	if len(forward) != 4 || len(slices.Compact(slices.Sorted(slices.Values(forward)))) != 4 || !slices.Equal(forward, identities()) {
		t.Fatalf("comparison identities: %q", forward)
	}
}
