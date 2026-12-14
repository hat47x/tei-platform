package workloadspec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// identityWorkload is a minimal valid declared workload for receipt tests.
func identityWorkload() Workload {
	return Workload{
		Version: SchemaVersion,
		ID:      "w-identity",
		Data: DataSpec{
			Rows: 1000, RowWidthBytes: 32, Seed: 7,
			Distributions: DefaultDistributions(DistUniform),
		},
		Pipeline: PipelineSpec{
			Filter:    FilterSpec{Column: "quantity", Threshold: 6, Selectivity: 0.4},
			Aggregate: AggregateSpec{Strategy: StrategyHash, GroupBy: "category", GroupCount: 10, BatchSize: 100},
			Write:     WriteSpec{Format: "csv", FlushEvery: 10, OutputRows: 10},
		},
		Resources: Resources{CPUCount: 8, MemLimitMB: 256, Parallelism: 1},
	}
}

func identityTargets() map[string]TargetMeasurement {
	units := map[string]string{
		TargetWallMS: "ms", TargetCPUMS: "ms", TargetPeakRSS: "MB",
		TargetReadMB: "MB", TargetWriteMB: "MB", TargetTempMB: "MB",
	}
	boundaries := map[string]string{
		TargetWallMS: "process wall clock", TargetCPUMS: "process CPU",
		TargetPeakRSS: "process peak working set", TargetReadMB: "logical read",
		TargetWriteMB: "logical write", TargetTempMB: "logical spill",
	}
	out := map[string]TargetMeasurement{}
	for target, unit := range units {
		out[target] = TargetMeasurement{Unit: unit, Method: "synthetic-test", Boundary: boundaries[target]}
	}
	return out
}

func identityJoin() JoinContext {
	return JoinContext{OperationName: "read/order_entry.recent_orders", RequestID: "req-1", Attempt: 1, RunID: "run-1"}
}

func identityReceipt() Receipt {
	workload := identityWorkload()
	return Receipt{
		Version: SchemaVersion, RunID: "run-1", ProfileID: workload.ID, Profile: workload,
		Join: func() *JoinContext { join := identityJoin(); return &join }(),
		Outcome: Outcome{
			WallMS: 100, CPUMS: 50, PeakRSSMB: 12, ReadMB: 1, WriteMB: 0.2, TempMB: 0,
			RowsIn: 1000, RowsOut: 10, Groups: 10, Checksum: "observed",
			MeasuredTargets: AllTargets,
			Measurement: MeasurementMetadata{
				Method: "synthetic-test", OS: "linux", Arch: "amd64", CPUCount: 8,
				MeasuredAt: "2026-12-12T00:00:00Z", Targets: identityTargets(),
			},
		},
	}
}

func identityConcern() *ConcernBinding {
	return &ConcernBinding{
		Join: identityJoin(),
		Records: []ConcernRecord{{
			Contribution: "audit", Kind: "audit", Join: "after-effect", Role: "observer",
			Required: true, Status: "applied", DurationMS: 1,
		}},
	}
}

// mutateOutcomeJSON edits the outcome object of one raw receipt document using
// json.RawMessage, so large integer fields such as the workload seed are not
// round-tripped through float64. null=true writes JSON null; null=false removes
// the field.
func mutateOutcomeJSON(t *testing.T, raw []byte, field string, null bool) []byte {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	var outcome map[string]json.RawMessage
	if err := json.Unmarshal(doc["outcome"], &outcome); err != nil {
		t.Fatalf("decode outcome: %v", err)
	}
	if null {
		outcome[field] = json.RawMessage("null")
	} else {
		delete(outcome, field)
	}
	outcomeRaw, err := json.Marshal(outcome)
	if err != nil {
		t.Fatalf("encode outcome: %v", err)
	}
	doc["outcome"] = outcomeRaw
	raw, err = json.Marshal(doc)
	if err != nil {
		t.Fatalf("encode receipt: %v", err)
	}
	return raw
}

// R2-B1 (#8340): the declared measured set must have real numeric JSON fields.
// Absent and null are unknown, not a measured zero, on every receipt decode
// path (file loader and JSONL loader).
func TestR2B1DecodeRejectsAbsentAndNullDeclaredFields(t *testing.T) {
	receipt := identityReceipt()
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeReceipt(raw); err != nil {
		t.Fatalf("full receipt was rejected: %v", err)
	}
	dir := t.TempDir()
	for _, testCase := range []struct {
		name string
		null bool
	}{
		{name: "absent", null: false},
		{name: "null", null: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			mutated := mutateOutcomeJSON(t, raw, "cpu_ms", testCase.null)
			if _, err := DecodeReceipt(mutated); err == nil {
				t.Fatalf("declared cpu_ms with %s JSON field was accepted", testCase.name)
			}
			path := filepath.Join(dir, "receipt-"+testCase.name+".json")
			if err := os.WriteFile(path, mutated, 0o644); err != nil {
				t.Fatal(err)
			}
			var loaded Receipt
			if err := LoadJSON(path, &loaded); err == nil {
				t.Fatalf("LoadJSON accepted declared cpu_ms with %s JSON field", testCase.name)
			}
		})
	}
	// An explicit measured zero stays accepted when declared and present. The
	// declared set is narrowed to wall and temp so cpu_ms is simply unmeasured;
	// temp keeps a real 0 value in the JSON.
	zero := identityReceipt()
	zero.Outcome.MeasuredTargets = []string{TargetWallMS, TargetTempMB}
	zero.Outcome.CPUMS = 0
	zero.Outcome.PeakRSSMB = 0
	zero.Outcome.ReadMB = 0
	zero.Outcome.WriteMB = 0
	zeroRaw, err := json.Marshal(zero)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeReceipt(zeroRaw)
	if err != nil {
		t.Fatalf("explicit measured zero was rejected: %v", err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("explicit measured zero receipt is invalid: %v", err)
	}
	if decoded.Outcome.TempMB != 0 {
		t.Fatalf("measured zero decoded as %v, want 0", decoded.Outcome.TempMB)
	}
}

// R2-B3 (#8340): a receipt that carries a concern binding must match its
// measured join in all four identity fields, whether the binding was attached
// through AttachConcern or embedded directly in JSON. run_id alone is not
// identity, and a missing receipt join is not a wildcard.
func TestR2B3ConcernIdentityRequiresAllFourFields(t *testing.T) {
	matching := identityReceipt()
	matching.Concern = identityConcern()
	if err := matching.Validate(); err != nil {
		t.Fatalf("matching concern identity was rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Receipt)
	}{
		{name: "attempt differs", mutate: func(r *Receipt) { r.Concern.Join.Attempt = 2 }},
		{name: "request differs", mutate: func(r *Receipt) { r.Concern.Join.RequestID = "req-other" }},
		{name: "operation differs", mutate: func(r *Receipt) { r.Concern.Join.OperationName = "op-other" }},
		{name: "run differs", mutate: func(r *Receipt) { r.Concern.Join.RunID = "run-other" }},
		{name: "concern run missing", mutate: func(r *Receipt) { r.Concern.Join.RunID = "" }},
		{name: "receipt join missing", mutate: func(r *Receipt) { r.Join = nil }},
		{name: "receipt join run missing", mutate: func(r *Receipt) { r.Join.RunID = "" }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			receipt := identityReceipt()
			receipt.Concern = identityConcern()
			testCase.mutate(&receipt)
			if err := receipt.Validate(); err == nil {
				t.Fatalf("receipt with %s was accepted", testCase.name)
			}
		})
	}

	// AttachConcern uses the same check: a mismatched attempt is refused and a
	// matching binding is attached; a second binding is not overwritten.
	receipt := identityReceipt()
	mismatched := identityConcern()
	mismatched.Join.Attempt = 2
	if err := AttachConcern(&receipt, mismatched); err == nil {
		t.Fatal("AttachConcern accepted a different attempt")
	}
	if err := AttachConcern(&receipt, identityConcern()); err != nil {
		t.Fatalf("AttachConcern rejected a matching identity: %v", err)
	}
	if err := AttachConcern(&receipt, identityConcern()); err == nil {
		t.Fatal("AttachConcern overwrote an existing concern binding")
	}
	if err := receipt.Validate(); err != nil {
		t.Fatalf("attached receipt is invalid: %v", err)
	}
}
