package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"tei/internal/settingsenv"
	"tei/internal/settingstatus"
	"tei/internal/workspace"
)

// settingsStatusArgs is the grammar of settings-status. The declaration is the
// Workspace; the deployment side is a configuration observation the caller
// supplies by path. Neither is inferred from the process environment: a CLI
// process's own environment is not the deployed application's configuration.
type settingsStatusArgs struct {
	workspace      string
	values         string
	secretDelivery string
}

func settingsStatusFlagSet(args *settingsStatusArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("settings-status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory whose settings declaration is read")
	fs.StringVar(&args.values, "values", "", "JSON object of setting names to the deployment's stated values, collected by the caller")
	fs.StringVar(&args.secretDelivery, "secret-delivery", "", "channel the deployment used for secrets: handle|file|environment; empty means none was declared")
	return fs
}

// settingsStatusReport is the command's result.
type settingsStatusReport struct {
	Check       settingstatus.Report            `json:"check"`
	Remediation settingstatus.RemediationReport `json:"remediation"`
}

func runSettingsStatusCommand(argv []string, out io.Writer) (int, error) {
	var args settingsStatusArgs
	fs := settingsStatusFlagSet(&args)
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "settings-status")
			return 0, nil
		}
		return resultInvalidArgument(out, "settings-status", err.Error())
	}
	return settingsStatusJSON(out, args, fs.NArg())
}

func settingsStatusJSON(out io.Writer, args settingsStatusArgs, extraArgs int) (int, error) {
	if extraArgs != 0 {
		return resultInvalidArgument(out, "settings-status", "settings-status does not accept positional arguments")
	}
	if args.workspace == "" {
		return resultInvalidArgument(out, "settings-status", "settings-status requires -workspace")
	}
	if args.values == "" {
		return resultInvalidArgument(out, "settings-status",
			"settings-status requires -values: the deployment configuration to check is not inferred from the CLI process")
	}
	delivery := settingsenv.SecretDelivery(args.secretDelivery)
	if delivery != "" && !delivery.Valid() {
		return resultInvalidArgument(out, "settings-status",
			"-secret-delivery must be handle, file or environment (or omitted when the deployment declared none)")
	}
	values, err := readSettingsObservation(args.values)
	if err != nil {
		return resultInvalidArgument(out, "settings-status", fmt.Sprintf("read -values: %v", err))
	}
	r, err := workspace.Load(args.workspace)
	if err != nil {
		return resultLoadFailure(out, "settings-status", err)
	}
	observedNames := make([]string, 0, len(values))
	declaredNames := map[string]bool{}
	for _, sheet := range r.SettingsSheets {
		for _, setting := range sheet.Settings {
			declaredNames[setting.Name] = true
		}
	}
	for name := range values {
		observedNames = append(observedNames, name)
	}
	// The source answers presence only. The value texts are read from the file
	// to know which names are stated, and are not carried into the check, the
	// report or a diagnostic: a secret's text must not reach a returned status.
	source := settingsenv.SourceFunc(func(name string) (settingsenv.Value, bool) {
		if _, stated := values[name]; stated {
			return settingsenv.Value{Text: "", Stated: true}, true
		}
		return settingsenv.Value{}, false
	})
	check := settingstatus.Check(settingstatus.Input{
		Startup:        r.SettingsStartupInput(),
		Values:         source,
		SecretDelivery: delivery,
		ObservedNames:  observedNames,
		DeclaredNames:  declaredNames,
	})
	identity := r.Identity()
	report := settingsStatusReport{
		Check:       check,
		Remediation: settingstatus.Suggest(check.Findings),
	}
	return emitResult(out, resultEnvelopeWithWorkspace("settings-status", "", report, &identity), 0)
}

// readSettingsObservation reads a JSON object of names to texts. The values are
// returned as a map so a caller can tell which names are stated; the texts are
// not kept in the report.
func readSettingsObservation(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var values map[string]json.RawMessage
	if err := decoder.Decode(&values); err != nil {
		return nil, fmt.Errorf("the observation must be a JSON object of setting names to text values: %w", err)
	}
	if values == nil {
		return nil, errors.New("the observation must be a JSON object, not null")
	}
	// A second document in the same file is an ambiguous observation: a
	// decode into any JSON value succeeding means a second document was read.
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != nil {
		if !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("the observation's remainder is not readable: %w", err)
		}
	} else {
		return nil, errors.New("the observation must be one JSON object and no second document")
	}
	out := make(map[string]string, len(values))
	for name, value := range values {
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return nil, fmt.Errorf("setting %s must have a text value: %w", name, err)
		}
		out[name] = text
	}
	return out, nil
}
