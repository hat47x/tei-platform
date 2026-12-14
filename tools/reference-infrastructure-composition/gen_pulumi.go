package main

import (
	"fmt"
	"strings"
)

// pulumiResource maps one AWS placement service to the Pulumi AWS SDK class a
// human would use. The class is referenced by the generated skeleton so that a
// TypeScript typecheck proves the names this generator writes exist in the
// declared SDK version.
func pulumiResource(service string) (string, error) {
	switch service {
	case "ecs-fargate-service", "ecs-fargate-worker":
		return "aws.ecs.Service", nil
	case "eventbridge-scheduler":
		return "aws.scheduler.Schedule", nil
	case "rds-postgres":
		return "aws.rds.Instance", nil
	case "s3-bucket":
		return "aws.s3.Bucket", nil
	case "elasticache-redis":
		return "aws.elasticache.Cluster", nil
	default:
		return "", refuse("GENERATION_SERVICE_NOT_MAPPABLE", "placement service %q has no Pulumi mapping", service)
	}
}

// pulumiPackageJSON is the project manifest a human runs `npm install` with.
// The versions are ranges: the plan does not derive a toolchain version.
// ts-node is the TypeScript runtime the Pulumi CLI uses to load index.ts.
const pulumiPackageJSON = `{
  "name": "tei-infrastructure-composition",
  "version": "0.0.0",
  "private": true,
  "dependencies": {
    "@pulumi/aws": "*",
    "@pulumi/pulumi": "*"
  },
  "devDependencies": {
    "@types/node": "*",
    "ts-node": "*",
    "typescript": "*"
  }
}
`

// pulumiProjectYAML names the Pulumi project and runtime.
const pulumiProjectYAML = `name: tei-infrastructure-composition
runtime: nodejs
`

// generatePulumi emits a Pulumi TypeScript skeleton for an AWS target verdict.
// The program declares the placements and the SDK classes they name, but
// instantiates no resource: the stack, credentials, provider configuration and
// resource arguments are not derived, and the generation record says so.
func generatePulumi(plan Plan, tv TargetVerdict) ([]genFile, error) {
	if tv.Target != "aws" {
		return nil, refuse("GENERATION_TARGET_NOT_APPLICABLE", "pulumi generation is declared for aws, not %q", tv.Target)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return nil, refuse("GENERATION_FINGERPRINT_FAILED", "compute the plan fingerprint: %v", err)
	}
	ids, _, err := placementSymbols(tv, symbol)
	if err != nil {
		return nil, err
	}
	var entries, resourceRefs []string
	seenService := map[string]bool{}
	for _, id := range ids {
		p := placementByID(tv, id)
		resource, err := pulumiResource(p.Service)
		if err != nil {
			return nil, err
		}
		entries = append(entries, fmt.Sprintf(
			"  { id: %s, kind: %s, service: %s, resource: %s, instances: %d },",
			tsQuote(p.ID), tsQuote(p.Kind), tsQuote(p.Service), tsQuote(resource), p.Instances))
		if !seenService[p.Service] {
			seenService[p.Service] = true
			resourceRefs = append(resourceRefs, fmt.Sprintf("  %s: %s,", tsQuote(p.Service), resource))
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s\n", tsComment(generationNote(plan, tv, tv.Target, "pulumi")))
	fmt.Fprintf(&b, "// plan fingerprint %s\n", fingerprint)
	for _, limit := range AuthorityLimits {
		fmt.Fprintf(&b, "// authority limit: %s\n", limit)
	}
	b.WriteString("import * as pulumi from '@pulumi/pulumi';\n")
	b.WriteString("import * as aws from '@pulumi/aws';\n\n")
	b.WriteString("// Placement facts the composition plan holds. Nothing here is a\n")
	b.WriteString("// constraint on the resource arguments a human adds later.\n")
	b.WriteString("export interface PlacementFact {\n")
	b.WriteString("  readonly id: string;\n  readonly kind: string;\n  readonly service: string;\n")
	b.WriteString("  readonly resource: string;\n  readonly instances: number;\n}\n\n")
	b.WriteString("export const placements: readonly PlacementFact[] = [\n")
	b.WriteString(strings.Join(entries, "\n"))
	b.WriteString("\n];\n\n")
	b.WriteString("// The SDK classes the placements name. They are referenced, not\n")
	b.WriteString("// instantiated: this skeleton creates no resource.\n")
	b.WriteString("export const resourceTypes = {\n")
	b.WriteString(strings.Join(resourceRefs, "\n"))
	b.WriteString("\n} as const;\n\n")
	b.WriteString("export class SkeletonState {\n")
	b.WriteString("  constructor(\n")
	b.WriteString("    public readonly config: pulumi.Config,\n")
	b.WriteString("    public readonly facts: readonly PlacementFact[],\n")
	b.WriteString("  ) {}\n}\n\n")
	b.WriteString("// NOT DERIVED: stack selection, credentials, provider configuration,\n")
	b.WriteString("// resource arguments, IAM, networking and every cross-resource reference.\n")
	return []genFile{
		{Path: "pulumi/index.ts", Content: []byte(b.String())},
		{Path: "pulumi/package.json", Content: []byte(pulumiPackageJSON)},
		{Path: "pulumi/Pulumi.yaml", Content: []byte(pulumiProjectYAML)},
	}, nil
}
