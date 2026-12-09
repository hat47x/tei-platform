package main

import (
	"strings"
	"testing"
)

// The full-coverage sheet exercises every profile service, so this test fixes
// the resource types the generator emits for each of them.
func TestTerraformCoversEveryProfileService(t *testing.T) {
	plan := composeFixture(t, "full-coverage.sheet.json")
	aws := string(fileWithPath(t, mustFiles(t, plan, "aws", "terraform"), "terraform/main.tf").Content)
	for _, want := range []string{
		`resource "aws_ecs_service" "cov_web"`,
		`resource "aws_ecs_service" "cov_worker"`,
		`resource "aws_scheduler_schedule" "cov_scheduler"`,
		`resource "aws_db_instance" "cov_db"`,
		`resource "aws_s3_bucket" "cov_objects"`,
		`resource "aws_elasticache_cluster" "cov_cache"`,
	} {
		if !strings.Contains(aws, want) {
			t.Fatalf("aws full-coverage configuration lacks %q", want)
		}
	}
	gcp := string(fileWithPath(t, mustFiles(t, plan, "gcp", "terraform"), "terraform/main.tf").Content)
	for _, want := range []string{
		`resource "google_cloud_run_service" "cov_web"`,
		`resource "google_cloud_run_v2_job" "cov_worker"`,
		`resource "google_cloud_scheduler_job" "cov_scheduler"`,
		`resource "google_sql_database_instance" "cov_db"`,
		`resource "google_storage_bucket" "cov_objects"`,
		`resource "google_redis_instance" "cov_cache"`,
	} {
		if !strings.Contains(gcp, want) {
			t.Fatalf("gcp full-coverage configuration lacks %q", want)
		}
	}
}

// Every variable the full-coverage configuration references must be declared,
// with the type terraform validate accepted.
func TestTerraformFullCoverageVariablesAreDeclared(t *testing.T) {
	plan := composeFixture(t, "full-coverage.sheet.json")
	cases := []struct {
		target string
		names  []string
	}{
		{"aws", []string{"db_instance_class", "schedule_expression", "flexible_time_window_mode", "scheduler_target_arn", "scheduler_role_arn"}},
		{"gcp", []string{"image", "database_version", "db_tier", "schedule_expression", "scheduler_uri", "memory_size_gb"}},
	}
	for _, c := range cases {
		main := string(fileWithPath(t, mustFiles(t, plan, c.target, "terraform"), "terraform/main.tf").Content)
		vars := string(fileWithPath(t, mustFiles(t, plan, c.target, "terraform"), "terraform/variables.tf").Content)
		for _, name := range c.names {
			if !strings.Contains(vars, `variable "`+name+`"`) {
				t.Fatalf("%s variables.tf does not declare %s", c.target, name)
			}
		}
		for _, name := range terraformVariableReferences(main) {
			if !strings.Contains(vars, `variable "`+name+`"`) {
				t.Fatalf("%s references var.%s without a declaration", c.target, name)
			}
		}
		if strings.Contains(vars, `variable "memory_size_gb"`) && !strings.Contains(vars, `type        = number`) {
			t.Fatalf("memory_size_gb must be declared as a number")
		}
	}
}
