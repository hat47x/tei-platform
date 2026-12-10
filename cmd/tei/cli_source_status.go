package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// sourceStatusArgs is the grammar of source-status. The recorded snapshot is a
// file the caller holds; the current sources are a Workspace. Neither is
// inferred from the other.
type sourceStatusArgs struct {
	workspace string
	recorded  string
}

func sourceStatusFlagSet(args *sourceStatusArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("source-status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory whose current Source Index is read")
	fs.StringVar(&args.recorded, "recorded", "", "JSON file a caller recorded from `tei source-index` (the envelope or its result)")
	return fs
}

// Source Index drift kinds. The vocabulary is closed.
type sourceStatusDriftKind string

const (
	// sourceStatusWorkspaceMoved means the recorded snapshot names another
	// Workspace. Comparing files across Workspaces would report every
	// difference between them as a change of one of them, so no per-file
	// comparison is made.
	sourceStatusWorkspaceMoved sourceStatusDriftKind = "workspace-identity-moved"
	// sourceStatusSourceAdded means the current Workspace has a managed Source
	// the recorded index does not list.
	sourceStatusSourceAdded sourceStatusDriftKind = "source-added"
	// sourceStatusSourceRemoved means the recorded index lists a managed Source
	// the current Workspace no longer has.
	sourceStatusSourceRemoved sourceStatusDriftKind = "source-removed"
	// sourceStatusContentMoved means both sides list the same path with
	// different byte fingerprints.
	sourceStatusContentMoved sourceStatusDriftKind = "source-content-moved"
)

type sourceStatusDrift struct {
	Kind                sourceStatusDriftKind `json:"kind"`
	Path                string                `json:"path,omitempty"`
	RecordedFingerprint string                `json:"recordedFingerprint,omitempty"`
	CurrentFingerprint  string                `json:"currentFingerprint,omitempty"`
	Reason              string                `json:"reason,omitempty"`
}

type sourceStatusIdentity struct {
	Present bool   `json:"present"`
	Name    string `json:"name,omitempty"`
	// ManifestSHA256 is the identity of the Workspace manifest bytes. It is
	// not a Source revision.
	ManifestSHA256 string `json:"manifestSha256,omitempty"`
}

type sourceStatusWorkspaceComparison struct {
	Recorded sourceStatusIdentity `json:"recorded"`
	Current  sourceStatusIdentity `json:"current"`
	// Checked is false when the recorded file names no Workspace; whether the
	// snapshot belongs to this Workspace is then not established.
	Checked bool `json:"checked"`
	Matched bool `json:"matched"`
}

type sourceStatusSummary struct {
	Artifacts     int    `json:"artifacts"`
	ModelRevision string `json:"modelRevision"`
}

type sourceStatusRemediationCandidate struct {
	DriftKind sourceStatusDriftKind `json:"driftKind"`
	Path      string                `json:"path,omitempty"`
	Kind      string                `json:"kind"`
	Why       string                `json:"why"`
	Caveats   []string              `json:"caveats,omitempty"`
}

type sourceStatusUnderived struct {
	DriftKind sourceStatusDriftKind `json:"driftKind"`
	Path      string                `json:"path,omitempty"`
	Reason    string                `json:"reason"`
}

type sourceStatusRemediation struct {
	Candidates []sourceStatusRemediationCandidate `json:"candidates"`
	NotDerived []sourceStatusUnderived            `json:"notDerived"`
	Note       string                             `json:"note"`
	Unchecked  []string                           `json:"unchecked"`
}

type sourceStatusReport struct {
	Status      string                          `json:"status"`
	Workspace   sourceStatusWorkspaceComparison `json:"workspace"`
	Recorded    sourceStatusSummary             `json:"recorded"`
	Current     sourceStatusSummary             `json:"current"`
	Drifts      []sourceStatusDrift             `json:"drifts"`
	Remediation sourceStatusRemediation         `json:"remediation"`
	Note        string                          `json:"note"`
	Unchecked   []string                        `json:"unchecked"`
}

func runSourceStatusCommand(argv []string, out io.Writer) (int, error) {
	var args sourceStatusArgs
	fs := sourceStatusFlagSet(&args)
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "source-status")
			return 0, nil
		}
		return resultInvalidArgument(out, "source-status", err.Error())
	}
	return sourceStatusJSON(out, args, fs.NArg())
}

func sourceStatusJSON(out io.Writer, args sourceStatusArgs, extraArgs int) (int, error) {
	if extraArgs != 0 {
		return resultInvalidArgument(out, "source-status", "source-status does not accept positional arguments")
	}
	if args.workspace == "" {
		return resultInvalidArgument(out, "source-status", "source-status requires -workspace")
	}
	if args.recorded == "" {
		return resultInvalidArgument(out, "source-status",
			"source-status requires -recorded: a snapshot that was not named was not observed")
	}
	recorded, err := readRecordedSourceIndex(args.recorded)
	if err != nil {
		return resultInvalidArgument(out, "source-status", fmt.Sprintf("read -recorded: %v", err))
	}
	loaded, err := workspace.Load(args.workspace)
	if err != nil {
		return resultLoadFailure(out, "source-status", err)
	}
	current, err := workspace.BuildSourceIndex(args.workspace, loaded)
	if err != nil {
		return emitResult(out, resultFailure("source-status", resultCodeSourceIndexFailed, err), 2)
	}
	identity := loaded.Identity()
	report := compareSourceIndexes(recorded, current, identity)
	report.Remediation = suggestSourceStatusRemediation(report.Drifts)
	return emitResult(out, resultEnvelopeWithWorkspace("source-status", "", report, &identity), 0)
}

// recordedSourceIndex is the part of a recorded snapshot this read compares:
// the managed Source artifacts and the Workspace identity, when the snapshot
// carries one. References are not compared (a byte change is already visible in
// the fingerprint, and references are derived from the same bytes).
type recordedSourceIndex struct {
	Artifacts []sourceindex.Artifact       `json:"artifacts"`
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

// readRecordedSourceIndex accepts the `tei source-index` envelope or its result
// object. The subject view is refused: it is not a whole index.
func readRecordedSourceIndex(path string) (recordedSourceIndex, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return recordedSourceIndex{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var top map[string]json.RawMessage
	if err := decoder.Decode(&top); err != nil {
		return recordedSourceIndex{}, fmt.Errorf("the recorded snapshot must be a JSON object: %w", err)
	}
	if top == nil {
		return recordedSourceIndex{}, errors.New("the recorded snapshot must be a JSON object, not null")
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != nil {
		if !errors.Is(err, io.EOF) {
			return recordedSourceIndex{}, fmt.Errorf("the recorded snapshot's remainder is not readable: %w", err)
		}
	} else {
		return recordedSourceIndex{}, errors.New("the recorded snapshot must be one JSON object and no second document")
	}

	var body recordedSourceIndex
	if rawResult, ok := top["result"]; ok {
		var envelope struct {
			SchemaVersion string `json:"schemaVersion"`
			Mode          string `json:"mode"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return recordedSourceIndex{}, err
		}
		if envelope.SchemaVersion != "" && envelope.SchemaVersion != "tei.cli.source-index/v0" {
			return recordedSourceIndex{}, fmt.Errorf("the recorded snapshot has schemaVersion %q, want tei.cli.source-index/v0", envelope.SchemaVersion)
		}
		if envelope.Mode != "" && envelope.Mode != "index" {
			return recordedSourceIndex{}, fmt.Errorf("the recorded snapshot is mode %q, not a whole Source Index", envelope.Mode)
		}
		if err := json.Unmarshal(rawResult, &body); err != nil {
			return recordedSourceIndex{}, fmt.Errorf("the recorded snapshot's result is not a Source Index: %w", err)
		}
	} else {
		if _, ok := top["artifacts"]; !ok {
			if _, ok := top["references"]; !ok {
				return recordedSourceIndex{}, errors.New("the recorded snapshot has neither result, artifacts nor references")
			}
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return recordedSourceIndex{}, fmt.Errorf("the recorded snapshot is not a Source Index: %w", err)
		}
	}
	for _, artifact := range body.Artifacts {
		normalized, err := sourceindex.NormalizeWorkspacePath(artifact.Path)
		if err != nil || normalized != artifact.Path {
			return recordedSourceIndex{}, fmt.Errorf("recorded artifact path %q is not a normalized workspace-relative path", artifact.Path)
		}
	}
	return body, nil
}

func compareSourceIndexes(recorded recordedSourceIndex, current sourceindex.Index, currentIdentity workspace.WorkspaceIdentity) sourceStatusReport {
	report := sourceStatusReport{
		Status: "current",
		Recorded: sourceStatusSummary{
			Artifacts:     len(recorded.Artifacts),
			ModelRevision: sourceindex.ModelRevision(sourceindex.Index{Artifacts: recorded.Artifacts}),
		},
		Current: sourceStatusSummary{
			Artifacts:     len(current.Artifacts),
			ModelRevision: sourceindex.ModelRevision(current),
		},
		Drifts: []sourceStatusDrift{},
		Note:   "this comparison states differences between a recorded Source Index and the Workspace's current managed Source bytes; it does not write the record, re-index for a consumer, or decide that a difference is an incident",
		Unchecked: []string{
			"whether the current files were read atomically: the Sources are read one by one",
			"whether a consumer or draft that recorded positions against the old index has been re-read",
			"which revision a Generator, Target or consumer actually used",
		},
		Workspace: sourceStatusWorkspaceComparison{
			Current: sourceStatusIdentity{
				Present:        true,
				Name:           currentIdentity.Name,
				ManifestSHA256: currentIdentity.Manifest.SHA256,
			},
			Checked: recorded.Workspace != nil,
			Matched: true,
		},
	}
	if recorded.Workspace != nil {
		report.Workspace.Recorded = sourceStatusIdentity{
			Present:        true,
			Name:           recorded.Workspace.Name,
			ManifestSHA256: recorded.Workspace.Manifest.SHA256,
		}
		// The identity is a comparable value today (strings and one integer);
		// comparing the whole struct keeps a manifest path or format change
		// from being read as "the same Workspace".
		if *recorded.Workspace != currentIdentity {
			report.Status = "stale"
			report.Workspace.Matched = false
			report.Drifts = append(report.Drifts, sourceStatusDrift{
				Kind:   sourceStatusWorkspaceMoved,
				Reason: "the recorded snapshot names another Workspace than the one whose sources were read",
			})
			return report
		}
	} else {
		report.Unchecked = append(report.Unchecked,
			"whether the recorded snapshot was captured from this Workspace: it names no Workspace identity")
	}

	recordedByPath := map[string]string{}
	for _, artifact := range recorded.Artifacts {
		recordedByPath[artifact.Path] = artifact.Fingerprint
	}
	currentByPath := map[string]string{}
	for _, artifact := range current.Artifacts {
		currentByPath[artifact.Path] = artifact.Fingerprint
	}
	paths := make([]string, 0, len(recordedByPath)+len(currentByPath))
	for path := range recordedByPath {
		paths = append(paths, path)
	}
	for path := range currentByPath {
		if _, ok := recordedByPath[path]; !ok {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		recordedFingerprint, inRecorded := recordedByPath[path]
		currentFingerprint, inCurrent := currentByPath[path]
		switch {
		case !inRecorded:
			report.Drifts = append(report.Drifts, sourceStatusDrift{
				Kind: sourceStatusSourceAdded, Path: path, CurrentFingerprint: currentFingerprint,
				Reason: "the current Workspace has this managed Source and the recorded index does not",
			})
		case !inCurrent:
			report.Drifts = append(report.Drifts, sourceStatusDrift{
				Kind: sourceStatusSourceRemoved, Path: path, RecordedFingerprint: recordedFingerprint,
				Reason: "the recorded index lists this managed Source and the current Workspace no longer has it",
			})
		}
		if inRecorded && inCurrent && recordedFingerprint != currentFingerprint {
			report.Drifts = append(report.Drifts, sourceStatusDrift{
				Kind: sourceStatusContentMoved, Path: path,
				RecordedFingerprint: recordedFingerprint, CurrentFingerprint: currentFingerprint,
				Reason: "the same Source has different bytes than the recorded index",
			})
		}
	}
	if len(report.Drifts) > 0 {
		report.Status = "stale"
	}
	return report
}

func suggestSourceStatusRemediation(drifts []sourceStatusDrift) sourceStatusRemediation {
	report := sourceStatusRemediation{
		Candidates: []sourceStatusRemediationCandidate{},
		NotDerived: []sourceStatusUnderived{},
		Note:       "candidates are proposed actions for the caller that holds the recorded snapshot; this read does not refresh it",
		Unchecked: []string{
			"whether the caller refreshes its recorded snapshot as the candidate describes",
			"whether every consumer of the old snapshot is re-read",
			"whether the refreshed snapshot is what a Generator, Target or consumer uses",
		},
	}
	for _, drift := range drifts {
		switch drift.Kind {
		case sourceStatusSourceAdded, sourceStatusSourceRemoved, sourceStatusContentMoved:
			report.Candidates = append(report.Candidates, sourceStatusRemediationCandidate{
				DriftKind: drift.Kind, Path: drift.Path,
				Kind: "refresh-recorded-source-index",
				Why:  "the recorded index no longer describes the current managed Source bytes; refreshing it re-reads the current Sources",
				Caveats: []string{
					"a consumer or draft that recorded positions, digests or decisions against the old index must be re-read; this read does not do that",
					"the refresh is a new read of the current files, not a merge of the two snapshots",
				},
			})
		default:
			report.NotDerived = append(report.NotDerived, sourceStatusUnderived{
				DriftKind: drift.Kind, Path: drift.Path,
				Reason: "the recorded snapshot names another Workspace, so no action about this Workspace's Sources is derived from it; capture the snapshot from the Workspace being compared",
			})
		}
	}
	if len(report.Candidates) == 0 && len(report.NotDerived) == 0 {
		report.Note = "no difference was reported, so no action is proposed; this says the recorded index and the current Sources agree, not that a consumer used the current Sources"
	}
	return report
}
