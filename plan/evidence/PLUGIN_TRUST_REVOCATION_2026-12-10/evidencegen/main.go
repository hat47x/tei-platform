package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

// trust-directory と revocation-list の証跡観測用の小さな補助プログラム。
// 製品CLIには専用変換の入口が無いため、証跡観測の小さなプログラムから
// plugin.MaterializePluginPackage・plugin.SignPluginPackage・
// plugin.EncodePluginTrustDirectory・plugin.EncodePluginRevocationList を
// 呼ぶ。製品CLIには手書きのJSONを渡さない。
//
// 引数: <package出力> <sidecar出力> <台帳出力> <失効一覧出力>
// 台帳は署名鍵を保証し、失効一覧は**別の鍵**を載せる（過剰拒否でないことの
// 観測と、載った鍵の拒否の観測の両方に使うため、失効鍵は別に生成する）。
func main() {
	packagePath, sidecarPath, directoryPath, listPath := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.evidence.trust"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityObservationProvider,
			ID:      core.MustCanonicalID("observation.evidence.trust"),
			Actions: []deployment.ActionKind{deployment.ActionApplicationStart},
		}},
	}
	plan := plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: source.ID, Version: source.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(source),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/tei-evidence-trust/1.0.0/plugin.tei",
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
			Entrypoint: "plugins/tei-evidence-trust/1.0.0/plugin.tei",
		},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
		Profile:    "reference",
	}
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		fmt.Fprintln(os.Stderr, "materialize:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write package:", err)
		os.Exit(1)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, "generate key:", err)
		os.Exit(1)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.trust", priv, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	if err != nil {
		fmt.Fprintln(os.Stderr, "sign:", err)
		os.Exit(1)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode sidecar:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write sidecar:", err)
		os.Exit(1)
	}
	dir := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
		Entries: []plugin.TrustDirectoryEntry{{
			Publisher: "publisher.trust",
			PublicKey: hexEncode(pub),
			AddedAt:   "2026-12-10T12:00:00Z",
		}},
	}
	dirBytes, err := plugin.EncodePluginTrustDirectory(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode directory:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(directoryPath, dirBytes, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write directory:", err)
		os.Exit(1)
	}
	// The revocation list carries a DIFFERENT key (not the signing key), so the
	// unlisted-key observation stays honest.
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, "generate other key:", err)
		os.Exit(1)
	}
	list := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
		Entries: []plugin.RevocationEntry{{
			PublicKey: hexEncode(otherPub),
			Publisher: "publisher.trust",
			RevokedAt: "2026-12-10T00:00:00Z",
		}},
	}
	listBytes, err := plugin.EncodePluginRevocationList(list)
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode list:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(listPath, listBytes, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write list:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes), %s, %s, %s (signing key %s)\n",
		filepath.Base(packagePath), len(raw), filepath.Base(sidecarPath), filepath.Base(directoryPath), filepath.Base(listPath), hexEncode(pub)[:16]+"…")
}

func hexEncode(key ed25519.PublicKey) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(key)*2)
	for _, b := range key {
		out = append(out, digits[b>>4], digits[b&0x0f])
	}
	return string(out)
}
