package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"tei/internal/database/changeclass"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
)

// changeClassSchema is the schemaVersion the classification response carries.
// The answer is advice about sequencing, not permission: the render and apply
// boundaries keep their own refusals.
const changeClassSchema = "tei.cli.change-classification/v0"

// changeClassResponse is the JSON body of `tei change-classification`.
type changeClassResponse struct {
	SchemaVersion string `json:"schemaVersion"`
	// DiffFingerprint binds the answer to the diff it judged. Two runs over
	// different snapshots are different answers even when the class counts
	// happen to match.
	DiffFingerprint string `json:"diffFingerprint"`
	changeclass.Report
	// Effect states what this answer is and is not. It is written rather than
	// implied, so a caller cannot read "no contract changes" as "safe to
	// apply".
	Effect  string                `json:"effect"`
	Limits  changeClassLimits     `json:"limits"`
	Sources changeClassFactSource `json:"factSources"`
}

type changeClassLimits struct {
	// Judged is what the classification covers.
	Judged []string `json:"judged"`
	// NotJudged names the questions a reader would otherwise assume it
	// answered. An empty contract list is not evidence that a migration is
	// safe.
	NotJudged []string `json:"notJudged"`
}

type changeClassFactSource struct {
	// ObservedConstraintData says whether existing rows were counted from a
	// provider observation file. Without it, every judgement that needs
	// existing rows stays undetermined.
	ObservedConstraintData bool `json:"observedConstraintData"`
}

// runChangeClassification implements `tei change-classification`. It reads two
// physical snapshots (the same files `schema-diff` reads), judges every change,
// and writes one JSON document.
//
// The optional -observation file is a postgres.SchemaObservation. When it is
// given, the constraint counts come from it; when it is absent, every
// judgement that needs existing rows stays undetermined rather than assuming
// the table is empty.
func runChangeClassification(out io.Writer, desiredPath, actualPath, observationPath string) error {
	var desired, actual physical.SchemaSnapshot
	if err := decodeJSONFile(desiredPath, &desired); err != nil {
		return fmt.Errorf("desired schema: %w", err)
	}
	if err := decodeJSONFile(actualPath, &actual); err != nil {
		return fmt.Errorf("actual schema: %w", err)
	}
	diff, err := schemadiff.Compare(desired.Normalize(), actual.Normalize())
	if err != nil {
		return err
	}
	facts, observed, err := loadChangeClassFacts(observationPath, diff)
	if err != nil {
		return err
	}

	report := changeclass.Classify(diff, facts)
	fingerprint, err := fingerprintDiff(diff)
	if err != nil {
		return err
	}

	response := changeClassResponse{
		SchemaVersion:   changeClassSchema,
		DiffFingerprint: fingerprint,
		Report:          report,
		Effect:          "read-only sequencing advice; it does not apply, render or permit the change",
		Limits: changeClassLimits{
			Judged: []string{
				"the release phase that carries each change so a reader or writer built before it keeps working or stops working",
				"whether existing rows must be written for a constraint the change adds, when their counts were observed",
				"whether applying the change can lose stored values",
			},
			NotJudged: []string{
				"whether the changes are correct or wanted: accepted meaning is not read here",
				"the order, transactions, locks or re-observation an apply needs",
				"whether an old consumer really exists, is deployed or still writes: no consumer inventory is read",
				"whether the resulting SQL is safe to run, or whether it will succeed",
				"migration execution and its observation",
			},
		},
		Sources: changeClassFactSource{ObservedConstraintData: observed},
	}

	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(response); err != nil {
		return fmt.Errorf("encode classification: %w", err)
	}
	return nil
}

// loadChangeClassFacts converts a postgres.SchemaObservation file into the
// facts the judgement reads. An empty path means "no observation": the zero
// Facts value, with observed=false.
func loadChangeClassFacts(path string, diff schemadiff.Diff) (changeclass.Facts, bool, error) {
	if strings.TrimSpace(path) == "" {
		return changeclass.Facts{}, false, nil
	}
	var observation postgres.SchemaObservation
	if err := decodeJSONFile(path, &observation); err != nil {
		return changeclass.Facts{}, false, fmt.Errorf("schema observation: %w", err)
	}
	if strings.TrimSpace(string(observation.Snapshot.Database)) == "" {
		return changeclass.Facts{}, false, errors.New("-observation carries no database; it is not an observation of the diff's database")
	}
	if string(observation.Snapshot.Database) != diff.Database {
		return changeclass.Facts{}, false, fmt.Errorf(
			"schema observation database %s differs from the diff database %s",
			observation.Snapshot.Database, diff.Database)
	}
	return changeClassFactsFromObservation(observation), true, nil
}

// changeClassFactsFromObservation is the one conversion boundary from a
// provider observation to the classification's facts. It lives here rather than
// in changeclass so the classification package stays free of a provider
// dependency.
func changeClassFactsFromObservation(observation postgres.SchemaObservation) changeclass.Facts {
	facts := changeclass.Facts{
		ConstraintData: make([]changeclass.ConstraintRowCounts, 0, len(observation.ConstraintData)),
	}
	for _, check := range observation.ConstraintData {
		facts.ConstraintData = append(facts.ConstraintData, changeclass.ConstraintRowCounts{
			Kind:                 string(check.Kind),
			Table:                check.Table,
			Columns:              append([]string(nil), check.Columns...),
			ReferencedTable:      check.ReferencedTable,
			ReferencedColumns:    append([]string(nil), check.ReferencedColumns...),
			BeforeColumns:        append([]string(nil), check.BeforeColumns...),
			Observed:             check.Observed,
			Reason:               check.Reason,
			DuplicateRows:        check.DuplicateRows,
			MissingReferenceRows: check.MissingReferenceRows,
			NullKeyRows:          check.NullKeyRows,
			RenameKind:           string(check.RenameKind),
			BeforeName:           check.BeforeName,
			NewName:              check.NewName,
			SourceFound:          check.SourceFound,
			NameOccupiedBy:       check.NameOccupiedBy,
		})
	}
	return facts
}

// fingerprintDiff is a stable digest of the judged diff.
func fingerprintDiff(diff schemadiff.Diff) (string, error) {
	raw, err := json.Marshal(diff)
	if err != nil {
		return "", fmt.Errorf("fingerprint diff: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
