package sourceedit

// 編集判定と適用（#4533のS2・S3）。ProjectionからSourceへの逆編集は、写像全体の
// 性質ではなく操作ごとに安全が決まる。このmoduleは1件の値編集を判定し、安全な
// 場合だけSourceへ書く。
//
// 6状態の語彙は契約が定めるものである。WITHHELDは語彙としてだけ在る: それを
// 返す条件（Grant失効の時点）は持ち主の判断待ちで、このmoduleはまだ返さない
// （#4533のNOT RUN「Grant失効」）。語彙を先に固定するのは、後から状態を足す
// ときに呼び手の分岐を壊さないためである。
//
// APPLIED以外の状態では1 byteも書かない。REJECTEDだけは例外で、契約の適用順
// （span置換→validate→失敗時は復元）に従って一時的に書き、validateが落ちたら
// 元のbyteへ戻す。復元に失敗したときは、書込みが不完全だったことをDetailで
// 報告する。

import (
	"fmt"
	"os"
	"sort"

	"tei/internal/sourceindex"
)

// The six states one reverse edit can end in (#4533 S2).
const (
	EditStateApplied     = "APPLIED"
	EditStateStale       = "STALE"
	EditStateAmbiguous   = "AMBIGUOUS"
	EditStateUnsupported = "UNSUPPORTED"
	EditStateWithheld    = "WITHHELD"
	EditStateRejected    = "REJECTED"
)

// TypedEditPlan is one value edit a projection proposed.
type TypedEditPlan struct {
	// Subject is the subject whose value the projection edits. Its definition
	// reference must resolve to exactly one place in the index.
	Subject sourceindex.Subject
	// ReviewFingerprint is the artifact fingerprint the projection was made
	// against. It is the index's artifact fingerprint at projection time.
	ReviewFingerprint string
	// ProjectedValue is the span text the projection showed to the editor.
	ProjectedValue string
	// NewValue is what the edit writes into the value span.
	NewValue string
}

// TypedEditResult reports the judgment and, when the edit was applied, what it
// changed. It never carries a half-applied state: REJECTED means the bytes were
// restored, and every other non-APPLIED state means nothing was written.
type TypedEditResult struct {
	State string `json:"state"`
	// Detail says why in the terms the caller can act on.
	Detail string `json:"detail,omitempty"`
	// Candidates lists the definition references found for an AMBIGUOUS subject,
	// so the reader can see the alternatives instead of a count alone.
	Candidates []sourceindex.Reference `json:"candidates,omitempty"`
	// AppliedArtifact names the file the edit wrote when State is APPLIED.
	AppliedArtifact string `json:"appliedArtifact,omitempty"`
	// AppliedRange is the span the edit replaced, in the artifact's coordinates.
	AppliedRange sourceindex.Range `json:"appliedRange,omitempty"`
}

// ValidateWorkspace is the acceptance check the apply pipeline runs after
// writing the patched Source. It is the caller's existing `tei validate` (or
// any check with the same contract): it receives the workspace root and
// reports whether the edited Source is still valid.
type ValidateWorkspace func(root string) error

// JudgeAndApplyTypedEdit judges one reverse edit against the index and the
// bytes on disk, and applies it only in the order the contract fixes:
// fingerprint match → span value match → span replacement → validate →
// restore on failure (#4533 S3).
//
// The judgment reads the definition references for the plan's subject. Zero
// definitions mean the projection shows a subject the Source never declared:
// UNSUPPORTED, and not Ambiguous, because there is nothing to choose between
// (this is the N4 correction — a prototype that folded zero references into
// Ambiguous reported the wrong state). Two or more mean the display element
// resolves to several places: AMBIGUOUS, with the candidates named.
//
// A fingerprint that no longer matches the bytes on disk means the Source
// moved since the projection: STALE, and re-projecting is the fix (N1). A
// span that no longer holds the projected value is also STALE (N5). Neither
// writes a byte.
//
// The apply itself writes the span, runs validate, and restores the original
// bytes when validate refuses (N3): REJECTED, with the validate error as the
// detail. A restore that cannot complete is reported in the detail, because
// leaving the Source half-edited is worse than either state alone.
func JudgeAndApplyTypedEdit(index sourceindex.Index, root string, plan TypedEditPlan, validate ValidateWorkspace) (TypedEditResult, error) {
	refs := index.ReferencesFor(plan.Subject)
	var definitions []sourceindex.Reference
	for _, ref := range refs {
		if ref.Role == sourceindex.RoleDefinition {
			definitions = append(definitions, ref)
		}
	}
	if len(definitions) == 0 {
		return TypedEditResult{
			State:  EditStateUnsupported,
			Detail: fmt.Sprintf("%s:%s has no definition reference in the index; the projection names a subject the Source does not declare", plan.Subject.Kind, plan.Subject.ID),
		}, nil
	}
	if len(definitions) > 1 {
		sorted := append([]sourceindex.Reference(nil), definitions...)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].ArtifactPath != sorted[j].ArtifactPath {
				return sorted[i].ArtifactPath < sorted[j].ArtifactPath
			}
			return sorted[i].Range.Start.Offset < sorted[j].Range.Start.Offset
		})
		return TypedEditResult{
			State:      EditStateAmbiguous,
			Detail:     fmt.Sprintf("%d definition references resolve for %s:%s; the display element does not name one place", len(definitions), plan.Subject.Kind, plan.Subject.ID),
			Candidates: sorted,
		}, nil
	}
	ref := definitions[0]

	artifact, err := artifactOnDisk(root, ref.ArtifactPath)
	if err != nil {
		return TypedEditResult{State: EditStateUnsupported, Detail: err.Error()}, nil
	}
	data, err := os.ReadFile(artifact)
	if err != nil {
		return TypedEditResult{
			State:  EditStateStale,
			Detail: fmt.Sprintf("read %s: %v", ref.ArtifactPath, err),
		}, nil
	}

	// 版の一致（N1/N5）。Projection時のfingerprintが現在のbyteと一致しなければ、
	// offsetは別の内容を指している。書かずに再投影を促す。
	current := sourceindex.Fingerprint(data)
	if plan.ReviewFingerprint != "" && plan.ReviewFingerprint != current {
		return TypedEditResult{
			State:  EditStateStale,
			Detail: fmt.Sprintf("%s was %s when the projection was made, now %s; re-project before editing", ref.ArtifactPath, plan.ReviewFingerprint, current),
		}, nil
	}

	// span値の一致（N5）。spanの中身が投影値と違えば、offsetが同じでも値は別。
	if ref.Range.End.Offset > len(data) || ref.Range.Start.Offset < 0 || ref.Range.Start.Offset > ref.Range.End.Offset {
		return TypedEditResult{
			State:  EditStateStale,
			Detail: fmt.Sprintf("%s: span [%d,%d) is outside the %d bytes on disk", ref.ArtifactPath, ref.Range.Start.Offset, ref.Range.End.Offset, len(data)),
		}, nil
	}
	currentValue := string(data[ref.Range.Start.Offset:ref.Range.End.Offset])
	if plan.ProjectedValue != "" && currentValue != plan.ProjectedValue {
		return TypedEditResult{
			State:  EditStateStale,
			Detail: fmt.Sprintf("%s: bytes in the span are %q, the projection showed %q", ref.ArtifactPath, currentValue, plan.ProjectedValue),
		}, nil
	}

	// 適用（N3を含む）。書いてvalidateし、落ちたら元へ戻す。復元できないときは
	// そのことをDetailに残す——半分だけ編集されたSourceは、どちらの状態よりも悪い。
	patched := append([]byte(nil), data...)
	patched = append(patched[:ref.Range.Start.Offset], append([]byte(plan.NewValue), patched[ref.Range.End.Offset:]...)...)
	if err := os.WriteFile(artifact, patched, 0o644); err != nil {
		return TypedEditResult{
			State:  EditStateRejected,
			Detail: fmt.Sprintf("write %s: %v", ref.ArtifactPath, err),
		}, nil
	}
	if validate != nil {
		if err := validate(root); err != nil {
			if restoreErr := os.WriteFile(artifact, data, 0o644); restoreErr != nil {
				return TypedEditResult{
					State: EditStateRejected,
					Detail: fmt.Sprintf("validate refused the edit (%v), and restoring %s failed too: %v; the Source needs manual recovery",
						err, ref.ArtifactPath, restoreErr),
				}, nil
			}
			return TypedEditResult{
				State:  EditStateRejected,
				Detail: fmt.Sprintf("validate refused the edit: %v; the Source was restored", err),
			}, nil
		}
	}
	return TypedEditResult{State: EditStateApplied,
		Detail:          fmt.Sprintf("%s: replaced %q with %q", ref.ArtifactPath, currentValue, plan.NewValue),
		AppliedArtifact: ref.ArtifactPath,
		AppliedRange:    ref.Range,
	}, nil
}
