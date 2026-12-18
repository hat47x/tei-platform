package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The plugin surface is advertised by `tei commands`; a reader who trusts that
// list expects every entry to run. This walks the advertised plugin commands
// against the shipped reference workspace and requires each to answer with a
// successful envelope.
//
// It is a whole-surface check, not a per-command expectation: the individual
// tests already pin what each command means. What this adds is that no command
// is advertised while being unrunnable, and that the shipped workspace is a
// fixture every plugin command accepts.
//
// Measured on 2026-12-08 by hand against reference/workspace: all fifteen plugin
// commands answered ok. Four of them need more than a workspace (-package,
// -environment, -current/-target, -plugin-lock), so this builds the two inputs
// they share.
func TestEveryAdvertisedPluginCommandRuns(t *testing.T) {
	binary := sharedCLIBinary(t)

	workspace := filepath.Join("..", "..", "reference", "workspace")
	example := filepath.Join("..", "..", "examples", "first-plugin")
	tmp := t.TempDir()

	run := func(argv ...string) (int, []byte) {
		t.Helper()
		cmd := exec.Command(binary, argv...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("run %v: %v", argv, err)
			}
			code = exit.ExitCode()
		}
		return code, stdout.Bytes()
	}

	// A real SB-1 package, built from the shipped example.
	pkg := filepath.Join(tmp, "package.json")
	code, out := run("plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", pkg)
	if code != 0 {
		t.Fatalf("materialize the package: exit=%d\n%s", code, out)
	}

	// A real lock, because plugin-runtime-plan requires one.
	lock := filepath.Join(tmp, "lock.json")
	code, out = run("plugin-lock", "-workspace", workspace, "-environment", "development")
	if code != 0 {
		t.Fatalf("build the lock: exit=%d\n%s", code, out)
	}
	if err := os.WriteFile(lock, out, 0o600); err != nil {
		t.Fatal(err)
	}

	// A recorded plan, because plugin-plan-recheck reads the plan the planner
	// produced.
	recordedPlan := filepath.Join(tmp, "recorded-plan.json")
	code, out = run("plugin-plan", "-workspace", workspace, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.postgres")
	if code != 0 {
		t.Fatalf("record a plan: exit=%d\n%s", code, out)
	}
	if err := os.WriteFile(recordedPlan, out, 0o600); err != nil {
		t.Fatal(err)
	}

	// A signing key and a package, because plugin-package-sign needs both to
	// produce the sidecar a consumer would check.
	signKey := filepath.Join(tmp, "signing-key.txt")
	_, signPrivate, signErr := ed25519.GenerateKey(rand.Reader)
	if signErr != nil {
		t.Fatal(signErr)
	}
	if err := os.WriteFile(signKey, []byte(hex.EncodeToString(signPrivate.Seed())), 0o600); err != nil {
		t.Fatal(err)
	}
	signOut := filepath.Join(tmp, "package.sig.json")
	trustKey := hex.EncodeToString(signPrivate.Public().(ed25519.PublicKey))

	cases := map[string][]string{
		"plugin-lock":                  {"-workspace", workspace, "-environment", "development"},
		"plugin-lock-status":           {"-workspace", workspace, "-environment", "development", "-plugin-lock", lock},
		"plugin-resolve":               {"-workspace", workspace, "-environment", "development"},
		"plugin-runtime-plan":          {"-workspace", workspace, "-environment", "development", "-plugin-lock", lock},
		"plugin-inventory":             {"-workspace", workspace, "-environment", "development"},
		"plugin-plan":                  {"-workspace", workspace, "-environment", "development", "-action", "disable", "-plugin", "tei.database.postgres"},
		"plugin-package-sign":          {"-package", pkg, "-publisher", "publisher.sign-probe", "-key", signKey, "-out", signOut},
		"plugin-trust-directory":       {"-entry", "publisher.run-probe=" + trustKey, "-out", filepath.Join(tmp, "trust-directory.json")},
		"plugin-revocation-list":       {"-revoked-key", trustKey, "-out", filepath.Join(tmp, "revocations.json")},
		"plugin-package-verify":        {"-package", pkg},
		"plugin-catalog-search":        {"-workspace", workspace},
		"plugin-dependency-closure":    {"-package", pkg, "-workspace", workspace},
		"plugin-package-adoption":      {"-package", pkg, "-workspace", workspace, "-environment", "development"},
		"plugin-package-conformance":   {"-package", pkg, "-workspace", workspace, "-environment", "development"},
		"plugin-package-switch":        {"-current", pkg, "-target", pkg, "-workspace", workspace, "-environment", "development"},
		"plugin-version-compatibility": {"-package", pkg},
		"plugin-dependency-coupling":   {"-package", pkg, "-workspace", workspace},
		"plugin-candidate-set":         {"-package", pkg, "-workspace", workspace},
		"plugin-plan-recheck":          {"-workspace", workspace, "-plan", recordedPlan},
		"plugin-package-materialize": {"-build-intent", filepath.Join(example, "build-intent.json"),
			"-build-catalog", filepath.Join(example, "build-catalog.json"),
			"-out", filepath.Join(tmp, "dry.json"), "-write=false"},
	}

	// Every advertised plugin command must be in this table, so adding a command
	// without giving it a runnable case fails here rather than passing silently.
	code, out = run("commands")
	if code != 0 {
		t.Fatalf("commands: exit=%d", code)
	}
	var catalogue struct {
		Commands []struct {
			Name          string   `json:"name"`
			Optional      []string `json:"optional"`
			OptionalFlags []string `json:"optionalFlags"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(out, &catalogue); err != nil {
		t.Fatalf("decode commands: %v", err)
	}
	var advertised []string
	for _, c := range catalogue.Commands {
		if strings.HasPrefix(c.Name, "plugin-") {
			advertised = append(advertised, c.Name)
		}
	}
	if len(advertised) == 0 {
		t.Fatal("no plugin commands were advertised; the check would be vacuous")
	}
	for _, name := range advertised {
		if _, ok := cases[name]; !ok {
			t.Errorf("the advertised plugin command %q has no case in this test, so its runnability is unchecked", name)
		}
	}

	for name, args := range cases {
		code, out := run(append([]string{name}, args...)...)
		if code != 0 {
			t.Errorf("%s exited %d; a reader who trusts `tei commands` would find it unrunnable:\n%s",
				name, code, out)
			continue
		}
		var envelope struct {
			OK bool `json:"ok"`
		}
		if err := json.Unmarshal(out, &envelope); err != nil {
			t.Errorf("%s did not return an envelope: %v\n%s", name, err, out)
			continue
		}
		if !envelope.OK {
			t.Errorf("%s answered with ok=false:\n%s", name, out)
		}
	}

	// Three commands also accept a declared plugin instead of package bytes. `tei
	// commands` advertises that flag, so a reader who trusts the advertisement can
	// pass it; this runs that mode too, so the discovery record cannot advertise a
	// mode that is unrunnable (P0-3, #951).
	declaredCases := map[string][]string{
		"plugin-dependency-closure":  {"-workspace", workspace, "-plugin", "tei.migration.atlas"},
		"plugin-dependency-coupling": {"-workspace", workspace, "-plugin", "tei.migration.atlas"},
		"plugin-candidate-set":       {"-workspace", workspace, "-plugin", "tei.migration.atlas"},
	}
	for name, args := range declaredCases {
		code, out := run(append([]string{name}, args...)...)
		if code != 0 {
			t.Errorf("%s with -plugin exited %d; the advertised declared mode is not runnable:\n%s",
				name, code, out)
			continue
		}
		var envelope struct {
			OK     bool `json:"ok"`
			Result struct {
				Source string `json:"source"`
			} `json:"result"`
		}
		if err := json.Unmarshal(out, &envelope); err != nil {
			t.Errorf("%s with -plugin did not return an envelope: %v\n%s", name, err, out)
			continue
		}
		if !envelope.OK || envelope.Result.Source != "declared-plugin" {
			t.Errorf("%s with -plugin must answer ok and name its source: source=%q\n%s",
				name, envelope.Result.Source, out)
		}
	}

	// The version flag must be advertised for the same three commands, and the
	// declared mode must be runnable with it: a reader who trusts the
	// advertisement can pass -version and select a declaration.
	declaredVersionCases := map[string][]string{
		"plugin-dependency-closure":  {"-workspace", workspace, "-plugin", "tei.migration.atlas", "-version", "1.0.0"},
		"plugin-dependency-coupling": {"-workspace", workspace, "-plugin", "tei.migration.atlas", "-version", "1.0.0"},
		"plugin-candidate-set":       {"-workspace", workspace, "-plugin", "tei.migration.atlas", "-version", "1.0.0"},
	}
	for name, args := range declaredVersionCases {
		code, out := run(append([]string{name}, args...)...)
		if code != 0 {
			t.Errorf("%s with -version exited %d; the advertised flag is not runnable:\n%s", name, code, out)
			continue
		}
		var envelope struct {
			OK     bool `json:"ok"`
			Result struct {
				Source         string `json:"source"`
				DeclaredPlugin *struct {
					Version string `json:"version"`
				} `json:"declaredPlugin"`
			} `json:"result"`
		}
		if err := json.Unmarshal(out, &envelope); err != nil {
			t.Errorf("%s with -version did not return an envelope: %v", name, err)
			continue
		}
		if !envelope.OK || envelope.Result.Source != "declared-plugin" ||
			envelope.Result.DeclaredPlugin == nil || envelope.Result.DeclaredPlugin.Version != "1.0.0" {
			t.Errorf("%s with -version must select that declared version: %+v", name, envelope.Result)
		}
		advertisedOptional := false
		for _, advertisedName := range catalogue.Commands {
			if advertisedName.Name == name {
				for _, flagName := range advertisedName.OptionalFlags {
					if flagName == "version" {
						advertisedOptional = true
					}
				}
			}
		}
		if !advertisedOptional {
			t.Errorf("%s advertises no optional flag %q in tei commands, so a reader cannot discover the version selection", name, "version")
		}

		// The typed optionalFlags and the human prose come from different places:
		// optionalFlags follows the accepted-flag allowlist, while the prose string
		// is the command declaration's own text. A caller reading the advertisement
		// text must also be told about -version, so both must name it.
		proseMentionsVersion := false
		for _, listed := range catalogue.Commands {
			if listed.Name != name {
				continue
			}
			for _, line := range listed.Optional {
				if strings.Contains(line, "-version") {
					proseMentionsVersion = true
				}
			}
		}
		if !proseMentionsVersion {
			t.Errorf("%s discovery prose does not mention -version, so a reader of the advertisement text misses the selection", name)
		}
	}

	// The three commands share one -plugin flag, so its help text is the only
	// place a reader learns what the flag means for each command. It must name
	// every command that accepts it, or a reader is told about a subset.
	helpCode, helpOut := run("plugin-dependency-closure", "-h")
	if helpCode != 0 {
		t.Fatalf("plugin-dependency-closure -h exited %d; the help text is the only place the shared flag is explained", helpCode)
	}
	for name := range declaredCases {
		if !strings.Contains(string(helpOut), name) {
			t.Errorf("the shared -plugin help text does not name %q, so a reader is told about only a subset:\n%s",
				name, helpOut)
		}
	}
}
