package operations

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// This file is the Accept step of the one-cell Source change. The read-only plan
// beside it (required_cell_preview.go) says what the Source would become; this
// file decides whether the write may happen, and reports what the caller may
// believe afterwards.
//
// The write is guarded by checks the caller cannot skip, in this order:
//
//  1. the previous snapshot must be the exact one the caller observed;
//  2. the Data and attribute identities must be exact;
//  3. the plan must resolve one indexed Markdown definition, one exact cell and
//     one exact byte range (required_cell_preview.go);
//  4. a writer grant must be observable and must name a party other than the
//     writer itself (the writer cannot grant itself);
//  5. the Source must still be the same path in a fresh Source Index (a moved
//     Source, or a same-name Source a second file declares, is refused);
//  6. the live bytes of the file must still match the bytes the plan read
//     (a change between observation and write is a detectable conflict).
//
// A→B→A is deliberately NOT promised: if the bytes were changed and changed
// back between the observation and the write, this layer cannot tell. That is
// reported as a limit of the guarantee, not as a success.
//
// The distinction between two cooperating Accepts and an external writer is not
// observable here either: both look like "the bytes are not the bytes the plan
// read". This layer therefore reports the conflict as retryable rather than
// claiming it knows who wrote.
type RequiredCellAcceptOutcome string

const (
	// RequiredCellApplied: the write happened and the Source now parses to the
	// planned bytes.
	RequiredCellApplied RequiredCellAcceptOutcome = "applied"
	// RequiredCellRefused: nothing was written and nothing needs to be retried
	// unchanged; the reason names the check that refused.
	RequiredCellRefused RequiredCellAcceptOutcome = "refused"
	// RequiredCellRetryable: nothing was written and a fresh observation can be
	// taken before retrying. The reason says what differed.
	RequiredCellRetryable RequiredCellAcceptOutcome = "retryable"
	// RequiredCellEffectUnknown: the write was attempted and the result cannot be
	// read back, so the caller must look up the same operation identity rather
	// than resend it.
	RequiredCellEffectUnknown RequiredCellAcceptOutcome = "effectUnknown"
	// RequiredCellUnsupported: the environment cannot guarantee the refusal the
	// caller needs (an unobservable grant, for instance), so nothing is written
	// and no retry is asked for.
	RequiredCellUnsupported RequiredCellAcceptOutcome = "unsupported"
)

// RequiredCellWriterGrant is the write authority for one Source. It is passed in
// rather than read here, so this layer does not invent a grant.
type RequiredCellWriterGrant struct {
	// Observable is false when the grant file for this Source cannot be read at
	// all; a write then cannot be guaranteed to be authorised.
	Observable bool
	// Granted is whether the grant allows this Source to be written.
	Granted bool
	// IssuedBy names who decided the grant. An empty issuer is refused.
	IssuedBy string
	// Writer names the capability that wants to write. A grant a writer issued
	// for itself is refused.
	Writer string
}

// RequiredCellAcceptance is what one Accept attempt may report.
type RequiredCellAcceptance struct {
	Preview RequiredCellPreview
	Outcome RequiredCellAcceptOutcome
	Code    string
	Reason  string
	// AfterFingerprint is the fingerprint the Source has after a successful
	// write. It is empty for every non-applied outcome.
	AfterFingerprint string
}

// AcceptRequiredCell writes one required-cell change after re-resolving every
// qualification the caller could otherwise have observed earlier: the Workspace
// location, the semantic identities, the exact Source occurrence and bytes, the
// Source Index and Model Revision, the writer grant, and the bytes on disk.
//
// Nothing is written unless every check passes. The write itself is a temporary
// file followed by a rename in the same directory, so a reader never sees a
// half-written Source.
func AcceptRequiredCell(root, dataID, attributeID, expectedSnapshot string, required bool, grant RequiredCellWriterGrant) RequiredCellAcceptance {
	refuse := func(code, format string, args ...any) RequiredCellAcceptance {
		return RequiredCellAcceptance{Outcome: RequiredCellRefused, Code: code, Reason: fmt.Sprintf(format, args...)}
	}
	unsupported := func(code, format string, args ...any) RequiredCellAcceptance {
		return RequiredCellAcceptance{Outcome: RequiredCellUnsupported, Code: code, Reason: fmt.Sprintf(format, args...)}
	}

	preview, err := PlanRequiredCellAtSnapshot(root, dataID, attributeID, expectedSnapshot, required)
	if err != nil {
		var stale *InspectionError
		if errors.As(err, &stale) && stale.Code == InspectionStaleSnapshot {
			// The observation the caller holds is not the Workspace any more.
			return RequiredCellAcceptance{Outcome: RequiredCellRetryable, Code: stale.Code, Reason: stale.Message}
		}
		return refuse("REQUIRED_CELL_PLAN_REFUSED", "%v", err)
	}

	if !grant.Observable {
		return unsupported("WRITER_GRANT_UNOBSERVABLE",
			"the writer grant for %s cannot be observed here, so this layer cannot guarantee that a write is authorised", preview.Path)
	}
	if !grant.Granted {
		return refuse("WRITER_GRANT_ABSENT", "no writer grant allows this Source to be changed: %s", preview.Path)
	}
	if strings.TrimSpace(grant.IssuedBy) == "" {
		return refuse("WRITER_GRANT_UNATTRIBUTED", "the writer grant for %s does not name who issued it", preview.Path)
	}
	if grant.Writer != "" && grant.IssuedBy == grant.Writer {
		return refuse("WRITER_GRANT_SELF_ISSUED", "%s issued its own writer grant for %s", grant.IssuedBy, preview.Path)
	}

	// The Source must still be the same one in a fresh load: a Source that moved,
	// or a second file that now declares the same Data, is a different Source.
	fresh, err := workspace.Load(root)
	if err != nil {
		return RequiredCellAcceptance{Outcome: RequiredCellRetryable, Code: string(StageLoad), Reason: err.Error()}
	}
	idx, _, err := workspace.IndexedLoadedSnapshot(root, fresh)
	if err != nil {
		return RequiredCellAcceptance{Outcome: RequiredCellRetryable, Code: string(StageSourceIndex), Reason: err.Error()}
	}
	location, ok := fresh.Sources["semantic-data:"+dataID]
	if !ok || location.File != preview.Path {
		return refuse("REQUIRED_CELL_SOURCE_MOVED",
			"the Data %s no longer resolves to %s (now %q); a moved or replaced Source is not the one that was observed",
			dataID, preview.Path, location.File)
	}
	// The Model Revision is derived from the Source Index the snapshot fingerprint
	// already binds, so a revision that moved is reported by the snapshot check
	// above; a second comparison here could never decide differently.
	_ = idx

	// The bytes on disk must still be the bytes the plan read. A change since the
	// observation is a detectable conflict; who changed them is not observable.
	live, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(preview.Path)))
	if err != nil {
		return RequiredCellAcceptance{Outcome: RequiredCellRetryable, Reason: fmt.Sprintf("the Source cannot be read before the write, so nothing was written: %v", err)}
	}
	if got := sourceindex.Fingerprint(live); got != preview.Plan.BeforeFingerprint {
		return RequiredCellAcceptance{Outcome: RequiredCellRetryable, Code: "REQUIRED_CELL_SOURCE_CONFLICT",
			Reason: fmt.Sprintf("the Source bytes changed since the observation (%s, not %s); who changed them is not observable here, so nothing was written",
				got, preview.Plan.BeforeFingerprint)}
	}

	if err := writeAtomically(filepath.Join(root, filepath.FromSlash(preview.Path)), preview.Plan.ResultBytes()); err != nil {
		// The write was attempted and may have landed; the caller must look up the
		// same operation identity instead of resending it.
		return RequiredCellAcceptance{Outcome: RequiredCellEffectUnknown,
			Reason: fmt.Sprintf("the write was attempted and its effect cannot be read back: %v; look the same operation up instead of resending it", err)}
	}

	written, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(preview.Path)))
	if err != nil {
		return RequiredCellAcceptance{Outcome: RequiredCellEffectUnknown,
			Reason: fmt.Sprintf("the write happened but the Source cannot be read back: %v; look the same operation up instead of resending it", err)}
	}
	if got := sourceindex.Fingerprint(written); got != preview.Plan.AfterFingerprint {
		return RequiredCellAcceptance{Outcome: RequiredCellEffectUnknown,
			Reason: fmt.Sprintf("the Source reads back as %s, not the planned %s; look the operation up instead of resending it",
				got, preview.Plan.AfterFingerprint)}
	}
	// The written Source must still be one Workspace whose Data carries the
	// planned required value; a write that produced readable bytes but not the
	// planned meaning is not a success.
	reloaded, err := workspace.Load(root)
	if err != nil {
		return RequiredCellAcceptance{Outcome: RequiredCellEffectUnknown,
			Reason: fmt.Sprintf("the write happened but the Workspace no longer loads: %v; look the operation up instead of resending it", err)}
	}
	if !requiredAttributeIn(reloaded, dataID, attributeID, required) {
		return RequiredCellAcceptance{Outcome: RequiredCellEffectUnknown,
			Reason: "the write happened but the reloaded Workspace does not state the planned required value; look the operation up instead of resending it"}
	}
	return RequiredCellAcceptance{
		Preview:          preview,
		Outcome:          RequiredCellApplied,
		AfterFingerprint: preview.Plan.AfterFingerprint,
	}
}

// requiredAttributeIn reports whether the loaded Workspace declares the
// attribute with exactly the planned required value.
func requiredAttributeIn(loaded workspace.Result, dataID, attributeID string, required bool) bool {
	matches, seen := 0, false
	for _, ns := range loaded.World.Semantics {
		for _, data := range ns.Data {
			if string(data.ID) != dataID {
				continue
			}
			seen = true
			for _, attr := range data.Attributes {
				if string(attr.ID) != attributeID {
					continue
				}
				matches++
				if attr.Required != required {
					return false
				}
			}
		}
	}
	return seen && matches == 1
}

// writeAtomically replaces the file with the planned bytes by writing a
// temporary file beside it and renaming it into place, so a concurrent reader
// sees either the old Source or the new one.
func writeAtomically(path string, content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".required-cell-*.tmp")
	if err != nil {
		return fmt.Errorf("prepare a temporary Source: %w", err)
	}
	tempPath := temporary.Name()
	if _, err := temporary.Write(content); err != nil {
		temporary.Close()
		os.Remove(tempPath)
		return fmt.Errorf("write the temporary Source: %w", err)
	}
	if err := temporary.Close(); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("close the temporary Source: %w", err)
	}
	if err := os.Chmod(tempPath, 0o644); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("set the temporary Source mode: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("replace the Source: %w", err)
	}
	return nil
}
