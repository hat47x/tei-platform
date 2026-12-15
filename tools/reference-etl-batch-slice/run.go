package etlbatchslice

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"tei/internal/artifact"
	"tei/internal/ir"
	"tei/internal/semantic"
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
	// ResumeJournal names the append-only journal the run is recorded in and,
	// when Resume is true, the history the resume decision reads. Empty means
	// no journal: the run starts unconditionally, as runs always have.
	ResumeJournal string
	// Resume asks the resume decision before the run starts (#4411 W7,
	// design §9.2). The journal's last record for this run's key decides
	// start, resume, or refuse; a refusal is returned as an error naming the
	// failed conditions instead of a run that repeats work it should not.
	Resume bool
	// EffectLookup answers the journal's unresolved steps when a resumed run
	// consults it (#4411 W7's receipt lookup, receipt.go). The slice itself
	// observes nothing external: this is the caller supplying what it saw — a
	// published artifact, a DB row — so a resume over a checkpoint whose
	// earlier attempt left steps unresolved can be decided instead of stopped.
	//
	// It is only consulted when the checkpoint's record carries unresolved
	// steps. A nil lookup keeps the existing refusal ("look each one up before
	// reprocessing"); an observation of "unknown" is never rounded to applied
	// or not-applied (N-07). Classes whose receipt is external (#1174) are
	// never resolved by a local lookup, whatever this supplies — the Run path
	// fixes its class to pure-conversion, so that boundary is receipt.go's to
	// hold, not this field's to override.
	EffectLookup EffectLookup
}

// Response is what one run produced. It is returned even when the run is partial
// or unavailable, so the caller reads the verdict instead of an error that hides
// the counts.
type Response struct {
	Record    RunRecord
	Manifest  Manifest
	Reading   Reading
	Transform TransformResult
	// Quality is the declared quality gate's answer for the read rows. It is
	// present on every run, including partial ones, so the partial result can
	// be read.
	Quality QualityResult
	// RelationQuality is the relation-scope half of the gate: one answer per
	// declared relation-unique rule the read could judge.
	RelationQuality QualityRelationResult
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

// worldNamespaces adapts ir.World to the quality gate's minimal view. It lives
// beside Run rather than in quality.go so the gate stays testable without a
// whole World.
type worldNamespaces struct{ world ir.World }

func (w worldNamespaces) Namespaces() []semantic.Namespace { return w.world.Semantics }

// NamespaceSourceOf exposes the same adapter to tests: the quality gate reads
// the World through its minimal view, and a test passes the loaded World
// without constructing one.
func NamespaceSourceOf(world ir.World) namespaceSource {
	return worldNamespaces{world: world}
}

// NamespacesSource adapts already-parsed namespaces to the quality gate's view.
// It exists so a test can pin the gate's counting with a hand-built namespace
// instead of a whole Workspace.
func NamespacesSource(namespaces []semantic.Namespace) namespaceSource {
	return namespacesSource{namespaces: namespaces}
}

// namespacesSource is the plain slice form of the gate's minimal view.
type namespacesSource struct{ namespaces []semantic.Namespace }

func (s namespacesSource) Namespaces() []semantic.Namespace { return s.namespaces }

// Run executes the slice: read, transform, decide the verdict, publish.
//
// Publishing is skipped unless the verdict is complete, so a partial run cannot
// leave a summary that looks like a finished one (N-10). The run record and
// manifest are still written for a partial run when OutDir is set, because the
// record is how the partial result is read.
func Run(world ir.World, workspaceManifestDigest string, request Request, identity artifact.CLIBuildIdentity) (Response, error) {
	// The Batch declaration is checked before any data is read: a declaration
	// that does not describe the implemented steps is refused as the run's
	// first diagnostic, ahead of the conversion table, the quality gate and
	// everything else. A Workspace that declares no plan keeps its fixed
	// contract (see bindDeclaredPlan).
	declaredPlan, err := FindDeclaredBatchPlan(world, DeclaredBatchPlanID)
	if err != nil {
		return Response{}, err
	}
	if declaredPlan != nil {
		if err := CheckDeclaredBatchPlan(*declaredPlan); err != nil {
			return Response{}, err
		}
		// The resume strategy is the caller's intent against the declaration,
		// not a property of the implementation: a "none" declaration forbids
		// the -resume entry but not a fresh run.
		if err := CheckResumePermitted(*declaredPlan, request.Resume); err != nil {
			return Response{}, err
		}
	}
	spec := DefaultContractSpec()
	data, err := DataOf(world, spec.DataID)
	if err != nil {
		return Response{}, err
	}
	rateData, err := DataOf(world, RateDataID)
	if err != nil {
		return Response{}, err
	}
	rates, err := ReadRateTableWithQuality(worldNamespaces{world: world}, rateData, TypesOf(world.Semantics), request.Rates, request.RateOptions)
	if err != nil {
		return Response{}, fmt.Errorf("read the conversion table: %w", err)
	}
	if rates.Quality == nil {
		// The gate could not run over the conversion table: the run carries no
		// answer for it and must not read that as "the table was checked".
		return Response{}, fmt.Errorf("the conversion table's quality gate did not run")
	}
	contract := DefaultContract(rates)
	ratesVersion := ratesVersionOf(rates.SourceRevision, rates)
	meaningDeclarations := []any{*data, *rateData}
	if declaredPlan != nil {
		meaningDeclarations = append(meaningDeclarations, *declaredPlan)
	}
	meaningRevision, err := MeaningRevision(meaningDeclarations...)
	if err != nil {
		return Response{}, err
	}
	inputDigest := sourceindex.Fingerprint(request.Input)
	revision := InputRevision(inputDigest, meaningRevision, ratesVersion, RulesVersion)
	// The resume decision's claim (effect state, lookup requirement,
	// not-compared conditions) rides on the attempt, so the published run says
	// both "which attempt" and "how safe is a resume" — not only a refusal
	// message when the decision happens to refuse.
	decision, resumeNote, err := startOrResumeDecision(request, meaningRevision, inputDigest, revision)
	if err != nil {
		return Response{}, err
	}

	// A declared relation-unique rule over this Data needs its attribute
	// observed before the read excludes any row, so the read is told which
	// attribute to keep. The relation rules this read cannot judge are named
	// in the answer's Unchecked, not half-decided.
	readOptions := request.ReadOptions
	relationRuleIDs := RelationUniqueRuleIDs(worldNamespaces{world: world}, data)
	for _, ruleID := range relationRuleIDs {
		symbol, err := RelationAttributeSymbol(worldNamespaces{world: world}, data, ruleID)
		if err != nil {
			return Response{}, fmt.Errorf("resolve the declared relation-unique rule %s: %w", ruleID, err)
		}
		if symbol != "" {
			readOptions.ObserveAttribute = symbol
			break // one read observes one attribute; the rest stay unchecked
		}
	}

	reading, err := Read(data, TypesOf(world.Semantics), request.Input, readOptions)
	if err != nil {
		return Response{}, err
	}
	response := Response{Reading: reading}

	// The declared quality gate runs before every early return and before the
	// verdict: a rule the Workspace declares about this Data is part of what
	// "complete" means, so a row the gate refused cannot end in a published
	// summary (N-10's discipline, applied to declared rules). The answer is
	// carried on every record, including the unavailable and unsupported ones,
	// so a partial result is readable in one place.
	qualityRuleIDs := RuleIDsOf(worldNamespaces{world: world}, data)
	quality, qualityErr := Quality(worldNamespaces{world: world}, data, qualityRuleIDs, reading)
	if qualityErr != nil {
		// An unknown rule reference is a configuration refusal, the same
		// shape as an undeclared currency: the run stops rather than
		// evaluating fewer rules than declared.
		return Response{}, fmt.Errorf("evaluate the declared quality rules: %w", qualityErr)
	}
	response.Quality = quality
	relationQuality, relationErr := QualityRelationRules(worldNamespaces{world: world}, data, relationRuleIDs, reading)
	if relationErr != nil {
		return Response{}, fmt.Errorf("evaluate the declared relation-unique rules: %w", relationErr)
	}
	response.RelationQuality = relationQuality

	if reading.Completeness == VPartial && len(reading.Rows) == 0 {
		// Nothing usable was read. This is unavailable, not an empty complete
		// input: the two are different claims (N-11).
		record := NewRunRecord(PlanID, inputDigest, revision, meaningRevision, contract.DataID,
			reading.SourceRevision, rates, ratesVersion, decision, VUnavailable, "the input could not be read to its end",
			reading.Counts, identity, reading.Unchecked)
		// No row was evaluated, so the gate's answer is the empty one, with
		// the same unchecked list: an unavailable read is not a passing gate.
		record = bindDeclaredPlan(record, declaredPlan)
		record = bindResumeNote(record, resumeNote)
		record.Quality = quality
		record.RelationQuality = relationQuality
		record.RateQuality = rates.Quality
		record.InputClosed = reading.InputClosed
		record.InputClosureReason = reading.InputClosureReason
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
			record = bindDeclaredPlan(record, declaredPlan)
			record = bindResumeNote(record, resumeNote)
			record.Quality = quality
			record.RelationQuality = relationQuality
			record.RateQuality = rates.Quality
			record.InputClosed = reading.InputClosed
			record.InputClosureReason = reading.InputClosureReason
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
	case qualityNotSatisfied(quality) > 0:
		verdict = VPartial
		reason = fmt.Sprintf("%d row(s) did not satisfy the declared quality rules", qualityNotSatisfied(quality))
	case qualityUndecided(quality) > 0:
		verdict = VPartial
		reason = fmt.Sprintf("%d row(s) could not be decided against the declared quality rules", qualityUndecided(quality))
	case relationRefused(relationQuality) != "":
		// A relation the rule refuses, or one the run could not decide, stops
		// the summary the same way a refused row does: the relation-scope
		// answer is part of what "complete" means.
		verdict = VPartial
		reason = "the declared relation-unique rule was " + relationRefused(relationQuality)
	}
	unchecked := append([]string(nil), reading.Unchecked...)
	if request.Workspace != "" && workspaceManifestDigest != "" {
		unchecked = append(unchecked, "workspace-manifest-read:"+workspaceManifestDigest)
	}

	record := NewRunRecord(PlanID, inputDigest, revision, meaningRevision, contract.DataID,
		reading.SourceRevision, rates, ratesVersion, decision, verdict, reason, transformed.Counts, identity, unchecked)
	record = bindDeclaredPlan(record, declaredPlan)
	record = bindResumeNote(record, resumeNote)
	record.Quality = quality
	record.RelationQuality = relationQuality
	record.RateQuality = rates.Quality
	record.InputClosed = reading.InputClosed
	record.InputClosureReason = reading.InputClosureReason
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
		published, manifest, err := PublishPartial(request.OutDir, contract.Output.FileName, revision, record)
		if err != nil {
			return Response{}, err
		}
		if journalErr := AppendJournal(request.ResumeJournal, published); journalErr != nil {
			return Response{}, fmt.Errorf("append the published run to the journal: %w", journalErr)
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
	if journalErr := AppendJournal(request.ResumeJournal, published); journalErr != nil {
		return Response{}, fmt.Errorf("append the published run to the journal: %w", journalErr)
	}
	response.Record = published
	response.Manifest = manifest
	return response, nil
}

// bindDeclaredPlan records the Batch declaration the attempt was bound to, or
// names its absence. It is applied to every record the run builds — including
// the early returns — so a partial run says the same thing about its
// declaration that a complete one does.
func bindDeclaredPlan(record RunRecord, plan *DeclaredBatchPlan) RunRecord {
	if plan == nil {
		record.Unchecked = append(record.Unchecked, "batch-declaration:absent")
		return record
	}
	record.DeclaredPlanID = plan.ID
	record.DeclaredPlanRevision = plan.Revision
	if plan.Resume != "checkpoint" {
		// A fresh run is allowed under a "none" declaration; the record names
		// that resuming this run would not be permitted, so a reader does not
		// mistake the run for one that may be continued.
		record.Unchecked = append(record.Unchecked, "batch-declaration:resume-not-declared")
	}
	return record
}

// bindResumeNote records the resume decision's claim on the attempt: which
// class the decision was taken for and how certain it is about the earlier
// attempt's effect. It is applied to every record the run builds — including
// the early returns — so a partial run says the same thing about its resume
// decision that a complete one does.
func bindResumeNote(record RunRecord, note resumeNoteValue) RunRecord {
	if note.EffectState == "" {
		return record
	}
	record.ResumeEffectState = note.EffectState
	record.ResumeLookupRequired = note.LookupRequired
	for _, entry := range note.Unchecked {
		record.Unchecked = append(record.Unchecked, entry)
	}
	return record
}

// resumeNoteValue is the resume decision's claim in the form the run record
// carries: how certain the decision is about the earlier attempt's effect, and
// whether a lookup is still required.
type resumeNoteValue struct {
	// EffectState is the decision's own effect claim: EffectNoEffect when the
	// class performs no external effect, EffectReported when the caller
	// supplied an observation, EffectNotObservable when neither is true.
	EffectState string
	// LookupRequired is true when the decision still asks for a lookup before
	// this run may continue.
	LookupRequired bool
	// Unchecked names what the decision did not compare, so a resumed run is
	// not read as "every condition matched".
	Unchecked []string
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

// qualityNotSatisfied counts the rows any declared rule refused. One number is
// reported in the run record's reason instead of one sentence per rule, so a
// reader that wants the per-rule answer reads the quality result.
func qualityNotSatisfied(quality QualityResult) int {
	total := 0
	for _, rule := range quality.Rules {
		total += rule.NotSatisfied
	}
	return total
}

// qualityUndecided counts the rows the gate could not decide. Undecided stays
// beside not-satisfied: the two have different answers to "can this run be
// repeated" and are never folded into one (N-01).
func qualityUndecided(quality QualityResult) int {
	total := 0
	for _, rule := range quality.Rules {
		total += rule.Undecided
	}
	return total
}

// relationRefused returns the relation-scope answer's state when it stops the
// summary, or empty when it does not. Both "not-satisfied" and "undecided"
// stop it (the summary must not claim a relation it cannot vouch for);
// "satisfied" and an empty answer do not.
func relationRefused(quality QualityRelationResult) string {
	for _, rule := range quality.Rules {
		if rule.State == "not-satisfied" || rule.State == "undecided" {
			return rule.State
		}
	}
	return ""
}
