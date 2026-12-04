#!/usr/bin/env bash
# プラグイン配布の読取り専用面を、実バイト列で通す証跡の再実行手順。
#
# 前提: リポジトリのルートで実行する。Go のツールチェーンが必要。
# この実行は読み取り専用で、Workspace もリポジトリも変更しない
# （作業用のディレクトリを一時領域に作るだけ）。
set -euo pipefail

workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
gobuild() { go build -o "$1" "$2"; }
gobuild "$tei" ./cmd/tei

# パッケージを材料化する。製品CLIには材料化の入口が無いため、
# 証跡専用の小さなプログラムから plugin.MaterializePluginPackage を呼ぶ。
cat >"$workdir/evidencegen.go" <<'GO'
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"tei/internal/core"
	"tei/internal/plugin"
)

func main() {
	outPath, id, version := os.Args[1], core.CanonicalID(os.Args[2]), os.Args[3]
	definition := plugin.Definition{
		ID:      id,
		Version: version,
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.CanonicalID("runtime.candidate.observer"),
		}},
	}
	plan := plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: definition.ID, Version: definition.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(definition),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/candidate/" + version + "/plugin.tei",
			Digest:  "sha256:0000000000000000000000000000000000000000000000000000000000000000",
		}},
		Builder: plugin.BuilderIdentity{
			ID:              core.MustCanonicalID("tei.builder.package.evidence"),
			Version:         "1.0.0",
			ContractVersion: "tei.plugin-build/v1",
			ArtifactDigest:  "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		},
		Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/candidate/" + version + "/plugin.tei"},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
	}
	raw, err := plugin.MaterializePluginPackage(definition, plan)
	if err != nil {
		fmt.Fprintln(os.Stderr, "materialize:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "mkdir:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(outPath, raw, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes)\n", outPath, len(raw))
}
GO

# 証跡専用プログラムは internal を読むため、module の中に置く。
helper_dir="./cmd/evidencegen-tmp"
mkdir -p "$helper_dir"
cp "$workdir/evidencegen.go" "$helper_dir/main.go"
trap 'rm -rf "$workdir"; rm -rf "$helper_dir"' EXIT
go build -o "$workdir/evidencegen" "./cmd/evidencegen-tmp"

# Workspace: seed を宣言し、development 環境は candidate を選ぶ。
ws="$workdir/ws"
mkdir -p "$ws/plugins/seed/1.0.0" "$ws/environments/development"
cat >"$ws/tei.workspace.yaml" <<'YAML'
workspace: plugin_evidence
formatVersion: 1
sources:
  - plugins
  - environments
YAML
cat >"$ws/plugins/seed/1.0.0/plugin.tei" <<'TEI'
plugin tei.runtime.seed v1.0.0 {
    runtime builtin
}
TEI
cat >"$ws/environments/development/environment.tei" <<'TEI'
environment development {
    plugin tei.runtime.seed ^1
    plugin tei.runtime.candidate ^1
}
TEI

pkg="$workdir/packages/candidate-1.0.0.json"
new="$workdir/packages/candidate-1.1.0.json"
"$workdir/evidencegen" "$pkg" tei.runtime.candidate 1.0.0
"$workdir/evidencegen" "$new" tei.runtime.candidate 1.1.0

"$tei" plugin-package-verify -package "$pkg"
"$tei" plugin-package-adoption -package "$pkg" -workspace "$ws" -environment development
"$tei" plugin-package-switch -current "$pkg" -target "$new" -workspace "$ws" -environment development
"$tei" plugin-package-conformance -package "$new" -current "$pkg" -workspace "$ws" -environment development
"$tei" plugin-dependency-closure -package "$pkg" -workspace "$ws"
"$tei" plugin-catalog-search -workspace "$ws" -capability-kind observation-provider
"$tei" plugin-catalog-search -workspace "$ws"
