package etlbatchslice

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/artifact"
	"tei/internal/runlog"
	"tei/internal/sourceindex"
)

// SummaryFile is the deterministic data output. Its bytes are a pure function of
// the input revision and the summary groups: no timestamp, path, attempt number
// or build identity is written into it, so two entries that report the same
// digest produced the same rows.
type SummaryFile struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Bytes  int    `json:"bytes"`
}

// RunRecord is what a single attempt observed. Unlike the summary, it carries
// time, attempt, fence and build identity, so its bytes are not expected to
// match between two entries (design ﾂｧ12.3).
type RunRecord struct {
	SchemaVersion string `json:"schemaVersion"`
	PlanID        string `json:"planId"`
	RunKey        string `json:"runKey"`
	Attempt       int    `json:"attempt"`
	FenceEpoch    int    `json:"fenceEpoch"`

	Verdict Verdict `json:"verdict"`
	// Reason says why the verdict is not complete, in the contract's words.
	Reason string `json:"reason,omitempty"`
	// Counts is the same shape as the read and transform counts, so a reader
	// compares one structure instead of two.
	Counts Counts `json:"counts"`

	InputDigest     string `json:"inputDigest"`
	InputRevision   string `json:"inputRevision"`
	MeaningRevision string `json:"meaningRevision"`
	RatesVersion    string `json:"ratesVersion"`
	// Unresolved lists the steps whose earlier attempt ended without saying
	// whether their effect was applied (runlog.Record.Unresolved). It rides in
	// the published record so the journal — and with it the next attempt's
	// resume decision — sees the same durable state the runlog rule acts on
	// (#4411 W7).
	Unresolved []string `json:"unresolved,omitempty"`
	// InputClosed is the read's own closure assertion, separate from the
	// verdict: did the read reach the end of its input bytes? A malformed last
	// row leaves the bytes fully consumed (closed=true) while the verdict is
	// partial — the two answers are different assertions and folding one into
	// the other is what design §18.5 P0 forbids. Population completeness
	// relative to a claim is a further, undecided question and stays in
	// Unchecked.
	InputClosed bool `json:"inputClosed"`
	// InputClosureReason names why the input was not closed. Empty when
	// InputClosed is true.
	InputClosureReason string `json:"inputClosureReason,omitempty"`
	// RateSourceRevision is the digest of the rate file's bytes, and RatePeriod
	// is the business period the run applied. Both are recorded so "which rate
	// converted this amount" is answerable from the run, not inferred from a
	// timestamp (design §W1: 実行時刻からrate適用日を推測しない).
	RateSourceRevision string `json:"rateSourceRevision"`
	RatePeriod         string `json:"ratePeriod"`
	RateBaseCurrency   string `json:"rateBaseCurrency"`
	RulesVersion       string `json:"rulesVersion"`
	DataID             string `json:"dataId"`
	SourceRevision     string `json:"sourceRevision"`

	Summary   *SummaryFile `json:"summary,omitempty"`
	OutputDir string       `json:"outputDir,omitempty"`

	// Quality is the declared quality gate's answer over the read rows. It is
	// recorded beside the counts, so "which rule refused which row" is
	// answerable from the record and the per-rule totals are not recomputed by
	// a reader. A run with no declared rule carries an empty list, which is
	// "no declared rule ran", not "the data is valid".
	Quality QualityResult `json:"quality"`
	// RelationQuality is the relation-scope half of the gate: one answer per
	// declared relation-unique rule the read could judge. A rule the read
	// could not judge is named in its Unchecked, not half-decided.
	RelationQuality QualityRelationResult `json:"relationQuality"`
	// RateQuality is the same gate's answer over the conversion table's rows.
	// It is a separate answer about a separate Data: the rate table's rule
	// speaks about the conversion table, not about the input rows, and one
	// never stands in for the other.
	RateQuality *QualityResult `json:"rateQuality,omitempty"`

	// DeclaredPlanID and DeclaredPlanRevision bind the attempt to the Batch
	// declaration the Workspace carries, when it carries one. Empty means the
	// Workspace declared no Batch: the run used its fixed contract and says so
	// in Unchecked rather than inventing a declaration.
	DeclaredPlanID       string `json:"declaredPlanId,omitempty"`
	DeclaredPlanRevision string `json:"declaredPlanRevision,omitempty"`
	// ResumeEffectState and ResumeLookupRequired carry the resume decision's
	// own claim into the record (#4411 W7's receipt lookup). They are set only
	// when a journal was consulted: a fresh run has no resume decision to
	// report, and an empty state says exactly that rather than "no effect".
	// ResumeEffectState is the decision's EffectNoEffect / EffectReported /
	// EffectNotObservable; ResumeLookupRequired is true when the decision still
	// asks for a lookup before continuing.
	ResumeEffectState    string `json:"resumeEffectState,omitempty"`
	ResumeLookupRequired bool   `json:"resumeLookupRequired,omitempty"`
	// Identity is the build identity of the process that ran the slice. It
	// describes the executable, not the checkout.
	Identity artifact.CLIBuildIdentity `json:"identity"`
	// Unchecked repeats what this run did not decide, so a green verdict is
	// not read as "the data is valid".
	Unchecked []string `json:"unchecked"`
}

// ManifestMember is one published file. The manifest lists members and their
// digests; it is not proof that a Consumer read them (design ﾂｧ16).
type ManifestMember struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Bytes  int    `json:"bytes"`
}

// Manifest binds the published members to one input revision. It copies the
// rules of internal/artifact.Manifest instead of inventing a second manifest
// truth: every member must share the input revision, and the digest is over the
// ordered member list.
type Manifest struct {
	SchemaVersion string           `json:"schemaVersion"`
	InputRevision string           `json:"inputRevision"`
	Members       []ManifestMember `json:"members"`
	Digest        string           `json:"digest"`
	// Complete is true only when no declared member is missing. It says
	// nothing about whether the summary was accepted or read.
	Complete bool `json:"complete"`
}

// Verify recomputes the manifest digest.
func (m Manifest) Verify() error {
	if m.Digest != fingerprintManifest(m) {
		return fmt.Errorf("manifest digest does not match its members")
	}
	return nil
}

func fingerprintManifest(m Manifest) string {
	var builder strings.Builder
	builder.WriteString("tei.reference.etl-batch-slice.manifest/v0\n")
	builder.WriteString(m.InputRevision + "\n")
	for _, member := range m.Members {
		fmt.Fprintf(&builder, "%s\t%s\t%d\n", member.Name, member.Digest, member.Bytes)
	}
	fmt.Fprintf(&builder, "complete=%t\n", m.Complete)
	return sourceindex.Fingerprint([]byte(builder.String()))
}

// NewManifest builds a manifest of the published members. Members from another
// input revision are refused instead of being listed beside this one.
func NewManifest(inputRevision string, members []ManifestMember) (Manifest, error) {
	if inputRevision == "" {
		return Manifest{}, fmt.Errorf("manifest input revision is required")
	}
	ordered := append([]ManifestMember(nil), members...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	manifest := Manifest{
		SchemaVersion: SchemaVersion,
		InputRevision: inputRevision,
		Members:       ordered,
		Complete:      len(ordered) > 0,
	}
	manifest.Digest = fingerprintManifest(manifest)
	return manifest, nil
}

// renderSummary writes the summary TSV. Column order, LF line endings and the
// amount's scale are declared by the contract, so the bytes are deterministic.
func renderSummary(groups []Group, output Output) []byte {
	var builder strings.Builder
	builder.WriteString(strings.Join(output.Columns, "\t"))
	builder.WriteString("\n")
	for _, group := range groups {
		builder.WriteString(group.Key)
		builder.WriteString("\t")
		fmt.Fprintf(&builder, "%d", group.Quantity)
		builder.WriteString("\t")
		builder.WriteString(group.AmountJPY)
		builder.WriteString("\n")
	}
	return []byte(builder.String())
}

// The names of the members published beside the summary file. They were
// literals before; naming them once keeps the writer and the read-back check
// spelling them the same way.
const (
	// RecordFileName is the run record a publish writes into the output
	// directory.
	RecordFileName = "run.json"
	// ManifestFileName is the manifest that binds the members to one input
	// revision.
	ManifestFileName = "manifest.json"
)

// Publish writes the summary, the run record and the manifest into dir.
//
// The three files are first written into a temporary directory inside dir and
// then moved into place one by one, so a failure before the first move leaves no
// partial file in the published directory. A file that already exists with
// different bytes is refused: the same name with a different content is a
// different output, not an update (design ﾂｧW3).
//
// The returned record carries the published summary's digest and the manifest
// covers the two data-and-run members. Neither the return value nor a verified
// manifest says that a Consumer read the files (design ﾂｧ16).
func Publish(dir string, summary []byte, output Output, inputRevision string, record RunRecord) (RunRecord, Manifest, error) {
	if dir == "" {
		return record, Manifest{}, fmt.Errorf("output directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return record, Manifest{}, err
	}
	staging, err := os.MkdirTemp(dir, ".staging-")
	if err != nil {
		return record, Manifest{}, err
	}
	defer os.RemoveAll(staging)

	summaryDigest := sourceindex.Fingerprint(summary)
	record.Summary = &SummaryFile{Name: output.FileName, Digest: summaryDigest, Bytes: len(summary)}
	recordBytes := mustJSON(record)

	manifest, err := NewManifest(inputRevision, []ManifestMember{
		{Name: output.FileName, Digest: summaryDigest, Bytes: len(summary)},
		{Name: RecordFileName, Digest: sourceindex.Fingerprint(recordBytes), Bytes: len(recordBytes)},
	})
	if err != nil {
		return record, Manifest{}, err
	}

	files := []struct {
		name string
		data []byte
	}{
		{output.FileName, summary},
		{RecordFileName, recordBytes},
		{ManifestFileName, mustJSON(manifest)},
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(staging, file.name), file.data, 0o644); err != nil {
			return record, Manifest{}, err
		}
	}
	for _, file := range files {
		target := filepath.Join(dir, file.name)
		existing, readErr := os.ReadFile(target)
		switch {
		case readErr == nil:
			if string(existing) != string(file.data) {
				return record, Manifest{}, fmt.Errorf("%s already exists with different bytes: refusing to overwrite a different output", file.name)
			}
			continue // identical bytes: publishing twice is not a new output
		case !os.IsNotExist(readErr):
			return record, Manifest{}, readErr
		}
		if err := os.Rename(filepath.Join(staging, file.name), target); err != nil {
			return record, Manifest{}, err
		}
	}
	return record, manifest, nil
}

// PublishPartial writes the run record for a run that is not complete. It
// deliberately publishes no summary: a summary under the final name would be
// read as a finished result (N-10). The manifest therefore lists only the record
// and is marked incomplete.
//
// A summary file already sitting in the directory is refused, whatever its
// bytes: this run did not produce it, and publishing a partial set beside it
// would let a reader promote the leftover bytes to "this run's finished
// result". The refusal names the file instead (#4411's W7 round: a partial is
// never promoted to a complete set).
func PublishPartial(dir, summaryName, inputRevision string, record RunRecord) (RunRecord, Manifest, error) {
	if dir == "" {
		return record, Manifest{}, fmt.Errorf("output directory is required")
	}
	if summaryName == "" {
		return record, Manifest{}, fmt.Errorf("the summary file name is required")
	}
	if record.Verdict == VComplete {
		return record, Manifest{}, fmt.Errorf("PublishPartial was called for a complete run")
	}
	if _, statErr := os.Stat(filepath.Join(dir, summaryName)); statErr == nil {
		return record, Manifest{}, fmt.Errorf(
			"%s already exists in the output directory: a partial run publishes no summary and must not sit beside one it did not produce", summaryName)
	} else if !os.IsNotExist(statErr) {
		return record, Manifest{}, statErr
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return record, Manifest{}, err
	}
	staging, err := os.MkdirTemp(dir, ".staging-")
	if err != nil {
		return record, Manifest{}, err
	}
	defer os.RemoveAll(staging)

	recordBytes := mustJSON(record)
	manifest := Manifest{
		SchemaVersion: SchemaVersion,
		InputRevision: inputRevision,
		Members: []ManifestMember{
			{Name: RecordFileName, Digest: sourceindex.Fingerprint(recordBytes), Bytes: len(recordBytes)},
		},
		Complete: false, // no summary member: this set is not a finished result
	}
	manifest.Digest = fingerprintManifest(manifest)

	files := []struct {
		name string
		data []byte
	}{
		{RecordFileName, recordBytes},
		{ManifestFileName, mustJSON(manifest)},
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(staging, file.name), file.data, 0o644); err != nil {
			return record, Manifest{}, err
		}
	}
	for _, file := range files {
		target := filepath.Join(dir, file.name)
		existing, readErr := os.ReadFile(target)
		switch {
		case readErr == nil:
			if string(existing) != string(file.data) {
				return record, Manifest{}, fmt.Errorf("%s already exists with different bytes: refusing to overwrite a different output", file.name)
			}
			continue
		case !os.IsNotExist(readErr):
			return record, Manifest{}, readErr
		}
		if err := os.Rename(filepath.Join(staging, file.name), target); err != nil {
			return record, Manifest{}, err
		}
	}
	return record, manifest, nil
}

func mustJSON(value any) []byte {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(encoded, '\n')
}

// NewRunRecord builds the record for one attempt that finished with verdict and
// counts.
func NewRunRecord(planID, inputDigest, inputRevision, meaningRevision, dataID, sourceRevision string, rates RateTable, ratesVersion string, decision runlog.Decision, verdict Verdict, reason string, counts Counts, identity artifact.CLIBuildIdentity, unchecked []string) RunRecord {
	return RunRecord{
		SchemaVersion:      SchemaVersion,
		PlanID:             planID,
		RunKey:             RunKey(planID, inputRevision),
		Attempt:            decision.Attempt,
		FenceEpoch:         decision.FenceEpoch,
		Verdict:            verdict,
		Reason:             reason,
		Counts:             counts,
		InputDigest:        inputDigest,
		InputRevision:      inputRevision,
		MeaningRevision:    meaningRevision,
		RatesVersion:       ratesVersion,
		RateSourceRevision: rates.SourceRevision,
		RatePeriod:         fmt.Sprintf("%d/%d", rates.FiscalYear, rates.MonthSequence),
		RateBaseCurrency:   rates.BaseCurrency,
		RulesVersion:       RulesVersion,
		DataID:             dataID,
		SourceRevision:     sourceRevision,
		Identity:           identity,
		Unchecked:          append([]string(nil), unchecked...),
	}
}
