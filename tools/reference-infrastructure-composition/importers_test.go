package main

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// importCloudFormationFixture is a small saved template. Its resources are
// deliberately not in ID order, and it carries every template section the
// observation says it does not read, so the test can show both that the
// importer sorts assets and that it names the unread sections.
const importCloudFormationFixture = `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Parameters": {
    "Environment": {"Type": "String"}
  },
  "Mappings": {
    "Regions": {"us-east-1": {"Ami": "ami-1"}}
  },
  "Conditions": {
    "IsProd": {"Fn::Equals": [{"Ref": "Environment"}, "prod"]}
  },
  "Resources": {
    "Queue": {"Type": "AWS::SQS::Queue", "Properties": {"VisibilityTimeout": 30}},
    "Db": {"Type": "AWS::RDS::DBInstance", "Properties": {"Engine": "postgres"}},
    "Assets": {"Type": "AWS::S3::Bucket", "Properties": {"BucketName": "assets"}},
    "Api": {"Type": "AWS::ECS::Service", "Properties": {"DesiredCount": 2}}
  },
  "Outputs": {
    "ApiName": {"Value": {"Ref": "Api"}}
  }
}`

// importTerraformFixture is a small saved Terraform file. It mixes mapped and
// unmapped resource types, a provider block, a module block, and a nested block
// inside a resource, so the test checks the depth tracking as well as the
// mappings.
const importTerraformFixture = `provider "aws" {}

module "x" {
  source = "./modules/x"
}

resource "aws_ecs_service" "api" {
  name = "api"
  network_configuration {
    subnets = ["subnet-1", "subnet-2"]
  }
}

resource "aws_s3_bucket" "assets" {
  bucket = "assets-bucket"
}

resource "aws_kinesis_stream" "events" {
  shard_count = 1
}
`

// importOnPremFixture is a small saved inventory. Its hosts are not in name
// order and one role is outside the table, so the test shows the sort, the
// mapping, and the unmapped-role entry together.
const importOnPremFixture = `hosts:
  - name: search
    role: search
    site: osaka
  - name: api
    role: web
    site: tokyo
  - name: db
    role: db
    site: tokyo
`

// importTestRefusal asserts that err is a *Refusal and returns it.
func importTestRefusal(t *testing.T, err error) *Refusal {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error, want a refusal")
	}
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("error %v is not a *Refusal", err)
	}
	return refusal
}

// importTestCodes returns the unresolved codes in order, so a test can assert
// a count and a sequence without pinning prose.
func importTestCodes(unresolved []Unresolved) []string {
	codes := make([]string, 0, len(unresolved))
	for _, u := range unresolved {
		codes = append(codes, u.Code)
	}
	return codes
}

// importTestSubjectsByCode returns the subjects of the entries carrying one
// code. Absent codes yield an empty list, which is itself assertable.
func importTestSubjectsByCode(unresolved []Unresolved, code string) []string {
	subjects := make([]string, 0)
	for _, u := range unresolved {
		if u.Code == code {
			subjects = append(subjects, u.Subject)
		}
	}
	return subjects
}

func TestImportCloudFormationTemplate(t *testing.T) {
	observation, err := importCloudFormation([]byte(importCloudFormationFixture))
	if err != nil {
		t.Fatalf("importCloudFormation: %v", err)
	}
	// The expected observation is written from the fixture, not derived from
	// the importer's mapping table.
	want := Observation{
		Schema: ObservationSchema,
		Format: "cloudformation",
		Assets: []Asset{
			{ID: "Api", Type: "AWS::ECS::Service", Category: "compute", Origin: "AWS::ECS::Service"},
			{ID: "Assets", Type: "AWS::S3::Bucket", Category: "object", Origin: "AWS::S3::Bucket"},
			{ID: "Db", Type: "AWS::RDS::DBInstance", Category: "relational", Origin: "AWS::RDS::DBInstance"},
			// Queue's type is not mapped: the asset is kept, its category stays
			// empty, and the type is named in Unresolved.
			{ID: "Queue", Type: "AWS::SQS::Queue", Origin: "AWS::SQS::Queue"},
		},
		Unresolved: []Unresolved{
			{Code: "IMPORT_RESOURCE_TYPE_NOT_MAPPED", Subject: "Queue", Reason: "resource type AWS::SQS::Queue is not mapped"},
			{Code: "IMPORT_ATTRIBUTES_NOT_COMPARED", Subject: "template", Reason: "resource properties, parameters, mappings, conditions and outputs are not read"},
		},
		AuthorityLimits: AuthorityLimits,
	}
	if !reflect.DeepEqual(observation, want) {
		t.Fatalf("observation =\n%#v\nwant\n%#v", observation, want)
	}
	if observation.Source != (SourcePin{}) {
		t.Fatalf("importer set Source: %#v", observation.Source)
	}
}

func TestImportCloudFormationResourceTypeMapping(t *testing.T) {
	cases := []struct {
		name           string
		resourceType   string
		wantCategory   string
		notMappedCount int
	}{
		{name: "ecs service", resourceType: "AWS::ECS::Service", wantCategory: "compute"},
		{name: "ec2 instance", resourceType: "AWS::EC2::Instance", wantCategory: "compute"},
		{name: "rds instance", resourceType: "AWS::RDS::DBInstance", wantCategory: "relational"},
		{name: "s3 bucket", resourceType: "AWS::S3::Bucket", wantCategory: "object"},
		{name: "elasticache cluster", resourceType: "AWS::ElastiCache::CacheCluster", wantCategory: "cache"},
		{name: "load balancer", resourceType: "AWS::ElasticLoadBalancingV2::LoadBalancer", wantCategory: "network"},
		{name: "vpc", resourceType: "AWS::EC2::VPC", wantCategory: "network"},
		{name: "security group", resourceType: "AWS::EC2::SecurityGroup", wantCategory: "network"},
		{name: "secret", resourceType: "AWS::SecretsManager::Secret", wantCategory: "secret"},
		{name: "unmapped", resourceType: "AWS::SQS::Queue", wantCategory: "", notMappedCount: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := fmt.Sprintf(`{"Resources":{"R":{"Type":%q}}}`, tc.resourceType)
			observation, err := importCloudFormation([]byte(raw))
			if err != nil {
				t.Fatalf("importCloudFormation: %v", err)
			}
			wantAssets := []Asset{{
				ID:       "R",
				Type:     tc.resourceType,
				Category: tc.wantCategory,
				Origin:   tc.resourceType,
			}}
			if !reflect.DeepEqual(observation.Assets, wantAssets) {
				t.Fatalf("assets = %#v, want %#v", observation.Assets, wantAssets)
			}
			notMapped := importTestSubjectsByCode(observation.Unresolved, "IMPORT_RESOURCE_TYPE_NOT_MAPPED")
			if len(notMapped) != tc.notMappedCount {
				t.Fatalf("IMPORT_RESOURCE_TYPE_NOT_MAPPED subjects = %v, want %d entry", notMapped, tc.notMappedCount)
			}
			if tc.notMappedCount > 0 && notMapped[0] != "R" {
				t.Fatalf("unmapped subject = %q, want %q", notMapped[0], "R")
			}
		})
	}
}

func TestImportCloudFormationUnreadable(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "not JSON", raw: `Resources: nope`},
		{name: "empty document", raw: ""},
		{name: "JSON null", raw: `null`},
		{name: "array at top level", raw: `[]`},
		{name: "missing Resources", raw: `{"Parameters":{"Environment":{"Type":"String"}}}`},
		{name: "Resources is null", raw: `{"Resources": null}`},
		{name: "Resources is an array", raw: `{"Resources": []}`},
		{name: "resource value is not an object", raw: `{"Resources":{"Api":"AWS::ECS::Service"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := importCloudFormation([]byte(tc.raw))
			refusal := importTestRefusal(t, err)
			if refusal.Code != "IMPORT_TEMPLATE_UNREADABLE" {
				t.Fatalf("refusal code = %q, want %q", refusal.Code, "IMPORT_TEMPLATE_UNREADABLE")
			}
		})
	}
}

func TestImportTerraformFile(t *testing.T) {
	observation, err := importTerraform([]byte(importTerraformFixture))
	if err != nil {
		t.Fatalf("importTerraform: %v", err)
	}
	if observation.Schema != ObservationSchema {
		t.Fatalf("schema = %q, want %q", observation.Schema, ObservationSchema)
	}
	if observation.Format != "terraform" {
		t.Fatalf("format = %q, want %q", observation.Format, "terraform")
	}
	if !reflect.DeepEqual(observation.AuthorityLimits, AuthorityLimits) {
		t.Fatalf("authority limits = %v, want %v", observation.AuthorityLimits, AuthorityLimits)
	}
	// The expected assets are written from the fixture. The file order is
	// ecs-service, s3-bucket, kinesis; the observation order is by ID, so the
	// sort is visible here.
	wantAssets := []Asset{
		{ID: "aws_ecs_service.api", Type: "aws_ecs_service", Category: "compute", Origin: "aws_ecs_service"},
		{ID: "aws_kinesis_stream.events", Type: "aws_kinesis_stream", Origin: "aws_kinesis_stream"},
		{ID: "aws_s3_bucket.assets", Type: "aws_s3_bucket", Category: "object", Origin: "aws_s3_bucket"},
		{ID: "module.x", Type: "module", Origin: "module"},
	}
	if !reflect.DeepEqual(observation.Assets, wantAssets) {
		t.Fatalf("assets = %#v, want %#v", observation.Assets, wantAssets)
	}
	wantCodes := []string{
		"IMPORT_CONSTRUCT_NOT_MAPPED",     // provider "aws"
		"IMPORT_MODULE_SOURCE_NOT_READ",   // module "x"
		"IMPORT_RESOURCE_TYPE_NOT_MAPPED", // aws_kinesis_stream
		"IMPORT_ATTRIBUTES_NOT_COMPARED",
	}
	if !reflect.DeepEqual(importTestCodes(observation.Unresolved), wantCodes) {
		t.Fatalf("unresolved codes = %v, want %v", importTestCodes(observation.Unresolved), wantCodes)
	}
	if subjects := importTestSubjectsByCode(observation.Unresolved, "IMPORT_CONSTRUCT_NOT_MAPPED"); !reflect.DeepEqual(subjects, []string{"provider.aws"}) {
		t.Fatalf("construct subjects = %v, want [provider.aws]", subjects)
	}
	if subjects := importTestSubjectsByCode(observation.Unresolved, "IMPORT_MODULE_SOURCE_NOT_READ"); !reflect.DeepEqual(subjects, []string{"module.x"}) {
		t.Fatalf("module subjects = %v, want [module.x]", subjects)
	}
	if subjects := importTestSubjectsByCode(observation.Unresolved, "IMPORT_RESOURCE_TYPE_NOT_MAPPED"); !reflect.DeepEqual(subjects, []string{"aws_kinesis_stream.events"}) {
		t.Fatalf("unmapped resource subjects = %v, want [aws_kinesis_stream.events]", subjects)
	}
	if observation.Source != (SourcePin{}) {
		t.Fatalf("importer set Source: %#v", observation.Source)
	}
}

// A module block is an identity-only asset: its name is read, its source and
// the resources it expands to are named as unread.
func TestImportTerraformModuleIsAnIdentityAsset(t *testing.T) {
	observation, err := importTerraform([]byte("module \"legacy_network\" {\n  source = \"./modules/network\"\n}\n"))
	if err != nil {
		t.Fatalf("importTerraform: %v", err)
	}
	if len(observation.Assets) != 1 {
		t.Fatalf("assets = %#v, want the module identity", observation.Assets)
	}
	asset := observation.Assets[0]
	if asset.ID != "module.legacy_network" || asset.Type != "module" || asset.Origin != "module" || asset.Category != "" {
		t.Fatalf("module asset = %#v", asset)
	}
	if subjects := importTestSubjectsByCode(observation.Unresolved, "IMPORT_MODULE_SOURCE_NOT_READ"); !reflect.DeepEqual(subjects, []string{"module.legacy_network"}) {
		t.Fatalf("module ceilings = %v", subjects)
	}
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_CONSTRUCT_NOT_MAPPED" {
			t.Fatalf("a module was treated as an unmapped construct: %#v", unresolved)
		}
	}
}

func TestImportTerraformEmptyFile(t *testing.T) {
	for _, raw := range [][]byte{nil, {}} {
		_, err := importTerraform(raw)
		refusal := importTestRefusal(t, err)
		if refusal.Code != "IMPORT_TERRAFORM_UNREADABLE" {
			t.Fatalf("refusal code = %q, want %q", refusal.Code, "IMPORT_TERRAFORM_UNREADABLE")
		}
	}
}

func TestImportTerraformNoResourceFound(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "whitespace only", raw: " \n\t\n"},
		{name: "provider only", raw: `provider "aws" {}`},
		{name: "comment only", raw: "# nothing to import here\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Non-empty bytes are never refused: unknown content is named in
			// Unresolved instead.
			observation, err := importTerraform([]byte(tc.raw))
			if err != nil {
				t.Fatalf("importTerraform: %v", err)
			}
			if len(observation.Assets) != 0 {
				t.Fatalf("assets = %#v, want none", observation.Assets)
			}
			noResource := importTestSubjectsByCode(observation.Unresolved, "IMPORT_NO_RESOURCE_FOUND")
			if len(noResource) != 1 {
				t.Fatalf("IMPORT_NO_RESOURCE_FOUND entries = %v, want exactly one", noResource)
			}
			attributes := importTestSubjectsByCode(observation.Unresolved, "IMPORT_ATTRIBUTES_NOT_COMPARED")
			if len(attributes) != 1 || attributes[0] != "file" {
				t.Fatalf("IMPORT_ATTRIBUTES_NOT_COMPARED subjects = %v, want [file]", attributes)
			}
		})
	}
}

func TestImportOnPremInventoryFile(t *testing.T) {
	observation, err := importOnPremInventory([]byte(importOnPremFixture))
	if err != nil {
		t.Fatalf("importOnPremInventory: %v", err)
	}
	if observation.Schema != ObservationSchema {
		t.Fatalf("schema = %q, want %q", observation.Schema, ObservationSchema)
	}
	if observation.Format != "onprem-inventory" {
		t.Fatalf("format = %q, want %q", observation.Format, "onprem-inventory")
	}
	if !reflect.DeepEqual(observation.AuthorityLimits, AuthorityLimits) {
		t.Fatalf("authority limits = %v, want %v", observation.AuthorityLimits, AuthorityLimits)
	}
	// The fixture lists search, api, db; the observation is sorted by host ID.
	wantAssets := []Asset{
		{ID: "api", Type: "web", Category: "compute", Origin: "inventory-host"},
		{ID: "db", Type: "db", Category: "relational", Origin: "inventory-host"},
		{ID: "search", Type: "search", Origin: "inventory-host"},
	}
	if !reflect.DeepEqual(observation.Assets, wantAssets) {
		t.Fatalf("assets = %#v, want %#v", observation.Assets, wantAssets)
	}
	wantCodes := []string{
		"IMPORT_ROLE_NOT_MAPPED",
		"IMPORT_INVENTORY_ATTRIBUTES_NOT_COMPARED",
	}
	if !reflect.DeepEqual(importTestCodes(observation.Unresolved), wantCodes) {
		t.Fatalf("unresolved codes = %v, want %v", importTestCodes(observation.Unresolved), wantCodes)
	}
	if subjects := importTestSubjectsByCode(observation.Unresolved, "IMPORT_ROLE_NOT_MAPPED"); !reflect.DeepEqual(subjects, []string{"search"}) {
		t.Fatalf("unmapped role subjects = %v, want [search]", subjects)
	}
	if observation.Source != (SourcePin{}) {
		t.Fatalf("importer set Source: %#v", observation.Source)
	}
}

func TestImportOnPremRoleMapping(t *testing.T) {
	cases := []struct {
		role         string
		wantCategory string
	}{
		{role: "web", wantCategory: "compute"},
		{role: "worker", wantCategory: "compute"},
		{role: "db", wantCategory: "relational"},
		{role: "storage", wantCategory: "object"},
		{role: "proxy", wantCategory: "network"},
		{role: "cache", wantCategory: "cache"},
		{role: "search", wantCategory: ""},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			raw := fmt.Sprintf("hosts:\n  - name: host-1\n    role: %s\n", tc.role)
			observation, err := importOnPremInventory([]byte(raw))
			if err != nil {
				t.Fatalf("importOnPremInventory: %v", err)
			}
			wantAssets := []Asset{{
				ID:       "host-1",
				Type:     tc.role,
				Category: tc.wantCategory,
				Origin:   "inventory-host",
			}}
			if !reflect.DeepEqual(observation.Assets, wantAssets) {
				t.Fatalf("assets = %#v, want %#v", observation.Assets, wantAssets)
			}
			wantUnmapped := 0
			if tc.wantCategory == "" {
				wantUnmapped = 1
			}
			if got := importTestSubjectsByCode(observation.Unresolved, "IMPORT_ROLE_NOT_MAPPED"); len(got) != wantUnmapped {
				t.Fatalf("IMPORT_ROLE_NOT_MAPPED subjects = %v, want %d entry", got, wantUnmapped)
			}
		})
	}
}

func TestImportOnPremHostNameEmpty(t *testing.T) {
	raw := "hosts:\n" +
		"  - name: \"\"\n" +
		"    role: web\n" +
		"  - name: \"   \"\n" +
		"    role: db\n" +
		"  - name: api\n" +
		"    role: worker\n"
	observation, err := importOnPremInventory([]byte(raw))
	if err != nil {
		t.Fatalf("importOnPremInventory: %v", err)
	}
	wantAssets := []Asset{{ID: "api", Type: "worker", Category: "compute", Origin: "inventory-host"}}
	if !reflect.DeepEqual(observation.Assets, wantAssets) {
		t.Fatalf("assets = %#v, want %#v", observation.Assets, wantAssets)
	}
	// The two nameless hosts are named by their position and skipped, not given
	// invented IDs.
	if subjects := importTestSubjectsByCode(observation.Unresolved, "IMPORT_HOST_NAME_EMPTY"); !reflect.DeepEqual(subjects, []string{"hosts[0]", "hosts[1]"}) {
		t.Fatalf("empty host name subjects = %v, want [hosts[0] hosts[1]]", subjects)
	}
	unmappedRoles := importTestSubjectsByCode(observation.Unresolved, "IMPORT_ROLE_NOT_MAPPED")
	if len(unmappedRoles) != 0 {
		t.Fatalf("skipped hosts must not also produce role entries: %v", unmappedRoles)
	}
}

func TestImportOnPremUnreadable(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "invalid YAML", raw: "hosts: ["},
		{name: "missing hosts list", raw: "other: value"},
		{name: "empty document", raw: ""},
		{name: "hosts is not a list", raw: "hosts: web"},
		{name: "host entries are not mappings", raw: "hosts:\n  - api\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := importOnPremInventory([]byte(tc.raw))
			refusal := importTestRefusal(t, err)
			if refusal.Code != "IMPORT_INVENTORY_UNREADABLE" {
				t.Fatalf("refusal code = %q, want %q", refusal.Code, "IMPORT_INVENTORY_UNREADABLE")
			}
		})
	}
}

func TestImportObservationsAreDeterministic(t *testing.T) {
	cases := []struct {
		name string
		read func([]byte) (Observation, error)
		raw  string
	}{
		{name: "cloudformation", read: importCloudFormation, raw: importCloudFormationFixture},
		{name: "terraform", read: importTerraform, raw: importTerraformFixture},
		{name: "onprem-inventory", read: importOnPremInventory, raw: importOnPremFixture},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, err := tc.read([]byte(tc.raw))
			if err != nil {
				t.Fatalf("first read: %v", err)
			}
			second, err := tc.read([]byte(tc.raw))
			if err != nil {
				t.Fatalf("second read: %v", err)
			}
			if !reflect.DeepEqual(first, second) {
				t.Fatalf("two reads of the same bytes differ:\nfirst:\n%#v\nsecond:\n%#v", first, second)
			}
			if first.Source != (SourcePin{}) {
				t.Fatalf("importer set Source: %#v", first.Source)
			}
		})
	}
}
