package targetgen

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// An attempt is kept while its write is not settled. The screen offers to give
// it up only after a refusal, a lookup the Host answered without a receipt, and
// a request that states the row version it was decided on. Giving up never sends a save.
func TestGeneratedScreenReleasesAnAttemptOnlyAfterARefusalAndALookup(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; the generated recovery script was not observed")
	}
	type answer struct {
		Status int               `json:"status"`
		Body   map[string]string `json:"body"`
	}
	type step struct {
		Name   string            `json:"name"`
		Body   map[string]any    `json:"body"`
		Inputs map[string]string `json:"inputs,omitempty"`
		Save   answer            `json:"save"`
		Lookup *answer           `json:"lookup,omitempty"`
		Late   bool              `json:"late,omitempty"`
		// Cleared empties the tab's storage while the page stays open.
		Cleared bool `json:"cleared,omitempty"`
	}
	type report struct {
		Name                string
		KeptAfterSave       bool
		ReleaseBeforeLookup bool
		ReleaseAfterLookup  bool
		KeptAfterLookup     bool
		KeptAfterRelease    bool
		HintAfterSave       bool
		Calls               []string
		Acks                string
	}
	refused := func(status int, code, conflict string) answer {
		body := map[string]string{"status": "rejected", "code": code}
		if conflict != "" {
			body["conflict"] = conflict
		}
		return answer{status, body}
	}
	looked := func(status int, state, code string) *answer {
		return &answer{status, map[string]string{"status": state, "code": code}}
	}
	conflict := refused(409, "SAVE_EXPECTED_STATE_CONFLICT", "row-version")
	unauthorized := refused(403, "COMMAND_UNAUTHORIZED", "")
	unread := refused(503, "TARGET_PERMISSION_UNAVAILABLE", "")
	failed := refused(400, "COMMAND_EXECUTION_FAILED", "")
	timedOut := refused(400, "TIMEOUT", "")
	unrecorded := refused(400, "COMMAND_RECORD_FAILED", "")
	uncertain := answer{502, map[string]string{"status": "unknown", "code": "COMMAND_EFFECT_UNKNOWN"}}
	entry := refused(503, "HOST_REFUSED", "")
	invalid := refused(400, "INVALID_REQUEST", "")
	lost := answer{502, map[string]string{"status": "unknown", "code": "HOST_OUTCOME_UNKNOWN"}}
	applied := answer{200, map[string]string{"status": "applied"}}
	missing := looked(502, "unknown", "LOOKUP_NOT_RECORDED")
	unavailable := looked(502, "unknown", "LOOKUP_UNAVAILABLE")
	confirmed := looked(200, "applied", "LOOKUP_CONFIRMED")

	edit := map[string]any{"id": "1", "amount": "10", "expected": map[string]string{"amount": "10"}, "expectedVersion": "1"}
	approve := map[string]any{"id": "1", "expectedVersion": "1"}
	unstated := map[string]any{"id": "1"}
	unversioned := map[string]any{"id": "1", "amount": "10", "expected": map[string]string{"amount": "10"}}
	changed := map[string]string{"amount": "25"}

	cases := []struct {
		step
		kept, release, keptAfterLookup bool
	}{
		{step{Name: "conflict, no receipt", Body: edit, Inputs: changed, Save: conflict, Lookup: missing}, true, true, true},
		{step{Name: "conflict whose first copy wrote", Body: edit, Inputs: changed, Save: conflict, Lookup: confirmed}, true, false, false},
		{step{Name: "conflict, lookup unavailable", Body: edit, Inputs: changed, Save: conflict, Lookup: unavailable}, true, false, true},
		{step{Name: "refused approval of an unchanged row", Body: approve, Save: unauthorized, Lookup: missing}, true, true, true},
		{step{Name: "permission could not be read", Body: approve, Save: unread, Lookup: missing}, true, true, true},
		{step{Name: "lost answer, no receipt", Body: edit, Inputs: changed, Save: lost, Lookup: missing}, true, false, true},
		{step{Name: "failed, no receipt", Body: approve, Save: failed, Lookup: missing}, true, true, true},
		{step{Name: "failed, first copy wrote", Body: approve, Save: failed, Lookup: confirmed}, true, false, false},
		{step{Name: "failed, lookup unavailable", Body: approve, Save: failed, Lookup: unavailable}, true, false, true},
		{step{Name: "timed out before the commit", Body: approve, Save: timedOut, Lookup: missing}, true, true, true},
		{step{Name: "commit not confirmed", Body: approve, Save: uncertain, Lookup: missing}, true, false, true},
		{step{Name: "a failure this screen does not know", Body: approve, Save: unrecorded, Lookup: missing}, true, false, true},
		{step{Name: "failed, no version", Body: unversioned, Save: failed, Lookup: missing}, true, false, true},
		{step{Name: "refusal of a request that states no row", Body: unstated, Save: unauthorized, Lookup: missing}, true, false, true},
		{step{Name: "values without a version", Body: unversioned, Inputs: changed, Save: conflict, Lookup: missing}, true, false, true},
		{step{Name: "kept values without a version", Body: unversioned, Save: conflict, Lookup: missing}, true, false, true},
		{step{Name: "another writer at the Host", Body: approve, Save: refused(409, "WRITER_MISMATCH", ""), Lookup: unavailable}, true, false, true},
		{step{Name: "no place for the receipt", Body: approve, Save: refused(503, "RECEIPT_UNAVAILABLE", ""), Lookup: unavailable}, true, false, true},
		{step{Name: "the attempt cannot be verified", Body: approve, Save: refused(403, "ATTEMPT_UNAVAILABLE", ""), Lookup: unavailable}, true, false, true},
		{step{Name: "the attempt cannot be bound", Body: approve, Save: refused(400, "INVALID_ATTEMPT", ""), Lookup: missing}, true, true, true},
		{step{Name: "invalid request", Body: approve, Save: invalid}, false, false, false},
		{step{Name: "the login entry cannot ask the issuer", Body: approve, Save: entry, Lookup: looked(503, "rejected", "HOST_REFUSED")}, true, false, true},
		{step{Name: "the issuer answers again", Body: approve, Save: entry, Lookup: missing}, true, true, true},
		{step{Name: "late refusal", Body: approve, Save: unauthorized, Late: true, Lookup: missing}, true, false, true},
		{step{Name: "storage cleared under an open page", Body: approve, Save: unauthorized, Lookup: confirmed, Cleared: true}, true, false, false},
		{step{Name: "late confirmation", Body: approve, Save: applied, Late: true}, false, false, false},
	}
	steps := make([]step, len(cases))
	for i := range cases {
		steps[i] = cases[i].step
	}
	dir := t.TempDir()
	raw, err := json.Marshal(steps)
	if err != nil {
		t.Fatal(err)
	}
	script, input := filepath.Join(dir, "screen.js"), filepath.Join(dir, "cases.json")
	if err := os.WriteFile(script, []byte(screenOperationResultScriptForTest(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(node, filepath.Join("testdata", "screen_recovery_release.cjs"), script, input)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		t.Fatalf("run the generated script: %v\n%s", err, stderr.String())
	}
	var got []report
	if err := json.Unmarshal(out, &got); err != nil || len(got) != len(cases) {
		t.Fatalf("report: %v\n%s", err, out)
	}
	for i, want := range cases {
		t.Run(want.Name, func(t *testing.T) {
			g := got[i]
			if g.KeptAfterSave != want.kept || g.ReleaseBeforeLookup || g.ReleaseAfterLookup != want.release || g.KeptAfterLookup != want.keptAfterLookup {
				t.Errorf("got %+v, want kept=%t release=%t keptAfterLookup=%t", g, want.kept, want.release, want.keptAfterLookup)
			}
			// Another tab is held only while the save may still have applied. A
			// refusal leaves the attempt in its own tab alone.
			code := want.Save.Body["code"]
			held := want.Save.Body["status"] == "unknown" || code == "COMMAND_EXECUTION_FAILED" ||
				code == "TIMEOUT" || code == "COMMAND_RECORD_FAILED" ||
				want.Late && want.Save.Body["status"] == "rejected" // an answer to an older operation changes nothing
			if g.HintAfterSave != held {
				t.Errorf("the row is held for another tab=%t, want %t", g.HintAfterSave, held)
			}
			// Only a confirmed save is reported as seen, once. A refusal, a missing
			// receipt or giving the attempt up must leave it on the pending list.
			acks := ""
			if want.Save.Body["status"] == "applied" || want.Lookup == confirmed && !want.Cleared {
				acks = "/op/result"
			}
			if g.Acks != acks {
				t.Errorf("acknowledged %q, want %q", g.Acks, acks)
			}
			if want.release && g.KeptAfterRelease {
				t.Error("the released attempt is still kept")
			}
			for _, call := range g.Calls {
				if call == "/op POST" {
					t.Error("the save was sent again")
				}
				if want.Cleared {
					t.Errorf("the open page still sent %s", call)
				}
			}
		})
	}
}

// A receipt is bound to the screen's source revision. After a regeneration the
// kept attempt is neither looked up nor given up, and the screen says why.
func TestGeneratedScreenExplainsAnAttemptOfAnEarlierGeneration(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	type save struct {
		Name        string         `json:"name"`
		Body        map[string]any `json:"body"`
		Save        any            `json:"save"`
		Regenerated bool           `json:"regenerated"`
		Writer      string         `json:"writer"`
	}
	lost := map[string]any{"status": 502, "body": map[string]string{"status": "unknown", "code": "HOST_OUTCOME_UNKNOWN"}}
	conflict := map[string]any{"status": 409, "body": map[string]string{"status": "rejected", "code": "SAVE_EXPECTED_STATE_CONFLICT", "conflict": "row-version"}}
	versioned := map[string]any{"id": "1", "expectedVersion": "1"}
	unversioned := map[string]any{"id": "1", "amount": "10", "expected": map[string]string{"amount": "10"}}
	cases := []struct {
		save
		newTab bool
	}{
		{save{"lost answer", versioned, lost, true, "w"}, true},
		{save{"conflict", versioned, conflict, true, "w"}, true},
		{save{"no version", unversioned, lost, true, "w"}, false},
		{save{"another writer", versioned, lost, true, "other"}, false},
	}
	inputs := make([]save, len(cases))
	for i := range cases {
		inputs[i] = cases[i].save
	}
	raw, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script, input := filepath.Join(dir, "screen.js"), filepath.Join(dir, "cases.json")
	if err := os.WriteFile(script, []byte(screenOperationResultScriptForTest(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, filepath.Join("testdata", "screen_recovery_release.cjs"), script, input).Output()
	if err != nil {
		t.Fatalf("run the generated script: %v", err)
	}
	var got []struct {
		KeptAfterLookup bool
		Calls, Buttons  []string
		Next            string
		Submit          bool
	}
	if err := json.Unmarshal(out, &got); err != nil || len(got) != len(cases) {
		t.Fatalf("report: %v\n%s", err, out)
	}
	for i, want := range cases {
		t.Run(want.Name, func(t *testing.T) {
			g := got[i]
			if !g.KeptAfterLookup || len(g.Calls) != 0 || len(g.Buttons) != 0 || g.Submit {
				t.Errorf("got %+v, want the attempt kept, nothing sent and no button", g)
			}
			if !strings.Contains(g.Next, "作り直された") || strings.Contains(g.Next, "新しいタブ") != want.newTab {
				t.Errorf("next step %q, want a new tab suggested=%t", g.Next, want.newTab)
			}
		})
	}
}

// A new revision changes the source a receipt is bound to, not the writer: the
// screen compares the writer alone before it suggests a new tab.
func TestGeneratedScreenNamesTheWriterApartFromTheRevision(t *testing.T) {
	values := func(writer, revision string) (source, target string) {
		var b bytes.Buffer
		if err := writeScreenHandler(&b, &Reader{}, nil, "/orders", false, nil, []Operation{{ID: "app.update", Writer: writer, Revision: revision}}); err != nil {
			t.Fatal(err)
		}
		text := b.String()
		value := func(name string) string {
			_, rest, ok := strings.Cut(text, "var "+name+" = map[string]string{\n")
			line, _, _ := strings.Cut(rest, "\n")
			if !ok || !strings.Contains(line, "sha256.Sum256(") {
				t.Fatalf("%s is not generated: %q", name, line)
			}
			return line
		}
		return value("screenRecoveryFor"), value("screenRecoveryWriterFor")
	}
	source1, writer1 := values("east", "rev1")
	source2, writer2 := values("east", "rev2")
	_, other := values("west", "rev1")
	if source1 == source2 {
		t.Error("a receipt of an earlier generation would be looked up")
	}
	if writer1 != writer2 {
		t.Error("the writer looks different after a new revision")
	}
	if writer1 == other {
		t.Error("another writer looks the same")
	}
}
