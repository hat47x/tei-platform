// Package perfprobe is a read-only probe of the performance measurement records
// the VS Bear Simulator's perf_baseline.gd runner produces.
//
// This is the third genre in the game-domain probe series: unlike the game
// domain (actors and ticks) and the writing domain (fragments and decisions),
// the performance domain records statistical aggregates of a timing run,
// compared against declared budgets from the project's performance baseline
// document.
//
// The fixture is a real headless measurement taken on this host (2026-12-08,
// Godot 4.7.2, host class "reference"). The runner reports review_flags and
// hard_failures when a measurement exceeds its declared budget; both are
// findings this probe reads and reports, never repairs.
package perfprobe

import (
	"encoding/json"
	"fmt"
	"math/big"
)

// Budgets are the performance budgets the baseline document declares (§3 of
// docs/PERFORMANCE_BASELINE.md). The runner also states them in the report's
// budgets_ms field; this copy must agree with what the runner states.
var Budgets = map[string]string{
	"physics_tick_p95":     "4",
	"encounter_finish_p95": "33",
}

// ProviderIDs are the decision providers the baseline runner measures.
var ProviderIDs = []string{"baseline", "fly_inspired", "local_typed_hybrid"}

// MetricKinds are the budgeted metric kinds. static_memory_mb is measured but
// has no declared budget, so it is not in this set.
var MetricKinds = []string{"physics_tick_p95", "encounter_finish_p95"}

// HostClasses are the host classes the baseline document declares.
var HostClasses = []string{"reference", "minimum_candidate"}

// PerfReport is the structure the perf_baseline.gd runner writes.
type PerfReport struct {
	BudgetsMs struct {
		EncounterFinishReview float64 `json:"encounter_finish_review"`
		PhysicsTickP95        float64 `json:"physics_tick_p95"`
	} `json:"budgets_ms"`
	Host struct {
		CPU      string `json:"cpu"`
		Renderer string `json:"renderer"`
		OS       string `json:"os"`
		Godot    string `json:"godot"`
	} `json:"host"`
	HostClassDeclared string                   `json:"host_class_declared"`
	HardFailures      []string                 `json:"hard_failures"`
	ReviewFlags       []string                 `json:"review_flags"`
	StaticMemoryMB    float64                  `json:"static_memory_mb"`
	PhysicsTickMS     map[string]ProviderStats `json:"physics_tick_ms"`
	EncounterFinishMS ProviderStats            `json:"encounter_finish_ms"`
}

// ProviderStats is one provider's statistical aggregate for one metric.
type ProviderStats struct {
	Count          int64   `json:"count"`
	Max            float64 `json:"max"`
	Mean           float64 `json:"mean"`
	P50            float64 `json:"p50"`
	P95            float64 `json:"p95"`
	P99            float64 `json:"p99"`
	TerminalStepMS float64 `json:"terminal_step_ms"`
}

// DecodeReport reads one perf baseline report.
func DecodeReport(data []byte) (PerfReport, error) {
	var report PerfReport
	if err := json.Unmarshal(data, &report); err != nil {
		return PerfReport{}, fmt.Errorf("report is not JSON: %w", err)
	}
	if report.HostClassDeclared == "" {
		return PerfReport{}, fmt.Errorf("report states no host_class_declared")
	}
	return report, nil
}

// Finding is one statement about a measurement. It is a report, never a repair.
type Finding struct {
	Code    string
	Subject string
	Detail  string
}

// Finding codes.
const (
	FindingP95ExceedsBudget = "P95_EXCEEDS_BUDGET"
	FindingBudgetMismatch   = "BUDGET_MISMATCH"
	FindingUnknownProvider  = "PROVIDER_UNRECORDED"
)

// P95Readings extracts the p95 measurement per provider for one metric.
// physics_tick_ms is a per-provider map; encounter_finish_ms is a single
// aggregate (the runner pools all providers for encounter finish timing).
func P95Readings(report PerfReport, metric string) map[string]*big.Rat {
	readings := map[string]*big.Rat{}
	switch metric {
	case "physics_tick_p95":
		for provider, s := range report.PhysicsTickMS {
			readings[provider] = p95ToRat(s.P95)
		}
	case "encounter_finish_p95":
		readings["pooled"] = p95ToRat(report.EncounterFinishMS.P95)
	}
	return readings
}

func p95ToRat(p95 float64) *big.Rat {
	return big.NewRat(int64(p95*10000), 10000)
}

// P95ExceedsBudget reports providers whose p95 exceeds the declared budget for
// one metric kind. The budget is the caller's, because the declaration cannot
// select a budget by metric kind (a known limitation).
func P95ExceedsBudget(readings map[string]*big.Rat, budget *big.Rat) []Finding {
	var findings []Finding
	for provider, value := range readings {
		if value == nil {
			continue
		}
		if value.Cmp(budget) <= 0 {
			continue
		}
		findings = append(findings, Finding{
			Code:    FindingP95ExceedsBudget,
			Subject: provider,
			Detail:  fmt.Sprintf("p95 %s ms exceeds the declared budget %s ms", value.RatString(), budget.RatString()),
		})
	}
	return sortFindings(findings)
}

// BudgetsAgreeWithRunner checks that the probe's budget copy agrees with what
// the runner states in its budgets_ms field.
func BudgetsAgreeWithRunner(report PerfReport) []Finding {
	var findings []Finding
	runnerPhysics := big.NewRat(int64(report.BudgetsMs.PhysicsTickP95*10), 10).RatString()
	declaredPhysics := big.NewRat(40, 10).RatString()
	if runnerPhysics != declaredPhysics {
		findings = append(findings, Finding{
			Code:    FindingBudgetMismatch,
			Subject: "physics_tick_p95",
			Detail:  fmt.Sprintf("runner states %s, the probe declares %s", runnerPhysics, Budgets["physics_tick_p95"]),
		})
	}
	runnerEncounter := big.NewRat(int64(report.BudgetsMs.EncounterFinishReview*10), 10).RatString()
	declaredEncounter := big.NewRat(330, 10).RatString()
	if runnerEncounter != declaredEncounter {
		findings = append(findings, Finding{
			Code:    FindingBudgetMismatch,
			Subject: "encounter_finish_p95",
			Detail:  fmt.Sprintf("runner states %s, the probe declares %s", runnerEncounter, Budgets["encounter_finish_p95"]),
		})
	}
	return findings
}

func sortFindings(findings []Finding) []Finding {
	// Deterministic order by code then subject.
	for i := 0; i < len(findings); i++ {
		for j := i + 1; j < len(findings); j++ {
			if findings[j].Code < findings[i].Code ||
				(findings[j].Code == findings[i].Code && findings[j].Subject < findings[i].Subject) {
				findings[i], findings[j] = findings[j], findings[i]
			}
		}
	}
	return findings
}
