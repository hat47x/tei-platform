package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/codegen/record"
)

// generationRecordFixture is a real published generation: the two records a
// `tei target -workspace examples/dispatch-reasons -rule
// dispatch.shipment.hold_reason_required` run wrote. A hand-built record would
// drift from what the generator actually publishes.
func generationRecordFixture(t *testing.T) string {
	t.Helper()
	return filepath.Join(testRepositoryRoot(t), "cmd", "tei", "testdata", "project-index-generation")
}

func TestProjectIndexTraceReportsThePubishedGenerationThatLoweredTheUnit(t *testing.T) {
	generation := generationRecordFixture(t)
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"),
		"", "text", "dispatch.shipment", generation, false, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"生成への入力（公開された生成記録から）:",
		"対象: go main",
		"生成物: 5 ファイル",
		"この単位が宣言する意味のうち、生成に入った規則:",
		"dispatch.shipment.hold_reason_required — 規則 dispatch.shipment.hold_reason_required（semantic/dispatch/hold-reason-rules.tei.md:17）",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("generation trace lacks %q:\n%s", want, out.String())
		}
	}
}

func TestProjectIndexTraceDoesNotAssignForeignGenerationRulesToCurrentUnit(t *testing.T) {
	// A publication from a different manifest cannot establish the scope of
	// any recorded rule in the current feature map.
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "project-index", "nested"),
		"", "text", "customer", generationRecordFixture(t), false, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "この単位が宣言する意味のうち、生成に入った規則:") {
		t.Fatalf("an unrelated unit reports a lowered rule:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "現在の単位・下位への所属: 未判定") {
		t.Fatalf("the empty case does not say what it is not:\n%s", out.String())
	}
}

func TestProjectIndexTraceCarriesTheGenerationInJSON(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"),
		"", "json", "dispatch.shipment", generationRecordFixture(t), false, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result struct {
			Generation *struct {
				Directory         string                `json:"directory"`
				SourceRevision    string                `json:"sourceRevision"`
				Files             int                   `json:"files"`
				InputRecordDigest string                `json:"inputRecordDigest"`
				ManifestFiles     []record.ManifestFile `json:"manifestFiles"`
				Rules             []struct {
					Subject struct {
						Kind string `json:"kind"`
						ID   string `json:"id"`
					} `json:"subject"`
					Scope string `json:"scope"`
				} `json:"rules"`
			} `json:"generation"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "memberEvidence") {
		t.Fatal("records-only trace included member evidence")
	}
	generation := envelope.Result.Generation
	if generation == nil {
		t.Fatalf("no generation in the trace JSON:\n%s", out.String())
	}
	if generation.Directory == "" || generation.SourceRevision == "" || generation.Files != 5 {
		t.Fatalf("generation=%+v, want the record identity and 5-member bundle", generation)
	}
	if generation.InputRecordDigest != "51f95718a9ed9849f3f1848aadddfd792b72939ace21c14b9a04526fad3dfdf9" {
		t.Fatalf("inputRecordDigest=%q", generation.InputRecordDigest)
	}
	wantFiles := []record.ManifestFile{
		{Path: "app.go", SHA256: "0a8280e5aee9e79040a7e8028430ef84b8d08fe80e8582a977d255932479e1a5", Writer: "tei.targetgen/go-application/v0"},
		{Path: "decimal.go", SHA256: "03fdcdee32e8c3e0d67371d860970f7d137e505811a73022155652e32d44047e", Writer: "tei.targetgen/go-application/v0"},
		{Path: "hold_reason_required_required_if.go", SHA256: "7655e15399dfd2defaf25d788fb469953bda8c32137fc12a0538a38b4ce0ade8", Writer: "tei.targetgen/go-application/v0"},
		{Path: "presence_read.go", SHA256: "599b09537ca2a8c4c00820b7c1afb269ece23b46296ed7aee416e238627efbef", Writer: "tei.targetgen/go-application/v0"},
		{Path: "result.go", SHA256: "f2a5db3e45d62181cb28041552b1667a88a2e0ca41d25dc48a6a27d35604bd85", Writer: "tei.targetgen/go-application/v0"},
	}
	if !reflect.DeepEqual(generation.ManifestFiles, wantFiles) {
		t.Fatalf("manifestFiles=%+v, want %+v", generation.ManifestFiles, wantFiles)
	}
	if len(generation.Rules) != 1 || generation.Rules[0].Subject.ID != "dispatch.shipment.hold_reason_required" ||
		generation.Rules[0].Scope != "unit" {
		t.Fatalf("generation rules=%+v, want the unit's own rule", generation.Rules)
	}
}

func TestProjectIndexTraceExposesLegacyManifestMembersWithoutInputDigest(t *testing.T) {
	root := t.TempDir()
	manifest := record.NewManifest("", []record.FileContent{{Path: "bundle.bin", Content: []byte("bundle")}}, "fixture-writer", "fixture-hook")
	manifestFiles := append([]record.ManifestFile{}, manifest.Files...)
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "codegen-manifest.json"), manifestJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	generation, err := readProjectIndexGeneration(root, false)
	if err != nil {
		t.Fatalf("read legacy generation: %v", err)
	}
	if generation.Files != 1 || generation.InputRecordDigest != "" {
		t.Fatalf("legacy bundle files=%d inputRecordDigest=%q", generation.Files, generation.InputRecordDigest)
	}
	if !reflect.DeepEqual(generation.ManifestFiles, manifestFiles) {
		t.Fatalf("manifestFiles=%+v, want manifest.Files %+v", generation.ManifestFiles, manifestFiles)
	}
	if _, err := readProjectIndexGeneration(root, true); !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "bundle.bin") {
		t.Fatalf("expected missing legacy member bundle.bin, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "bundle.bin"), []byte("bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacyTrace, err := readProjectIndexGeneration(root, true)
	if err != nil {
		t.Fatalf("trace legacy generation members: %v", err)
	}
	if e := legacyTrace.MemberEvidence; e == nil || e.InputRecordAvailable || !e.ManifestListedBytesMatchedRecordedDigestsWhenRead || len(e.Members) != 1 || len(e.Members[0].RecordedSubjectsNamedByHeader) != 0 {
		t.Fatalf("legacy member evidence: %+v", legacyTrace.MemberEvidence)
	}

	emptyRoot := t.TempDir()
	emptyManifestJSON, err := json.Marshal(record.NewManifest("", nil, "fixture-writer", ""))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(emptyRoot, "codegen-manifest.json"), emptyManifestJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	emptyGeneration, err := readProjectIndexGeneration(emptyRoot, false)
	if err != nil {
		t.Fatalf("read empty legacy generation: %v", err)
	}
	if emptyGeneration.Files != 0 || emptyGeneration.ManifestFiles == nil || len(emptyGeneration.ManifestFiles) != 0 {
		t.Fatalf("empty manifest files=%#v count=%d, want non-nil empty inventory", emptyGeneration.ManifestFiles, emptyGeneration.Files)
	}
}

func TestProjectIndexTraceWithoutAGenerationOmitsIt(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"), "", "json", "dispatch.shipment", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "generation") {
		t.Fatalf("a trace without -generation reports one:\n%s", out.String())
	}
}

func TestProjectIndexTraceRefusesAnUnreadableGenerationBeforeAnyProjection(t *testing.T) {
	empty := t.TempDir()
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"),
		"", "text", "dispatch.shipment", empty, false, 0)
	// The failure is carried in the envelope, which is how the other
	// project-index failures are reported: a written failure is not also returned
	// as a Go error.
	if err != nil {
		t.Fatalf("err=%v, want the failure in the envelope; body=%s", err, out.String())
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2", code)
	}
	var envelope struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if decodeErr := json.Unmarshal([]byte(out.String()), &envelope); decodeErr != nil || envelope.Error == nil {
		t.Fatalf("no failure envelope: %v\n%s", decodeErr, out.String())
	}
	if envelope.Error.Code != "PROJECT_INDEX_GENERATION_FAILED" {
		t.Fatalf("error code=%q", envelope.Error.Code)
	}
	if strings.Contains(out.String(), "変更範囲") {
		t.Fatalf("the projection was written after the record failed to read:\n%s", out.String())
	}
}

func TestProjectIndexGenerationMembersFlags(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	binary := sharedCLIBinary(t)
	root, dir := publishProjectIndexSubtree(t)
	base := []string{"project-index", "-workspace", root, "-generation-members"}
	for _, flags := range [][]string{nil, {"-trace", "hq"}, {"-generation", dir}} {
		got := runCLIProcessWithStreams(t, binary, append(base, flags...)...)
		if got.code != 2 || !strings.Contains(got.stdout, "INVALID_ARGUMENT") || !strings.Contains(got.stdout, "-generation-members requires both -trace and -generation") {
			t.Fatalf("flags %v: %+v", flags, got)
		}
	}
	got := runCLIProcessWithStreams(t, binary, append(base, "-trace", "hq.desk", "-generation", dir)...)
	var response struct {
		SchemaVersion string
		Result        struct{ Generation projectIndexGeneration }
	}
	if got.code != 0 || json.Unmarshal([]byte(got.stdout), &response) != nil || response.SchemaVersion != "tei.cli.project-index/v0" ||
		response.Result.Generation.MemberEvidence == nil || len(response.Result.Generation.Rules) != 1 || response.Result.Generation.Rules[0].Scope != "unit" {
		t.Fatalf("member trace: %+v", got)
	}
}

func TestProjectIndexGenerationMembersRejectBadBytesBeforeProjection(t *testing.T) {
	for _, problem := range []string{"tampered", "missing", "traversal", "symlink"} {
		t.Run(problem, func(t *testing.T) {
			root, dir := publishProjectIndexSubtree(t)
			memberName := "result.go"
			path := filepath.Join(dir, memberName)
			switch problem {
			case "tampered":
				writeHostFile(t, dir, "result.go", "changed")
			case "missing":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "traversal":
				// Use a one-member manifest so the traversal path is still a
				// valid sorted manifest and rejection comes from os.Root containment.
				memberName = "../result.go"
				path = filepath.Join(dir, "result.go")
				input, err := os.ReadFile(filepath.Join(dir, "input-record.json"))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(path, filepath.Join(filepath.Dir(dir), "result.go")); err != nil {
					t.Fatal(err)
				}
				manifest, err := json.Marshal(record.NewManifest(record.DigestHex(input), []record.FileContent{{Path: memberName, Content: []byte("outside")}}, "fixture", ""))
				if err != nil {
					t.Fatal(err)
				}
				writeHostFile(t, dir, "codegen-manifest.json", string(manifest))
			case "symlink":
				outside := filepath.Join(t.TempDir(), "result.go")
				if err := os.Rename(path, outside); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, path); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			var out bytes.Buffer
			code, err := projectIndexTraceCommandWithGeneration(&out, root, "", "text", "hq", dir, true, 0)
			if err != nil || code != 2 || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "PROJECT_INDEX_GENERATION_FAILED") || !strings.Contains(out.String(), memberName) || strings.Contains(out.String(), "memberEvidence") {
				t.Fatalf("failure: code=%d err=%v %s", code, err, out.String())
			}
		})
	}
}

func TestProjectIndexGenerationMembersLegacyWithoutInputRecord(t *testing.T) {
	dir := t.TempDir()
	file := record.FileContent{Path: "result.go", Content: []byte("// Code generated by TEI from dispatch.shipment;\n")}
	writeHostFile(t, dir, file.Path, string(file.Content))
	raw, err := json.Marshal(record.NewManifest("", []record.FileContent{file}, "fixture-writer", ""))
	if err != nil {
		t.Fatal(err)
	}
	writeHostFile(t, dir, "codegen-manifest.json", string(raw))

	g, err := readProjectIndexGeneration(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	e := g.MemberEvidence
	if e == nil || e.InputRecordAvailable || !e.ManifestListedBytesMatchedRecordedDigestsWhenRead ||
		len(e.Members) != 1 || len(e.Members[0].RecordedSubjectsNamedByHeader) != 0 {
		t.Fatalf("legacy member evidence: %+v", e)
	}
}

func TestProjectIndexGenerationMembersUnknownAndAbsentHeaders(t *testing.T) {
	dir := t.TempDir()
	input, err := os.ReadFile(filepath.Join(generationRecordFixture(t), "input-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	writeHostFile(t, dir, "input-record.json", string(input))
	files := []record.FileContent{
		{Path: "absent.go", Content: []byte("package main\n")},
		{Path: "unknown.go", Content: []byte("// Code generated by TEI from dispatch.shipment;\n")},
	}
	for _, file := range files {
		writeHostFile(t, dir, file.Path, string(file.Content))
	}
	raw, err := json.Marshal(record.NewManifest(record.DigestHex(input), files, "fixture-writer", ""))
	if err != nil {
		t.Fatal(err)
	}
	writeHostFile(t, dir, "codegen-manifest.json", string(raw))
	g, err := readProjectIndexGeneration(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	m := g.MemberEvidence.Members
	if len(m) != 2 || len(m[0].HeaderIDs) != 0 || !reflect.DeepEqual(m[1].HeaderIDs, []string{"dispatch.shipment"}) ||
		len(m[0].RecordedSubjectsNamedByHeader) != 0 || len(m[1].RecordedSubjectsNamedByHeader) != 0 {
		t.Fatalf("unmatched headers: %+v", m)
	}
}
