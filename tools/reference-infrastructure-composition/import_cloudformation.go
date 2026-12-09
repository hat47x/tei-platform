package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// cloudFormationCategories maps the CloudFormation resource types this importer
// knows to the asset categories the tool uses. A type outside the table keeps
// its asset with an empty category and is named in Unresolved: the importer
// does not guess what an unknown resource means.
var cloudFormationCategories = map[string]string{
	"AWS::ECS::Service":                         "compute",
	"AWS::EC2::Instance":                        "compute",
	"AWS::RDS::DBInstance":                      "relational",
	"AWS::S3::Bucket":                           "object",
	"AWS::ElastiCache::CacheCluster":            "cache",
	"AWS::ElasticLoadBalancingV2::LoadBalancer": "network",
	"AWS::EC2::VPC":                             "network",
	"AWS::EC2::SecurityGroup":                   "network",
	"AWS::SecretsManager::Secret":               "secret",
}

// cloudFormationResource is the part of one CloudFormation resource this
// importer reads. Properties are deliberately absent: the importer names
// assets, it does not compare what they are configured with.
type cloudFormationResource struct {
	Type string `json:"Type"`
}

// cloudFormationTemplate is the part of one CloudFormation template this
// importer reads. Parameters, mappings, conditions and outputs are absent for
// the same reason.
type cloudFormationTemplate struct {
	Resources map[string]cloudFormationResource `json:"Resources"`
}

// importCloudFormation reads the Resources section of one saved CloudFormation
// JSON template into an observation. It sets no Source: the caller pins the
// bytes it read. It never writes the template and never promotes the
// observation into a plan or into accepted meaning.
//
// The template is read as data only. An unreadable template, or one without a
// Resources object, is refused with IMPORT_TEMPLATE_UNREADABLE rather than
// imported as an empty observation, because "I could not read it" and "it
// declares no resource" are different facts.
func importCloudFormation(raw []byte) (Observation, error) {
	var template cloudFormationTemplate
	// A saved template may carry a UTF-8 byte-order mark; the observation
	// still covers the bytes as saved.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(raw, &template); err != nil {
		return Observation{}, refuse("IMPORT_TEMPLATE_UNREADABLE", "decode the CloudFormation template: %v", err)
	}
	if template.Resources == nil {
		return Observation{}, refuse("IMPORT_TEMPLATE_UNREADABLE", "the CloudFormation template has no Resources object")
	}

	// Resource ordering is part of the observation: two runs over the same bytes
	// must produce the same asset order, so the map keys are sorted explicitly.
	logicalIDs := make([]string, 0, len(template.Resources))
	for logicalID := range template.Resources {
		logicalIDs = append(logicalIDs, logicalID)
	}
	sort.Strings(logicalIDs)

	assets := make([]Asset, 0, len(logicalIDs))
	unresolved := make([]Unresolved, 0, len(logicalIDs)+1)
	for _, logicalID := range logicalIDs {
		resourceType := template.Resources[logicalID].Type
		category, mapped := cloudFormationCategories[resourceType]
		assets = append(assets, Asset{
			ID:       logicalID,
			Type:     resourceType,
			Category: category,
			Origin:   resourceType,
		})
		if !mapped {
			unresolved = append(unresolved, Unresolved{
				Code:    "IMPORT_RESOURCE_TYPE_NOT_MAPPED",
				Subject: logicalID,
				Reason:  fmt.Sprintf("resource type %s is not mapped", resourceType),
			})
		}
	}
	// The importer reads resource identities only. It says so unconditionally:
	// a fully mapped template must not be read as a full comparison.
	unresolved = append(unresolved, Unresolved{
		Code:    "IMPORT_ATTRIBUTES_NOT_COMPARED",
		Subject: "template",
		Reason:  "resource properties, parameters, mappings, conditions and outputs are not read",
	})

	sort.SliceStable(assets, func(i, j int) bool { return assets[i].ID < assets[j].ID })
	return Observation{
		Schema:          ObservationSchema,
		Format:          "cloudformation",
		Assets:          assets,
		Unresolved:      unresolved,
		AuthorityLimits: AuthorityLimits,
	}, nil
}
