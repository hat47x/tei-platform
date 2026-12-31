package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestDBRealizationPlanCommandReportsComparableForms checks the plan's
// comparison groups end to end: two measurement files, one per declared form
// under the same conditions, produce one comparable group in the answer.
func TestDBRealizationPlanCommandReportsComparableForms(t *testing.T) {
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
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id-sql.tei"), `contract-query-sql-realization {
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
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id-function.tei"), `contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    function postgres "customer_api.find_customer"
    input id -> p_customer_id
    result {
        column customer_id -> customer.customer.customer_id
    }
}
`)
	nativeMeasurement := filepath.Join(root, "native.json")
	writeDBRealizationFixture(t, nativeMeasurement, `{
  "schemaVersion": "tei.db-realization.measurement/v1",
  "contractSignature": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "declarationFingerprint": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "inputFingerprint": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "effect": "declared-observation",
  "database": "master_data",
  "contract": "master_data.customer",
  "query": "find_by_id",
  "provider": "postgres",
  "form": "native-sql",
  "datasetDigest": "sha256:dataset-shared",
  "workloadDigest": "sha256:workload-shared",
  "expectedDigest": "sha256:expected-shared",
  "sampleCount": 30,
  "p50Microseconds": 850,
  "p95Microseconds": 1400,
  "measuredAt": "2026-12-09T03:00:00Z",
  "host": "ci-postgres-16"
}`)
	functionMeasurement := filepath.Join(root, "function.json")
	writeDBRealizationFixture(t, functionMeasurement, `{
  "schemaVersion": "tei.db-realization.measurement/v1",
  "contractSignature": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "declarationFingerprint": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "inputFingerprint": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "effect": "declared-observation",
  "database": "master_data",
  "contract": "master_data.customer",
  "query": "find_by_id",
  "provider": "postgres",
  "form": "database-function",
  "callable": "customer_api.find_customer",
  "datasetDigest": "sha256:dataset-shared",
  "workloadDigest": "sha256:workload-shared",
  "expectedDigest": "sha256:expected-shared",
  "sampleCount": 30,
  "p50Microseconds": 900,
  "p95Microseconds": 1500,
  "measuredAt": "2026-09-03T03:00:00Z",
  "host": "ci-postgres-16"
}`)

	outPath := filepath.Join(root, "plan.json")
	if err := runDBRealizationPlanCommand(root, "", "", "", []string{nativeMeasurement, functionMeasurement}, outPath); err != nil {
		t.Fatalf("db-realization-plan with two measurements failed: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the projection file was not written: %v", err)
	}
	var surface struct {
		Comparisons []struct {
			Status  string `json:"status"`
			Entries []struct {
				Form            string `json:"form"`
				P50Microseconds int64  `json:"p50Microseconds"`
			} `json:"entries"`
			DatasetDigest  string `json:"datasetDigest"`
			WorkloadDigest string `json:"workloadDigest"`
			ExpectedDigest string `json:"expectedDigest"`
		} `json:"comparisons"`
		UnmatchedMeasurements []any `json:"unmatchedMeasurements"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the projection is not valid JSON: %v", err)
	}
	if len(surface.UnmatchedMeasurements) != 0 {
		t.Fatalf("matching measurements were reported unmatched: %#v", surface.UnmatchedMeasurements)
	}
	if len(surface.Comparisons) != 1 {
		t.Fatalf("comparisons = %d, want 1: %#v", len(surface.Comparisons), surface.Comparisons)
	}
	comparison := surface.Comparisons[0]
	if comparison.Status != "comparable" || len(comparison.Entries) != 2 {
		t.Fatalf("the plan comparison changed: %#v", comparison)
	}
	if comparison.DatasetDigest != "sha256:dataset-shared" || comparison.WorkloadDigest != "sha256:workload-shared" || comparison.ExpectedDigest != "sha256:expected-shared" {
		t.Fatalf("comparison conditions changed: %#v", comparison)
	}
	byForm := map[string]int64{}
	for _, entry := range comparison.Entries {
		byForm[entry.Form] = entry.P50Microseconds
	}
	if byForm["native-sql"] != 850 || byForm["database-function"] != 900 {
		t.Fatalf("entries were merged or changed: %#v", comparison.Entries)
	}
}
