// Command reference-performance-forecast is a self-contained reference for
// predicting processing cost/resource use from declared workload data plus
// measured receipts, and for refusing to treat predictions as observations.
//
// It is a reference/verification tool, not product acceptance, not an SLO, and
// not evidence about a provider's real performance. It is intentionally
// independent of the product `tei` CLI and does not add a new engine, registry,
// gate, or ledger. See issue #8009 for the connection conditions.
//
// The concern boundary mirrors internal/concern's records: only join identity
// and explicitly declared numeric facts may be reused; DurationMS is a
// contribution-handler duration, never operation latency or provider cost.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	spec "tei/tools/reference-performance-forecast/workloadspec"

	"tei/tools/reference-performance-forecast/forecast"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `reference-performance-forecast - reference prediction tool (issue #8009)

Commands:
  calibrate     fit a model from observed receipts JSONL
  predict       predict one declared workload profile
  evaluate      score a model against observed receipts
  join-concern  attach an actual concern-tool JSON output to observed receipts
  version       print tool identity

This tool is a reference verifier, not product acceptance or an SLO.
`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "version":
		fmt.Fprintf(stdout, "reference-performance-forecast (tei reference; %s/%s, go %s)\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	case "calibrate":
		err = cmdCalibrate(args[1:], stdout)
	case "predict":
		err = cmdPredict(args[1:], stdout)
	case "evaluate":
		err = cmdEvaluate(args[1:], stdout)
	case "join-concern":
		err = cmdJoinConcern(args[1:], stdout)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func loadReceipts(paths []string) ([]spec.Receipt, error) {
	var all []spec.Receipt
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 1<<16), 1<<24)
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			raw := strings.TrimSpace(scanner.Text())
			if raw == "" {
				continue
			}
			var receipt spec.Receipt
			decoded, err := spec.DecodeReceipt([]byte(raw))
			if err != nil {
				file.Close()
				return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
			}
			receipt = decoded
			if err := receipt.Validate(); err != nil {
				file.Close()
				return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
			}
			all = append(all, receipt)
		}
		if err := scanner.Err(); err != nil {
			file.Close()
			return nil, err
		}
		file.Close()
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no observed receipts loaded")
	}
	return all, nil
}

func writeOutput(path string, data []byte, stdout io.Writer) error {
	if path == "" {
		_, err := stdout.Write(data)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func cmdCalibrate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("calibrate", flag.ContinueOnError)
	receiptsPath := fs.String("receipts", "", "comma-separated observed receipts JSONL")
	outPath := fs.String("out", "", "artifact JSON output")
	lambda := fs.Float64("lambda", 1.0, "ridge strength")
	method := fs.String("method", forecast.MethodHybrid, "prior|global|hybrid|per-target")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *receiptsPath == "" || *outPath == "" {
		return fmt.Errorf("-receipts and -out are required")
	}
	receipts, err := loadReceipts(splitComma(*receiptsPath))
	if err != nil {
		return err
	}
	obs, err := forecast.AggregateReceipts(receipts)
	if err != nil {
		return err
	}
	var artifact *forecast.Artifact
	switch *method {
	case forecast.MethodPrior:
		artifact = forecast.PriorArtifact()
		artifact.ModelID = "reference-prior"
	case forecast.MethodPerTarget:
		artifact, _, err = forecast.CalibratePerTarget(obs, *lambda)
		if artifact != nil {
			artifact.ModelID = "reference-per-target"
		}
	default:
		artifact, err = forecast.Calibrate(obs, forecast.FitConfig{
			Lambda: *lambda, OffsetPrior: *method == forecast.MethodHybrid, Method: *method,
		})
		if artifact != nil {
			artifact.ModelID = "reference-" + *method
		}
	}
	if err != nil {
		return err
	}
	artifact.TrainReceipts = len(receipts)
	artifact.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := spec.SaveJSON(*outPath, artifact); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "calibrated %s: %d receipts, %d profiles, method=%s\n", artifact.ModelID, len(receipts), len(obs), artifact.Method)
	return nil
}

func cmdPredict(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("predict", flag.ContinueOnError)
	profilePath := fs.String("profile", "", "declared workload JSON")
	modelPath := fs.String("model", "", "artifact JSON")
	outPath := fs.String("out", "", "prediction JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profilePath == "" || *modelPath == "" {
		return fmt.Errorf("-profile and -model are required")
	}
	var workload spec.Workload
	if err := spec.LoadJSON(*profilePath, &workload); err != nil {
		return err
	}
	var artifact forecast.Artifact
	if err := spec.LoadJSON(*modelPath, &artifact); err != nil {
		return err
	}
	prediction, err := artifact.Predict(&workload)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(prediction, "", "  ")
	if err != nil {
		return err
	}
	if err := writeOutput(*outPath, append(raw, '\n'), stdout); err != nil {
		return err
	}
	if *outPath != "" {
		fmt.Fprintf(stdout, "prediction for %s written to %s (confidence=%s, extrapolated=%v)\n", workload.ID, *outPath, prediction.Confidence, prediction.OOD)
	}
	return nil
}

func cmdEvaluate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	receiptsPath := fs.String("receipts", "", "comma-separated observed receipts JSONL")
	modelPath := fs.String("model", "", "artifact JSON")
	inSample := fs.Bool("in-sample", false, "explicit in-sample diagnostic; overlaps training and is not independent")
	allowEnv := fs.Bool("allow-environment-mismatch", false, "record a non-comparable evaluation across environments")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *receiptsPath == "" || *modelPath == "" {
		return fmt.Errorf("-receipts and -model are required")
	}
	receipts, err := loadReceipts(splitComma(*receiptsPath))
	if err != nil {
		return err
	}
	obs, err := forecast.AggregateReceipts(receipts)
	if err != nil {
		return err
	}
	var artifact forecast.Artifact
	if err := spec.LoadJSON(*modelPath, &artifact); err != nil {
		return err
	}
	evaluation, err := forecast.EvaluateHoldout(&artifact, obs, forecast.EvaluateOptions{
		InSample: *inSample, AllowEnvironmentMismatch: *allowEnv,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "model %s (%s), train %d, test %d, extrapolated %d\n", evaluation.ModelID, evaluation.Method, evaluation.TrainProfiles, evaluation.TestProfiles, evaluation.OODCount)
	fmt.Fprintf(stdout, "evaluation kind: %s; comparable: %v; in-sample: %v\n", evaluation.EvaluationKind, evaluation.Comparable, evaluation.InSample)
	fmt.Fprintf(stdout, "metric definition: %s\n", evaluation.MetricDefinition)
	if !evaluation.Comparable {
		fmt.Fprintf(stdout, "NOT COMPARABLE: environment or independence not established; do not use these numbers as an independent holdout result\n")
	}
	fmt.Fprintf(stdout, "%-20s %8s %9s %9s %9s %9s\n", "target", "n", "MedAPE", "MAPE", "cov80", "cov95")
	for _, target := range spec.AllTargets {
		m := evaluation.Targets[target]
		fmt.Fprintf(stdout, "%-20s %8d %8.1f%% %8.1f%% %8.1f%% %8.1f%%\n", target, m.N, m.MedAPE*100, m.MAPE*100, m.Coverage80*100, m.Coverage95*100)
	}
	fmt.Fprintf(stdout, "primary MedAPE %.1f%% (wall/peak RSS); predicted values are not measured PASS\n", evaluation.PrimaryMedAPE*100)
	return nil
}

func cmdJoinConcern(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("join-concern", flag.ContinueOnError)
	receiptsPath := fs.String("receipts", "", "comma-separated observed receipts JSONL (verified mode)")
	concernPath := fs.String("concern", "", "concern tool output JSON")
	identityPath := fs.String("identity", "", "run identity JSON (JoinContext) for the concern attempt; required for verified attachment")
	outPath := fs.String("out", "", "output path (joined receipts JSONL, or related material JSON)")
	relatedOnly := fs.Bool("related-only", false, "write unverified related material; do not attach it to receipt identity")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *concernPath == "" || *outPath == "" {
		return fmt.Errorf("-concern and -out are required")
	}
	concern, err := spec.LoadConcernToolOutput(*concernPath)
	if err != nil {
		return err
	}
	var binding *spec.ConcernBinding
	if *identityPath != "" {
		var identity spec.JoinContext
		if err := spec.LoadJSON(*identityPath, &identity); err != nil {
			return err
		}
		if identity.OperationName != concern.Operation {
			return fmt.Errorf("identity operation %q does not match concern output operation %q", identity.OperationName, concern.Operation)
		}
		if identity.RunID == "" {
			return fmt.Errorf("identity file has no run_id; cannot establish run identity")
		}
		binding = &spec.ConcernBinding{Join: identity, Records: concern.Records}
	}
	if *relatedOnly {
		doc := struct {
			Verified  bool                 `json:"verified"`
			Operation string               `json:"operation"`
			Records   []spec.ConcernRecord `json:"records"`
			Reason    string               `json:"reason"`
		}{false, concern.Operation, concern.Records, "concern output is related material until a same-run identity is supplied"}
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		if err := writeOutput(*outPath, append(raw, '\n'), stdout); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "wrote unverified related material for %q; no receipt identity was created\n", concern.Operation)
		return nil
	}
	if *receiptsPath == "" {
		return fmt.Errorf("-receipts is required for verified attachment")
	}
	if binding == nil {
		return fmt.Errorf("verified attachment requires -identity from the same run; operation name alone cannot prove execution identity (use -related-only for unverified material)")
	}
	receipts, err := loadReceipts(splitComma(*receiptsPath))
	if err != nil {
		return err
	}
	matches := []int{}
	for i, receipt := range receipts {
		join := receipt.Join
		if join != nil && join.RunID == binding.Join.RunID && join.RequestID == binding.Join.RequestID &&
			join.Attempt == binding.Join.Attempt && join.OperationName == binding.Join.OperationName {
			matches = append(matches, i)
		}
	}
	if len(matches) != 1 {
		return fmt.Errorf("verified concern identity matched %d receipts, want exactly 1; refusing ambiguous or repeated attachment", len(matches))
	}
	joined := receipts
	if err := spec.AttachConcern(&joined[matches[0]], binding); err != nil {
		return err
	}
	var out strings.Builder
	for _, receipt := range joined {
		raw, err := json.Marshal(receipt)
		if err != nil {
			return err
		}
		out.Write(raw)
		out.WriteByte('\n')
	}
	if err := writeOutput(*outPath, []byte(out.String()), stdout); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "attached verified concern %q to run %q (handler durations are not operation latency)\n", concern.Operation, binding.Join.RunID)
	return nil
}

func splitComma(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
