package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"tei/internal/reacandidate"
	"tei/internal/threeelement"

	"tei/internal/operations"
	"tei/internal/sourceindex"
)

// reaIntakeArgs is the grammar of `tei three-element rea-intake`. The FlagSet
// is built once and reused for parsing and help.
type reaIntakeArgs struct {
	evidence  string
	output    string
	before    string
	model     string
	mapping   string
	workspace string
}

// reaIntakeResponse is the envelope `three-element rea-intake` writes.
type reaIntakeResponse struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	// OKScope qualifies the ok boolean. The rea subcommands only build a review
	// packet; ok never means the evidence was accepted as meaning, and never means
	// an Owner decided. Diff had the same gap and got the qualifier in #6369.
	OKScope string                `json:"okScope,omitempty"`
	Result  interface{}           `json:"result,omitempty"`
	Error   *cliInspectionFailure `json:"error,omitempty"`
}

// reaIntakeFlagSet builds the FlagSet for the subcommand.
func reaIntakeFlagSet(args *reaIntakeArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("three-element rea-intake", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.evidence, "evidence", "", "path to the REA evidence JSON")
	fs.StringVar(&args.output, "output", "", "path to write the review packet")
	fs.StringVar(&args.before, "before", "", "previous review packet (source-backed comparison is unavailable; fails closed)")
	fs.StringVar(&args.model, "model", "", "path to the three-element model JSON")
	fs.StringVar(&args.mapping, "mapping", "", "owner mapping JSON; requires -workspace")
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory for binding")
	return fs
}

// reaIntakeInputs are the paths one rea-intake invocation read its bytes from.
// They are inputs, not scratch space: overwriting any of them destroys the
// provenance a receipt or digest refers to.
func (a reaIntakeArgs) inputPaths() []string {
	var paths []string
	for _, path := range []string{a.evidence, a.model, a.mapping, a.before} {
		if strings.TrimSpace(path) != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// writeReaIntakeReviewPacket writes the review packet to a new path and never
// overwrites what is already there.
//
// os.WriteFile truncates, so the earlier implementation let `-output` name a
// path that already exists. Pointing it at `-evidence` destroyed the saved
// external analysis bytes this command had just read, and the command still
// answered ok:true — the one input that cannot be regenerated was gone, while
// the envelope said the run succeeded. `-output` is documented as a path to
// write, so refusing to clobber an existing file is the same discipline
// rea-candidates already applies to its own output.
func writeReaIntakeReviewPacket(destination string, inputs []string, packet any) error {
	for _, input := range inputs {
		if samePath(input, destination) {
			return fmt.Errorf("%s is the evidence this command read; the review packet must not overwrite it", destination)
		}
	}
	raw, err := json.MarshalIndent(packet, "", "  ")
	if err != nil {
		return fmt.Errorf("encode review packet: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return fmt.Errorf("prepare %s: %w", destination, err)
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists: the review packet is a derived record, so it is not overwritten", destination)
	}
	if err != nil {
		return fmt.Errorf("create %s: %w", destination, err)
	}
	defer file.Close()
	if _, err := file.Write(append(raw, '\n')); err != nil {
		_ = os.Remove(destination)
		return fmt.Errorf("write %s: %w", destination, err)
	}
	return file.Close()
}

// samePath reports whether two paths name the same file. Cleaning and
// absolutising first means "./ev.json" and "ev.json" are recognised as one
// path rather than passing as two.
func samePath(a, b string) bool {
	return cleanPath(a) == cleanPath(b)
}

func cleanPath(path string) string {
	cleaned := filepath.Clean(path)
	if absolute, err := filepath.Abs(cleaned); err == nil {
		return absolute
	}
	return cleaned
}

// writeReaIntakeResponse writes the envelope and exit code.
func writeReaIntakeResponse(out io.Writer, response reaIntakeResponse, exit int) (int, error) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(response); err != nil {
		return 2, err
	}
	return exit, nil
}

// failReaIntake writes a failure envelope.
func failReaIntake(code, message string, exit int, out io.Writer) (int, error) {
	return writeReaIntakeResponse(out, reaIntakeResponse{
		SchemaVersion: "tei.cli.three-element.rea-intake/v0",
		Error: &cliInspectionFailure{
			Code:    code,
			Message: message,
		},
	}, exit)
}

// runThreeElementReaIntake is the review entry point of the candidate-only
// intake path. It never accepts meaning; it only produces a review packet.

// refuseReaEvidence reports the generator's own refusal code. The generator
// already names the defect (for example EDGE_IDENTITY_DUPLICATE); collapsing it
// into one wrapper code would hide which rule the evidence broke.
func refuseReaEvidence(err error, out io.Writer) (int, error) {
	var evidenceErr *reacandidate.EvidenceError
	if errors.As(err, &evidenceErr) {
		return failReaIntake(evidenceErr.Code, evidenceErr.Message, 2, out)
	}
	return failReaIntake("EVIDENCE_INVALID", err.Error(), 2, out)
}

func runThreeElementReaIntake(args []string, out io.Writer) (int, error) {
	var parsed reaIntakeArgs
	fs := reaIntakeFlagSet(&parsed)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element rea-intake")
			return 0, nil
		}
		return failReaIntake("INVALID_ARGUMENT", err.Error(), 2, out)
	}
	if fs.NArg() != 0 {
		return failReaIntake("INVALID_ARGUMENT",
			fmt.Sprintf("three-element rea-intake does not take positional arguments: %s", strings.Join(fs.Args(), " ")), 2, out)
	}
	if strings.TrimSpace(parsed.evidence) == "" {
		return failReaIntake("INVALID_ARGUMENT", "three-element rea-intake requires -evidence", 2, out)
	}

	evidence, err := os.ReadFile(parsed.evidence)
	if err != nil {
		return failReaIntake("EVIDENCE_READ_FAILED", err.Error(), 2, out)
	}

	// Check for reported failure in evidence envelope.
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Failure *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"failure"`
		} `json:"data"`
	}
	if err := json.Unmarshal(evidence, &envelope); err == nil {
		if !envelope.OK || envelope.Data.Failure != nil {
			code := "EVIDENCE_REPORTED_FAILURE"
			msg := "evidence reports a failure"
			if envelope.Data.Failure != nil && envelope.Data.Failure.Code != "" {
				code = envelope.Data.Failure.Code
			}
			if envelope.Data.Failure != nil && envelope.Data.Failure.Message != "" {
				msg = envelope.Data.Failure.Message
			}
			return failReaIntake(code, msg, 2, out)
		}
	}

	var document map[string]interface{}
	if err := json.Unmarshal(evidence, &document); err != nil {
		return failReaIntake("EVIDENCE_INVALID_JSON", err.Error(), 2, out)
	}

	// If a mapping is provided without a workspace, refuse.
	if strings.TrimSpace(parsed.mapping) != "" && strings.TrimSpace(parsed.workspace) == "" {
		return failReaIntake("INVALID_ARGUMENT", "-mapping requires -workspace; a mapping alone resolves nothing", 2, out)
	}

	// Project real structure candidates from the receipt. The evidence is the
	// same document read above: DecodeAttemptEvidence maps REA's own document
	// keys onto TEI's camelCase and refuses an incomplete attempt. Without this
	// the packet carried three synthetic candidates that named no external
	// occurrence, so parallel edges could not be told apart.
	attempt, err := reacandidate.DecodeAttemptEvidence(evidence)
	if err != nil {
		return refuseReaEvidence(err, out)
	}
	set, err := reacandidate.GenerateCandidates(attempt)
	if err != nil {
		return refuseReaEvidence(err, out)
	}

	// Build the review packet from the generated candidate set. BuildReviewPacket
	// owns the carrier audit, three-element coverage, unresolved aggregation and
	// the authority limits, so this tool never restates them by hand.
	built := reacandidate.BuildReviewPacket(set, nil, nil, nil)
	encoded, err := json.Marshal(built)
	if err != nil {
		return failReaIntake("PACKET_ENCODE_FAILED", err.Error(), 2, out)
	}
	var packet map[string]interface{}
	if err := json.Unmarshal(encoded, &packet); err != nil {
		return failReaIntake("PACKET_ENCODE_FAILED", err.Error(), 2, out)
	}
	// Legacy field: fingerprint the bytes actually read, not the candidate set.
	// It does not establish Candidate or Meaning identity, and says so.
	packet["candidateSetFingerprint"] = fmt.Sprintf("sha256:%x", sha256.Sum256(evidence))
	packet["fingerprintBasis"] = "raw-evidence-bytes-not-candidate-identity"
	packet["generatedCandidateSetFingerprint"] = built.CandidateSetFingerprint

	// Handle adoption preview. PreviewAdoption projects the candidate set onto
	// the model without writing it: the preview is a what-if, never acceptance.
	if strings.TrimSpace(parsed.model) != "" {
		model, err := loadThreeElementModel(parsed.model)
		if err != nil {
			return failReaIntake("MODEL_LOAD_FAILED", err.Error(), 2, out)
		}
		preview, err := reacandidate.PreviewAdoption(set, model)
		if err != nil {
			return failReaIntake("ADOPTION_PREVIEW_FAILED", err.Error(), 2, out)
		}
		packet["adoptionPreviewed"] = true
		packet["adoption"] = preview
	}

	// Handle comparison with previous set.
	if strings.TrimSpace(parsed.before) != "" {
		before, err := os.ReadFile(parsed.before)
		if err != nil {
			return failReaIntake("BEFORE_SET_READ_FAILED", err.Error(), 2, out)
		}
		var previous map[string]interface{}
		if err := json.Unmarshal(before, &previous); err != nil {
			return failReaIntake("BEFORE_SET_READ_FAILED", err.Error(), 2, out)
		}
		if previous == nil {
			return failReaIntake("BEFORE_SET_READ_FAILED", "previous review packet must be a JSON object", 2, out)
		}
		// This legacy CLI has synthetic candidate IDs, not source-backed
		// CandidateSet identities. It cannot infer unchanged/added/removed
		// from a parsed earlier packet or identical current input bytes.
		// Fail closed rather than publishing fabricated comparison entries.
		return failReaIntake("REA_COMPARISON_UNAVAILABLE",
			"rea-intake -before cannot compare source-backed candidate sets; use the dedicated reacandidate comparison after a verified intake", 2, out)
	}

	// Load owner mapping if provided.
	ownerMapping := map[string]map[string]string{}
	if strings.TrimSpace(parsed.mapping) != "" {
		raw, err := os.ReadFile(parsed.mapping)
		if err != nil {
			return failReaIntake("MAPPING_READ_FAILED", err.Error(), 2, out)
		}
		if err := json.Unmarshal(raw, &ownerMapping); err != nil {
			return failReaIntake("MAPPING_INVALID_JSON", err.Error(), 2, out)
		}
	}

	// Extract observations from evidence and optionally bind against workspace.
	data, _ := document["data"].(map[string]interface{})
	if data != nil {
		normalizedResult, _ := data["normalized_result"].(map[string]interface{})
		if normalizedResult != nil {
			graph, _ := normalizedResult["graph"].(map[string]interface{})
			if graph != nil {
				nodes, _ := graph["nodes"].([]interface{})
				edges, _ := graph["edges"].([]interface{})
				observed := bindObservations(nodes, edges, parsed.workspace, ownerMapping, candidateIDsByNode(set.Candidates))
				packet["bindings"] = observed.Bindings
				if len(observed.Bindings) > 0 {
					packet["bindingAttempted"] = true
				}
				if len(observed.Unresolved) > 0 {
					existing, _ := packet["unresolved"].([]interface{})
					packet["unresolved"] = append(existing, observed.Unresolved...)
				}
			}
		}
	}

	response := reaIntakeResponse{
		SchemaVersion: "tei.cli.three-element.rea-intake/v0",
		OKScope:       threeelement.OKScopeProjectionProducedOnly,
		OK:            true,
		Result:        packet,
	}

	// Write review packet if requested.
	if strings.TrimSpace(parsed.output) != "" {
		if err := writeReaIntakeReviewPacket(parsed.output, parsed.inputPaths(), packet); err != nil {
			return failReaIntake("OUTPUT_WRITE_FAILED", err.Error(), 2, out)
		}
	}

	return writeReaIntakeResponse(out, response, 0)
}

type observationResult struct {
	Bindings   []map[string]interface{}
	Unresolved []interface{}
}

// candidateIDsByNode maps an external node identity to the data candidate the
// generator produced for it. Bindings name the real candidate instead of
// patching a placeholder by position.
func candidateIDsByNode(candidates []reacandidate.StructureCandidate) map[string]string {
	byNode := make(map[string]string, len(candidates))
	for _, candidate := range candidates {
		if candidate.Kind != reacandidate.CandidateKindDataElement {
			continue
		}
		if id := candidate.Facts.ExternalIdentity; id != "" {
			byNode[id] = candidate.CandidateID
		}
	}
	return byNode
}

func bindObservations(nodes, edges []interface{}, workspaceRoot string, ownerMapping map[string]map[string]string, candidateIDs map[string]string) observationResult {
	var result observationResult
	for _, rawNode := range nodes {
		node, _ := rawNode.(map[string]interface{})
		nodeID, _ := node["node_id"].(string)
		observations, _ := node["observations"].([]interface{})
		for _, rawObs := range observations {
			obs, _ := rawObs.(map[string]interface{})
			evidenceMap, _ := obs["evidence"].(map[string]interface{})
			artifact, _ := evidenceMap["artifact"].(map[string]interface{})
			digest, _ := artifact["sha256"].(string)
			location, _ := evidenceMap["location"].(map[string]interface{})
			value, _ := location["value"].(map[string]interface{})
			source, _ := value["source"].(string)

			candidateID := candidateIDs[nodeID]

			if strings.TrimSpace(workspaceRoot) == "" {
				continue
			}

			sourceBinding, resolution, notes := bindSource(source, digest, workspaceRoot)
			binding := map[string]interface{}{
				"candidateId":   candidateID,
				"sourceBinding": sourceBinding,
				"resolution":    resolution,
			}
			if sourceBinding == "independently-bound" {
				var coincident []string
				for _, rawEdge := range edges {
					edge, _ := rawEdge.(map[string]interface{})
					if edge["source_node_id"] == nodeID || edge["target_node_id"] == nodeID {
						edgeEvidence, _ := edge["evidence"].(map[string]interface{})
						if edgeEvidence != nil {
							edgeLocation, _ := edgeEvidence["location"].(map[string]interface{})
							if edgeLocation != nil {
								edgeValue, _ := edgeLocation["value"].(map[string]interface{})
								if edgeValue != nil && edgeValue["kind"] == "source-range" {
									if src, ok := edgeValue["source"].(string); ok {
										coincident = append(coincident, src)
									}
								}
							}
						}
					}
				}
				binding["coincidentDeclarations"] = coincident
				binding["sourceBindingNotes"] = append(notes, "coincident-declaration-is-structural-not-acceptance")
			}
			if sourceBinding == "source-digest-conflict" {
				result.Unresolved = append(result.Unresolved, "source-digest-conflict-requires-fresh-analysis")
			}

			// Apply owner mapping if provided for this candidate.
			if mapping, ok := ownerMapping[candidateID]; ok {
				mappedKind, _ := mapping["kind"]
				mappedID, _ := mapping["id"]
				if strings.TrimSpace(mappedKind) != "" {
					binding["mappedSubject"] = map[string]interface{}{
						"kind": mappedKind,
						"id":   mappedID,
					}
					binding["ownerDecision"] = "mapped"

					// Consult the existing InspectSubject when we have both a
					// kind and an id.
					if strings.TrimSpace(mappedKind) != "" && strings.TrimSpace(mappedID) != "" {
						status := "not-attempted"
						if strings.TrimSpace(workspaceRoot) != "" {
							inspection, err := operations.InspectSubject(workspaceRoot, sourceindex.Subject{
								Kind: mappedKind,
								ID:   mappedID,
							})
							if err != nil {
								status = fmt.Sprintf("inspect-failed:%v", err)
							} else {
								status = "indexed"
								if inspection.SourceStatus != "" {
									status = inspection.SourceStatus
								}
							}
						}
						binding["inspectStatus"] = status
					}
				}
			}

			result.Bindings = append(result.Bindings, binding)
		}
	}
	return result
}

func bindSource(source, expectedDigest, workspaceRoot string) (string, string, []string) {
	if strings.Contains(source, "..") || filepath.IsAbs(source) {
		return "rejected-escaping-path", "unresolved", []string{"source-path-escapes-workspace"}
	}
	workspacePath := filepath.Join(workspaceRoot, source)
	fileBytes, err := os.ReadFile(workspacePath)
	if err != nil {
		return "not-present-in-read-artifact-set", "unresolved", nil
	}
	actualDigest := fmt.Sprintf("%x", sha256.Sum256(fileBytes))
	if actualDigest == expectedDigest {
		return "independently-bound", "unresolved", nil
	}
	return "source-digest-conflict", "unresolved", nil
}
