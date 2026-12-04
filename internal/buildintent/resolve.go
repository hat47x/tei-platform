// This file holds the resolver: the step that turns a declaration plus an
// observed context into an exact BuildPlan.
//
// SB-C0 §4.13 declined to move this (case I-1b) because ResolutionContext would
// drag the fixture catalog into internal/ and make the reference fixture look
// like a product surface. That objection is about the CATALOG, not about the
// interfaces: this file defines only the ports the resolver needs
// (SourceResolver, BuilderResolver, DependencyResolver, TargetCatalog) and the
// receipt shape. The fixture implementations still live in
// tools/reference-build-authoring-intent, so nothing here ships a fixture.
//
// Resolving here does not accept anything. A receipt is a derived cache
// (AuthorityDerivedCache) and the boundary string says so.

package buildintent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"tei/internal/plugin"
	"tei/internal/syntax"
)

const ReceiptFormatVersion = 1

// SourceResolver は論理Source参照からexactなBuildSourceを導出する入口である。
// 言語固有のSource closure解決（#1096）はここへ接続する。
type SourceResolver interface {
	Resolve(IntentSource) (ResolvedSource, error)
}

// ResolvedSource は導出したBuildSourceと、digestの計算に使った同じバイト列である。
// Files のkeyは参照先からの相対pathで、単一ファイルの参照は"."である。
// 定義の解析にも同じバイト列を使い、digest用と解析用の二度読みによる食い違いを避ける。
type ResolvedSource struct {
	Source plugin.BuildSource
	Files  map[string][]byte
}

// BuilderRequest はBuilder Contract解決（#1101）への入力である。
type BuilderRequest struct {
	Contract        string
	CompatibleMajor int
	Provider        *ProviderWiring
	Pin             *ArtifactPin
	RecipeKind      string
	Target          string
	Profile         string
}

// BuilderResolution は解決されたexact Builderと、その観測Evidenceの識別である。
type BuilderResolution struct {
	Identity       plugin.BuilderIdentity `json:"identity"`
	Implementation string                 `json:"implementation"`
	Pinned         bool                   `json:"pinned"`
}

type BuilderResolver interface {
	Resolve(BuilderRequest) (BuilderResolution, error)
	CatalogFingerprint() (string, error)
}

// DependencyResolver はBuild graph（#1103）のproducer outputを解決する入口である。
type DependencyResolver interface {
	Resolve(DependencyRequirement) (plugin.BuildDependency, error)
	CatalogFingerprint() (string, error)
}

// TargetCatalog はTarget / Profileの存在を確認する。
type TargetCatalog interface {
	Check(target, profile string) error
	CatalogFingerprint() (string, error)
}

// ResolutionContext はResolverが観測する外部状態への入口をまとめる。
type ResolutionContext struct {
	Sources      SourceResolver
	Builders     BuilderResolver
	Dependencies DependencyResolver
	Targets      TargetCatalog
}

// ResolutionContextFingerprints はContextの各部分とResolver版のfingerprintである。
// 現在時刻、読込順、Host pathは含めない。
type ResolutionContextFingerprints struct {
	ResolverVersion      string `json:"resolverVersion"`
	SourceClosure        string `json:"sourceClosure"`
	BuilderCatalog       string `json:"builderCatalog"`
	DependencyCatalog    string `json:"dependencyCatalog"`
	TargetProfileCatalog string `json:"targetProfileCatalog"`
}

// ResolvedBuildReceipt はIntent、観測Context、導出したexact BuildPlanを束ねる。
// これは再生成可能なderived cacheであり、Canonical Sourceではない。
type ResolvedBuildReceipt struct {
	FormatVersion                   int                           `json:"formatVersion"`
	Authority                       string                        `json:"authority"`
	IntentFingerprint               string                        `json:"intentFingerprint"`
	ResolutionContext               ResolutionContextFingerprints `json:"resolutionContext"`
	ResolutionContextFingerprint    string                        `json:"resolutionContextFingerprint"`
	PlanFingerprint                 string                        `json:"planFingerprint"`
	SourceClosureFingerprint        string                        `json:"sourceClosureFingerprint"`
	BuilderResolution               BuilderResolution             `json:"builderResolution"`
	BuilderResolutionFingerprint    string                        `json:"builderResolutionFingerprint"`
	DependencyResolutionFingerprint string                        `json:"dependencyResolutionFingerprint"`
	SecretRequirementNames          []string                      `json:"secretRequirementNames,omitempty"`
	Plan                            plugin.BuildPlan              `json:"plan"`
	// Definition is the parsed plugin declaration the plan was derived from. It
	// is present for a plugin build and nil for a command build, whose plan is
	// derived from the package source rather than a declaration.
	Definition *plugin.Definition `json:"definition,omitempty"`
}

// AuthorityDerivedCache は、Receiptが編集してよい正本ではないことを示す。
const AuthorityDerivedCache = "derived-cache"

// Resolve はBuildIntentとResolutionContextからexact BuildPlanを決定的に導出する。
// Provider選択が曖昧な場合、読込順では選ばず停止する。
func Resolve(intent BuildIntent, ctx ResolutionContext) (ResolvedBuildReceipt, error) {
	if err := intent.Validate(); err != nil {
		return ResolvedBuildReceipt{}, err
	}
	if ctx.Sources == nil || ctx.Builders == nil || ctx.Dependencies == nil || ctx.Targets == nil {
		return ResolvedBuildReceipt{}, fmt.Errorf("resolution context is incomplete")
	}
	intentFP, err := IntentFingerprint(intent)
	if err != nil {
		return ResolvedBuildReceipt{}, err
	}
	n := NormalizeIntent(intent)

	sources := make([]plugin.BuildSource, 0, len(n.Sources))
	var definitionRaw []byte
	var definitionSource plugin.BuildSource
	for _, s := range n.Sources {
		resolved, err := ctx.Sources.Resolve(s)
		if err != nil {
			return ResolvedBuildReceipt{}, fmt.Errorf("resolve source %q: %w", s.ID, err)
		}
		if resolved.Source.Kind != s.Kind || resolved.Source.ID != s.ID {
			return ResolvedBuildReceipt{}, fmt.Errorf("resolved source %q identity does not match requested kind %q and id %q", s.ID, s.Kind, s.ID)
		}
		sources = append(sources, resolved.Source)
		if s.ID == n.Subject.DefinitionSource {
			// A command build is defined by the package it compiles, which may be a
			// directory of files; only a plugin build needs one file it can parse.
			if n.Recipe.Kind != RecipeKindCommand {
				data, ok := resolved.Files["."]
				if !ok || len(resolved.Files) != 1 {
					return ResolvedBuildReceipt{}, fmt.Errorf("plugin definition source %q must be a single file", s.ID)
				}
				definitionRaw = data
			}
			definitionSource = resolved.Source
		}
	}
	// Source closureの観測値は、Source自体のidentity（Kind/ID/Locator/Digest）である。
	sourceFP, err := FingerprintJSON(plugin.NormalizeBuildPlan(plugin.BuildPlan{Sources: sources}).Sources)
	if err != nil {
		return ResolvedBuildReceipt{}, err
	}

	// The plan carries one identity for the input that defines the subject. A
	// plugin build takes it from the parsed declaration; a command build takes it
	// from the package source itself, because there is no declaration to parse.
	// The recipe kind says which derivation applies, so a reader is never left to
	// guess what the value was computed from.
	//
	// The parsed declaration is carried on the receipt as well, because a caller
	// that materializes the artifact needs the exact definition the plan was
	// derived from. Re-parsing it downstream would be a second parse that could
	// pick up a different file between the two reads.
	var definitionFingerprint string
	var parsedDefinition *plugin.Definition
	if n.Recipe.Kind == RecipeKindCommand {
		definitionFingerprint, err = FingerprintJSON(definitionSource)
		if err != nil {
			return ResolvedBuildReceipt{}, err
		}
	} else {
		definition, parseErr := syntax.NewParser(string(definitionRaw)).ParsePlugin()
		if parseErr != nil {
			return ResolvedBuildReceipt{}, fmt.Errorf("parse plugin definition: %w", parseErr)
		}
		if definition.ID != n.Subject.ID || definition.Version != n.Subject.Version {
			return ResolvedBuildReceipt{}, fmt.Errorf(
				"plugin definition %s@%s does not match build intent subject %s@%s",
				definition.ID, definition.Version, n.Subject.ID, n.Subject.Version,
			)
		}
		definitionFingerprint = plugin.BuildDefinitionFingerprint(definition)
		parsedDefinition = &definition
	}

	if err := ctx.Targets.Check(n.Target, n.Profile); err != nil {
		return ResolvedBuildReceipt{}, err
	}
	builder, err := ctx.Builders.Resolve(BuilderRequest{
		Contract:        n.Builder.Contract,
		CompatibleMajor: n.Builder.CompatibleMajor,
		Provider:        n.Builder.Provider,
		Pin:             n.Builder.Pin,
		RecipeKind:      n.Recipe.Kind,
		Target:          n.Target,
		Profile:         n.Profile,
	})
	if err != nil {
		return ResolvedBuildReceipt{}, fmt.Errorf("resolve builder: %w", err)
	}
	// Ports may be supplied by callers. Structural BuildPlan validation cannot
	// establish that their answers satisfy the original declaration.
	if builder.Identity.ContractVersion != BuilderContractVersion(n.Builder.Contract, n.Builder.CompatibleMajor) {
		return ResolvedBuildReceipt{}, fmt.Errorf("resolved builder contract does not match requested contract")
	}
	if provider := n.Builder.Provider; provider != nil {
		if builder.Identity.ID != provider.Plugin {
			return ResolvedBuildReceipt{}, fmt.Errorf("resolved builder provider does not match requested provider")
		}
		if provider.Implementation != "" && builder.Implementation != provider.Implementation {
			return ResolvedBuildReceipt{}, fmt.Errorf("resolved builder implementation does not match requested implementation")
		}
	}
	if pin := n.Builder.Pin; pin != nil && builder.Identity.ArtifactDigest != pin.ArtifactDigest {
		return ResolvedBuildReceipt{}, fmt.Errorf("resolved builder artifact does not match requested pin")
	}
	if builder.Pinned != (n.Builder.Pin != nil) {
		return ResolvedBuildReceipt{}, fmt.Errorf("resolved builder pinned status does not match requested pin")
	}

	dependencies := make([]plugin.BuildDependency, 0, len(n.Dependencies))
	for _, requirement := range n.Dependencies {
		resolved, err := ctx.Dependencies.Resolve(requirement)
		if err != nil {
			return ResolvedBuildReceipt{}, fmt.Errorf("resolve build dependency %s/%s: %w", requirement.Kind, requirement.ID, err)
		}
		if resolved.Kind != requirement.Kind || resolved.ID != requirement.ID || !plugin.CompatibleMajor(resolved.Version, requirement.CompatibleMajor) {
			return ResolvedBuildReceipt{}, fmt.Errorf("resolved build dependency does not match requested %s/%s major %d", requirement.Kind, requirement.ID, requirement.CompatibleMajor)
		}
		dependencies = append(dependencies, resolved)
	}

	plan := plugin.NormalizeBuildPlan(plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: n.Subject.ID, Version: n.Subject.Version},
		PluginDefinitionFingerprint: definitionFingerprint,
		Sources:                     sources,
		Builder:                     builder.Identity,
		Recipe:                      n.Recipe,
		OutputKind:                  n.OutputKind,
		Dependencies:                dependencies,
		Target:                      n.Target,
		Profile:                     n.Profile,
		Parameters:                  n.Parameters,
	})
	planFP, err := plugin.BuildPlanFingerprint(plan)
	if err != nil {
		return ResolvedBuildReceipt{}, fmt.Errorf("derived build plan is invalid: %w", err)
	}

	contextFPs := ResolutionContextFingerprints{ResolverVersion: ResolverVersion, SourceClosure: sourceFP}
	if contextFPs.BuilderCatalog, err = ctx.Builders.CatalogFingerprint(); err != nil {
		return ResolvedBuildReceipt{}, err
	}
	if contextFPs.DependencyCatalog, err = ctx.Dependencies.CatalogFingerprint(); err != nil {
		return ResolvedBuildReceipt{}, err
	}
	if contextFPs.TargetProfileCatalog, err = ctx.Targets.CatalogFingerprint(); err != nil {
		return ResolvedBuildReceipt{}, err
	}
	contextFP, err := FingerprintJSON(contextFPs)
	if err != nil {
		return ResolvedBuildReceipt{}, err
	}
	builderFP, err := FingerprintJSON(builder)
	if err != nil {
		return ResolvedBuildReceipt{}, err
	}
	dependencyFP, err := FingerprintJSON(plan.Dependencies)
	if err != nil {
		return ResolvedBuildReceipt{}, err
	}

	secretNames := make([]string, 0, len(n.SecretRequirements))
	for _, s := range n.SecretRequirements {
		secretNames = append(secretNames, s.Name)
	}
	sort.Strings(secretNames)

	return ResolvedBuildReceipt{
		FormatVersion:                   ReceiptFormatVersion,
		Authority:                       AuthorityDerivedCache,
		IntentFingerprint:               intentFP,
		ResolutionContext:               contextFPs,
		ResolutionContextFingerprint:    contextFP,
		PlanFingerprint:                 planFP,
		SourceClosureFingerprint:        sourceFP,
		BuilderResolution:               builder,
		BuilderResolutionFingerprint:    builderFP,
		DependencyResolutionFingerprint: dependencyFP,
		SecretRequirementNames:          secretNames,
		Plan:                            plan,
		Definition:                      parsedDefinition,
	}, nil
}

// MarshalReceipt はReceiptを決定的なJSONへ直列化する。
func MarshalReceipt(r ResolvedBuildReceipt) ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// VerifyDerivedReceipt は保存済みReceiptがIntentとContextからの再導出と
// bytes一致することを確認する。人が編集したReceiptはSourceへ昇格せず、
// 乖離として拒否する。
func VerifyDerivedReceipt(intent BuildIntent, ctx ResolutionContext, stored []byte) error {
	fresh, err := Resolve(intent, ctx)
	if err != nil {
		return err
	}
	want, err := MarshalReceipt(fresh)
	if err != nil {
		return err
	}
	// 保存したバイト列そのものを比べる。復号して整形し直すと、重複key、
	// 大文字小文字違いのkey、末尾の余分なJSONが同じ値に見えてしまう。
	// 正規化するのは改行（CRLFとファイル末尾の改行）だけである。
	if !bytes.Equal(normalizeNewlines(stored), normalizeNewlines(want)) {
		return fmt.Errorf("stored derived receipt diverges from the intent resolution; edit the build intent and re-derive, never the derived receipt")
	}
	return nil
}

func normalizeNewlines(raw []byte) []byte {
	out := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	return bytes.TrimRight(out, "\n")
}
