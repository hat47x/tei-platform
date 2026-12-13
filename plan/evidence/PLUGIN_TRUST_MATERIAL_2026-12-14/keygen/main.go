// 証跡観測用の小さな補助。署名対象のSB-1パッケージと、その sidecar を
// ライブラリの関数で作り、署名鍵のファイルも書く。製品CLIの署名入口
// （plugin-package-sign）とは別経路で材料を用意し、証跡の観測が製品の一入口に
// 依存しないようにする。
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

func main() {
	packagePath, sidecarPath, keyPath := os.Args[1], os.Args[2], os.Args[3]
	src := plugin.Definition{
		ID:      core.MustCanonicalID("tei.evidence.trustmat"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityObservationProvider,
			ID:      core.MustCanonicalID("observation.evidence.trustmat"),
			Actions: []deployment.ActionKind{deployment.ActionApplicationStart},
		}},
	}
	plan := plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: src.ID, Version: src.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(src),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/tei-evidence-trustmat/1.0.0/plugin.tei",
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
			Entrypoint: "plugins/tei-evidence-trustmat/1.0.0/plugin.tei",
		},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
		Profile:    "reference",
	}
	raw, err := plugin.MaterializePluginPackage(src, plan)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.trustmat", priv, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(keyPath, []byte(hex.EncodeToString(priv.Seed())+"\n"), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(hex.EncodeToString(pub))
}
