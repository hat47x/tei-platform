package main

import (
	"fmt"
	"sort"
	"strconv"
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
			return "aws_scheduler_schedule", []string{"schedule_expression", "flexible_time_window_mode", "target_arn", "role_arn"}, nil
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
			return "google_cloud_scheduler_job", []string{"schedule_expression", "http_target_uri", "service_account"}, nil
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

// resourceName maps a placement ID to the form provider name arguments accept:
// lowercase letters, digits and single hyphens. Placement IDs may contain dots
// and underscores, which masters like aws_db_instance.identifier reject
// (terraform validate reports the reason, not this comment).
func resourceName(id string) string {
	var b strings.Builder
	previousHyphen := false
	for _, r := range strings.ToLower(id) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			previousHyphen = false
		default:
			if !previousHyphen && b.Len() > 0 {
				b.WriteRune('-')
				previousHyphen = true
			}
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" {
		return "x"
	}
	if name[0] >= '0' && name[0] <= '9' {
		return "x-" + name
	}
	return name
}

// hclAttr is one top-level attribute of a Terraform resource block.
type hclAttr struct {
	key   string
	value string
}

// writeHCLAttrs writes attributes with the alignment `terraform fmt` produces:
// every `=` in one contiguous group sits one column after the longest key. The
// generator must emit that canonical form itself; otherwise `terraform fmt
// -check` changes the file and the generation is not the byte a formatter
// accepts.
func writeHCLAttrs(b *strings.Builder, attrs []hclAttr) {
	width := 0
	for _, a := range attrs {
		if len(a.key) > width {
			width = len(a.key)
		}
	}
	for _, a := range attrs {
		fmt.Fprintf(b, "  %s%s= %s\n", a.key, strings.Repeat(" ", width-len(a.key)+1), a.value)
	}
}

// terraformBlock renders one Terraform resource block for one placement.
func terraformBlock(tv TargetVerdict, p Placement, name string, missing []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: %s (%s)\n", p.ID, p.Service, p.Kind)
	for _, m := range missing {
		fmt.Fprintf(&b, "# not derived: %s\n", m)
	}
	fmt.Fprintf(&b, "resource %s %s {\n", hclQuote(missingResourceType(tv.Target, p.Service)), hclQuote(name))
	var attrs []hclAttr
	var nested string
	switch {
	case p.Kind == "component" && (p.Service == "ecs-fargate-service" || p.Service == "ecs-fargate-worker"):
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"desired_count", strconv.Itoa(p.Instances)},
			{"launch_type", hclQuote("FARGATE")},
		}
	case p.Kind == "store" && p.Service == "rds-postgres":
		attrs = []hclAttr{
			{"identifier", hclQuote(resourceName(p.ID))},
			{"engine", hclQuote("postgres")},
			{"instance_class", "var.db_instance_class"},
		}
		if availabilityDeclared(tv) {
			attrs = append(attrs, hclAttr{"multi_az", "true"})
		}
	case p.Kind == "store" && p.Service == "elasticache-redis":
		attrs = []hclAttr{
			{"cluster_id", hclQuote(resourceName(p.ID))},
			{"engine", hclQuote("redis")},
		}
	case p.Kind == "store" && p.Service == "s3-bucket":
		// The bucket argument is named "bucket", not "name"; a generic name
		// attribute is not accepted by the provider and terraform validate
		// rejects it.
		attrs = []hclAttr{{"bucket", hclQuote(resourceName(p.ID))}}
	case p.Service == "cloud-run-service":
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"location", "var.region"},
		}
	case p.Service == "cloud-run-job":
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"location", "var.region"},
		}
		nested = "  template {\n    template {\n      containers {\n        image = var.image\n      }\n    }\n  }\n"
	case p.Service == "gcs-bucket":
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"location", "var.region"},
		}
	case p.Service == "cloud-sql-postgres":
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"database_version", "var.database_version"},
		}
		nested = "  settings {\n    tier = var.db_tier\n  }\n"
	case p.Service == "eventbridge-scheduler":
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"schedule_expression", "var.schedule_expression"},
		}
		nested = "  flexible_time_window {\n    mode = var.flexible_time_window_mode\n  }\n" +
			"  target {\n    arn      = var.scheduler_target_arn\n    role_arn = var.scheduler_role_arn\n  }\n"
	case p.Service == "cloud-scheduler-job":
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"schedule", "var.schedule_expression"},
		}
		nested = "  http_target {\n    uri = var.scheduler_uri\n  }\n"
	case p.Service == "memorystore-redis":
		attrs = []hclAttr{
			{"name", hclQuote(resourceName(p.ID))},
			{"memory_size_gb", "var.memory_size_gb"},
		}
	default:
		attrs = []hclAttr{{"name", hclQuote(resourceName(p.ID))}}
	}
	writeHCLAttrs(&b, attrs)
	b.WriteString(nested)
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
	required := map[string]bool{}
	for _, id := range ids {
		p := placementByID(tv, id)
		_, missing, err := terraformResource(tv.Target, p.Service)
		if err != nil {
			return nil, err
		}
		for _, name := range terraformRequiredVariables(tv.Target, p, missing) {
			required[name] = true
		}
	}
	requiredNames := make([]string, 0, len(required))
	for name := range required {
		requiredNames = append(requiredNames, name)
	}
	sort.Strings(requiredNames)
	for _, name := range requiredNames {
		vars.WriteString("\nvariable \"" + name + "\" {\n  type        = " + tfvVariableType(name) + "\n  description = \"" +
			tfvVariableReason(name) + "\"\n  sensitive   = " + boolLiteral(tfvVariableSensitive(name)) + "\n}\n")
	}
	return []genFile{
		{Path: "terraform/main.tf", Content: []byte(mainFile.String())},
		{Path: "terraform/variables.tf", Content: []byte(vars.String())},
	}, nil
}

// boolLiteral renders a Terraform boolean.
func boolLiteral(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// terraformRequiredVariables returns the variable names a resource of this
// target/profile service needs for required attributes the plan does not
// derive. The names are stable so a caller can fill them once.
func terraformRequiredVariables(target string, p Placement, missing []string) []string {
	switch {
	case target == "aws" && p.Service == "rds-postgres":
		return []string{"db_instance_class"}
	case target == "aws" && p.Service == "eventbridge-scheduler":
		return []string{"schedule_expression", "flexible_time_window_mode", "scheduler_target_arn", "scheduler_role_arn"}
	case target == "gcp" && p.Service == "cloud-run-job":
		return []string{"image"}
	case target == "gcp" && p.Service == "cloud-sql-postgres":
		return []string{"database_version", "db_tier"}
	case target == "gcp" && p.Service == "cloud-scheduler-job":
		return []string{"schedule_expression", "scheduler_uri"}
	case target == "gcp" && p.Service == "memorystore-redis":
		return []string{"memory_size_gb"}
	}
	return nil
}

// tfvVariableReason explains why a variable exists. It is not derived from the
// sheet; it is a required argument the generator refuses to invent.
func tfvVariableReason(name string) string {
	switch name {
	case "db_instance_class":
		return "instance class is not derived from the NFR sheet"
	case "image":
		return "container image is not derived from the NFR sheet"
	case "database_version":
		return "database version is not derived from the NFR sheet"
	case "db_tier":
		return "database tier is not derived from the NFR sheet"
	case "schedule_expression":
		return "schedule expression is not derived from the NFR sheet"
	case "flexible_time_window_mode":
		return "flexible time window mode is not derived from the NFR sheet"
	case "scheduler_target_arn":
		return "scheduler target ARN is not derived from the NFR sheet"
	case "scheduler_role_arn":
		return "scheduler role ARN is not derived from the NFR sheet"
	case "scheduler_uri":
		return "scheduler target URI is not derived from the NFR sheet"
	case "memory_size_gb":
		return "cache memory size is not derived from the NFR sheet"
	default:
		return "the plan does not derive this attribute"
	}
}

// tfvVariableType renders the Terraform type of a required variable.
func tfvVariableType(name string) string {
	switch name {
	case "memory_size_gb":
		return "number"
	default:
		return "string"
	}
}

// tfvVariableSensitive marks a variable whose value must not be printed.
func tfvVariableSensitive(name string) bool {
	switch name {
	case "db_password":
		return true
	default:
		return false
	}
}
