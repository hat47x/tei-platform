package main

import (
	"fmt"
	"strings"
)

// terraformResource maps one placement service to one Terraform resource type
// for the named target. The second result is the list of attributes the
// generator deliberately leaves for a human.
func terraformResource(target, service string) (string, []string, error) {
	switch target {
	case "aws":
		switch service {
		case "ecs-fargate-service", "ecs-fargate-worker":
			return "aws_ecs_service", []string{"cluster", "task_definition", "network_configuration"}, nil
		case "eventbridge-scheduler":
			return "aws_scheduler_schedule", []string{"schedule_expression", "target", "role_arn"}, nil
		case "rds-postgres":
			return "aws_db_instance", []string{"instance_class", "allocated_storage", "subnet_group", "password", "backup_retention_period"}, nil
		case "s3-bucket":
			return "aws_s3_bucket", []string{"bucket_policy", "lifecycle", "encryption"}, nil
		case "elasticache-redis":
			return "aws_elasticache_cluster", []string{"node_type", "subnet_group", "parameter_group"}, nil
		}
	case "gcp":
		switch service {
		case "cloud-run-service":
			return "google_cloud_run_service", []string{"image", "service_account", "scaling", "vpc_connector"}, nil
		case "cloud-run-job":
			return "google_cloud_run_v2_job", []string{"template", "service_account", "scaling"}, nil
		case "cloud-scheduler-job":
			return "google_cloud_scheduler_job", []string{"schedule", "target", "service_account"}, nil
		case "cloud-sql-postgres":
			return "google_sql_database_instance", []string{"database_version", "settings", "credentials"}, nil
		case "gcs-bucket":
			return "google_storage_bucket", []string{"location", "iam", "lifecycle"}, nil
		case "memorystore-redis":
			return "google_redis_instance", []string{"memory_size_gb", "tier", "network"}, nil
		}
	}
	return "", nil, refuse("GENERATION_SERVICE_NOT_MAPPABLE",
		"placement service %q has no Terraform mapping on target %q", service, target)
}

// hclQuote quotes one HCL string.
func hclQuote(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + replacer.Replace(s) + `"`
}

// hclComment sanitizes a comment so that a generated note cannot end the line
// early or add a second line.
func hclComment(s string) string {
	replacer := strings.NewReplacer("\n", " ", "\r", " ")
	return replacer.Replace(s)
}

// terraformBlock renders one Terraform resource block for one placement.
func terraformBlock(tv TargetVerdict, p Placement, name string, missing []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: %s (%s)\n", p.ID, p.Service, p.Kind)
	for _, m := range missing {
		fmt.Fprintf(&b, "# not derived: %s\n", m)
	}
	fmt.Fprintf(&b, "resource %s %s {\n", hclQuote(missingResourceType(tv.Target, p.Service)), hclQuote(name))
	switch {
	case p.Kind == "component" && (p.Service == "ecs-fargate-service" || p.Service == "ecs-fargate-worker"):
		fmt.Fprintf(&b, "  name          = %s\n", hclQuote(p.ID))
		fmt.Fprintf(&b, "  desired_count = %d\n", p.Instances)
		fmt.Fprintf(&b, "  launch_type   = %s\n", hclQuote("FARGATE"))
	case p.Kind == "store" && p.Service == "rds-postgres":
		fmt.Fprintf(&b, "  identifier = %s\n", hclQuote(p.ID))
		fmt.Fprintf(&b, "  engine     = %s\n", hclQuote("postgres"))
		if availabilityDeclared(tv) {
			b.WriteString("  multi_az   = true\n")
		}
	case p.Kind == "store" && p.Service == "elasticache-redis":
		fmt.Fprintf(&b, "  cluster_id = %s\n", hclQuote(p.ID))
		fmt.Fprintf(&b, "  engine     = %s\n", hclQuote("redis"))
	default:
		fmt.Fprintf(&b, "  name = %s\n", hclQuote(p.ID))
	}
	b.WriteString("}\n")
	return b.String()
}

// missingResourceType is a helper for terraformBlock; it is called only after
// terraformResource already succeeded for the placement.
func missingResourceType(target, service string) string {
	t, _, err := terraformResource(target, service)
	if err != nil {
		panic(err)
	}
	return t
}

// generateTerraform emits one Terraform skeleton and one variables file for an
// AWS or GCP target verdict. The output is a skeleton: required attributes the
// plan does not hold are named in comments and in the generation record.
func generateTerraform(plan Plan, tv TargetVerdict) ([]genFile, error) {
	if tv.Target != "aws" && tv.Target != "gcp" {
		return nil, refuse("GENERATION_TARGET_NOT_APPLICABLE", "terraform generation is declared for aws and gcp, not %q", tv.Target)
	}
	fingerprint, err := PlanFingerprint(plan)
	if err != nil {
		return nil, refuse("GENERATION_FINGERPRINT_FAILED", "compute the plan fingerprint: %v", err)
	}
	ids, names, err := placementSymbols(tv, terraformName)
	if err != nil {
		return nil, err
	}
	var blocks []string
	for _, id := range ids {
		p := placementByID(tv, id)
		_, missing, err := terraformResource(tv.Target, p.Service)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, terraformBlock(tv, p, names[id], missing))
	}

	var mainFile strings.Builder
	fmt.Fprintf(&mainFile, "# %s\n", hclComment(generationNote(plan, tv, tv.Target, "terraform")))
	fmt.Fprintf(&mainFile, "# plan fingerprint %s\n", fingerprint)
	for _, limit := range AuthorityLimits {
		fmt.Fprintf(&mainFile, "# authority limit: %s\n", limit)
	}
	mainFile.WriteString("\nterraform {\n  required_version = \">= 1.5\"\n}\n\n")
	if tv.Target == "aws" {
		mainFile.WriteString("provider \"aws\" {\n  region = var.region\n}\n\n")
	} else {
		mainFile.WriteString("provider \"google\" {\n  project = var.project\n  region  = var.region\n}\n\n")
	}
	mainFile.WriteString(strings.Join(blocks, "\n"))

	var vars strings.Builder
	vars.WriteString("# variables a human must fill; the composition plan does not derive them\n")
	vars.WriteString("variable \"region\" {\n  type        = string\n  description = \"region is not derived from the NFR sheet\"\n}\n")
	if tv.Target == "gcp" {
		vars.WriteString("\nvariable \"project\" {\n  type        = string\n  description = \"project is not derived from the NFR sheet\"\n}\n")
	}
	return []genFile{
		{Path: "terraform/main.tf", Content: []byte(mainFile.String())},
		{Path: "terraform/variables.tf", Content: []byte(vars.String())},
	}, nil
}
