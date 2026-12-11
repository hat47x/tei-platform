package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/environment"
	"tei/internal/plugin"
	"tei/internal/workspace"
)

// This test runs the Publisher署名・導入経路 alongside a real, disposable
// PostgreSQL read, through one product CLI binary and one workspace.
//
// The point is the real-environment round trip: the plugin path (verify,
// trust-directory binding, revocation refusal, install plan) and the real DB
// read (rows through a declared Query) hold in the same workspace at the same
// revision, and the plugin path does not disturb the DB read.
//
// A missing DSN skips the test. A skip is not a pass: the workflow that runs
// this file rejects a skip that names the DSN.
func TestPluginSignaturePathHoldsAlongsideARealPostgresRead(t *testing.T) {
	const databaseName = "tei_plugin_signature_e2e"
	dsn := os.Getenv("TEI_PLUGIN_SIGN_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_PLUGIN_SIGN_PG_DSN is unset; the plugin signature real PostgreSQL round trip was not run")
	}
	if os.Getenv("TEI_PLUGIN_SIGN_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspacePath := filepath.Join("..", "..", "reference", "workspace")
	fixtures := filepath.Join("..", "..", "testdata", "destination-order-change")
	binary := buildCLIForLifecycle(t)

	// The real-DB half uses the same shipped setup the browse real-PostgreSQL
	// test performs: DDL from the declarations, the Seed fixtures.
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspacePath,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspacePath); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// The rows are fixed by the Seed: three seeded orders.
	readRows := func(t *testing.T) []string {
		t.Helper()
		got := runViewWithPGEnv(t, binary, dsn, workspacePath,
			"-application", "order_entry",
			"-pattern", "order_entry.recent_orders",
			"-environment", "development",
			"-input", "from=2026-01-01T00:00:00Z",
			"-format", "json",
		)
		if got.code != 0 {
			t.Fatalf("the real DB read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		var envelope struct {
			OK     bool `json:"ok"`
			Result struct {
				Rows []json.RawMessage `json:"rows"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil {
			t.Fatalf("read envelope: %v: %s", err, got.stdout)
		}
		if !envelope.OK {
			t.Fatalf("the real DB read reported not-ok: %s", got.stdout)
		}
		keys := make([]string, 0, len(envelope.Result.Rows))
		for _, row := range envelope.Result.Rows {
			var fields struct {
				Key string `json:"key"`
			}
			if err := json.Unmarshal(row, &fields); err != nil {
				t.Fatalf("row decode: %v: %s", err, row)
			}
			keys = append(keys, fields.Key)
		}
		return keys
	}

	// The real DB read before the plugin observations: three seeded orders.
	wantKeys := []string{"1001", "1002", "1003"}
	before := readRows(t)
	if !reflect.DeepEqual(before, wantKeys) {
		t.Fatalf("the real DB read before the plugin path: got %v want %v", before, wantKeys)
	}

	// The plugin half: materialize one canonical SB-1 package with a fresh key
	// through the same functions the evidence helper uses. The package's
	// identity is not declared by the reference Workspace, so an install plan
	// can name it without repeating a declaration.
	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.evidence.realpg"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityObservationProvider,
			ID:      core.MustCanonicalID("observation.evidence.realpg"),
			Actions: []deployment.ActionKind{deployment.ActionApplicationStart},
		}},
	}
	materialize := plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: source.ID, Version: source.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(source),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/tei-evidence-realpg/1.0.0/plugin.tei",
			Digest:  "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		}},
		Builder: plugin.BuilderIdentity{
			ID:              core.MustCanonicalID("tei.builder.package.seed"),
			Version:         "1.0.0",
			ContractVersion: "tei.plugin-build/v1",
			ArtifactDigest:  "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		},
		Recipe: plugin.BuildRecipe{
			Kind:       "tei-plugin-package",
			Entrypoint: "plugins/tei-evidence-realpg/1.0.0/plugin.tei",
		},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
		Profile:    "reference",
	}
	raw, err := plugin.MaterializePluginPackage(source, materialize)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified {
		t.Fatalf("fixture package refused: %+v", verification.Findings)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.realpg", priv, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	evidence := plugin.VerifyPluginSignature(raw, sidecar)
	if evidence.Status != plugin.SignatureVerified {
		t.Fatalf("the signature must verify: %+v", evidence)
	}

	// The trust directory vouches for the signing key: the binding is answered
	// against the caller's own supply.
	directory := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries: []plugin.TrustDirectoryEntry{{
			Publisher: "publisher.realpg",
			PublicKey: hexKeyOfPub(pub),
			AddedAt:   "2026-12-10T12:00:00Z",
		}},
	}
	if dirRaw, err := plugin.EncodePluginTrustDirectory(directory); err != nil {
		t.Fatal(err)
	} else if dirEvidence, supply := plugin.ReadPluginTrustDirectory(dirRaw); !dirEvidence.Accepted || len(supply) != 1 {
		t.Fatalf("the trust directory must read: %+v", dirEvidence)
	}
	binding := plugin.ProjectPublisherKeyBinding(evidence, []plugin.TrustedPublisherKey{{
		Publisher: "publisher.realpg",
		PublicKey: hexKeyOfPub(pub),
	}})
	if binding.Status != plugin.KeyBindingBound {
		t.Fatalf("the directory supply must bind: %+v", binding)
	}

	// The revocation list carries a DIFFERENT key: the signing key stays
	// usable, so the unlisted-key observation is honest rather than built.
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	withdrawn := []plugin.RevocationEntry{{PublicKey: hexKeyOfPub(otherPub), Publisher: "publisher.realpg"}}
	if plugin.ApplyRevocation(&evidence, withdrawn) {
		t.Fatalf("an unlisted key must not be refused: %+v", evidence)
	}

	// The install plan against the REAL reference Workspace: the catalog is the
	// workspace's own plugins, the environment is the workspace's own
	// development environment with the incoming package added to its selection.
	loaded, loadErr := workspace.Load(workspacePath)
	if loadErr != nil {
		t.Fatalf("workspace load: %v", loadErr)
	}
	var dev environment.Environment
	found := false
	for _, declared := range loaded.World.Environments {
		if declared.ID == core.MustCanonicalID("development") {
			dev = declared
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("the reference Workspace declares no development environment")
	}
	augmented := plugin.Catalog{
		Plugins: append(append([]plugin.Definition(nil), loaded.World.Plugins...), source),
		Bundles: loaded.World.Bundles,
	}
	withIncoming := dev
	withIncoming.Plugins = append(append([]environment.ExtensionRequirement(nil), dev.Plugins...),
		environment.ExtensionRequirement{ID: source.ID, CompatibleMajor: 1})
	resolved, resolveErr := augmented.ResolveEnvironmentScoped(withIncoming)
	if resolveErr != nil {
		t.Fatalf("install resolution: %v", resolveErr)
	}
	joined := false
	for _, ident := range resolved.Plugins {
		if ident.ID == source.ID {
			joined = true
		}
	}
	if !joined {
		t.Fatalf("the incoming plugin must join the install resolution: %+v", resolved.Plugins)
	}

	// The decision entry, in the same workspace: an install plan made under the
	// verified signature and the directory-vouched key records the trust facts,
	// and the same plan made under a withdrawal of that key is refused. The
	// package and the material are written to disk so the CLI reads what the
	// test signed.
	materialDir := t.TempDir()
	packagePath := filepath.Join(materialDir, "realpg.sb1")
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sidecarPath := filepath.Join(materialDir, "realpg.sig.json")
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	directoryPath := filepath.Join(materialDir, "trust-directory.json")
	directoryBytes, err := plugin.EncodePluginTrustDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(directoryPath, directoryBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	revocationPath := filepath.Join(materialDir, "revocations.json")
	revocationList := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
		Entries:       []plugin.RevocationEntry{{PublicKey: hexKeyOfPub(pub), Publisher: "publisher.realpg"}},
	}
	revocationBytes, err := plugin.EncodePluginRevocationList(revocationList)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(revocationPath, revocationBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	type planResult struct {
		Action  string `json:"action"`
		Reasons []struct {
			Code string `json:"code"`
		} `json:"reasons"`
		Additional []string `json:"additional"`
		Snapshot   struct {
			Incoming *struct {
				ArtifactDigest string `json:"artifactDigest"`
				Trust          struct {
					Signature            string `json:"signature"`
					Publisher            string `json:"publisher"`
					PublicKeyFingerprint string `json:"publicKeyFingerprint"`
					KeyBinding           string `json:"keyBinding"`
					RevocationAsked      bool   `json:"revocationAsked"`
				} `json:"trust"`
			} `json:"incoming"`
		} `json:"snapshot"`
	}
	runPlan := func(t *testing.T, args ...string) planResult {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary, append([]string{"plugin-plan", "-workspace", workspacePath}, args...)...)
		if got.code != 0 {
			// A refused signature is a completed observation with a reason, not
			// a process failure.
			if got.code != 2 {
				t.Fatalf("install plan: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
		}
		var envelope struct {
			OK     bool       `json:"ok"`
			Result planResult `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil {
			t.Fatalf("plan envelope: %v: %s", err, got.stdout)
		}
		return envelope.Result
	}

	// The verified, bound plan records what it was made from and that the
	// signature question was answered.
	signed := runPlan(t, "-environment", "development", "-action", "install",
		"-package", packagePath, "-signature", sidecarPath, "-trusted-keys", directoryPath)
	if signed.Snapshot.Incoming == nil {
		t.Fatalf("the snapshot must record the incoming package: %+v", signed)
	}
	if signed.Snapshot.Incoming.Trust.Signature != "verified" {
		t.Fatalf("the verified signature must be recorded: %+v", signed.Snapshot.Incoming.Trust)
	}
	if signed.Snapshot.Incoming.Trust.KeyBinding != "bound" {
		t.Fatalf("the bound key must be recorded: %+v", signed.Snapshot.Incoming.Trust)
	}
	if signed.Snapshot.Incoming.ArtifactDigest == "" {
		t.Fatal("the byte digest must be recorded")
	}

	// The same plan under a withdrawal of the signing key is refused, and the
	// package contributes nothing to the join.
	refused := runPlan(t, "-environment", "development", "-action", "install",
		"-package", packagePath, "-signature", sidecarPath, "-revocations", revocationPath)
	refusedCode := false
	for _, reason := range refused.Reasons {
		if reason.Code == "incoming-signature-refused" {
			refusedCode = true
		}
	}
	if !refusedCode {
		t.Fatalf("a withdrawn key must stop the plan: %+v", refused.Reasons)
	}
	if len(refused.Additional) != 0 {
		t.Fatalf("a refused signature must not contribute to the join: %+v", refused.Additional)
	}

	// The real DB read AFTER the plugin observations: the same three orders.
	// The plugin path is read-only and did not disturb the DB read.
	after := readRows(t)
	if !reflect.DeepEqual(after, wantKeys) {
		t.Fatalf("the real DB read after the plugin path: got %v want %v", after, wantKeys)
	}
}

// runViewWithPGEnv runs `tei view -workspace <workspace> …` with the real
// PostgreSQL DSN in the child process's environment. The browse read relies on
// the inherited environment; this test owns its DSN, so it sets it explicitly.
func runViewWithPGEnv(t *testing.T, binary, dsn, workspacePath string, rest ...string) cliProcessStreams {
	t.Helper()
	command := exec.Command(binary, append([]string{"view", "-workspace", workspacePath}, rest...)...)
	command.Env = append(os.Environ(), "TEI_VIEW_PG_DSN="+dsn)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	return cliProcessStreams{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func hexKeyOfPub(key ed25519.PublicKey) string {
	return hex.EncodeToString(key)
}
