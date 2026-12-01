package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The CRUD inspector plan leaves one item open: "従来 `crud` 出力の互換性を別に確認"
// (confirm the compatibility of the legacy crud output separately). crud-snapshot
// repeats the rows of crud and adds origins, fingerprint and the two verdicts; crud-cell
// repeats the row of the named cell. A consumer may switch between these three, so the
// rows have to be the same rows, and the fingerprint they cite has to be the model's.
//
// These expectations close that item for the shipped fixtures.

// crudSnapshotRow and crudCellPayload decode just the parts that must agree.
type crudSnapshotRow struct {
	FunctionID string `json:"functionId"`
	DataID     string `json:"dataId"`
	Create     bool   `json:"create"`
	Read       bool   `json:"read"`
	Update     bool   `json:"update"`
	Delete     bool   `json:"delete"`
	Source     string `json:"source"`
}

// runThreeElementDecoded runs a subcommand and decodes the envelope's result into out.
func runThreeElementDecoded(t *testing.T, fixture string, out any, args ...string) {
	t.Helper()
	var buffer bytes.Buffer
	command := append(append([]string{}, args...), "-model", fixture)
	exit, err := runThreeElementCommand(command, &buffer)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("%v exited %d: %s", args, exit, buffer.String())
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(buffer.Bytes(), &envelope); err != nil {
		t.Fatalf("decode %v: %v", args, err)
	}
	if err := json.Unmarshal(envelope.Result, out); err != nil {
		t.Fatalf("decode %v result: %v", args, err)
	}
}

// crudResult decodes the crud result.
type crudResult struct {
	SchemaVersion string            `json:"schemaVersion"`
	Rows          []crudSnapshotRow `json:"rows"`
}

// crudSnapshotResult decodes the crud-snapshot result.
type crudSnapshotResult struct {
	SchemaVersion    string            `json:"schemaVersion"`
	ModelFingerprint string            `json:"modelFingerprint"`
	Rows             []crudSnapshotRow `json:"rows"`
}

// crudCellResult decodes the crud-cell result.
type crudCellResult struct {
	SchemaVersion    string          `json:"schemaVersion"`
	ModelFingerprint string          `json:"modelFingerprint"`
	FunctionID       string          `json:"functionId"`
	DataID           string          `json:"dataId"`
	Row              crudSnapshotRow `json:"row"`
}

// validateResult decodes just the fingerprint of validate.
type validateResult struct {
	ModelFingerprint string `json:"modelFingerprint"`
}

// crud-snapshot repeats the crud rows without changing them.
func TestCRUDSnapshotRepeatsTheCRUDRows(t *testing.T) {
	for _, fixture := range []string{
		"../../testdata/three-element/order-system/model.json",
		"../../testdata/three-element/tei-self-model/model.json",
	} {
		t.Run(fixture, func(t *testing.T) {
			var crud crudResult
			runThreeElementDecoded(t, fixture, &crud, "crud")
			var snapshot crudSnapshotResult
			runThreeElementDecoded(t, fixture, &snapshot, "crud-snapshot")

			if len(crud.Rows) == 0 || len(snapshot.Rows) == 0 {
				t.Fatalf("a projection produced no rows")
			}

			key := func(row crudSnapshotRow) string { return row.FunctionID + "\x00" + row.DataID }
			byKey := map[string]crudSnapshotRow{}
			for _, row := range crud.Rows {
				byKey[key(row)] = row
			}
			if len(byKey) != len(crud.Rows) {
				t.Fatalf("crud produced duplicate pairs")
			}

			snapshotByKey := map[string]crudSnapshotRow{}
			for _, row := range snapshot.Rows {
				snapshotByKey[key(row)] = row
			}
			if len(snapshotByKey) != len(snapshot.Rows) {
				t.Fatalf("crud-snapshot produced duplicate pairs")
			}

			for pair, row := range byKey {
				other, ok := snapshotByKey[pair]
				if !ok {
					t.Errorf("crud shows %q, but crud-snapshot does not", pair)
					continue
				}
				if row != other {
					t.Errorf("crud and crud-snapshot disagree on %q: %+v vs %+v", pair, row, other)
				}
			}
			for pair := range snapshotByKey {
				if _, ok := byKey[pair]; !ok {
					t.Errorf("crud-snapshot shows %q, but crud does not", pair)
				}
			}
		})
	}
}

// The three commands that carry a fingerprint cite the same model revision.
func TestThreeElementCommandsCiteTheSameFingerprint(t *testing.T) {
	fixture := "../../testdata/three-element/tei-self-model/model.json"

	var validated validateResult
	runThreeElementDecoded(t, fixture, &validated, "validate")
	var snapshot crudSnapshotResult
	runThreeElementDecoded(t, fixture, &snapshot, "crud-snapshot")
	var cell crudCellResult
	runThreeElementDecoded(t, fixture, &cell, "crud-cell",
		"-expected-fingerprint", snapshot.ModelFingerprint,
		"-function", "validate",
		"-data", "validationReport")

	if validated.ModelFingerprint == "" {
		t.Fatalf("validate returned no fingerprint")
	}
	if snapshot.ModelFingerprint != validated.ModelFingerprint {
		t.Fatalf("crud-snapshot cites %s but validate cites %s", snapshot.ModelFingerprint, validated.ModelFingerprint)
	}
	if cell.ModelFingerprint != snapshot.ModelFingerprint {
		t.Fatalf("crud-cell cites %s but crud-snapshot cites %s", cell.ModelFingerprint, snapshot.ModelFingerprint)
	}
}

// crud-cell's row is the same row crud-snapshot shows for that pair.
func TestCRUDCellRepeatsTheSnapshotRow(t *testing.T) {
	fixture := "../../testdata/three-element/tei-self-model/model.json"

	var snapshot crudSnapshotResult
	runThreeElementDecoded(t, fixture, &snapshot, "crud-snapshot")

	var cell crudCellResult
	runThreeElementDecoded(t, fixture, &cell, "crud-cell",
		"-expected-fingerprint", snapshot.ModelFingerprint,
		"-function", "validate",
		"-data", "validationReport")

	var found bool
	for _, row := range snapshot.Rows {
		if row.FunctionID != cell.FunctionID || row.DataID != cell.DataID {
			continue
		}
		found = true
		if row != cell.Row {
			t.Fatalf("crud-cell row %+v disagrees with the snapshot row %+v", cell.Row, row)
		}
	}
	if !found {
		t.Fatalf("crud-snapshot has no row for %s/%s, which crud-cell returned", cell.FunctionID, cell.DataID)
	}
}

// The schema versions stay distinct: adding crud-snapshot must not renumber the crud
// envelope, because a consumer of the old output keeps reading it.
func TestCRUDEnvelopeVersionsAreDistinct(t *testing.T) {
	fixture := "../../testdata/three-element/tei-self-model/model.json"

	var crud crudResult
	runThreeElementDecoded(t, fixture, &crud, "crud")
	var snapshot crudSnapshotResult
	runThreeElementDecoded(t, fixture, &snapshot, "crud-snapshot")

	if crud.SchemaVersion != "tei.three-element.crud/v0" {
		t.Fatalf("crud result version = %q, want tei.three-element.crud/v0", crud.SchemaVersion)
	}
	if snapshot.SchemaVersion != "tei.three-element.crud-snapshot/v0" {
		t.Fatalf("crud-snapshot result version = %q, want tei.three-element.crud-snapshot/v0", snapshot.SchemaVersion)
	}
	if strings.HasPrefix(snapshot.SchemaVersion, crud.SchemaVersion) && snapshot.SchemaVersion == crud.SchemaVersion {
		t.Fatalf("the two versions collide")
	}
}
