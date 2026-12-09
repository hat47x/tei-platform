package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"tei/internal/artifact"
	"tei/internal/core"
	"tei/internal/deployment"
	deploymentdurable "tei/internal/deployment/durable"
	"tei/internal/deploystatus"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/plugin"
	"tei/internal/settingsenv"
	"tei/internal/settingstatus"
	"tei/internal/workspace"
)

// lifecycleStatusArgs is the grammar of lifecycle-status. Every input is
// optional: a domain runs only when its own inputs are all supplied, so one read
// can be used by a periodic job with whatever observations that job has.
type lifecycleStatusArgs struct {
	workspace string

	environment string
	run         string
	current     string

	application string
	published   string

	pluginLock string

	values         string
	secretDelivery string

	recorded string

	failOnStale bool
}

func lifecycleStatusFlagSet(args *lifecycleStatusArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("lifecycle-status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory all design/config declarations are read from")
	fs.StringVar(&args.environment, "environment", "", "environment canonical ID; enables the deployment and plugin-lock domains")
	fs.StringVar(&args.run, "run", "", "durable deployment run JSON; with -environment, reads the run's state and pins")
	fs.StringVar(&args.current, "current", "", "fresh deployment observation; requires -run and compares with what the run recorded")
	fs.StringVar(&args.application, "application", "", "application whose published artifacts are compared; with -published")
	fs.StringVar(&args.published, "published", "", "directory a previous `tei artifacts -out` published; with -application")
	fs.StringVar(&args.pluginLock, "plugin-lock", "", "resolved Plugin Lock JSON; with -environment compares the lock with the current declaration")
	fs.StringVar(&args.values, "values", "", "JSON object of setting names to the deployment's stated values")
	fs.StringVar(&args.secretDelivery, "secret-delivery", "", "channel the deployment used for secrets: handle|file|environment")
	fs.StringVar(&args.recorded, "recorded", "", "JSON snapshot a caller recorded from `tei source-index`")
	fs.BoolVar(&args.failOnStale, "fail-on-stale", false, "exit 3 when the aggregate status is not current (for periodic jobs)")
	return fs
}

// lifecycleDomain is one domain's answer inside the aggregate read. Status is a
// closed set: current, stale, unresolved, not-checked.
type lifecycleDomain struct {
	Domain string `json:"domain"`
	Status string `json:"status"`
	// Drifts counts the differences the domain reported (including pin
	// differences).
	Drifts int `json:"drifts"`
	// Candidates counts the candidate repairs the domain proposed.
	Candidates int `json:"candidates"`
	// NotDerived counts the differences for which no candidate was derived.
	NotDerived int `json:"notDerived"`
	// Detail carries the domain's own report, so a caller does not have to
	// re-run the domain to read what it found.
	Detail any `json:"detail,omitempty"`
	// Reason explains a not-checked domain.
	Reason string `json:"reason,omitempty"`
}

// lifecycleStatusReport is the aggregate answer. Status is current only when at
// least one domain ran and every domain that ran is current.
type lifecycleStatusReport struct {
	Status    string            `json:"status"`
	Domains   []lifecycleDomain `json:"domains"`
	Evaluated []string          `json:"evaluated"`
	// NotChecked names the domains this call did not run and why.
	NotChecked []string `json:"notChecked"`
	Note       string   `json:"note"`
	Unchecked  []string `json:"unchecked"`
}

// lifecycle status values.
const (
	lifecycleStatusCurrent    = "current"
	lifecycleStatusStale      = "stale"
	lifecycleStatusUnresolved = "unresolved"
	lifecycleStatusNotChecked = "not-checked"
)

// Domain names. The set is closed.
const (
	lifecycleDomainDeployment = "deployment"
	lifecycleDomainArtifact   = "artifact"
	lifecycleDomainPlugin     = "plugin"
	lifecycleDomainSettings   = "configuration-settings"
	lifecycleDomainSource     = "design-source"
)

func runLifecycleStatusCommand(argv []string, out io.Writer) (int, error) {
	var args lifecycleStatusArgs
	fs := lifecycleStatusFlagSet(&args)
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "lifecycle-status")
			return 0, nil
		}
		return resultInvalidArgument(out, "lifecycle-status", err.Error())
	}
	return lifecycleStatusJSON(out, args, fs.NArg())
}

func lifecycleStatusJSON(out io.Writer, args lifecycleStatusArgs, extraArgs int) (int, error) {
	if extraArgs != 0 {
		return resultInvalidArgument(out, "lifecycle-status", "lifecycle-status does not accept positional arguments")
	}
	if args.workspace == "" {
		return resultInvalidArgument(out, "lifecycle-status", "lifecycle-status requires -workspace")
	}
	if args.current != "" && args.run == "" {
		return resultInvalidArgument(out, "lifecycle-status",
			"-current compares a fresh observation with what a run recorded, so it requires -run")
	}
	if args.pluginLock != "" && args.environment == "" {
		return resultInvalidArgument(out, "lifecycle-status",
			"-plugin-lock compares the current declaration's pins, so it requires -environment")
	}
	delivery := settingsenv.SecretDelivery(args.secretDelivery)
	if delivery != "" && !delivery.Valid() {
		return resultInvalidArgument(out, "lifecycle-status",
			"-secret-delivery must be handle, file or environment (or omitted when the deployment declared none)")
	}
	loaded, err := workspace.Load(args.workspace)
	if err != nil {
		return resultLoadFailure(out, "lifecycle-status", err)
	}
	identity := loaded.Identity()
	world := loaded.World

	report := lifecycleStatusReport{
		Domains:    []lifecycleDomain{},
		Evaluated:  []string{},
		NotChecked: []string{},
		Note:       "this read runs the lifecycle reconciliations whose inputs were supplied and rolls up their statuses; it does not run them periodically, does not persist a result, and each domain's own note and unchecked list remain authoritative",
		Unchecked: []string{
			"whether the supplied observations describe the same moment: the domains are read one after another",
			"whether each supplied observation is current",
			"whether a consumer used any artifact, setting or source this read compared",
			"whether an environment is healthy: a current status is agreement between the inputs, not a health claim",
		},
	}

	// Deployment domain: the environment declaration, and optionally the run,
	// the fresh observation and the current pins.
	if args.environment == "" {
		report.addNotChecked(lifecycleDomainDeployment, "requires -environment")
	} else {
		deploymentDomain, deploymentErr := lifecycleDeploymentDomain(world, args)
		if deploymentErr != nil {
			return lifecycleInputFailure(out, deploymentErr)
		}
		report.addDomain(deploymentDomain)
	}

	// Artifact domain: a published set and the current derivation.
	if args.application == "" || args.published == "" {
		report.addNotChecked(lifecycleDomainArtifact, "requires both -application and -published")
	} else {
		set, artifactLoaded, _, err := artifact.RenderWorkspaceWithIndex(args.workspace, args.application)
		if err != nil {
			return resultLoadFailure(out, "lifecycle-status", err)
		}
		_ = artifactLoaded
		publishedManifest, publishedFindings, err := artifact.ReadPublishedManifest(args.published)
		if err != nil {
			return resultInvalidArgument(out, "lifecycle-status", fmt.Sprintf("read -published: %v", err))
		}
		comparison, err := artifact.ComparePublication(args.published, publishedManifest, publishedFindings, args.application, set)
		if err != nil {
			return resultInvalidArgument(out, "lifecycle-status", err.Error())
		}
		remediation := artifact.SuggestPublicationRemediation(comparison, set)
		domain := lifecycleDomain{
			Domain:     lifecycleDomainArtifact,
			Status:     comparison.Status,
			Drifts:     len(comparison.Drifts),
			Candidates: len(remediation.Candidates),
			NotDerived: len(remediation.NotDerived),
			Detail:     lifecycleArtifactDetail{Comparison: comparison, Remediation: remediation},
		}
		report.addDomain(domain)
	}

	// Plugin domain: a recorded lock and the current declaration's selection.
	if args.environment == "" || args.pluginLock == "" {
		report.addNotChecked(lifecycleDomainPlugin, "requires both -environment and -plugin-lock")
	} else {
		domain, err := lifecyclePluginDomain(world, args)
		if err != nil {
			return lifecycleInputFailure(out, err)
		}
		report.addDomain(domain)
	}

	// Settings domain: the declared environment settings and an observation.
	if args.values == "" {
		report.addNotChecked(lifecycleDomainSettings, "requires -values (the deployment configuration observation)")
	} else {
		domain, err := lifecycleSettingsDomain(loaded, args)
		if err != nil {
			return lifecycleInputFailure(out, err)
		}
		report.addDomain(domain)
	}

	// Design-source domain: a recorded Source Index and the current Sources.
	if args.recorded == "" {
		report.addNotChecked(lifecycleDomainSource, "requires -recorded (a snapshot from `tei source-index`)")
	} else {
		domain, err := lifecycleSourceDomain(args, loaded, identity)
		if err != nil {
			return lifecycleInputFailure(out, err)
		}
		report.addDomain(domain)
	}

	report.Status = lifecycleAggregateStatus(report.Domains)
	envelope := resultEnvelopeWithWorkspace("lifecycle-status", "", report, &identity)
	code := 0
	if args.failOnStale && report.Status != lifecycleStatusCurrent {
		code = 3
	}
	return emitResult(out, envelope, code)
}

// lifecycleInputFailure maps a domain's input problem to the envelope. The
// policy is the same as the domain commands: bad arguments and unusable inputs
// answer with the shared codes rather than a rolled-up status.
func lifecycleInputFailure(out io.Writer, err error) (int, error) {
	if plugin.IsInvalidLock(err) {
		return emitResult(out, resultFailure("lifecycle-status", resultCodeInvalidPluginLock, err), 2)
	}
	return resultInvalidArgument(out, "lifecycle-status", err.Error())
}

func (r *lifecycleStatusReport) addDomain(domain lifecycleDomain) {
	r.Domains = append(r.Domains, domain)
	r.Evaluated = append(r.Evaluated, domain.Domain)
}

func (r *lifecycleStatusReport) addNotChecked(domain, reason string) {
	r.NotChecked = append(r.NotChecked, fmt.Sprintf("%s: %s", domain, reason))
}

// lifecycleAggregateStatus rolls the domains up. No domain ran is not-checked,
// not current; any stale or unresolved domain makes the aggregate stale.
func lifecycleAggregateStatus(domains []lifecycleDomain) string {
	if len(domains) == 0 {
		return lifecycleStatusNotChecked
	}
	status := lifecycleStatusCurrent
	for _, domain := range domains {
		switch domain.Status {
		case lifecycleStatusStale, lifecycleStatusUnresolved:
			return lifecycleStatusStale
		case lifecycleStatusNotChecked:
			status = lifecycleStatusNotChecked
		}
	}
	return status
}

// lifecycleDeploymentDetail is the deployment domain's report.
type lifecycleDeploymentDetail struct {
	Configuration  deploystatus.EnvironmentConfiguration `json:"configuration"`
	Status         *deploystatus.Status                  `json:"status,omitempty"`
	Drift          *deploystatus.DriftReport             `json:"drift,omitempty"`
	Remediation    *deploystatus.RemediationReport       `json:"remediation,omitempty"`
	PinRemediation *deploystatus.PinRemediationReport    `json:"pinRemediation,omitempty"`
}

func lifecycleDeploymentDomain(world ir.World, args lifecycleStatusArgs) (lifecycleDomain, error) {
	environmentID, err := core.ParseCanonicalID(args.environment)
	if err != nil {
		return lifecycleDomain{}, fmt.Errorf("invalid -environment: %w", err)
	}
	env, ok := lifecycleEnvironment(world, environmentID)
	if !ok {
		return lifecycleDomain{}, fmt.Errorf("workspace declares no environment %s", environmentID)
	}
	detail := lifecycleDeploymentDetail{Configuration: deploystatus.Configured(env)}
	domain := lifecycleDomain{
		Domain: lifecycleDomainDeployment,
		Status: lifecycleStatusCurrent,
		Drifts: 0,
		Detail: nil,
	}
	if len(detail.Configuration.Gaps) > 0 {
		domain.Status = lifecycleStatusStale
	}
	if args.run != "" {
		var run deploymentdurable.Run
		if err := decodeJSONFile(args.run, &run); err != nil {
			return lifecycleDomain{}, fmt.Errorf("read -run: %w", err)
		}
		pinObservation := deploystatus.PinObservation{}
		if args.pluginLock != "" {
			lockFingerprint, policyFingerprint, pinErr := runtimeFingerprintsForEnvironment(world, args.pluginLock, env.ID)
			if pinErr != nil {
				return lifecycleDomain{}, pinErr
			}
			pinObservation = deploystatus.PinObservation{
				Checked: true, PluginLockFingerprint: lockFingerprint, RuntimePolicyFingerprint: policyFingerprint,
			}
		}
		status := deploystatus.ReadWithPins(env, run, pinObservation)
		detail.Status = &status
		domain.Drifts += len(status.Findings)
		if status.Pins != nil {
			domain.Drifts += len(status.Pins.Drifts)
			if args.pluginLock != "" {
				remediation := deploystatus.SuggestPinRemediation(*status.Pins, run)
				detail.PinRemediation = &remediation
				domain.Candidates += len(remediation.Candidates)
				domain.NotDerived += len(remediation.NotDerived)
			}
		}
		if len(status.Findings) > 0 || (status.Pins != nil && len(status.Pins.Drifts) > 0) || status.Step == deploystatus.StepFixConfiguration {
			domain.Status = lifecycleStatusStale
		}
		if args.current != "" {
			var observed deployment.Snapshot
			if err := decodeJSONFile(args.current, &observed); err != nil {
				return lifecycleDomain{}, fmt.Errorf("read -current: %w", err)
			}
			drift := deploystatus.CompareObserved(run.LastObserved, observed)
			detail.Drift = &drift
			remediation := deploystatus.SuggestRemediation(run, drift)
			detail.Remediation = &remediation
			domain.Drifts += len(drift.Drifts)
			domain.Candidates += len(remediation.Candidates)
			domain.NotDerived += len(remediation.NotDerived)
			if len(drift.Drifts) > 0 {
				domain.Status = lifecycleStatusStale
			}
		}
	}
	domain.Detail = detail
	return domain, nil
}

// lifecycleArtifactDetail is the artifact domain's report.
type lifecycleArtifactDetail struct {
	Comparison  artifact.PublicationComparison        `json:"comparison"`
	Remediation artifact.PublicationRemediationReport `json:"remediation"`
}

func lifecyclePluginDomain(world ir.World, args lifecycleStatusArgs) (lifecycleDomain, error) {
	environmentID, err := core.ParseCanonicalID(args.environment)
	if err != nil {
		return lifecycleDomain{}, fmt.Errorf("invalid -environment: %w", err)
	}
	env, ok := lifecycleEnvironment(world, environmentID)
	if !ok {
		return lifecycleDomain{}, fmt.Errorf("workspace declares no environment %s", environmentID)
	}
	lock, err := decodePluginLockFile(args.pluginLock)
	if err != nil {
		return lifecycleDomain{}, err
	}
	catalog := plugin.Catalog{Plugins: world.Plugins, Bundles: world.Bundles}
	comparison, err := plugin.CompareLockWithSelection(catalog, env, lock)
	if err != nil {
		return lifecycleDomain{}, err
	}
	remediation := plugin.SuggestLockRemediation(comparison)
	status := lifecycleStatusCurrent
	switch comparison.Status {
	case plugin.LockStatusStale:
		status = lifecycleStatusStale
	case plugin.LockStatusUnresolved:
		status = lifecycleStatusUnresolved
	}
	return lifecycleDomain{
		Domain:     lifecycleDomainPlugin,
		Status:     status,
		Drifts:     len(comparison.Drifts),
		Candidates: len(remediation.Candidates),
		NotDerived: len(remediation.NotDerived),
		Detail:     lifecyclePluginDetail{Comparison: comparison, Remediation: remediation},
	}, nil
}

type lifecyclePluginDetail struct {
	Comparison  plugin.LockDriftReport       `json:"comparison"`
	Remediation plugin.LockRemediationReport `json:"remediation"`
}

func lifecycleSettingsDomain(loaded workspace.Result, args lifecycleStatusArgs) (lifecycleDomain, error) {
	values, err := readSettingsObservation(args.values)
	if err != nil {
		return lifecycleDomain{}, fmt.Errorf("read -values: %w", err)
	}
	observedNames := make([]string, 0, len(values))
	declaredNames := map[string]bool{}
	for _, sheet := range loaded.SettingsSheets {
		for _, setting := range sheet.Settings {
			declaredNames[setting.Name] = true
		}
	}
	for name := range values {
		observedNames = append(observedNames, name)
	}
	source := settingsenv.SourceFunc(func(name string) (settingsenv.Value, bool) {
		if _, stated := values[name]; stated {
			return settingsenv.Value{Text: "", Stated: true}, true
		}
		return settingsenv.Value{}, false
	})
	check := settingstatus.Check(settingstatus.Input{
		Startup:        loaded.SettingsStartupInput(),
		Values:         source,
		SecretDelivery: settingsenv.SecretDelivery(args.secretDelivery),
		ObservedNames:  observedNames,
		DeclaredNames:  declaredNames,
	})
	remediation := settingstatus.Suggest(check.Findings)
	status := lifecycleStatusCurrent
	switch check.Status {
	case settingstatus.StatusRefused:
		status = lifecycleStatusStale
	case settingstatus.StatusNothingToCheck, settingstatus.StatusUnchecked:
		status = lifecycleStatusNotChecked
	}
	return lifecycleDomain{
		Domain:     lifecycleDomainSettings,
		Status:     status,
		Drifts:     len(check.Findings),
		Candidates: len(remediation.Candidates),
		NotDerived: len(remediation.NotDerived),
		Detail:     lifecycleSettingsDetail{Check: check, Remediation: remediation},
	}, nil
}

type lifecycleSettingsDetail struct {
	Check       settingstatus.Report            `json:"check"`
	Remediation settingstatus.RemediationReport `json:"remediation"`
}

func lifecycleSourceDomain(args lifecycleStatusArgs, loaded workspace.Result, identity workspace.WorkspaceIdentity) (lifecycleDomain, error) {
	recorded, err := readRecordedSourceIndex(args.recorded)
	if err != nil {
		return lifecycleDomain{}, fmt.Errorf("read -recorded: %w", err)
	}
	current, err := workspace.BuildSourceIndex(args.workspace, loaded)
	if err != nil {
		return lifecycleDomain{}, err
	}
	report := compareSourceIndexes(recorded, current, identity)
	remediation := suggestSourceStatusRemediation(report.Drifts)
	status := lifecycleStatusCurrent
	if report.Status == "stale" {
		status = lifecycleStatusStale
	}
	return lifecycleDomain{
		Domain:     lifecycleDomainSource,
		Status:     status,
		Drifts:     len(report.Drifts),
		Candidates: len(remediation.Candidates),
		NotDerived: len(remediation.NotDerived),
		Detail:     lifecycleSourceDetail{Comparison: report, Remediation: remediation},
	}, nil
}

type lifecycleSourceDetail struct {
	Comparison  sourceStatusReport      `json:"comparison"`
	Remediation sourceStatusRemediation `json:"remediation"`
}

// lifecycleEnvironment mirrors findEnvironment for this read.
func lifecycleEnvironment(world ir.World, id core.CanonicalID) (environment.Environment, bool) {
	for _, env := range world.Environments {
		if env.ID == id {
			return env, true
		}
	}
	return environment.Environment{}, false
}
