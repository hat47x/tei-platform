package sinkjsonl

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/concern"
)

func sampleRecords() []concern.Record {
	return []concern.Record{
		{
			Contribution: "inspection",
			Kind:         concern.KindInspection,
			Join:         concern.JoinBeforeEffect,
			Role:         concern.RoleGuard,
			Required:     true,
			Status:       concern.StatusApplied,
			Code:         "inputs-ok",
			DurationMS:   1,
		},
		{
			Contribution:  "outcome-audit",
			Kind:          concern.KindAudit,
			Join:          concern.JoinAfterEffect,
			Role:          concern.RoleObserver,
			Required:      true,
			Status:        concern.StatusApplied,
			Code:          "audited",
			DurationMS:    2,
			EffectApplied: true,
		},
	}
}

func TestEmitThenReadReturnsTheSameRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concern.jsonl")
	sink := Sink{Path: path}
	if err := sink.Emit(context.Background(), sampleRecords()); err != nil {
		t.Fatalf("Emit() error = %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	want := sampleRecords()
	if len(got) != len(want) {
		t.Fatalf("Read() returned %d records, want %d", len(got), len(want))
	}
	for index := range want {
		if !reflect.DeepEqual(got[index], want[index]) {
			t.Fatalf("record %d = %+v, want %+v", index, got[index], want[index])
		}
	}
}

func TestEmitAppendsRatherThanReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concern.jsonl")
	sink := Sink{Path: path}
	if err := sink.Emit(context.Background(), sampleRecords()); err != nil {
		t.Fatalf("first Emit() error = %v", err)
	}
	if err := sink.Emit(context.Background(), []concern.Record{
		{Contribution: "metrics", Kind: concern.KindMetrics, Join: concern.JoinAfterEffect, Role: concern.RoleObserver, Status: concern.StatusApplied},
	}); err != nil {
		t.Fatalf("second Emit() error = %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("Read() returned %d records, want 3", len(got))
	}
	if got[2].Contribution != "metrics" {
		t.Fatalf("appended record = %+v, want metrics", got[2])
	}
}

func TestAMissingFileReadsAsEmpty(t *testing.T) {
	got, err := Read(filepath.Join(t.TempDir(), "absent.jsonl"))
	if err != nil {
		t.Fatalf("Read() error = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("Read() returned %d records, want 0", len(got))
	}
}

func TestADamagedLineIsAnErrorAndTheEarlierRecordsAreReturned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concern.jsonl")
	if err := os.WriteFile(path, []byte("{\"contribution\":\"first\",\"status\":\"applied\"}\nnot-json\n"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	got, err := Read(path)
	if err == nil {
		t.Fatal("Read() error = nil, want a damaged-line error")
	}
	if len(got) != 1 {
		t.Fatalf("Read() returned %d records, want the single record before the damage", len(got))
	}
	if got[0].Contribution != "first" {
		t.Fatalf("record before the damage = %+v", got[0])
	}
}

func TestTheSinkPersistsWhatTheEngineReported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concern.jsonl")
	plan, err := concern.Resolve([]concern.Contribution{
		{
			ID:       "outcome-audit",
			Kind:     concern.KindAudit,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler: concern.HandlerFunc(func(context.Context, concern.Operation) (concern.Observation, error) {
				return concern.Observation{Code: "audited"}, nil
			}),
		},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	engine := concern.Engine{Plan: plan, Sink: Sink{Path: path}}
	result, runErr := engine.Run(context.Background(), concern.Operation{Name: "op"}, func(context.Context) (concern.Outcome, error) {
		return concern.Outcome{EffectApplied: true}, nil
	})
	if runErr != nil {
		t.Fatalf("Run() error = %v", runErr)
	}
	persisted, err := Read(path)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if len(persisted) != len(result.Records) {
		t.Fatalf("persisted %d records, want %d", len(persisted), len(result.Records))
	}
	for index, record := range result.Records {
		if !reflect.DeepEqual(persisted[index], record) {
			t.Fatalf("persisted record %d = %+v, want %+v", index, persisted[index], record)
		}
	}
	if !persisted[0].EffectApplied {
		t.Fatal("the persisted record lost the operation's effect report")
	}
}
