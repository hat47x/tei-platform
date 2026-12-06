package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/plugin"
	"tei/internal/scenariotest"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

type scenarioStepEvidence struct {
	StepID            string            `json:"stepId"`
	Operation         string            `json:"operation"`
	Pattern           string            `json:"pattern"`
	Verified          bool              `json:"verified"`
	EvidenceNature    string            `json:"evidenceNature"`
	RowCount          int               `json:"rowCount,omitempty"`
	ValidationResults map[string]string `json:"validationResults,omitempty"`
	// ValidationImplementations names, per rule decided by a declared
	// operator, the implementation that was called to decide it.
	ValidationImplementations map[string]string `json:"validationImplementations,omitempty"`
	ObservationResult         any               `json:"observationResult,omitempty"`
}

// scenarioActions lists the actions this command runs, in the order the help
// names them. It is the closed set runScenarioCommand dispatches on.
var scenarioActions = []string{"verify", "generate", "translate", "run", "check"}

// scenarioActionFlags names the flags each action reads. The help prints this
// table because the flags are shared but their validity is not: -scenario-md is
// translate's, -step is run's, and -plan is check's, so the flag list alone
// cannot tell a caller which action to pair it with.
var scenarioActionFlags = []struct {
	action string
	flags  string
}{
	{"verify", "-scenario -workspace"},
	{"generate", "-scenario -workspace"},
	{"translate", "-scenario-md -scenario-id -workspace"},
	{"run", "-scenario -workspace -step -scenario-sha256 -world-sha256 -plugin-lock-sha256 -operator-selection-sha256 -fixture-sha256"},
	{"check", "-scenario -workspace -plan"},
}

// isScenarioHelp reports whether the words are a help request. The flag package
// answers -h, --help and -help; runScenarioCommand sees the first word as an
// action, so it has to recognise them itself.
func isScenarioHelp(words []string) bool {
	for _, word := range words {
		switch word {
		case "-h", "--help", "-help":
			return true
		}
	}
	return false
}

func scenarioFlagHelp() string {
	return "  -scenario string\n\tDriver Scenario JSON\n" +
		"  -scenario-md string\n\tMarkdown test authoring source\n" +
		"  -scenario-id string\n\tScenario ID for Markdown translation\n" +
		"  -workspace string\n\tTEI Workspace root\n" +
		"  -step string\n\tspecific Scenario step for run\n" +
		"  -plan string\n\tgenerated CLI plan for check\n" +
		"  -scenario-sha256 string\n\trequired Scenario revision of generated command\n" +
		"  -world-sha256 string\n\trequired resolved World fingerprint of generated command\n" +
		"  -plugin-lock-sha256 string\n\trequired plugin lock fingerprint of generated command\n" +
		"  -operator-selection-sha256 string\n\trequired selected Operator implementation fingerprint of generated command\n" +
		"  -fixture-sha256 string\n\trequired synthetic Fixture fingerprint of generated command\n"
}

// printScenarioHelp writes this command's usage to output. Every other CLI
// command answers -h by printing its own flags; scenario did not, so its five
// actions and eleven flags were only discoverable by reading the source or by
// failing a run and reading the error (#6564).
func printScenarioHelp(output io.Writer, action string) {
	var b strings.Builder
	if action == "" {
		b.WriteString("usage: tei scenario <verify|generate|translate|run|check> [options]\n")
		b.WriteString("  verify     run one Scenario's steps against a Workspace and report evidence\n")
		b.WriteString("  generate   write the generated CLI plan for one Scenario\n")
		b.WriteString("  translate  turn Markdown test authoring tables into a Scenario document\n")
		b.WriteString("  run        execute one Scenario step, optionally with command pins\n")
		b.WriteString("  check      compare a generated CLI plan with a Scenario\n")
		b.WriteString("\nflags, and the actions that read them:\n")
		for _, row := range scenarioActionFlags {
			b.WriteString("  " + row.action + "\t" + row.flags + "\n")
		}
		b.WriteString("\n")
		b.WriteString(scenarioFlagHelp())
	} else {
		b.WriteString("usage: tei scenario " + action + " [options]\n")
		for _, row := range scenarioActionFlags {
			if row.action == action {
				b.WriteString("  reads: " + row.flags + "\n")
			}
		}
		b.WriteString(scenarioFlagHelp())
	}
	fmt.Fprint(output, b.String())
}

func runScenarioCommand(args []string, output io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("scenario requires %s", strings.Join(scenarioActions, ", "))
	}
	action := args[0]
	if isScenarioHelp(args[:1]) {
		printScenarioHelp(output, "")
		return nil
	}
	switch action {
	case "verify", "generate", "translate", "run", "check":
	default:
		return fmt.Errorf("unsupported scenario action %q; scenario takes %s", action, strings.Join(scenarioActions, ", "))
	}
	flags := flag.NewFlagSet("scenario "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	scenarioPath := flags.String("scenario", "", "Driver Scenario JSON")
	scenarioMarkdown := flags.String("scenario-md", "", "Markdown test authoring source")
	scenarioID := flags.String("scenario-id", "", "Scenario ID for Markdown translation")
	workspacePath := flags.String("workspace", "", "TEI Workspace root")
	stepID := flags.String("step", "", "specific Scenario step for run")
	planPath := flags.String("plan", "", "generated CLI plan for check")
	expectedScenarioSHA := flags.String("scenario-sha256", "", "required Scenario revision of generated command")
	expectedWorldSHA := flags.String("world-sha256", "", "required resolved World fingerprint of generated command")
	expectedLockSHA := flags.String("plugin-lock-sha256", "", "required plugin lock fingerprint of generated command")
	expectedOperatorSelectionSHA := flags.String("operator-selection-sha256", "", "required selected Operator implementation fingerprint of generated command")
	expectedFixtureSHA := flags.String("fixture-sha256", "", "required synthetic Fixture fingerprint of generated command")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printScenarioHelp(output, action)
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("scenario accepts only named flags, no positional arguments")
	}
	if action == "translate" {
		if strings.TrimSpace(*scenarioMarkdown) == "" || strings.TrimSpace(*scenarioID) == "" || strings.TrimSpace(*workspacePath) == "" {
			return fmt.Errorf("scenario translate requires -scenario-md, -scenario-id and -workspace")
		}
	} else if *scenarioPath == "" || *workspacePath == "" {
		return fmt.Errorf("scenario requires -scenario and -workspace, with no positional arguments")
	}
	if *stepID != "" && action != "run" {
		return fmt.Errorf("-step is only valid for run")
	}
	if (*planPath != "") != (action == "check") {
		return fmt.Errorf("-plan is required only for check")
	}
	if action != "run" && (*expectedScenarioSHA != "" || *expectedWorldSHA != "" || *expectedLockSHA != "" || *expectedOperatorSelectionSHA != "" || *expectedFixtureSHA != "") {
		return fmt.Errorf("generated-command fingerprint flags are valid only for run")
	}
	pinsSupplied := *expectedScenarioSHA != "" || *expectedWorldSHA != "" || *expectedLockSHA != "" || *expectedOperatorSelectionSHA != "" || *expectedFixtureSHA != ""
	if action == "run" && pinsSupplied && (*stepID == "" || *expectedScenarioSHA == "" || *expectedWorldSHA == "" || *expectedLockSHA == "" || *expectedOperatorSelectionSHA == "") {
		return fmt.Errorf("generated Scenario run requires complete Scenario, World, Plugin Lock and Operator Selection pins and one Step")
	}
	if action == "translate" {
		markdownSource, err := os.ReadFile(strings.TrimSpace(*scenarioMarkdown))
		if err != nil {
			return err
		}
		translated, err := scenariotest.ParseMarkdownScenarioTables(string(markdownSource), strings.TrimSpace(*scenarioID))
		if err != nil {
			return err
		}
		return json.NewEncoder(output).Encode(translated)
	}
	source, err := os.ReadFile(*scenarioPath)
	if err != nil {
		return err
	}
	s, err := scenariotest.Parse(source)
	if err != nil {
		return err
	}
	loaded, err := workspace.Load(*workspacePath)
	if err != nil {
		return err
	}
	applicationID, err := core.ParseCanonicalID(s.Application)
	if err != nil {
		return err
	}
	resolver := driver.NewResolver(loaded.World)
	evidence := make([]scenarioStepEvidence, 0, len(s.Steps))
	selected := false
	fixtureDigests := make(map[string]string)
	resolvedFixtures := make(map[string]scenariotest.BrowseFixture)
	validationFixtures := make(map[string]scenariotest.ValidationFixture)
	observationFixtures := make(map[string]scenariotest.ObservationFixture)
	stepsByID := make(map[string]scenariotest.Step)
	for _, st := range s.Steps {
		if st.Operation == "observe-synthetic-state" {
			path, err := scenarioFixturePath(*scenarioPath, st.Fixture)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			fixture, err := scenariotest.ParseObservationFixture(source)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			if fixture.ReadIdentity != st.ReadIdentity {
				return fmt.Errorf("step %s: Observation identity mismatch", st.ID)
			}
			digest := sha256.Sum256(source)
			fixtureDigests[st.ID] = hex.EncodeToString(digest[:])
			observationFixtures[st.ID] = fixture
			if *stepID != "" && *stepID != st.ID {
				continue
			}
			selected = true
			stepsByID[st.ID] = st
			evidence = append(evidence, scenarioStepEvidence{StepID: st.ID, Operation: st.Operation, Verified: false, EvidenceNature: "synthetic-observation-bound; not-read"})
			continue
		}
		if st.Operation == "evaluate-validations" {
			path, err := scenarioFixturePath(*scenarioPath, st.Fixture)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			fixture, err := scenariotest.ParseValidationFixture(source)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			digest := sha256.Sum256(source)
			fixtureDigests[st.ID] = hex.EncodeToString(digest[:])
			validationFixtures[st.ID] = fixture
			if *stepID != "" && *stepID != st.ID {
				continue
			}
			// Validate selection without re-declaring it in Scenario.
			if _, err := resolver.ResolveApplicationValidations(applicationID); err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			selected = true
			stepsByID[st.ID] = st
			evidence = append(evidence, scenarioStepEvidence{StepID: st.ID, Operation: st.Operation, Verified: false, EvidenceNature: "canonical-validations-bound; not-evaluated"})
			continue
		}
		patternID, err := core.ParseCanonicalID(st.Pattern)
		if err != nil {
			return fmt.Errorf("step %s: %w", st.ID, err)
		}
		resolved, err := resolver.ResolvePattern(applicationID, patternID)
		if err != nil {
			return fmt.Errorf("step %s: %w", st.ID, err)
		}
		if string(resolved.Pattern.Kind) != st.ExpectKind {
			return fmt.Errorf("step %s: expected Pattern kind %s, resolved %s", st.ID, st.ExpectKind, resolved.Pattern.Kind)
		}
		if resolved.Data == nil || string(resolved.Data.ID) != st.ExpectData {
			return fmt.Errorf("step %s: expected Data %s not resolved", st.ID, st.ExpectData)
		}
		if st.ExpectQuery != "" && (resolved.Query == nil || string(resolved.Query.ID) != st.ExpectQuery) {
			return fmt.Errorf("step %s: expected Query %s not resolved", st.ID, st.ExpectQuery)
		}
		var fixture scenariotest.BrowseFixture
		if st.Operation == "execute-browse-query" {
			fixturePath, err := scenarioFixturePath(*scenarioPath, st.Fixture)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			fixtureSource, err := os.ReadFile(fixturePath)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			fixture, err = scenariotest.ParseBrowseFixture(fixtureSource)
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			digest := sha256.Sum256(fixtureSource)
			fixtureDigests[st.ID] = hex.EncodeToString(digest[:])
			resolvedFixtures[st.ID] = fixture
			if resolved.Query == nil || fixture.Query != string(resolved.Query.ID) || resolved.Datasource == nil ||
				fixture.DatasourceAlias != string(resolved.Datasource.Alias) ||
				fixture.TargetDatabase != string(resolved.Datasource.TargetDatabase) {
				return fmt.Errorf("step %s: Browse Fixture query/datasource differs from Canonical", st.ID)
			}
		}
		if *stepID != "" && st.ID != *stepID {
			continue
		}
		selected = true
		stepsByID[st.ID] = st
		rowCount := 0
		nature := "canonical-pattern-resolution-only"
		verified := true
		if st.Operation == "execute-browse-query" {
			nature = "synthetic-fixture-bound; query-not-executed"
			verified = false
		}
		evidence = append(evidence, scenarioStepEvidence{StepID: st.ID, Operation: st.Operation, Pattern: st.Pattern, Verified: verified, EvidenceNature: nature, RowCount: rowCount})
	}
	if action == "run" && !selected {
		return fmt.Errorf("unknown or unselected scenario step %q", *stepID)
	}
	plan, err := scenariotest.Generate(s, source, *scenarioPath, *workspacePath)
	if err != nil {
		return err
	}
	if len(plan.Commands) != len(s.Steps) {
		return fmt.Errorf("generator omitted a Scenario step")
	}
	if len(fixtureDigests) != 0 {
		plan.FixtureSHA256 = fixtureDigests
	}
	worldBytes, err := json.Marshal(loaded.World)
	if err != nil {
		return fmt.Errorf("fingerprint resolved Canonical World: %w", err)
	}
	worldDigest := sha256.Sum256(worldBytes)
	plan.WorldSHA256 = hex.EncodeToString(worldDigest[:])
	// The pin covers the decoded lock, not its file bytes, so reformatting the
	// lock or storing it in the plugin-lock envelope does not change it.
	workspaceLock, err := decodePluginLockFile(filepath.Join(*workspacePath, ".tei", "plugin-lock.json"))
	if err != nil {
		return fmt.Errorf("pin Workspace plugin lock: %w", err)
	}
	plan.PluginLockSHA256, err = plugin.LockSHA256(workspaceLock)
	if err != nil {
		return fmt.Errorf("pin Workspace plugin lock: %w", err)
	}
	// The selected Operator implementations are not Canonical World or
	// Plugin Lock. They require a separate pin before any generated run.
	plan.OperatorSelectionSHA256, err = fingerprintScenarioOperatorSelection(loaded.OperatorImplementations)
	if err != nil {
		return err
	}
	for i := range plan.Commands {
		command := &plan.Commands[i]
		command.Argv = append(command.Argv,
			"-world-sha256", plan.WorldSHA256,
			"-plugin-lock-sha256", plan.PluginLockSHA256,
			"-operator-selection-sha256", plan.OperatorSelectionSHA256)
		if expected, ok := plan.FixtureSHA256[command.StepID]; ok {
			command.Argv = append(command.Argv, "-fixture-sha256", expected)
		}
	}
	if action == "run" {
		_, stepHasFixture := plan.FixtureSHA256[*stepID]
		if pinsSupplied && (stepHasFixture != (*expectedFixtureSHA != "")) {
			return fmt.Errorf("generated Scenario run requires the exact Fixture pin for the selected Step")
		}
		if *expectedScenarioSHA != "" && *expectedScenarioSHA != plan.ScenarioSHA256 {
			return fmt.Errorf("generated CLI command is stale: Scenario fingerprint differs")
		}
		if *expectedWorldSHA != "" && *expectedWorldSHA != plan.WorldSHA256 {
			return fmt.Errorf("generated CLI command is stale: Canonical World fingerprint differs")
		}
		if *expectedLockSHA != "" && *expectedLockSHA != plan.PluginLockSHA256 {
			return fmt.Errorf("generated CLI command is stale: Plugin Lock fingerprint differs")
		}
		if *expectedOperatorSelectionSHA != "" && *expectedOperatorSelectionSHA != plan.OperatorSelectionSHA256 {
			return fmt.Errorf("generated CLI command is stale: Operator Selection fingerprint differs")
		}
		if *expectedFixtureSHA != "" {
			if *stepID == "" || *expectedFixtureSHA != plan.FixtureSHA256[*stepID] {
				return fmt.Errorf("generated CLI command is stale: Fixture fingerprint differs")
			}
		}
		// No Driver Query invocation occurs until all source/binding fingerprints pass.
		for i := range evidence {
			if evidence[i].Operation == "observe-synthetic-state" {
				st := stepsByID[evidence[i].StepID]
				result, err := executeScenarioObservation(st, observationFixtures[st.ID])
				if err != nil {
					return fmt.Errorf("step %s: %w", st.ID, err)
				}
				evidence[i].ObservationResult = result
				evidence[i].Verified = true
				evidence[i].EvidenceNature = "synthetic-independent-observation-read"
				continue
			}
			if evidence[i].Operation == "evaluate-validations" {
				st := stepsByID[evidence[i].StepID]
				results, implementations, err := executeScenarioValidations(resolver, applicationID, st, validationFixtures[st.ID],
					scenarioImplementationSelections(loaded.OperatorImplementations), validationeval.BuiltinImplementations())
				if err != nil {
					return fmt.Errorf("step %s: %w", st.ID, err)
				}
				evidence[i].ValidationResults = results
				if len(implementations) != 0 {
					evidence[i].ValidationImplementations = implementations
				}
				evidence[i].Verified = true
				evidence[i].EvidenceNature = "canonical-validations-synthetic-input-evaluated"
				continue
			}
			if evidence[i].Operation != "execute-browse-query" {
				continue
			}
			st := stepsByID[evidence[i].StepID]
			rows, err := executeScenarioBrowse(resolver, applicationID, st, resolvedFixtures[st.ID])
			if err != nil {
				return fmt.Errorf("step %s: %w", st.ID, err)
			}
			evidence[i].RowCount = rows
			evidence[i].Verified = true
			evidence[i].EvidenceNature = "synthetic-browse-query-executed"
		}
	}
	switch action {
	case "generate":
		return json.NewEncoder(output).Encode(plan)
	case "check":
		saved, err := os.ReadFile(*planPath)
		if err != nil {
			return err
		}
		if err := scenariotest.RejectDuplicateJSONMembers(saved); err != nil {
			return fmt.Errorf("invalid generated CLI plan: %w", err)
		}
		var old scenariotest.Plan
		d := json.NewDecoder(bytes.NewReader(saved))
		d.DisallowUnknownFields()
		if err := d.Decode(&old); err != nil {
			return err
		}
		if d.Decode(new(any)) != io.EOF {
			return fmt.Errorf("invalid trailing plan content")
		}
		for _, command := range old.Commands {
			if err := scenariotest.ValidateStdinPlan(command.Stdin); err != nil {
				return fmt.Errorf("step %s: %w", command.StepID, err)
			}
		}
		if !reflect.DeepEqual(old, plan) {
			return fmt.Errorf("stale or modified CLI plan: regenerate from Scenario")
		}
		return json.NewEncoder(output).Encode(map[string]any{"scenarioId": s.ID, "planMatches": true})
	case "verify", "run":
		mode := "static-verification"
		if action == "run" {
			mode = "exploratory-unpinned"
			if pinsSupplied {
				mode = "generated-pinned"
			}
		}
		return json.NewEncoder(output).Encode(map[string]any{
			"scenarioId": s.ID, "scenarioSha256": plan.ScenarioSHA256, "evidence": evidence,
			"executionMode": mode, "selectedStepCount": len(evidence),
			"scope": "reference Pattern, synthetic Browse, Canonical Validation and independent synthetic Observation only; no Auth/Command/Web E2E",
		})
	}
	return fmt.Errorf("unreachable scenario action %q", action)
}

// fingerprintScenarioOperatorSelection reuses the Workspace's selection
// fingerprint. The CLI and the read-only Plan reviewer must never diverge.
func fingerprintScenarioOperatorSelection(selected []workspace.OperatorImplementationSelection) (string, error) {
	return workspace.FingerprintOperatorImplementationSelections(selected)
}
