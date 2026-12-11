// This file checks that the schemaVersion a command advertises is the one it
// really emits.
//
// `tei commands` publishes a schemaVersion per command, and
// plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md repeats it for a reader. The
// existing tests compare those two sources with each other
// (TestContractDocumentCoversEveryAdvertisedCommand) and compare `output` with
// `jsonContract` (TestAdvertisedOutputAgreesWithJSONContract). Neither runs the
// command: a catalog entry that named the wrong version would agree with the
// document and with itself while every real envelope carried a different
// string, and an external reader pinning the advertised version would break.
//
// Measured on main at 3b29272471: 31 enveloped commands, and all 31 emit the
// advertised schemaVersion on their failure path. So the repository is correct
// today and this check records the property rather than fixing a defect. The
// failure path is used because it makes every enveloped command emit its
// envelope without touching a database, a network, or the filesystem.
//
// The check builds the CLI once, asks `tei commands` for the catalog, then runs
// each enveloped command with `-json` and a nonexistent workspace and compares
// the envelope's schemaVersion with the advertised one. Commands that take no
// workspace get the argument-free invocation. `decide` and `decisions` name
// JSON with `-format json` rather than `-json`, so they are probed with that
// flag.
//
// What it does not do: it does not judge the envelope's other fields, and it
// does not prove the success path carries the same version (the failure path
// builds the envelope through the same helper, which is why one path is enough
// to pin the string).
package main

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// advertisedCatalog is the part of `tei commands` this check reads. The catalog
// is not wrapped in the usual envelope: `tei commands` prints
// {schemaVersion, scope, commands} at the top level, which the fields mirror.
type advertisedCatalog struct {
	Commands []struct {
		Name          string   `json:"name"`
		SchemaVersion string   `json:"schemaVersion"`
		JSONContract  string   `json:"jsonContract"`
		Required      []string `json:"required"`
	} `json:"commands"`
}

// probeEmittedSchemaVersion runs one command word list and returns the
// schemaVersion of the envelope it prints. The second result is false when the
// command printed no envelope, which the caller reports as a failure rather than
// a skip: a command that answers "nothing" has not been checked.
//
// formatJSON selects the commands that name JSON with -format json instead of a
// -json flag (`decide` and `decisions`); asking them for -json would be an
// unknown flag and would answer in text.
func probeEmittedSchemaVersion(t *testing.T, binary string, words []string, takesWorkspace, formatJSON bool) (string, bool) {
	t.Helper()
	args := append([]string(nil), words...)
	if takesWorkspace {
		args = append(args, "-workspace", filepath.Join(t.TempDir(), "absent-workspace"))
	}
	if formatJSON {
		args = append(args, "-format", "json")
	} else {
		args = append(args, "-json")
	}
	run := exec.Command(binary, args...)
	out, _ := run.CombinedOutput()
	text := string(out)
	start := strings.Index(text, "{")
	if start < 0 {
		return "", false
	}
	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
	}
	if err := json.Unmarshal([]byte(text[start:]), &envelope); err != nil {
		return "", false
	}
	if envelope.SchemaVersion == "" {
		return "", false
	}
	return envelope.SchemaVersion, true
}

// TestEveryAdvertisedSchemaVersionIsTheEmittedOne reports a command whose
// advertisement and real envelope disagree, and one that printed no envelope.
func TestEveryAdvertisedSchemaVersionIsTheEmittedOne(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := buildProbeCLI(t)
	run := exec.Command(binary, "commands")
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("tei commands failed: %v\n%s", err, out)
	}
	start := strings.Index(string(out), "{")
	if start < 0 {
		t.Fatalf("tei commands printed no JSON: %s", out)
	}
	var catalog advertisedCatalog
	if err := json.Unmarshal(out[start:], &catalog); err != nil {
		t.Fatalf("tei commands JSON: %v", err)
	}
	if len(catalog.Commands) == 0 {
		t.Fatal("tei commands advertised no commands, so this check has no subject")
	}

	checked := 0
	var failures []string
	for _, cmd := range catalog.Commands {
		if cmd.JSONContract != "enveloped" {
			continue
		}
		takesWorkspace := false
		for _, required := range cmd.Required {
			if strings.Contains(required, "workspace") {
				takesWorkspace = true
			}
		}
		// The model subcommands dispatch on os.Args[2:], so the probe passes the
		// subcommand name as a second argument.
		words := []string{cmd.Name}
		if strings.HasPrefix(cmd.Name, "model ") {
			// The model subcommands dispatch on os.Args[2:], so the probe passes
			// the subcommand name as a second word.
			words = []string{"model", strings.TrimPrefix(cmd.Name, "model ")}
		}
		{
			formatJSON := cmd.Name == "decide" || cmd.Name == "decisions"
			got, ok := probeEmittedSchemaVersion(t, binary, words, takesWorkspace, formatJSON)
			if !ok {
				failures = append(failures, cmd.Name+": printed no envelope")
				continue
			}
			checked++
			if got != cmd.SchemaVersion {
				failures = append(failures, cmd.Name+": advertises "+
					cmd.SchemaVersion+" but emits "+got)
			}
		}
	}
	if len(failures) > 0 {
		t.Fatalf("%d command(s) advertise a schemaVersion they do not emit:\n%s",
			len(failures), strings.Join(failures, "\n"))
	}
	if checked < 20 {
		t.Fatalf("only %d enveloped command(s) were checked; the catalog form "+
			"changed, so this check no longer covers it", checked)
	}
}
