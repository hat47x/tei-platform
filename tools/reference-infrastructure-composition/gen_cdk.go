package main

import (
	"fmt"
	"strings"
)

// cdkConstructName maps one AWS placement service to the CDK construct family
// a human would wire. An unmapped service is refused for the same reason the
// CloudFormation generator refuses it: the skeleton must not invent a service.
func cdkConstructName(service string) (string, error) {
	switch service {
	case "ecs-fargate-service", "ecs-fargate-worker":
		return "aws_ecs.FargateService", nil
	case "eventbridge-scheduler":
		return "aws_scheduler.Schedule", nil
	case "rds-postgres":
		return "aws_rds.DatabaseInstance", nil
	case "s3-bucket":
		return "aws_s3.Bucket", nil
	case "elasticache-redis":
		return "aws_elasticache.CacheCluster", nil
	default:
		return "", refuse("GENERATION_SERVICE_NOT_MAPPABLE", "placement service %q has no CDK mapping", service)
	}
}

// tsQuote quotes one TypeScript string literal.
func tsQuote(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", " ", "\r", " ")
	return `'` + replacer.Replace(s) + `'`
}

// tsComment sanitizes a TypeScript comment.
func tsComment(s string) string {
	replacer := strings.NewReplacer("\n", " ", "\r", " ")
	return replacer.Replace(s)
}

// cdkPackageJSON is the project manifest a human runs `npm install` with. It
// names the CDK library, the CLI used by `cdk synth`, and the TypeScript runner.
const cdkPackageJSON = `{
  "name": "tei-infrastructure-composition",
  "version": "0.0.0",
  "private": true,
  "dependencies": {
    "aws-cdk-lib": "*",
    "constructs": "*"
  },
  "devDependencies": {
    "@types/node": "*",
    "aws-cdk": "*",
    "ts-node": "^10",
    "typescript": "^5"
  }
}
`

// cdkConfigJSON tells the CDK CLI how to load the app entry.
const cdkConfigJSON = `{
  "app": "npx ts-node --prefer-ts-exts bin/app.ts"
}
`

// cdkTSConfigJSON is the project's TypeScript configuration.
const cdkTSConfigJSON = `{
  "compilerOptions": {
    "target": "ES2022",
    "module": "node16",
    "moduleResolution": "node16",
    "strict": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "types": ["node"]
  },
  "include": ["app.ts", "bin/**/*.ts"]
}
`

// generateCDK emits one TypeScript skeleton of the AWS placements plus the
// project files the CDK CLI needs to load it. Every construct family is named,
// and the wiring a stack needs is listed as not derived: the stack currently
// synthesizes an empty template, which is the skeleton's declared ceiling.
func generateCDK(plan Plan, tv TargetVerdict) ([]genFile, error) {
	if tv.Target != "aws" {
		return nil, refuse("GENERATION_TARGET_NOT_APPLICABLE", "cdk generation is declared for aws, not %q", tv.Target)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return nil, refuse("GENERATION_FINGERPRINT_FAILED", "compute the plan fingerprint: %v", err)
	}
	ids, _, err := placementSymbols(tv, symbol)
	if err != nil {
		return nil, err
	}
	var entries, familes []string
	for _, id := range ids {
		p := placementByID(tv, id)
		construct, err := cdkConstructName(p.Service)
		if err != nil {
			return nil, err
		}
		entries = append(entries, fmt.Sprintf(
			"  { id: %s, kind: %s, service: %s, construct: %s, instances: %d },",
			tsQuote(p.ID), tsQuote(p.Kind), tsQuote(p.Service), tsQuote(construct), p.Instances))
		familes = append(familes, fmt.Sprintf(
			"//   %s -> %s (%s, %d instances); wiring not derived", p.ID, construct, p.Service, p.Instances))
	}
	stackClass := symbol(plan.ID) + "Stack"

	var b strings.Builder
	fmt.Fprintf(&b, "// %s\n", tsComment(generationNote(plan, tv, tv.Target, "cdk")))
	fmt.Fprintf(&b, "// plan fingerprint %s\n", fingerprint)
	for _, limit := range AuthorityLimits {
		fmt.Fprintf(&b, "// authority limit: %s\n", limit)
	}
	b.WriteString("import * as cdk from 'aws-cdk-lib';\n\n")
	b.WriteString("// Placement facts the composition plan holds. Nothing here is a\n")
	b.WriteString("// constraint on how the stack is wired later.\n")
	b.WriteString("export interface PlacementFact {\n")
	b.WriteString("  readonly id: string;\n  readonly kind: string;\n  readonly service: string;\n")
	b.WriteString("  readonly construct: string;\n  readonly instances: number;\n}\n\n")
	b.WriteString("export const placements: readonly PlacementFact[] = [\n")
	b.WriteString(strings.Join(entries, "\n"))
	b.WriteString("\n];\n\n")
	b.WriteString("// Constructs a human would create for these placements.\n")
	b.WriteString(strings.Join(familes, "\n"))
	b.WriteString("\n// NOT DERIVED: cluster, task definition, container image, port mappings,\n")
	b.WriteString("// VPC, subnets, IAM roles, scaling policy, and every cross-resource reference.\n\n")
	fmt.Fprintf(&b, "export class %s extends cdk.Stack {\n", stackClass)
	b.WriteString("  constructor(scope: cdk.App, id: string, props?: cdk.StackProps) {\n")
	b.WriteString("    super(scope, id, props);\n")
	b.WriteString("    // The placements above are declared here; construct creation is left\n")
	b.WriteString("    // to the stack author because the plan does not derive it.\n")
	b.WriteString("  }\n}\n")

	var bin strings.Builder
	fmt.Fprintf(&bin, "// %s\n", tsComment(generationNote(plan, tv, tv.Target, "cdk")))
	fmt.Fprintf(&bin, "// plan fingerprint %s\n", fingerprint)
	bin.WriteString("import * as cdk from 'aws-cdk-lib';\n")
	fmt.Fprintf(&bin, "import { %s } from '../app';\n\n", stackClass)
	bin.WriteString("const app = new cdk.App();\n")
	fmt.Fprintf(&bin, "new %s(app, %s, {\n  description: %s,\n});\n",
		stackClass, tsQuote(stackClass), tsQuote("tei-infrastructure-composition skeleton, plan "+plan.ID))

	return []genFile{
		{Path: "cdk/app.ts", Content: []byte(b.String())},
		{Path: "cdk/bin/app.ts", Content: []byte(bin.String())},
		{Path: "cdk/cdk.json", Content: []byte(cdkConfigJSON)},
		{Path: "cdk/package.json", Content: []byte(cdkPackageJSON)},
		{Path: "cdk/tsconfig.json", Content: []byte(cdkTSConfigJSON)},
	}, nil
}
