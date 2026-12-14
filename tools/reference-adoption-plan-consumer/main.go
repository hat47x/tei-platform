// Command tei-adoption-plan-consumer reads a saved `tei adoption-plan` answer
// as a consumer (#6964 increment B).
//
// The plan is the producer's answer: it decides each observed table's coverage
// and smallest next step. This command does not repeat that decision — a
// consumer that recomputed the coverage would make "a consumer read the plan"
// and "the producer decided the coverage" the same claim, which is exactly the
// separation the adoption design keeps. It reads what the plan published:
//
//   - the envelope (schemaVersion, ok) and the plan's own schema version;
//   - the per-state totals and the table rows behind them;
//   - each row's owner handoffs, split into the ones a caller can follow as
//     given (followable) and the ones that name a prerequisite first;
//   - the plan's own authorityLimits, plus this consumer's own non-claims.
//
// Exit codes: 0 read, 1 read or contract failure, 2 argument error.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

// SchemaVersion identifies this command's JSON output.
const SchemaVersion = "tei.reference.adoption-plan-consumer/v0"

// planSchemaVersion is the plan shape this consumer understands. A plan that
// names another version is not read as if it were this one: an unrecognised
// version is a refusal, not a best-effort decode.
const planSchemaVersion = "tei.adoption.plan/v0"

// envelopeSchemaVersion is the CLI envelope the saved plan came in.
const envelopeSchemaVersion = "tei.cli.adoption-plan/v0"

// ConsumerReport is the JSON answer: what the consumer read, and what it did
// not decide.
type ConsumerReport struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Mode          string `json:"mode"`

	// PlanPath is the saved plan this consumer read.
	PlanPath string `json:"planPath"`
	// EnvelopeSchemaVersion and PlanSchemaVersion are the versions the consumer
	// verified before reading the rest.
	EnvelopeSchemaVersion string `json:"envelopeSchemaVersion"`
	PlanSchemaVersion     string `json:"planSchemaVersion"`

	// Database is the TEI Database definition the plan was computed against.
	Database string `json:"database"`
	// CapturedAt and ObservedFingerprint are copied so a reader can match the
	// report to the observation the plan came from.
	CapturedAt          string `json:"capturedAt,omitempty"`
	ObservedFingerprint string `json:"observedFingerprint,omitempty"`

	// Totals is the plan's own per-state count, as read.
	Totals PlanTotals `json:"totals"`
	// Tables is one row per table with the state and next step the plan
	// published. It is the consumer's own projection of the plan, not a
	// recomputation: the state is copied, never derived here.
	Tables []TableRead `json:"tables"`

	// Followable lists every handoff a caller can run as given.
	Followable []HandoffRead `json:"followable"`
	// NeedsPrerequisite lists every handoff whose command needs a step first,
	// with the prerequisite the plan named. A consumer that hid these would
	// send a caller to a command that fails.
	NeedsPrerequisite []HandoffRead `json:"needsPrerequisite"`
	// HandoffsWithoutCommand counts handoffs the consumer could not interpret as
	// a runnable reference. It is reported rather than dropped.
	HandoffsWithoutCommand int `json:"handoffsWithoutCommand"`

	// MappingsWithoutTable copies the plan's inverse gap: accepted declarations
	// the catalog contradicts. The consumer did not check the catalog.
	MappingsWithoutTable []string `json:"mappingsWithoutTable,omitempty"`
	// PlanAuthorityLimits is what the plan itself said it is not.
	PlanAuthorityLimits []string `json:"planAuthorityLimits"`
	// AuthorityLimits states what *this consumer* is not, on top of the plan's.
	AuthorityLimits []string `json:"authorityLimits"`
}

// PlanTotals mirrors the plan's totals block.
type PlanTotals struct {
	Tables          int `json:"tables"`
	Modelled        int `json:"modelled"`
	MappedWithDrift int `json:"mappedWithDrift"`
	CandidateOnly   int `json:"candidateOnly"`
	Unexplained     int `json:"unexplained"`
}

// TableRead is one table as this consumer read it from the plan.
type TableRead struct {
	Table        string `json:"table"`
	State        string `json:"state"`
	NextStep     string `json:"nextStep"`
	MappingCount int    `json:"mappingCount,omitempty"`
}

// HandoffRead is one owner handoff the consumer can or cannot follow.
type HandoffRead struct {
	Object        string   `json:"object"`
	Command       string   `json:"command"`
	CandidateKind string   `json:"candidateKind,omitempty"`
	Carries       string   `json:"carries"`
	DoesNotCarry  string   `json:"doesNotCarry,omitempty"`
	Prerequisite  string   `json:"prerequisite,omitempty"`
	ArgumentFlags []string `json:"argumentFlags,omitempty"`
}

// publishedEnvelope is the slice of the CLI envelope the consumer reads.
type publishedEnvelope struct {
	SchemaVersion string          `json:"schemaVersion"`
	OK            bool            `json:"ok"`
	Result        json.RawMessage `json:"result"`
}

// publishedPlan is the slice of the plan the consumer reads. Fields the plan
// may add later do not break this decode.
type publishedPlan struct {
	SchemaVersion       string `json:"schemaVersion"`
	Effect              string `json:"effect"`
	Database            string `json:"database"`
	CapturedAt          string `json:"capturedAt,omitempty"`
	ObservedFingerprint string `json:"observedFingerprint,omitempty"`
	Tables              []struct {
		Table        string `json:"table"`
		State        string `json:"state"`
		NextStep     string `json:"nextStep"`
		MappingCount int    `json:"mappingCount,omitempty"`
		Owner        []struct {
			Command       string `json:"command"`
			CandidateKind string `json:"candidateKind,omitempty"`
			Carries       string `json:"carries"`
			DoesNotCarry  string `json:"doesNotCarry,omitempty"`
			Prerequisite  *struct {
				Command  string `json:"command"`
				Produces string `json:"produces,omitempty"`
				Why      string `json:"why,omitempty"`
			} `json:"prerequisite,omitempty"`
			Followable bool `json:"followable"`
			Arguments  []struct {
				Flag      string `json:"flag"`
				Value     string `json:"value,omitempty"`
				ValueFrom string `json:"valueFrom,omitempty"`
			} `json:"arguments,omitempty"`
		} `json:"owner,omitempty"`
	} `json:"tables"`
	MappingsWithoutTable []struct {
		Mapping string `json:"mapping"`
		Table   string `json:"table,omitempty"`
	} `json:"mappingsWithoutTable,omitempty"`
	Totals          PlanTotals `json:"totals"`
	AuthorityLimits []string   `json:"authorityLimits"`
}

func main() {
	planPath := flag.String("plan", "", "saved `tei adoption-plan` JSON (the command's stdout)")
	asJSON := flag.Bool("json", true, "write one JSON report on stdout")
	flag.Parse()
	if strings.TrimSpace(*planPath) == "" {
		fail(fmt.Errorf("-plan, the saved adoption-plan JSON, is required"), 2)
	}
	if flag.NArg() != 0 {
		fail(fmt.Errorf("positional arguments are not accepted: %s", strings.Join(flag.Args(), " ")), 2)
	}

	raw, err := os.ReadFile(*planPath)
	if err != nil {
		fail(err, 1)
	}

	// The envelope is the published contract of the CLI answer; the plan alone
	// is not written to disk by the product, so a bare plan is not accepted as
	// if it were one.
	var envelope publishedEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		fail(fmt.Errorf("the saved answer is not JSON: %w", err), 1)
	}
	if envelope.SchemaVersion != envelopeSchemaVersion {
		fail(fmt.Errorf("the saved answer's envelope version is %q, this consumer reads %q",
			envelope.SchemaVersion, envelopeSchemaVersion), 1)
	}
	if !envelope.OK {
		fail(fmt.Errorf("the saved answer reports ok=false: there is no plan to read"), 1)
	}
	if len(envelope.Result) == 0 {
		fail(fmt.Errorf("the saved answer carries no result"), 1)
	}
	var plan publishedPlan
	if err := json.Unmarshal(envelope.Result, &plan); err != nil {
		fail(fmt.Errorf("the result is not a plan: %w", err), 1)
	}
	if plan.SchemaVersion != planSchemaVersion {
		fail(fmt.Errorf("the plan version is %q, this consumer reads %q", plan.SchemaVersion, planSchemaVersion), 1)
	}

	report := ConsumerReport{
		SchemaVersion:         SchemaVersion,
		OK:                    true,
		Mode:                  "consumer-readback",
		PlanPath:              *planPath,
		EnvelopeSchemaVersion: envelope.SchemaVersion,
		PlanSchemaVersion:     plan.SchemaVersion,
		Database:              plan.Database,
		CapturedAt:            plan.CapturedAt,
		ObservedFingerprint:   plan.ObservedFingerprint,
		Totals:                plan.Totals,
		PlanAuthorityLimits:   plan.AuthorityLimits,
		AuthorityLimits: []string{
			"a-consumer-read-is-not-a-recomputation",
			"a-followable-handoff-is-not-an-applied-migration",
			"the-consumer-did-not-read-the-database-or-the-source",
		},
	}

	for _, row := range plan.Tables {
		report.Tables = append(report.Tables, TableRead{
			Table: row.Table, State: row.State, NextStep: row.NextStep, MappingCount: row.MappingCount,
		})
		for _, handoff := range row.Owner {
			read := HandoffRead{
				Object:        row.Table,
				Command:       handoff.Command,
				CandidateKind: handoff.CandidateKind,
				Carries:       handoff.Carries,
				DoesNotCarry:  handoff.DoesNotCarry,
			}
			for _, argument := range handoff.Arguments {
				read.ArgumentFlags = append(read.ArgumentFlags, argument.Flag)
			}
			if handoff.Prerequisite != nil {
				read.Prerequisite = handoff.Prerequisite.Command
				if handoff.Prerequisite.Why != "" {
					read.Prerequisite += " (" + handoff.Prerequisite.Why + ")"
				}
			}
			switch {
			case strings.TrimSpace(handoff.Command) == "":
				report.HandoffsWithoutCommand++
			case handoff.Followable && handoff.Prerequisite == nil:
				report.Followable = append(report.Followable, read)
			default:
				report.NeedsPrerequisite = append(report.NeedsPrerequisite, read)
			}
		}
	}
	sort.SliceStable(report.Followable, func(i, j int) bool {
		if report.Followable[i].Object != report.Followable[j].Object {
			return report.Followable[i].Object < report.Followable[j].Object
		}
		return report.Followable[i].Command < report.Followable[j].Command
	})
	sort.SliceStable(report.NeedsPrerequisite, func(i, j int) bool {
		if report.NeedsPrerequisite[i].Object != report.NeedsPrerequisite[j].Object {
			return report.NeedsPrerequisite[i].Object < report.NeedsPrerequisite[j].Object
		}
		return report.NeedsPrerequisite[i].Command < report.NeedsPrerequisite[j].Command
	})
	for _, gap := range plan.MappingsWithoutTable {
		entry := gap.Mapping
		if gap.Table != "" {
			entry += " -> " + gap.Table
		}
		report.MappingsWithoutTable = append(report.MappingsWithoutTable, entry)
	}

	if *asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(report); err != nil {
			fail(err, 1)
		}
	} else {
		fmt.Fprintf(os.Stdout, "database=%s tables=%d modelled=%d drift=%d candidate=%d unexplained=%d followable=%d needs-prerequisite=%d\n",
			report.Database, report.Totals.Tables, report.Totals.Modelled, report.Totals.MappedWithDrift,
			report.Totals.CandidateOnly, report.Totals.Unexplained,
			len(report.Followable), len(report.NeedsPrerequisite))
	}
	os.Exit(0)
}

func fail(err error, code int) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(code)
}
