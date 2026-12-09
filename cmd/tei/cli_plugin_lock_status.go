package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"tei/internal/core"
	"tei/internal/plugin"
)

// pluginLockStatusArgs is the grammar of plugin-lock-status. The environment
// and the lock are both named, never inferred: a lock that was not pointed at
// was not observed, and an environment cannot be guessed from the lock.
type pluginLockStatusArgs struct {
	workspace   string
	world       string
	environment string
	pluginLock  string
}

// pluginLockStatusFlagSet builds the grammar once, so the parser and the help
// listing read the same set.
func pluginLockStatusFlagSet(args *pluginLockStatusArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("plugin-lock-status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory whose declaration is read")
	fs.StringVar(&args.world, "world", "", "normalized M0 IR JSON whose declaration is read")
	fs.StringVar(&args.environment, "environment", "", "environment canonical ID whose lock entry is compared")
	fs.StringVar(&args.pluginLock, "plugin-lock", "", "Plugin Lock JSON that was issued earlier and is compared")
	return fs
}

// pluginLockStatusReport is the command's result. The comparison states the
// differences; the remediation states what the read could and could not propose.
type pluginLockStatusReport struct {
	Comparison  plugin.LockDriftReport       `json:"comparison"`
	Remediation plugin.LockRemediationReport `json:"remediation"`
}

// runPluginLockStatusCommand compares a recorded Plugin Lock with the selection
// the current declaration resolves to.
func runPluginLockStatusCommand(argv []string, out io.Writer) (int, error) {
	var args pluginLockStatusArgs
	fs := pluginLockStatusFlagSet(&args)
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "plugin-lock-status")
			return 0, nil
		}
		return resultInvalidArgument(out, "plugin-lock-status", err.Error())
	}
	return pluginLockStatusJSON(out, args, fs.NArg())
}

// pluginLockStatusJSON is the command body, separate from argument parsing so a
// test can exercise it without building a process.
func pluginLockStatusJSON(out io.Writer, args pluginLockStatusArgs, extraArgs int) (int, error) {
	if extraArgs != 0 {
		return resultInvalidArgument(out, "plugin-lock-status",
			"plugin-lock-status does not accept positional arguments")
	}
	if (args.workspace == "") == (args.world == "") {
		return resultInvalidArgument(out, "plugin-lock-status",
			"plugin-lock-status requires exactly one of -workspace or -world")
	}
	if args.environment == "" {
		return resultInvalidArgument(out, "plugin-lock-status",
			"plugin-lock-status requires -environment: the lock entry to compare is not inferred")
	}
	if args.pluginLock == "" {
		return resultInvalidArgument(out, "plugin-lock-status",
			"plugin-lock-status requires -plugin-lock: a lock that was not named was not observed")
	}
	world, identity, err := loadWorldWithIdentity(args.world, args.workspace)
	if err != nil {
		return resultLoadFailure(out, "plugin-lock-status", err)
	}
	environmentID, idErr := core.ParseCanonicalID(args.environment)
	if idErr != nil {
		return resultInvalidArgument(out, "plugin-lock-status", "invalid -environment: "+idErr.Error())
	}
	env, ok := findEnvironment(world, environmentID)
	if !ok {
		return emitResult(out, resultFailure("plugin-lock-status", resultCodeUnknownEnvironment,
			fmt.Errorf("workspace declares no environment %s", environmentID)), 2)
	}
	lock, decodeErr := decodePluginLockFile(args.pluginLock)
	if decodeErr != nil {
		return emitResult(out, resultFailure("plugin-lock-status", resultCodeInvalidPluginLock, decodeErr), 2)
	}
	catalog := plugin.Catalog{Plugins: world.Plugins, Bundles: world.Bundles}
	comparison, compareErr := plugin.CompareLockWithSelection(catalog, env, lock)
	if compareErr != nil {
		if plugin.IsInvalidLock(compareErr) {
			return emitResult(out, resultFailure("plugin-lock-status", resultCodeInvalidPluginLock, compareErr), 2)
		}
		return emitResult(out, resultFailure("plugin-lock-status", resultCodePluginResolveFailed, compareErr), 2)
	}
	report := pluginLockStatusReport{
		Comparison:  comparison,
		Remediation: plugin.SuggestLockRemediation(comparison),
	}
	return emitResult(out, resultEnvelopeWithWorkspace("plugin-lock-status", "", report, identity), 0)
}
