package main

import (
	"fmt"
	"sort"
)

// cfnResource is one CloudFormation resource entry. Properties is a map so the
// encoder sorts it; the generator never emits a declaration order a caller
// happened to use.
type cfnResource struct {
	Type       string         `json:"Type"`
	Properties map[string]any `json:"Properties"`
}

// cfnTemplate is the generated CloudFormation skeleton. It is deliberately
// called a skeleton: the record's NotEstablished list says the template is not
// validated by CloudFormation and that cross-resource references are absent.
type cfnTemplate struct {
	AWSTemplateFormatVersion string                 `json:"AWSTemplateFormatVersion"`
	Description              string                 `json:"Description"`
	Metadata                 map[string]any         `json:"Metadata"`
	Resources                map[string]cfnResource `json:"Resources"`
}

// cloudFormationType maps one AWS placement service to an CloudFormation
// resource type. A service the profile names but the generator cannot map is
// refused rather than emitted as a guessed type.
func cloudFormationType(service string) (string, map[string]any, string, error) {
	switch service {
	case "ecs-fargate-service", "ecs-fargate-worker":
		return "AWS::ECS::Service", nil, "cluster, task definition, image, ports and network configuration are not derived", nil
	case "eventbridge-scheduler":
		return "AWS::Scheduler::Schedule", nil, "schedule expression, target and role are not derived", nil
	case "rds-postgres":
		return "AWS::RDS::DBInstance", map[string]any{"Engine": "postgres"}, "instance class, storage, subnet group, credentials and backups are not derived", nil
	case "s3-bucket":
		return "AWS::S3::Bucket", nil, "bucket policy, lifecycle, encryption and public access settings are not derived", nil
	case "elasticache-redis":
		return "AWS::ElastiCache::CacheCluster", map[string]any{"Engine": "redis"}, "node type, subnet group and parameters are not derived", nil
	default:
		return "", nil, "", refuse("GENERATION_SERVICE_NOT_MAPPABLE",
			"placement service %q has no CloudFormation mapping", service)
	}
}

// generateCloudFormation emits one CloudFormation skeleton for an AWS target
// verdict. The template carries only facts the plan holds: the resource type
// the profile selected, the declared instance count, and the engine name for a
// relational store. Everything else is named in Metadata.NotEstablished.
func generateCloudFormation(plan Plan, tv TargetVerdict) ([]genFile, error) {
	if tv.Target != "aws" {
		return nil, refuse("GENERATION_TARGET_NOT_APPLICABLE", "cloudformation generation is declared for aws, not %q", tv.Target)
	}
	ids, names, err := placementSymbols(tv, symbol)
	if err != nil {
		return nil, err
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return nil, refuse("GENERATION_FINGERPRINT_FAILED", "compute the plan fingerprint: %v", err)
	}
	notDerived := map[string]any{}
	resources := map[string]cfnResource{}
	var order []string
	for _, id := range ids {
		p := placementByID(tv, id)
		resourceType, properties, notEstablished, err := cloudFormationType(p.Service)
		if err != nil {
			return nil, err
		}
		if properties == nil {
			properties = map[string]any{}
		}
		if p.Kind == "component" && p.Instances > 0 {
			properties["DesiredCount"] = p.Instances
		}
		if p.Kind == "store" && p.Service == "rds-postgres" {
			if availabilityDeclared(tv) {
				properties["MultiAZ"] = true
			}
		}
		resources[names[id]] = cfnResource{Type: resourceType, Properties: properties}
		notDerived[names[id]] = notEstablished
		order = append(order, names[id])
	}
	sort.Strings(order)
	// A map is written as-is; the explicit sort above exists so a caller can
	// also read the logical-ID order deterministically from Metadata.
	metadata := map[string]any{
		"Generator":       "cloudformation",
		"Plan":            plan.ID,
		"PlanFingerprint": fingerprint,
		"Target":          tv.Target,
		"TargetVerdict":   string(tv.Verdict),
		"SourceSHA256":    plan.Source.SHA256,
		"LogicalIDOrder":  order,
		"NotEstablished":  notDerived,
		"AuthorityLimits": AuthorityLimits,
	}
	template := cfnTemplate{
		AWSTemplateFormatVersion: "2010-09-09",
		Description:              generationNote(plan, tv, tv.Target, "cloudformation"),
		Metadata:                 metadata,
		Resources:                resources,
	}
	raw, err := canonicalJSON(template)
	if err != nil {
		return nil, refuse("GENERATION_ENCODE_FAILED", "encode the CloudFormation skeleton: %v", err)
	}
	return []genFile{{Path: "cloudformation/aws.template.json", Content: raw}}, nil
}

// placementByID returns the placement with the given ID. The caller already
// checked that every ID came from this verdict.
func placementByID(tv TargetVerdict, id string) Placement {
	for _, p := range tv.Placements {
		if p.ID == id {
			return p
		}
	}
	panic(fmt.Sprintf("placement %q is not in the verdict", id))
}

// availabilityDeclared reports whether the verdict's availability answer named
// a multi-availability-zone mechanism. MultiAZ is only emitted when the plan
// named it; the generator does not assume it.
func availabilityDeclared(tv TargetVerdict) bool {
	for _, q := range tv.Qualities {
		if q.Category == "availability" && q.Mechanism == "multi-availability-zone" {
			return true
		}
	}
	return false
}
