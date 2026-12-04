package etlbatchslice

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"tei/internal/artifact"
	"tei/internal/ir"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// PlanID names the one run plan this slice implements. It is part of the run key
// so a record from another plan is never read as this one's.
const PlanID = "etl.first-slice"

// Request is one invocation of the slice. It is the whole grammar: a Workspace
// that declares the meaning, the fixed input bytes, the declared conversion
// table with its business period, and a directory to publish into. There is no
// flag for a second Filter, Convert or Aggregate.
type Request struct {
	Workspace   string
	Input       []byte
	InputPath   string
	Rates       []byte
	RateOptions RateOptions
	OutDir      string
	ReadOptions ReadOptions
}

// Response is what one run produced. It is returned even when the run is partial
// or unavailable, so the caller reads the verdict instead of an error that hides
// the counts.
type Response struct {
	Record    RunRecord
	Manifest  Manifest
	Reading   Reading
	Transform TransformResult
	// Summary is the published summary bytes, or nil when nothing was published.
	Summary []byte
}

// Complete reports whether this run read and decided everything and published
// the summary.
func (r Response) Complete() bool {
	return r.Record.Verdict == VComplete
}

// MeaningRevision fingerprints the Data declarations the run reads through: the
// input row's meaning and the conversion table's meaning. The same bytes read
// through a changed declaration are a different input revision.
func MeaningRevision(declarations ...any) (string, error) {
	encoded, err := json.Marshal(declarations)
	if err != nil {
		return "", err
	}
	return sourceindex.Fingerprint(encoded), nil
}

// LoadWorld reads the Workspace that declares the meaning.
func LoadWorld(root string) (ir.World, string, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return ir.World{}, "", err
	}
	return loaded.World, loaded.Identity().Manifest.SHA256, nil
}

// Run executes the slice: read, transform, decide the verdict, publish.
//
// Publishing is skipped unless the verdict is complete, so a partial run cannot
// leave a summary that looks like a finished one (N-10). The run record and
// manifest are still written for a partial run when OutDir is set, because the
// record is how the partial result is read.
func Run(world ir.World, workspaceManifestDigest string, request Request, identity artifact.CLIBuildIdentity) (Response, error) {
	spec := DefaultContractSpec()
	data, err := DataOf(world, spec.DataID)
	if err != nil {
		return Response{}, err
	}
	rateData, err := DataOf(world, RateDataID)
	if err != nil {
		return Response{}, err
	}
	rates, err := ReadRateTable(rateData, TypesOf(world.Semantics), request.Rates, request.RateOptions)
	if err != nil {
		return Response{}, fmt.Errorf("read the conversion table: %w", err)
	}
	contract := DefaultContract(rates)
	ratesVersion := ratesVersionOf(rates.SourceRevision, rates)
	meaningRevision, err := MeaningRevision(*data, *rateData)
	if err != nil {
		return Response{}, err
	}
	inputDigest := sourceindex.Fingerprint(request.Input)
	revision := InputRevision(inputDigest, meaningRevision, ratesVersion, RulesVersion)
	decision := StartDecision()

	reading, err := Read(data, TypesOf(world.Semantics), request.Input, request.ReadOptions)
	if err != nil {
		return Response{}, err
	}
	response := Response{Reading: reading}

	if reading.Completeness == VPartial && len(reading.Rows) == 0 {
		// Nothing usable was read. This is unavailable, not an empty complete
		// input: the two are different claims (N-11).
		record := NewRunRecord(PlanID, inputDigest, revision, meaningRevision, contract.DataID,
			reading.SourceRevision, rates, ratesVersion, decision, VUnavailable, "the input could not be read to its end",
			reading.Counts, identity, reading.Unchecked)
		response.Record = record
		return response, nil
	}

	transformed, err := Transform(reading, contract)
	if err != nil {
		var unsupported *ErrUnsupported
		if ok := asUnsupported(err, &unsupported); ok {
			counts := reading.Counts
			record := NewRunRecord(PlanID, inputDigest, revision, meaningRevision, contract.DataID,
				reading.SourceRevision, rates, ratesVersion, decision, VPartial, unsupported.Error(), counts, identity,
				append(append([]string(nil), reading.Unchecked...), "unsupported:"+unsupported.What))
			response.Record = record
			return response, nil
		}
		return Response{}, err
	}
	response.Transform = transformed

	verdict := VComplete
	reason := ""
	switch {
	case reading.Completeness == VPartial:
		// A read that did not reach the end of its input cannot produce a
		// complete summary, however many rows it did read (N-04).
		verdict = VPartial
		reason = "the input could not be read to its end"
	case transformed.Counts.Rejected > 0:
		verdict = VPartial
		reason = fmt.Sprintf("%d row(s) were rejected", transformed.Counts.Rejected)
	case transformed.Counts.Undecided > 0:
		verdict = VPartial
		reason = fmt.Sprintf("%d row(s) could not be decided", transformed.Counts.Undecided)
	case len(reading.Findings) > 0:
		verdict = VPartial
		reason = "the input's declared shape did not match the Data"
	}
	unchecked := append([]string(nil), reading.Unchecked...)
	if request.Workspace != "" && workspaceManifestDigest != "" {
		unchecked = append(unchecked, "workspace-manifest-read:"+workspaceManifestDigest)
	}

	record := NewRunRecord(PlanID, inputDigest, revision, meaningRevision, contract.DataID,
		reading.SourceRevision, rates, ratesVersion, decision, verdict, reason, transformed.Counts, identity, unchecked)
	summary := renderSummary(transformed.Groups, contract.Output)
	response.Record = record
	response.Summary = summary
	if request.OutDir == "" {
		record.Unchecked = append(record.Unchecked, "not-published:no output directory")
		response.Record = record
		return response, nil
	}
	if verdict != VComplete {
		// No summary is published for a partial run: a partial summary with the
		// final name is exactly the "partial success shown as success" case
		// N-10 forbids. The run record is still written so the partial result
		// can be read.
		published, manifest, err := PublishPartial(request.OutDir, revision, record)
		if err != nil {
			return Response{}, err
		}
		response.Record = published
		response.Manifest = manifest
		response.Summary = nil
		return response, nil
	}
	published, manifest, err := Publish(request.OutDir, summary, contract.Output, revision, record)
	if err != nil {
		return Response{}, err
	}
	response.Record = published
	response.Manifest = manifest
	return response, nil
}

// RunFromWorkspace is the direct-Go entry used by the reference command: it loads
// the Workspace and runs the slice.
func RunFromWorkspace(request Request, identity artifact.CLIBuildIdentity) (Response, error) {
	world, manifestDigest, err := LoadWorld(request.Workspace)
	if err != nil {
		return Response{}, fmt.Errorf("load Workspace: %w", err)
	}
	return Run(world, manifestDigest, request, identity)
}

// ReadInputFile reads the fixed input and reports the path it came from, so the
// run record and the CLI can name the input without the core needing file paths.
func ReadInputFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// unsupportedAs is errors.As specialised to ErrUnsupported, so the call site
// reads one line.
func asUnsupported(err error, target **ErrUnsupported) bool {
	return errors.As(err, target)
}
