package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"tei/internal/failure"
	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/studiohost"
	"tei/internal/workspace"
	"tei/tools/sharedacceptance"
)

// This file composes Studio's one-cell required change (#4583) from parts that
// already own each step; it adds no Reader, Writer, Registry or Acceptance:
//
//   - the selected Inspector Provider plans the cell at the caller's snapshot
//     (studiohost.PlanRequiredCell → operations.PlanRequiredCellAtSnapshot);
//   - Shared Acceptance reviews and accepts the typed candidate
//     (tools/sharedacceptance, the same code as reference-shared-acceptance);
//   - an operator-issued Writer Grant, read from a file outside every
//     Workspace, decides whether this Studio may write that Source.
//
// What this file owns is only the order of those checks and what a renderer is
// allowed to send: IDs, a snapshot fingerprint, a candidate fingerprint and a
// review fingerprint. A renderer never sends a path, an offset or bytes.

const (
	sourceWriteGrantSchema = "tei.studio.source-write-grant/v0"
	studioWriterID         = "tei-studio"
	candidateSchema        = "tei.reference.change-candidate/v0"
	opSetAttributeRequired = "set-attribute-required"
)

// Failure codes this entrance adds to the ones its parts already return.
const (
	codeWriteNotConfigured   = "SOURCE_WRITE_NOT_CONFIGURED"
	codeCandidateUnknown     = "REQUIRED_CELL_CANDIDATE_UNKNOWN"
	codeAlreadyAccepted      = "REQUIRED_CELL_ALREADY_ACCEPTED"
	codeOutcomeUnknown       = "REQUIRED_CELL_ACCEPT_OUTCOME_UNKNOWN"
	codeReviewMismatch       = "REQUIRED_CELL_REVIEW_MISMATCH"
	codeProviderChanged      = "REQUIRED_CELL_PROVIDER_CHANGED"
	codeSourceChanged        = "REQUIRED_CELL_SOURCE_CHANGED_SINCE_REVIEW"
	codeReviewNotAcceptable  = "REQUIRED_CELL_REVIEW_NOT_ACCEPTABLE"
	codeAcceptRefused        = "REQUIRED_CELL_ACCEPT_REFUSED"
	codeReloadDisagrees      = "REQUIRED_CELL_RELOAD_DISAGREES"
	codeWriterGrantAbsent    = "WRITER_GRANT_ABSENT"
	codeWriterGrantInvalid   = "WRITER_GRANT_INVALID"
	codeWriterGrantSelf      = "WRITER_GRANT_SELF_ISSUED"
	codeWriterGrantOtherRoot = "WRITER_GRANT_OTHER_WORKSPACE"
)

// sourceWriteGrant is the operator's decision, stored outside every Workspace,
// that this Studio may write the listed Sources of one Workspace. It is read at
// start-up (to fail early) and again before every Accept (so a revoked grant is
// honoured without restarting Studio).
type sourceWriteGrant struct {
	Schema    string   `json:"schema"`
	IssuedBy  string   `json:"issuedBy"`
	Writer    string   `json:"writer"`
	Workspace string   `json:"workspace"`
	Sources   []string `json:"sources"`
}

// RequiredCellChange is what Plan returns to the renderer.
type RequiredCellChange struct {
	WorkspaceID          string `json:"workspaceId"`
	DataID               string `json:"dataId"`
	AttributeID          string `json:"attributeId"`
	Required             bool   `json:"required"`
	ProviderID           string `json:"providerId"`
	SourcePath           string `json:"sourcePath"`
	Before               string `json:"before"`
	After                string `json:"after"`
	BeforeFingerprint    string `json:"beforeFingerprint"`
	AfterFingerprint     string `json:"afterFingerprint"`
	SnapshotFingerprint  string `json:"snapshotFingerprint"`
	ModelRevision        string `json:"modelRevision"`
	BaseModelRevision    string `json:"baseModelRevision"`
	CandidateFingerprint string `json:"candidateFingerprint"`
	ReviewFingerprint    string `json:"reviewFingerprint"`
	ReviewText           string `json:"reviewText"`
	Acceptable           bool   `json:"acceptable"`
	// WriterGrant is "granted" or the code that would refuse an Accept now.
	// It is shown before Accept; Accept reads the grant again.
	WriterGrant string `json:"writerGrant"`
}

// SavedSource is the independent reload after an accepted change: what the
// Workspace on disk says now, not what the plan expected. This is the version a
// Build may consume.
type SavedSource struct {
	WorkspaceID         string `json:"workspaceId"`
	DataID              string `json:"dataId"`
	AttributeID         string `json:"attributeId"`
	Required            bool   `json:"required"`
	SourcePath          string `json:"sourcePath"`
	SourceFingerprint   string `json:"sourceFingerprint"`
	ModelRevision       string `json:"modelRevision"`
	SnapshotFingerprint string `json:"snapshotFingerprint"`
}

// RequiredCellAcceptance is what Accept and Lookup return.
type RequiredCellAcceptance struct {
	State                string       `json:"state"` // accepted | not-recorded
	CandidateFingerprint string       `json:"candidateFingerprint"`
	DecisionRecord       string       `json:"decisionRecord,omitempty"`
	Warnings             []string     `json:"warnings,omitempty"`
	Saved                *SavedSource `json:"saved,omitempty"`
}

type RequiredCellChangeResponse struct {
	OK      bool                `json:"ok"`
	Value   *RequiredCellChange `json:"value,omitempty"`
	Failure *studiohost.Failure `json:"failure,omitempty"`
}

type RequiredCellAcceptanceResponse struct {
	OK      bool                    `json:"ok"`
	Value   *RequiredCellAcceptance `json:"value,omitempty"`
	Failure *studiohost.Failure     `json:"failure,omitempty"`
}

// acceptCandidate is Shared Acceptance's Accept. Tests replace it to lose the
// reply after a real write; nothing else may.
var acceptCandidate = sharedacceptance.Accept

type pendingState int

const (
	pendingReviewed pendingState = iota
	pendingAccepting
	pendingOutcomeUnknown
	pendingAccepted
	// Refused with nothing written. The candidate is spent, but the fact is
	// kept: the renderer may never have received the refusal.
	pendingRefused
)

type pendingChange struct {
	change    RequiredCellChange
	root      string
	candidate []byte
	review    string // Shared Acceptance's review fingerprint
	state     pendingState
	result    *RequiredCellAcceptance
}

type pendingKey struct{ workspaceID, candidateFingerprint string }

// studioSourceSave holds the reviewed candidates of this Studio process. It is
// not a second Decision ledger: Shared Acceptance's ledger stays the record,
// and this map only remembers what this renderer was shown, so that an Accept
// can name a candidate rather than send one.
type studioSourceSave struct {
	host      *studiohost.ReadOnly
	grantPath string // empty: writing is not configured

	mu      sync.Mutex
	pending map[pendingKey]*pendingChange
	// The review fingerprint shown to the renderer carries this process's nonce
	// and the refusal count, so that a late Accept of a refused Review, or of
	// one shown before a restart, cannot pass for a new Review of the same
	// content.
	nonce    [8]byte
	refusals int
}

func newStudioSourceSave(host *studiohost.ReadOnly, grantPath string, allowedRoots []string) (*studioSourceSave, error) {
	s := &studioSourceSave{host: host, pending: map[pendingKey]*pendingChange{}}
	if _, err := rand.Read(s.nonce[:]); err != nil {
		return nil, fmt.Errorf("source write: %w", err)
	}
	if grantPath == "" {
		return s, nil
	}
	absolute, err := filepath.Abs(grantPath)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, fmt.Errorf("source write grant: %w", err)
	}
	for _, root := range allowedRoots {
		if within(root, resolved) {
			return nil, errors.New("the source write grant must be stored outside every Workspace; a Workspace cannot grant writes to itself")
		}
	}
	if _, err := readSourceWriteGrant(resolved); err != nil {
		return nil, err
	}
	s.grantPath = resolved
	return s, nil
}

func readSourceWriteGrant(path string) (sourceWriteGrant, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return sourceWriteGrant{}, fmt.Errorf("source write grant cannot be read: %w", err)
	}
	var g sourceWriteGrant
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&g); err != nil {
		return sourceWriteGrant{}, fmt.Errorf("source write grant is not valid: %w", err)
	}
	if g.Schema != sourceWriteGrantSchema || strings.TrimSpace(g.IssuedBy) == "" ||
		g.Workspace == "" || len(g.Sources) == 0 {
		return sourceWriteGrant{}, errors.New("source write grant needs schema, issuedBy, workspace and sources")
	}
	return g, nil
}

// grantFor re-reads the grant file and decides whether this Studio may write
// sourcePath of the Workspace at root. It reuses operations' grant vocabulary.
func (s *studioSourceSave) grantFor(root, sourcePath string) *studiohost.Failure {
	if s.grantPath == "" {
		return rejection(codeWriteNotConfigured, "this Studio was started without a source write grant, so it cannot save")
	}
	g, err := readSourceWriteGrant(s.grantPath)
	if err != nil {
		return rejection(codeWriterGrantInvalid, "the source write grant is no longer readable or valid")
	}
	if g.Writer != "" && g.Writer != studioWriterID {
		return rejection(codeWriterGrantAbsent, "the source write grant names another writer")
	}
	if g.IssuedBy == studioWriterID {
		return rejection(codeWriterGrantSelf, "the source write grant was issued by the writer itself")
	}
	granted, err := filepath.EvalSymlinks(g.Workspace)
	if err != nil || !sameDirectory(granted, root) {
		return rejection(codeWriterGrantOtherRoot, "the source write grant is for another Workspace")
	}
	if !slices.Contains(g.Sources, sourcePath) {
		return rejection(codeWriterGrantAbsent, "the source write grant does not include this Source")
	}
	return nil
}

// Plan asks the selected Provider for the one-cell plan, turns it into a typed
// Shared Acceptance candidate on the Workspace's current base revision and
// returns the Review. Nothing is written.
func (s *studioSourceSave) Plan(workspaceID, dataID, attributeID, snapshot string, required bool) RequiredCellChangeResponse {
	plan, denied := s.host.PlanRequiredCell(workspaceID, dataID, attributeID, snapshot, required)
	if denied != nil {
		return RequiredCellChangeResponse{Failure: denied}
	}
	change, candidate, f := reviewPlan(plan, snapshot, required)
	if f != nil {
		return RequiredCellChangeResponse{Failure: f}
	}
	if g := s.grantFor(plan.TrustedRoot, change.SourcePath); g != nil {
		change.WriterGrant = g.Code
	} else {
		change.WriterGrant = "granted"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := pendingKey{workspaceID, change.CandidateFingerprint}
	if prior, ok := s.pending[key]; ok && prior.state != pendingReviewed && prior.state != pendingRefused {
		// The same candidate is being or was accepted. Do not hand out a second
		// reviewable copy; the renderer must look the first one up.
		return RequiredCellChangeResponse{Failure: rejection(codeAlreadyAccepted,
			"this candidate was already submitted for Accept; look its outcome up instead")}
	}
	review := change.ReviewFingerprint
	change.ReviewFingerprint = fmt.Sprintf("%s.%x.%d", review, s.nonce, s.refusals)
	s.pending[key] = &pendingChange{change: change, root: plan.TrustedRoot, candidate: candidate, review: review}
	return RequiredCellChangeResponse{OK: true, Value: &change}
}

// reviewPlan builds the Shared Acceptance candidate for a Provider plan and
// checks that Shared Acceptance's own Source edit is the planned one.
func reviewPlan(plan studiohost.RequiredCellPlan, snapshot string, required bool) (RequiredCellChange, []byte, *studiohost.Failure) {
	p := plan.Preview
	base, err := sharedacceptance.ModelRevision(plan.TrustedRoot)
	if err != nil {
		return RequiredCellChange{}, nil, technical("REQUIRED_CELL_BASE_REVISION_FAILED", "the Workspace base revision could not be read")
	}
	value := required
	candidate, err := json.Marshal(map[string]any{
		"schema":            candidateSchema,
		"id":                "studio-required-cell",
		"baseModelRevision": base,
		"origin":            map[string]any{"kind": "studio", "actor": studioWriterID},
		"intent":            fmt.Sprintf("set required=%t on %s", required, p.AttributeID),
		"delta":             []map[string]any{{"op": opSetAttributeRequired, "id": p.AttributeID, "required": &value}},
	})
	if err != nil {
		return RequiredCellChange{}, nil, technical("REQUIRED_CELL_CANDIDATE_FAILED", "the candidate could not be encoded")
	}
	review, err := sharedacceptance.Review(plan.TrustedRoot, candidate)
	if err != nil {
		// The cause may name local paths, so it goes to the operator's log only.
		log.Printf("required-cell review failed: %v", err)
		return RequiredCellChange{}, nil, technical("REQUIRED_CELL_REVIEW_FAILED", "Shared Acceptance could not review the candidate")
	}
	edits := review.Preview.SourceEdits
	if review.Preview.Acceptable && (len(edits) != 1 || edits[0].Path != p.Path ||
		edits[0].BeforeFingerprint != p.Plan.BeforeFingerprint ||
		edits[0].AfterFingerprint != p.Plan.AfterFingerprint) {
		// Two owners disagree about the same cell. Neither answer is shown as
		// the plan, and nothing can be accepted from it.
		return RequiredCellChange{}, nil, rejection(codeReviewMismatch,
			"the Provider plan and the Shared Acceptance review do not describe the same Source edit")
	}
	change := RequiredCellChange{
		WorkspaceID: plan.WorkspaceID, DataID: string(p.Inspection.Subject.ID), AttributeID: p.AttributeID,
		Required: required, ProviderID: plan.ProviderID, SourcePath: p.Path,
		Before: p.Plan.Before, After: p.Plan.After,
		BeforeFingerprint: p.Plan.BeforeFingerprint, AfterFingerprint: p.Plan.AfterFingerprint,
		SnapshotFingerprint: snapshot, ModelRevision: p.ModelRevision, BaseModelRevision: base,
		CandidateFingerprint: review.Projection.CandidateFingerprint,
		ReviewFingerprint:    review.Projection.ReviewFingerprint,
		ReviewText:           review.Text,
		Acceptable:           review.Preview.Acceptable,
	}
	return change, candidate, nil
}

// Accept saves a reviewed candidate. The renderer names it by Workspace and
// candidate fingerprint and repeats the review fingerprint it was shown.
func (s *studioSourceSave) Accept(workspaceID, candidateFingerprint, reviewFingerprint string) RequiredCellAcceptanceResponse {
	s.mu.Lock()
	p, ok := s.pending[pendingKey{workspaceID, candidateFingerprint}]
	if !ok {
		s.mu.Unlock()
		return acceptFailure(rejection(codeCandidateUnknown,
			"no reviewed candidate with this fingerprint exists for this Workspace in this Studio"))
	}
	// Before the state: a late Accept of an earlier Review is told nothing about
	// what became of a later one.
	if reviewFingerprint != p.change.ReviewFingerprint {
		s.mu.Unlock()
		return acceptFailure(rejection(codeReviewMismatch, "the review fingerprint is not the one shown for this candidate"))
	}
	switch p.state {
	case pendingRefused:
		s.mu.Unlock()
		return acceptFailure(rejection(codeCandidateUnknown,
			"this candidate was refused with nothing written; observe the Workspace and review again"))
	case pendingAccepted:
		result := *p.result
		s.mu.Unlock()
		f := rejection(codeAlreadyAccepted, "this candidate was already accepted; nothing was written again")
		return RequiredCellAcceptanceResponse{Value: &result, Failure: f}
	case pendingAccepting, pendingOutcomeUnknown:
		s.mu.Unlock()
		return acceptFailure(lookupFirst(codeOutcomeUnknown,
			"an earlier Accept of this candidate has no known outcome; look it up instead of resending"))
	}
	if !p.change.Acceptable {
		s.mu.Unlock()
		return acceptFailure(rejection(codeReviewNotAcceptable, "Shared Acceptance did not find this candidate acceptable"))
	}
	p.state = pendingAccepting
	s.mu.Unlock()

	result, f, settled := s.accept(p)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case settled && f == nil:
		p.state, p.result = pendingAccepted, result
		return RequiredCellAcceptanceResponse{OK: true, Value: result}
	case settled:
		// Refused before or by Accept with nothing written: the candidate is
		// spent. A new observation and plan are needed, and a Lookup can still
		// say that this one was not recorded.
		p.state = pendingRefused
		s.refusals++
	default:
		p.state = pendingOutcomeUnknown
	}
	return acceptFailure(f)
}

// accept performs the checks that must hold at the moment of the write.
// settled=false means the outcome could not be established.
func (s *studioSourceSave) accept(p *pendingChange) (*RequiredCellAcceptance, *studiohost.Failure, bool) {
	c := p.change
	// The Workspace ID must still name the same root identity.
	again, denied := s.host.PlanRequiredCell(c.WorkspaceID, c.DataID, c.AttributeID, c.SnapshotFingerprint, c.Required)
	if denied != nil {
		if denied.Code == operations.InspectionStaleSnapshot {
			return nil, rejection(codeSourceChanged, "the Workspace changed after the Review; observe it again"), true
		}
		// acceptCandidate has not run, so nothing was written whatever stopped
		// the replan. The candidate is spent: a lookup could only say unknown.
		refused := *denied
		refused.EffectUnknown, refused.Retryable = false, string(failure.NotRetryable)
		refused.Message += "; nothing was written; observe the Workspace and review again"
		return nil, &refused, true
	}
	if again.TrustedRoot != p.root {
		return nil, rejection("WORKSPACE_ROOT_CHANGED", "the Workspace ID resolves to another root than the reviewed one"), true
	}
	if again.ProviderID != c.ProviderID {
		return nil, rejection(codeProviderChanged, "the selected Inspector Provider changed after the Review"), true
	}
	if again.Preview.Path != c.SourcePath ||
		again.Preview.Plan.BeforeFingerprint != c.BeforeFingerprint ||
		again.Preview.Plan.AfterFingerprint != c.AfterFingerprint {
		return nil, rejection(codeSourceChanged, "the Source changed after the Review; observe it again"), true
	}
	if g := s.grantFor(p.root, c.SourcePath); g != nil {
		return nil, g, true
	}
	decision, err := acceptCandidate(p.root, p.candidate, p.review)
	// These two are returned before anything is read or written.
	if errors.Is(err, sharedacceptance.ErrReferenceBaseline) || errors.Is(err, sharedacceptance.ErrReviewFingerprintRequired) {
		return nil, rejection(codeAcceptRefused, "Shared Acceptance refused the candidate: "+err.Error()), true
	}
	if err != nil {
		return nil, lookupFirst(codeOutcomeUnknown,
			"Shared Acceptance could not establish the outcome; look this candidate up instead of resending it"), false
	}
	if decision.Decision != "accepted" {
		codes := make([]string, 0, len(decision.Refusals))
		for _, r := range decision.Refusals {
			codes = append(codes, r.Code)
		}
		if decision.SourceChanged {
			return nil, lookupFirst(codeOutcomeUnknown,
				"Shared Acceptance could not restore the Source ("+strings.Join(codes, ", ")+"); check the Source itself before observing the Workspace again"), false
		}
		return nil, rejection(codeAcceptRefused, "Shared Acceptance refused the candidate: "+strings.Join(codes, ", ")), true
	}
	saved, f := reloadSaved(c.WorkspaceID, p.root, c.DataID, c.AttributeID, c.Required)
	if f != nil {
		return nil, f, false
	}
	if saved.SourcePath != c.SourcePath || saved.SourceFingerprint != c.AfterFingerprint {
		return nil, lookupFirst(codeReloadDisagrees, "the reloaded Source is not the accepted one; look the candidate up"), false
	}
	result := &RequiredCellAcceptance{
		State: "accepted", CandidateFingerprint: c.CandidateFingerprint,
		DecisionRecord: decision.RecordPath, Saved: &saved,
	}
	for _, w := range decision.Warnings {
		result.Warnings = append(result.Warnings, w.Code)
	}
	return result, nil, true
}

// Lookup answers whether a candidate was accepted, from Shared Acceptance's
// Decision ledger and an independent reload. It is the only way out of an
// unknown outcome; it never writes.
func (s *studioSourceSave) Lookup(workspaceID, candidateFingerprint string) RequiredCellAcceptanceResponse {
	s.mu.Lock()
	p, ok := s.pending[pendingKey{workspaceID, candidateFingerprint}]
	// Read before the ledger: an Accept still running may record it afterwards.
	var state pendingState
	var accepted RequiredCellAcceptance
	if ok {
		state = p.state
		if state == pendingAccepted {
			accepted = *p.result
		}
	}
	s.mu.Unlock()
	if !ok {
		return acceptFailure(rejection(codeCandidateUnknown,
			"no candidate with this fingerprint was reviewed for this Workspace in this Studio"))
	}
	record, found, err := sharedacceptance.LookupDecision(p.root, candidateFingerprint)
	// A refusal already known to have written nothing stays known when the
	// ledger cannot be read.
	if err != nil && state != pendingRefused {
		return acceptFailure(technical("REQUIRED_CELL_LOOKUP_FAILED", "the Decision ledger could not be read"))
	}
	// No record is not proof that nothing was written: it answers only for a
	// candidate no Accept was ever started for.
	if !found {
		switch state {
		case pendingAccepted:
			return RequiredCellAcceptanceResponse{OK: true, Value: &accepted}
		case pendingAccepting:
			return acceptFailure(lookupFirst(codeOutcomeUnknown,
				"the Accept of this candidate is still running; look it up again"))
		case pendingOutcomeUnknown:
			return acceptFailure(lookupFirst(codeOutcomeUnknown,
				"no Decision record exists, which does not prove the Source is unchanged; check the Source itself before observing the Workspace again"))
		}
		return RequiredCellAcceptanceResponse{OK: true, Value: &RequiredCellAcceptance{
			State: "not-recorded", CandidateFingerprint: candidateFingerprint,
		}}
	}
	c := p.change
	saved, f := reloadSaved(c.WorkspaceID, p.root, c.DataID, c.AttributeID, c.Required)
	if f != nil {
		return acceptFailure(f)
	}
	result := &RequiredCellAcceptance{State: "accepted", CandidateFingerprint: candidateFingerprint,
		DecisionRecord: record.Path, Saved: &saved}
	s.mu.Lock()
	p.state, p.result = pendingAccepted, result
	s.mu.Unlock()
	return RequiredCellAcceptanceResponse{OK: true, Value: result}
}

// reloadSaved reads the Workspace again, with no state from the plan or the
// Accept, and reports the Source version that now holds the attribute.
func reloadSaved(workspaceID, root, dataID, attributeID string, required bool) (SavedSource, *studiohost.Failure) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return SavedSource{}, lookupFirst(codeReloadDisagrees, "the saved Workspace does not load")
	}
	idx, err := workspace.BuildSourceIndexFromLoad(root, loaded)
	if err != nil {
		return SavedSource{}, lookupFirst(codeReloadDisagrees, "the saved Workspace cannot be indexed")
	}
	refs := slices.DeleteFunc(idx.ReferencesFor(sourceindex.Subject{Kind: "semantic-data", ID: dataID}), func(ref sourceindex.Reference) bool {
		return ref.Role == sourceindex.RoleUsage
	})
	if len(refs) != 1 || refs[0].Role != sourceindex.RoleDefinition {
		return SavedSource{}, lookupFirst(codeReloadDisagrees, "the saved Data has no unique definition")
	}
	matches, value := 0, false
	for _, ns := range loaded.World.Semantics {
		for _, d := range ns.Data {
			if string(d.ID) != dataID {
				continue
			}
			for _, a := range d.Attributes {
				if string(a.ID) == attributeID {
					matches++
					value = a.Required
				}
			}
		}
	}
	if matches != 1 || value != required {
		return SavedSource{}, lookupFirst(codeReloadDisagrees, "the saved Workspace does not state the planned value")
	}
	saved := SavedSource{WorkspaceID: workspaceID, DataID: dataID, AttributeID: attributeID, Required: value,
		SourcePath: refs[0].ArtifactPath, ModelRevision: sourceindex.ModelRevision(idx)}
	for _, a := range idx.Artifacts {
		if a.Path == saved.SourcePath {
			saved.SourceFingerprint = a.Fingerprint
		}
	}
	inspection, err := operations.InspectionFromLoad(loaded, idx, sourceindex.Subject{Kind: "semantic-data", ID: dataID})
	if err == nil {
		saved.SnapshotFingerprint = inspection.SnapshotFingerprint
	}
	if saved.SourceFingerprint == "" || saved.SnapshotFingerprint == "" {
		return SavedSource{}, lookupFirst(codeReloadDisagrees, "the saved Source version could not be read back")
	}
	return saved, nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func sameDirectory(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

func acceptFailure(f *studiohost.Failure) RequiredCellAcceptanceResponse {
	return RequiredCellAcceptanceResponse{Failure: f}
}

func rejection(code, message string) *studiohost.Failure {
	return &studiohost.Failure{Code: code, Message: message,
		Kind: string(failure.BusinessRejection), Retryable: string(failure.NotRetryable)}
}

func technical(code, message string) *studiohost.Failure {
	return &studiohost.Failure{Code: code, Message: message,
		Kind: string(failure.TechnicalFailure), Retryable: string(failure.LookupFirst), EffectUnknown: false}
}

func lookupFirst(code, message string) *studiohost.Failure {
	return &studiohost.Failure{Code: code, Message: message,
		Kind: string(failure.TechnicalFailure), Retryable: string(failure.LookupFirst), EffectUnknown: true}
}
