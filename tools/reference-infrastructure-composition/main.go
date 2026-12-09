package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: tei-infrastructure-composition <plan|diagram|generate|import|reconcile|verify|invoke|capability-candidate|adopt|list|serve> [flags]")
		os.Exit(2)
	}
	cmd := os.Args[1]
	if cmd == "serve" {
		os.Exit(runServe())
	}
	var env envelope
	switch cmd {
	case "plan":
		env = runPlan(os.Args[2:])
	case "diagram":
		env = runDiagram(os.Args[2:])
	case "generate":
		env = runGenerate(os.Args[2:])
	case "import":
		env = runImport(os.Args[2:])
	case "reconcile":
		env = runReconcile(os.Args[2:])
	case "verify":
		env = runVerify(os.Args[2:])
	case "invoke":
		env = runInvoke(os.Args[2:])
	case "capability-candidate":
		env = runCapabilityCandidate(os.Args[2:])
	case "adopt":
		env = runAdopt(os.Args[2:])
	case "list":
		env = envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: cmd, Result: DescribeGroup()}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		os.Exit(2)
	}
	if err := printEnvelope(env); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !env.OK {
		os.Exit(1)
	}
}

// failEnvelope turns an error into the CLI's refusal envelope. A *Refusal keeps
// its closed code; any other error is reported as INTERNAL_ERROR rather than
// disguised as a schema or target refusal.
func failEnvelope(command string, err error) envelope {
	env := envelope{SchemaVersion: cliSchemaVersion, OK: false, Command: command}
	if refusal, ok := err.(*Refusal); ok {
		env.Error = refusal
		return env
	}
	env.Error = Refusal{Code: "INTERNAL_ERROR", Message: err.Error()}
	return env
}

func runPlan(args []string) envelope {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sheetPath := fs.String("sheet", "", "path to the NFR sheet JSON file")
	outPath := fs.String("out", "", "write the plan here instead of stdout")
	workspaceRoot := fs.String("workspace", "", "optional TEI workspace whose environment must select the group")
	environmentID := fs.String("environment", "", "environment of -workspace whose selection is checked")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("plan", refuse("INVALID_ARGUMENT", "%v", err))
	}
	if *sheetPath == "" {
		return failEnvelope("plan", refuse("INVALID_ARGUMENT", "plan needs -sheet"))
	}
	selection, err := selectionFor(*workspaceRoot, *environmentID, groupTargets)
	if err != nil {
		return failEnvelope("plan", err)
	}
	raw, source, err := readSource(*sheetPath)
	if err != nil {
		return failEnvelope("plan", refuse("SHEET_UNREADABLE", "%v", err))
	}
	plan, err := Compose(raw, source)
	if err != nil {
		return failEnvelope("plan", err)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return failEnvelope("plan", refuse("PLAN_FINGERPRINT_FAILED", "%v", err))
	}
	if *outPath != "" {
		rawPlan, encodeErr := canonicalJSON(plan)
		if encodeErr != nil {
			return failEnvelope("plan", refuse("PLAN_ENCODE_FAILED", "%v", encodeErr))
		}
		if err := writeText(*outPath, string(rawPlan)); err != nil {
			return failEnvelope("plan", err)
		}
		return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "plan", Result: planResult{
			PlanPath: *outPath, PlanFingerprint: fingerprint, Plan: plan, Selection: selectionString(selection),
		}}
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "plan", Result: planResult{
		PlanFingerprint: fingerprint, Plan: plan, Selection: selectionString(selection),
	}}
}

type planResult struct {
	PlanPath        string `json:"planPath,omitempty"`
	PlanFingerprint string `json:"planFingerprint"`
	Selection       string `json:"selection,omitempty"`
	Plan            Plan   `json:"plan"`
}

// readPlanFile reads one plan a previous `plan` command wrote.
func readPlanFile(path string) (Plan, error) {
	raw, _, err := readSource(path)
	if err != nil {
		return Plan{}, refuse("PLAN_UNREADABLE", "%v", err)
	}
	var plan Plan
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return Plan{}, refuse("PLAN_UNREADABLE", "decode the plan: %v", err)
	}
	if plan.Schema != PlanSchema {
		return Plan{}, refuse("PLAN_SCHEMA_UNKNOWN", "plan schema is %q, want %q", plan.Schema, PlanSchema)
	}
	return plan, nil
}

func runDiagram(args []string) envelope {
	fs := flag.NewFlagSet("diagram", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	planPath := fs.String("plan", "", "path to the plan JSON file")
	format := fs.String("format", "mermaid", "diagram format: mermaid, dot, ascii or svg")
	target := fs.String("target", "", "draw only this target (aws, gcp or onprem); empty draws all")
	outPath := fs.String("out", "", "write the diagram here instead of stdout")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("diagram", refuse("INVALID_ARGUMENT", "%v", err))
	}
	if *planPath == "" {
		return failEnvelope("diagram", refuse("INVALID_ARGUMENT", "diagram needs -plan"))
	}
	plan, err := readPlanFile(*planPath)
	if err != nil {
		return failEnvelope("diagram", err)
	}
	drawingPlan, err := planForTarget(plan, *target)
	if err != nil {
		return failEnvelope("diagram", err)
	}
	text, err := RenderDiagram(drawingPlan, *format)
	if err != nil {
		return failEnvelope("diagram", err)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return failEnvelope("diagram", refuse("PLAN_FINGERPRINT_FAILED", "%v", err))
	}
	result := diagramResult{Format: *format, Target: *target, PlanFingerprint: fingerprint, Bytes: len([]byte(text)), SHA256: digestBytes([]byte(text))}
	if *outPath != "" {
		if err := writeText(*outPath, text); err != nil {
			return failEnvelope("diagram", err)
		}
		result.Path = *outPath
	} else {
		result.Diagram = text
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "diagram", Result: result}
}

type diagramResult struct {
	Path            string `json:"path,omitempty"`
	Format          string `json:"format"`
	Target          string `json:"target,omitempty"`
	PlanFingerprint string `json:"planFingerprint"`
	Bytes           int    `json:"bytes"`
	SHA256          string `json:"sha256"`
	Diagram         string `json:"diagram,omitempty"`
}

func runGenerate(args []string) envelope {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	planPath := fs.String("plan", "", "path to the plan JSON file")
	target := fs.String("target", "", "target profile: aws, gcp or onprem")
	generator := fs.String("generator", "", "generator id: cloudformation, cdk, terraform or onprem-manifest")
	outDir := fs.String("out", "", "directory for the generated files and record.json")
	workspaceRoot := fs.String("workspace", "", "optional TEI workspace whose environment must select the group")
	environmentID := fs.String("environment", "", "environment of -workspace whose selection is checked")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("generate", refuse("INVALID_ARGUMENT", "%v", err))
	}
	if *planPath == "" || *target == "" || *generator == "" || *outDir == "" {
		return failEnvelope("generate", refuse("INVALID_ARGUMENT", "generate needs -plan, -target, -generator and -out"))
	}
	selection, err := selectionFor(*workspaceRoot, *environmentID, groupTargets, groupGenerators)
	if err != nil {
		return failEnvelope("generate", err)
	}
	plan, err := readPlanFile(*planPath)
	if err != nil {
		return failEnvelope("generate", err)
	}
	record, files, err := GenerateArtifacts(plan, *target, *generator)
	if err != nil {
		return failEnvelope("generate", err)
	}
	if err := writeArtifacts(*outDir, files, record); err != nil {
		return failEnvelope("generate", err)
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "generate", Result: generateResult{
		OutDir: *outDir, Record: record, Selection: selectionString(selection),
	}}
}

type generateResult struct {
	OutDir    string `json:"outDir"`
	Selection string `json:"selection,omitempty"`
	Record    Record `json:"record"`
}

func runImport(args []string) envelope {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	format := fs.String("format", "", "importer id: cloudformation, terraform or onprem-inventory")
	file := fs.String("file", "", "local saved file to read")
	outPath := fs.String("out", "", "write the observation here instead of stdout")
	workspaceRoot := fs.String("workspace", "", "optional TEI workspace whose environment must select the group")
	environmentID := fs.String("environment", "", "environment of -workspace whose selection is checked")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("import", refuse("INVALID_ARGUMENT", "%v", err))
	}
	if *format == "" || *file == "" {
		return failEnvelope("import", refuse("INVALID_ARGUMENT", "import needs -format and -file"))
	}
	selection, err := selectionFor(*workspaceRoot, *environmentID, groupImporters)
	if err != nil {
		return failEnvelope("import", err)
	}
	importer, err := FindImporter(*format)
	if err != nil {
		return failEnvelope("import", err)
	}
	raw, source, err := readSource(*file)
	if err != nil {
		return failEnvelope("import", refuse("IMPORT_UNREADABLE", "%v", err))
	}
	observation, err := importer.Read(raw)
	if err != nil {
		return failEnvelope("import", err)
	}
	observation.Source = source
	result := importResult{Observation: observation, Format: observation.Format, Selection: selectionString(selection)}
	if *outPath != "" {
		rawObservation, encodeErr := canonicalJSON(observation)
		if encodeErr != nil {
			return failEnvelope("import", refuse("IMPORT_ENCODE_FAILED", "%v", encodeErr))
		}
		if err := writeText(*outPath, string(rawObservation)); err != nil {
			return failEnvelope("import", err)
		}
		result.OutPath = *outPath
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "import", Result: result}
}

type importResult struct {
	OutPath     string      `json:"outPath,omitempty"`
	Format      string      `json:"format"`
	Selection   string      `json:"selection,omitempty"`
	Observation Observation `json:"observation"`
}
