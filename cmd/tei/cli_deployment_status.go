package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"tei/internal/core"
	"tei/internal/deployment"
	deploymentdurable "tei/internal/deployment/durable"
	"tei/internal/deploystatus"
	"tei/internal/ir"
)

// deploymentStatusArgs is the grammar of the deployment-status command. The
// environment is named, not inferred: TEI never guesses which declaration a run
// belongs to.
type deploymentStatusArgs struct {
	environment string
	run         string
	workspace   string
	world       string
	// current is a fresh observation to compare against what the run last
	// recorded. It is a separate input because the comparison needs two
	// observations, and reusing the run's own would always report sameness.
	current string
	// pluginLock is the current resolved Plugin Lock, when the caller supplies
	// one. It lets the read resolve the fingerprints the current declaration
	// pins and compare them with the run's recorded pins. It requires -run.
	pluginLock string
}

// deploymentStatusFlagSet builds the grammar once, so the parser and the help
// listing read the same set.
func deploymentStatusFlagSet(args *deploymentStatusArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("deployment-status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.environment, "environment", "", "environment canonical ID whose declaration is read")
	fs.StringVar(&args.run, "run", "", "durable deployment run JSON; omit to read only the declaration")
	fs.StringVar(&args.current, "current", "", "deployment snapshot observed now; compared with the run's last observation")
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory")
	fs.StringVar(&args.world, "world", "", "normalized M0 IR JSON")
	fs.StringVar(&args.pluginLock, "plugin-lock", "", "current resolved Plugin Lock JSON; compares the run's pinned plugin lock and runtime policy with the current declaration")
	return fs
}

// deploymentStatusReport is the command's result. With -run it carries the run's
// status; without it, only the configuration summary, so a caller can tell "this
// declaration is not configured for deployment" from "this run cannot proceed".
type deploymentStatusReport struct {
	Configuration deploystatus.EnvironmentConfiguration `json:"configuration"`
	Status        *deploystatus.Status                  `json:"status,omitempty"`
	Drift         *deploystatus.DriftReport             `json:"drift,omitempty"`
	// Remediation answers every drift with either one candidate repair or the
	// declaration fact that leaves it without one. It is present only when a
	// drift comparison was made: deriving candidates from a comparison that was
	// not made would invent a starting point.
	Remediation *deploystatus.RemediationReport `json:"remediation,omitempty"`
	// PinRemediation answers every pin difference with either one candidate
	// (start a new run under the current declaration) or the fact that leaves it
	// without one. It is present only when the caller supplied the current lock.
	PinRemediation *deploystatus.PinRemediationReport `json:"pinRemediation,omitempty"`
}

// runDeploymentStatusCommand reads one environment declaration, and one durable
// run against it when the caller names one.
func runDeploymentStatusCommand(argv []string, out io.Writer) (int, error) {
	var args deploymentStatusArgs
	fs := deploymentStatusFlagSet(&args)
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "deployment-status")
			return 0, nil
		}
		return resultInvalidArgument(out, "deployment-status", err.Error())
	}
	return deploymentStatusJSON(out, args, fs.NArg())
}

// deploymentStatusJSON is the command body, separate from argument parsing so a
// test can exercise it without building a process.
func deploymentStatusJSON(out io.Writer, args deploymentStatusArgs, extraArgs int) (int, error) {
	if extraArgs != 0 {
		return resultInvalidArgument(out, "deployment-status",
			"deployment-status does not accept positional arguments")
	}
	if args.environment == "" {
		return resultInvalidArgument(out, "deployment-status",
			"deployment-status requires -environment: which declaration to read is not inferred")
	}
	if (args.workspace == "") == (args.world == "") {
		return resultInvalidArgument(out, "deployment-status",
			"deployment-status requires exactly one of -workspace or -world")
	}
	environmentID, err := core.ParseCanonicalID(args.environment)
	if err != nil {
		return resultInvalidArgument(out, "deployment-status", fmt.Sprintf("invalid -environment: %v", err))
	}
	loaded, err := loadDeploymentStatusWorld(args.workspace, args.world)
	if err != nil {
		return emitResult(out, resultFailure("deployment-status", resultCodeWorkspaceLoadFailed, err), 2)
	}
	var found bool
	for _, env := range loaded.Environments {
		if env.ID != environmentID {
			continue
		}
		found = true
		report := deploymentStatusReport{Configuration: deploystatus.Configured(env)}
		if args.run != "" {
			var run deploymentdurable.Run
			if err := decodeJSONFile(args.run, &run); err != nil {
				return resultInvalidArgument(out, "deployment-status", fmt.Sprintf("read -run: %v", err))
			}
			pinObservation := deploystatus.PinObservation{}
			if args.pluginLock != "" {
				lockFingerprint, policyFingerprint, pinErr := runtimeFingerprintsForEnvironment(loaded, args.pluginLock, env.ID)
				if pinErr != nil {
					return emitResult(out, resultFailure("deployment-status", resultCodeInvalidPluginLock, pinErr), 2)
				}
				pinObservation = deploystatus.PinObservation{
					Checked: true, PluginLockFingerprint: lockFingerprint, RuntimePolicyFingerprint: policyFingerprint,
				}
			}
			status := deploystatus.ReadWithPins(env, run, pinObservation)
			report.Status = &status
			if args.pluginLock != "" && status.Pins != nil {
				remediation := deploystatus.SuggestPinRemediation(*status.Pins, run)
				report.PinRemediation = &remediation
			}
			// Drift needs two observations. The run's last observation is one;
			// -current is the other. Without -current the command does not compare,
			// rather than comparing the run with itself and reporting sameness.
			if args.current != "" {
				var observed deployment.Snapshot
				if err := decodeJSONFile(args.current, &observed); err != nil {
					return resultInvalidArgument(out, "deployment-status", fmt.Sprintf("read -current: %v", err))
				}
				drift := deploystatus.CompareObserved(run.LastObserved, observed)
				report.Drift = &drift
				// The remediation read derives candidates from the same run
				// declaration the drift was measured against, so a candidate
				// always names an action the run already contains. It reads
				// nothing extra and executes nothing.
				remediation := deploystatus.SuggestRemediation(run, drift)
				report.Remediation = &remediation
			}
		} else if args.current != "" {
			return resultInvalidArgument(out, "deployment-status",
				"-current compares a fresh observation with what a run recorded, so it requires -run")
		} else if args.pluginLock != "" {
			return resultInvalidArgument(out, "deployment-status",
				"-plugin-lock resolves the current declaration's pins for a run, so it requires -run")
		}
		// A configuration gap is a finding about the declaration, not a process
		// failure: the command read what it was asked to read. The exit code says
		// so, and a caller that wants to fail a pipeline on an unconfigured
		// environment reads configuration.gaps.
		return emitResult(out, resultEnvelope("deployment-status", "", report), 0)
	}
	if !found {
		return emitResult(out, resultFailure("deployment-status", resultCodeUnknownEnvironment,
			fmt.Errorf("workspace declares no environment %s", environmentID)), 2)
	}
	return emitResult(out, resultFailure("deployment-status", "DEPLOYMENT_STATUS_FAILED",
		errors.New("the environment lookup reached no answer")), 1)
}

// loadDeploymentStatusWorld loads the declaration from a Workspace or a
// normalized World. Exactly one was checked by the caller, and loadWorld is the
// same loader every other command uses, so the declaration read here is the one
// the rest of the CLI would see.
func loadDeploymentStatusWorld(workspacePath, worldPath string) (ir.World, error) {
	return loadWorld(worldPath, workspacePath)
}
