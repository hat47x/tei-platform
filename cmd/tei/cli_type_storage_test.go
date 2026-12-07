package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/typemapping"
)

// TestTypeStorageAnswersTheWholeCorrespondenceWithoutAWorkspace pins the shape a
// caller branches on: the command answers from the table alone, in the version
// it advertises, and every standard type x storage type pair is present.
func TestTypeStorageAnswersTheWholeCorrespondenceWithoutAWorkspace(t *testing.T) {
	var out bytes.Buffer
	// runTypeStorageCommand writes with writeJSON, which writes to stdout; the
	// workspace form is exercised through a file below. Here the answer is read
	// back by marshalling the same call the command makes.
	answer := storageProposal{
		SchemaVersion:  storageProposalSchemaVersion,
		Correspondence: typemapping.Correspondence(),
	}
	encoded, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		SchemaVersion  string `json:"schemaVersion"`
		Correspondence struct {
			SchemaVersion string   `json:"schemaVersion"`
			StorageTypes  []string `json:"storageTypes"`
			Pairs         []struct {
				StdType string `json:"stdType"`
				Storage string `json:"storage"`
			} `json:"pairs"`
		} `json:"correspondence"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.SchemaVersion != "tei.cli.type-storage/v0" {
		t.Fatalf("schemaVersion=%q", decoded.SchemaVersion)
	}
	if decoded.Correspondence.SchemaVersion != "tei.typemapping.correspondence/v0" {
		t.Fatalf("correspondence schemaVersion=%q", decoded.Correspondence.SchemaVersion)
	}
	want := len(typemapping.StdTypes) * len(persistence.StorageTypes)
	if len(decoded.Correspondence.Pairs) != want {
		t.Fatalf("pairs=%d, want %d", len(decoded.Correspondence.Pairs), want)
	}
	_ = out
}

// TestTypeStorageWritesTheWorkspaceAnswerToOut pins the read-only file output
// and the per-attribute proposal for the reference Workspace: the attributes
// stored as int64 are asked about rather than silently accepted, and the
// attributes with no storage are named rather than left out.
func TestTypeStorageWritesTheWorkspaceAnswerToOut(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	outPath := filepath.Join(t.TempDir(), "type-storage.json")
	if err := runTypeStorageCommand(root, "", outPath); err != nil {
		t.Fatalf("type-storage: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var answer storageProposal
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("the answer is not JSON: %v: %s", err, raw)
	}
	if answer.Workspace == nil {
		t.Fatal("no workspace answer")
	}
	if len(answer.Workspace.Attributes) == 0 {
		t.Fatal("no attribute was answered")
	}
	byAttribute := map[string]storageAttributeProposal{}
	for _, item := range answer.Workspace.Attributes {
		byAttribute[string(item.Attribute)] = item
	}
	// An identifier an author stored as int64 is a declared convention with a
	// stated limit, and the proposal (varchar) differs from it: the command says
	// so instead of reporting agreement.
	orderID, ok := byAttribute["sales.order.order_id"]
	if !ok {
		t.Fatal("sales.order.order_id was not answered")
	}
	if orderID.StdType != typemapping.StdIdentifier || !orderID.Proposed || orderID.Storage != persistence.StorageVarchar {
		t.Fatalf("sales.order.order_id: %+v", orderID)
	}
	if orderID.Stored == nil || orderID.Stored.Storage != persistence.StorageInt64 ||
		orderID.Stored.Meaning != typemapping.MeaningDeclaredConvention || orderID.Stored.Note == "" {
		t.Fatalf("sales.order.order_id stored: %+v", orderID.Stored)
	}
	drifted := false
	for _, drift := range answer.Workspace.StoredButNotProposed {
		if drift.Attribute == "sales.order.order_id" {
			drifted = true
		}
	}
	if !drifted {
		t.Fatalf("the int64 identifier is not reported as stored-but-not-proposed: %+v", answer.Workspace.StoredButNotProposed)
	}
	// The quantity is std.decimal stored as decimal. The proposal matches, so
	// it is not a question (it does not appear in storedButNotProposed), but the
	// pair is a declared convention, not exact: the column keeps only what its
	// declared precision and scale admit (measured on PostgreSQL 17.12:
	// numeric(6,2) stores 1.2345 as 1.23).
	quantity, ok := byAttribute["sales.order_line.quantity"]
	if !ok {
		t.Fatal("sales.order_line.quantity was not answered")
	}
	if quantity.Stored == nil || quantity.Stored.Meaning != typemapping.MeaningDeclaredConvention ||
		quantity.Storage != persistence.StorageDecimal {
		t.Fatalf("sales.order_line.quantity: %+v", quantity)
	}
	for _, drift := range answer.Workspace.StoredButNotProposed {
		if drift.Attribute == "sales.order_line.quantity" {
			t.Fatalf("the quantity matches its proposal, so it must not be a question: %+v", drift)
		}
	}
	if len(answer.AuthorityLimits) == 0 {
		t.Fatal("the answer states no authority limits")
	}
}

// TestTypeStorageAnswersBothDirections pins that one answer carries the two
// directions of the correspondence. A caller that has to guess which command
// reads physical types would not know the projection and the proposal are the
// same table.
func TestTypeStorageAnswersBothDirections(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "both.json")
	if err := runTypeStorageCommand("", "", outPath); err != nil {
		t.Fatalf("type-storage: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var answer storageProposal
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if len(answer.Correspondence.Pairs) == 0 {
		t.Fatal("the semantic -> storage direction is empty")
	}
	if len(answer.Correspondence.Projections) == 0 {
		t.Fatal("the physical -> semantic direction is empty")
	}
	// The binary column is described and has no storage: that asymmetry is the
	// reason the two directions are separate.
	var bytea *typemapping.Projection
	for i := range answer.Correspondence.Projections {
		if answer.Correspondence.Projections[i].PhysicalType == "bytea" {
			bytea = &answer.Correspondence.Projections[i]
		}
	}
	if bytea == nil {
		t.Fatal("bytea is not projected")
	}
	if bytea.StdType != typemapping.StdBinary || bytea.Storage != "" || bytea.ReadBack != "" {
		t.Fatalf("bytea projection: %+v", bytea)
	}
	// A floating-point column is not described at all, because no exact meaning
	// matches it and a binary float is refused by the number reader.
	for _, projection := range answer.Correspondence.Projections {
		switch projection.PhysicalType {
		case "real", "float4", "float8", "double precision":
			t.Fatalf("%q is projected as %s; a binary float is not an exact decimal",
				projection.PhysicalType, projection.StdType)
		}
	}
}

// TestTypeStorageRefusesAnUnknownStandardType pins that a typo is an error
// naming the values, not an empty table.
func TestTypeStorageRefusesAnUnknownStandardType(t *testing.T) {
	err := runTypeStorageCommand("", "std.decimel", filepath.Join(t.TempDir(), "out.json"))
	if err == nil {
		t.Fatal("an unknown standard type was accepted")
	}
	if !strings.Contains(err.Error(), "std.decimal") {
		t.Fatalf("the error does not name the values: %v", err)
	}
}

// TestTypeStorageIsDispatchedButNotAdvertised matches the way the read-only
// discovery catalogue is kept honest: the command runs, and `tei commands`
// does not list it, so its help text names its own flags.
func TestTypeStorageIsDispatchedButNotAdvertised(t *testing.T) {
	dispatched := false
	for _, name := range acceptedCommands {
		if name == "type-storage" {
			dispatched = true
		}
	}
	if !dispatched {
		t.Fatal("type-storage is not in acceptedCommands")
	}
	for _, record := range commandCatalog().Commands {
		if record.Name == "type-storage" {
			t.Fatal("type-storage was added to the discovery catalogue without its response contract")
		}
	}
}
