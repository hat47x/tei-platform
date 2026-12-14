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

// 署名・導入・有効化の証跡観測用の小さな補助プログラム。製品CLIには専用変換の
// 入口が無いため、証跡観測の小さなプログラムから plugin.MaterializePluginPackage
// と plugin.SignPluginPackage を呼ぶ。製品CLIには手書きのJSONを渡さない。
func main() {
	packagePath, sidecarPath, keyPath := os.Args[1], os.Args[2], os.Args[3]
	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.evidence.signed"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityObservationProvider,
			ID:      core.MustCanonicalID("observation.evidence.signed"),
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
			Locator: "plugins/tei-evidence-signed/1.0.0/plugin.tei",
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
			Entrypoint: "plugins/tei-evidence-signed/1.0.0/plugin.tei",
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
	sig, err := plugin.SignPluginPackage(raw, "publisher.evidence", priv, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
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
	if err := os.WriteFile(keyPath, []byte(hexEncode(pub)+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write key:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes), %s, %s\n", filepath.Base(packagePath), len(raw), filepath.Base(sidecarPath), hexEncode(pub)[:16]+"…")
}

func hexEncode(key ed25519.PublicKey) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(key)*2)
	for _, b := range key {
		out = append(out, digits[b>>4], digits[b&0x0f])
	}
	return string(out)
}
