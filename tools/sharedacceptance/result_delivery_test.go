package sharedacceptance

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type resultDeliveryFault struct {
	mode  string
	calls int
	bytes.Buffer
}

func (w *resultDeliveryFault) Write(p []byte) (int, error) {
	w.calls++
	n := len(p)
	var err error
	switch w.mode {
	case "zero-error":
		n, err = 0, errors.New("injected result delivery failure")
	case "partial-error":
		n, err = len(p)/2, errors.New("injected result delivery failure")
	case "short-nil":
		n = len(p) / 2
	case "full-error":
		err = errors.New("injected result delivery failure")
	default:
		panic("unknown fault mode")
	}
	_, _ = w.Buffer.Write(p[:n])
	return n, err
}

// io.WriteString must not bypass the injected failure via bytes.Buffer.
func (w *resultDeliveryFault) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func TestRequiredCellAcceptResultDeliveryFailure(t *testing.T) {
	for _, mode := range []string{"zero-error", "partial-error", "short-nil", "full-error"} {
		t.Run(mode, func(t *testing.T) {
			root, original := requiredAuthoringWorkspace(t)
			before := revisionOfDir(t, root)
			yes := true
			candidate := requiredCandidate(before, &yes)
			candidatePath := filepath.Join(t.TempDir(), "candidate.json")
			if err := os.WriteFile(candidatePath, mustJSON(t, candidate), 0o600); err != nil {
				t.Fatal(err)
			}
			review := reviewFingerprintViaCLI(t, root, candidatePath)
			sourceBefore := treeDigest(t, root)
			for _, command := range [][]string{{"preview"}, {"review", "-format", "text"}} {
				out := &resultDeliveryFault{mode: mode}
				var stderr bytes.Buffer
				args := append(append([]string{}, command...), "-workspace", root, "-candidate", candidatePath)
				if code := runCLI(args, out, &stderr); code != 1 || out.calls != 1 || !strings.Contains(stderr.String(), "結果の標準出力に失敗しました") {
					t.Fatalf("%s: code=%d calls=%d stderr=%q", command[0], code, out.calls, stderr.String())
				}
				assertTreeUnchanged(t, sourceBefore, treeDigest(t, root))
			}

			args := []string{"accept", "-workspace", root, "-candidate", candidatePath, "-expected-review-fingerprint", review}
			out := &resultDeliveryFault{mode: mode}
			var stderr bytes.Buffer
			if code := runCLI(args, out, &stderr); code != 1 || out.calls != 1 || !strings.Contains(stderr.String(), "結果の標準出力に失敗しました") {
				t.Fatalf("accept: code=%d calls=%d stderr=%q", code, out.calls, stderr.String())
			}

			// Independent expected bytes: only the selected Markdown cell changes.
			expected := strings.Replace(original, "| snapshotFingerprint | std.text | no | Snapshot |", "| snapshotFingerprint | std.text | yes | Snapshot |", 1)
			if expected == original {
				t.Fatal("fixture did not contain the expected cell")
			}
			got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(authoringRequiredFile)))
			if err != nil || string(got) != expected {
				t.Fatalf("accepted Source missing or unexpected edit: %v %q", err, got)
			}
			after := revisionOfDir(t, root)
			if before == after || !inspectedRequired(t, root) {
				t.Fatal("Source was not reloaded as required")
			}
			index, err := loadDecisionRecords(root, nil)
			if err != nil || len(index.Records) != 1 {
				t.Fatalf("accepted Decision record missing: %v %+v", err, index)
			}
			rec := index.Records[0]
			d := rec.Decision
			if rec.Status != "current" || rec.SourceEdits != "intact" || d.Decision != "accepted" || !d.SourceChanged || d.CandidateID != candidate.ID || d.ModelRevisionBefore != before || d.ModelRevisionAfter != after || d.ReviewBinding == nil || d.ReviewBinding.Fingerprint != review || len(d.SourceEdits) != 1 {
				t.Fatalf("unexpected recorded outcome: %+v", rec)
			}
			edit := d.SourceEdits[0]
			if edit.Path != authoringRequiredFile || edit.Created || edit.RemovedText != "no" || edit.InsertedText != "yes" ||
				edit.BeforeFingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(original))) ||
				edit.AfterFingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(expected))) {
				t.Fatalf("unexpected recorded Source edit: %+v", edit)
			}
			// Deliberately do not resubmit an operation whose response was lost.
		})
	}
}
