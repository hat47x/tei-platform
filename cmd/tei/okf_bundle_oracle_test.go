package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
)

// K1-C (#4386): the CLI's whole-bundle result for the K1 fixture against the
// baseline of testdata/okf-k1-reader.expected.json. The oracle is PROVISIONAL and
// was derived from the OKF v0.2 spec, not from this CLI; the per-case comparison
// lives in internal/okf (TestOracleReader). This only checks that the CLI passes
// the Reader's verdict through unchanged.
func TestOKFBundleCLIAgainstOracleBaseline(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/okf-k1-reader.expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Baseline struct {
			Expect struct {
				FormatConformant bool                      `json:"formatConformant"`
				Completeness     string                    `json:"completeness"`
				Counts           map[string]int            `json:"counts"`
				ConceptIDs       []string                  `json:"conceptIds"`
				Files            map[string]map[string]any `json:"files"`
			} `json:"expect"`
		} `json:"baseline"`
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	want := oracle.Baseline.Expect

	cmd := exec.Command(sharedCLIBinary(t), "okf-bundle", "-root", okfFixturePath)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
	var env struct {
		Result struct {
			Concepts []struct {
				ConceptID string `json:"conceptId"`
				Path      string `json:"path"`
				Digest    string `json:"artifactDigest"`
			} `json:"concepts"`
			Format struct {
				Conformant bool `json:"conformant"`
				Concepts   int  `json:"concepts"`
				Indexes    int  `json:"indexes"`
				Logs       int  `json:"logs"`
			} `json:"format"`
			Completeness struct {
				Complete bool `json:"complete"`
			} `json:"completeness"`
		} `json:"result"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	r := env.Result
	if r.Format.Conformant != want.FormatConformant {
		t.Errorf("formatConformant: oracle=%v cli=%v", want.FormatConformant, r.Format.Conformant)
	}
	if got := map[bool]string{true: "complete", false: "incomplete"}[r.Completeness.Complete]; got != want.Completeness {
		t.Errorf("completeness: oracle=%s cli=%s", want.Completeness, got)
	}
	if r.Format.Concepts != want.Counts["concepts"] || r.Format.Indexes != want.Counts["indexes"] || r.Format.Logs != want.Counts["logs"] {
		t.Errorf("counts: oracle=%v cli=%+v", want.Counts, r.Format)
	}
	var ids []string
	for _, c := range r.Concepts {
		ids = append(ids, c.ConceptID)
		if f, ok := want.Files[c.Path]; ok && c.Digest != "sha256:"+f["sha256"].(string) {
			t.Errorf("digest %s: oracle=%v cli=%s", c.Path, f["sha256"], c.Digest)
		}
	}
	sort.Strings(ids)
	wantIDs := append([]string{}, want.ConceptIDs...)
	sort.Strings(wantIDs)
	if strings.Join(ids, ",") != strings.Join(wantIDs, ",") {
		t.Errorf("conceptIds: oracle=%v cli=%v", wantIDs, ids)
	}
}
