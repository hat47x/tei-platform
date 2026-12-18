package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

// TestPluginSignaturePathHoldsAlongsideARealPostgresRead checks signed-package
// verification/adoption beside a PostgreSQL read in one CLI and Workspace.
// This historical probe does not assert real PostgreSQL rows on the read path.
func TestPluginSignaturePathHoldsAlongsideARealPostgresRead(t *testing.T) {
	const databaseName = "tei_plugin_signature_e2e"
	dsn := os.Getenv("TEI_PLUGIN_SIGN_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_PLUGIN_SIGN_PG_DSN is unset; the real PostgreSQL path did not run")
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
		t.Fatalf("isolated DB check failed: name=%q err=%v", actualName, err)
	}

	workspacePath := filepath.Join("..", "..", "reference", "workspace")
	fixtures := filepath.Join("..", "..", "testdata", "destination-order-change")
	binary := buildCLIForLifecycle(t)
	ddl := runCLIProcessWithStreams(t, binary, "desired-schema", "-workspace", workspacePath, "-database", "sales_core", "-provider", "postgres", "-format", "sql")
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
				t.Errorf("cannot clean %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(string(ddl.stdout)); err != nil {
		t.Fatalf("apply generated DDL: %v", err)
	}
	seed := runCLIProcessWithStreams(t, binary, "seed", "-workspace", workspacePath, "-data", filepath.Join(fixtures, "seed.tsv"), "-format", "sql")
	if seed.code != 0 {
		t.Fatalf("seed failed: code=%d stdout=%s stderr=%s", seed.code, seed.stdout, seed.stderr)
	}
	if _, err := db.Exec(string(seed.stdout)); err != nil {
		t.Fatalf("apply seed: %v", err)
	}
	readRows := func() []string {
		t.Helper()
		rows, err := db.Query("select order_id from public.orders order by order_id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var keys []string
		for rows.Next() {
			var value string
			if err := rows.Scan(&value); err != nil {
				t.Fatal(err)
			}
			keys = append(keys, value)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return keys
	}
	wantKeys := []string{"1001", "1002", "1003"}
	before := readRows()
	if !reflect.DeepEqual(before, wantKeys) {
		t.Fatalf("real DB rows before plugin path: got %v want %v", before, wantKeys)
	}

	source := plugin.Definition{ID: core.MustCanonicalID("tei.evidence.realpg"), Version: "1.0.0", Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin}, Provides: []plugin.Capability{{Kind: plugin.CapabilityObservationProvider, ID: core.MustCanonicalID("observation.evidence.realpg"), Actions: []deployment.ActionKind{deployment.ActionApplicationStart}}}}
	build := plugin.BuildPlan{FormatVersion: plugin.BuildPlanFormatVersion, Plugin: plugin.Identity{ID: source.ID, Version: source.Version}, PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(source), Sources: []plugin.BuildSource{{Kind: "plugin-definition", ID: "source", Locator: "plugins/tei-evidence-realpg/1.0.0/plugin.tei", Digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}, Builder: plugin.BuilderIdentity{ID: core.MustCanonicalID("tei.builder.package.seed"), Version: "1.0.0", ContractVersion: "tei.plugin-build/v1", ArtifactDigest: "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}, Recipe: plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/tei-evidence-realpg/1.0.0/plugin.tei"}, OutputKind: plugin.BuildOutputPluginPackage, Target: "plugin-package", Profile: "reference"}
	raw, err := plugin.MaterializePluginPackage(source, build)
	if err != nil {
		t.Fatal(err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified || verification.Plugin == nil {
		t.Fatalf("package verification refused: %+v", verification.Findings)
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
		t.Fatalf("signature invalid: %+v", evidence)
	}
	directory := plugin.PluginTrustDirectory{SchemaVersion: plugin.TrustDirectorySchemaVersion, FormatVersion: plugin.TrustDirectoryFormatVersion, Entries: []plugin.TrustDirectoryEntry{{Publisher: "publisher.realpg", PublicKey: hexKeyOfPub(pub), AddedAt: "2026-12-10T12:00:00Z"}}}
	if rawDir, err := plugin.EncodePluginTrustDirectory(directory); err != nil {
		t.Fatal(err)
	} else if accepted, supply := plugin.ReadPluginTrustDirectory(rawDir); !accepted.Accepted || len(supply) != 1 {
		t.Fatalf("trust directory invalid: %+v", accepted)
	}
	binding := plugin.ProjectPublisherKeyBinding(evidence, []plugin.TrustedPublisherKey{{Publisher: "publisher.realpg", PublicKey: hexKeyOfPub(pub)}})
	if binding.Status != plugin.KeyBindingBound {
		t.Fatalf("trusted key should bind: %+v", binding)
	}
	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if plugin.ApplyRevocation(&evidence, []plugin.RevocationEntry{{PublicKey: hexKeyOfPub(other), Publisher: "publisher.realpg"}}) {
		t.Fatalf("unlisted key was refused: %+v", evidence)
	}

	materialDir := t.TempDir()
	packagePath := filepath.Join(materialDir, "realpg.sb1")
	sidecarPath := filepath.Join(materialDir, "realpg.sig.json")
	directoryPath := filepath.Join(materialDir, "trust-directory.json")
	revocationPath := filepath.Join(materialDir, "revocations.json")
	for path, data := range map[string][]byte{packagePath: raw, sidecarPath: sidecar} {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dirBytes, err := plugin.EncodePluginTrustDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(directoryPath, dirBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	revocation := plugin.PluginRevocationList{SchemaVersion: plugin.RevocationListSchemaVersion, FormatVersion: plugin.RevocationListFormatVersion, Entries: []plugin.RevocationEntry{{PublicKey: hexKeyOfPub(pub), Publisher: "publisher.realpg"}}}
	revocationBytes, err := plugin.EncodePluginRevocationList(revocation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(revocationPath, revocationBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	type adoption struct {
		Verification struct {
			Signature *struct {
				Status               string `json:"status"`
				PublicKeyFingerprint string `json:"publicKeyFingerprint"`
				KeyBinding           *struct {
					Status string `json:"status"`
				} `json:"keyBinding"`
				RevocationAsked bool `json:"revocationAsked"`
			} `json:"signature"`
		} `json:"verification"`
		Adoption struct {
			Adoptable bool `json:"adoptable"`
			Blockers  []struct {
				Code string `json:"code"`
			} `json:"blockers"`
		} `json:"adoption"`
	}
	runAdoption := func(args ...string) adoption {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary, append([]string{"plugin-package-adoption", "-workspace", workspacePath, "-environment", "development", "-package", packagePath}, args...)...)
		if got.code != 0 {
			t.Fatalf("adoption failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		var env struct {
			Result adoption `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &env); err != nil {
			t.Fatalf("adoption envelope: %v: %s", err, got.stdout)
		}
		return env.Result
	}
	plain := runAdoption()
	if plain.Verification.Signature != nil {
		t.Fatalf("unsigned observation unexpectedly answered signature: %+v", plain.Verification.Signature)
	}
	signed := runAdoption("-signature", sidecarPath, "-trusted-keys", directoryPath)
	if signed.Verification.Signature == nil || signed.Verification.Signature.Status != "verified" || signed.Verification.Signature.KeyBinding == nil || signed.Verification.Signature.KeyBinding.Status != "bound" {
		t.Fatalf("signature/trust observations missing: %+v", signed.Verification.Signature)
	}
	selectedBlocker := false
	for _, blocker := range signed.Adoption.Blockers {
		if blocker.Code == plugin.AdoptionEnvironmentNotSelecting {
			selectedBlocker = true
		}
	}
	if signed.Adoption.Adoptable || !selectedBlocker {
		t.Fatalf("the real Workspace does not declare/select the arriving package; adoption should say so: %+v", signed.Adoption.Blockers)
	}
	refused := runAdoption("-signature", sidecarPath, "-revocations", revocationPath)
	if refused.Verification.Signature == nil || refused.Verification.Signature.Status != "refused" || !refused.Verification.Signature.RevocationAsked {
		t.Fatalf("revoked key signature must be refused: %+v", refused.Verification.Signature)
	}
	if len(refused.Adoption.Blockers) != len(signed.Adoption.Blockers) || refused.Adoption.Blockers[0].Code != signed.Adoption.Blockers[0].Code {
		t.Fatalf("trust evidence must not alter adoption decision: signed=%v refused=%v", signed.Adoption.Blockers, refused.Adoption.Blockers)
	}

	after := readRows()
	if !reflect.DeepEqual(after, wantKeys) {
		t.Fatalf("real DB rows after plugin path: got %v want %v", after, wantKeys)
	}
}

func hexKeyOfPub(key ed25519.PublicKey) string { return hex.EncodeToString(key) }
