package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"gopkg.in/yaml.v3"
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
// template into an observation. JSON and YAML templates are both accepted: many
// saved templates use YAML, and the importer reads only logical IDs and types
// either way. It never writes the template and never promotes the observation
// into a plan or into accepted meaning.
//
// The template is read as data only. An unreadable template, or one without a
// Resources object, is refused with IMPORT_TEMPLATE_UNREADABLE rather than
// imported as an empty observation, because "I could not read it" and "it
// declares no resource" are different facts.
func importCloudFormation(raw []byte) (Observation, error) {
	// A saved template may carry a UTF-8 byte-order mark; the observation still
	// covers the bytes as saved.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	resources, err := cloudFormationResources(raw)
	if err != nil {
		return Observation{}, err
	}

	// Resource ordering is part of the observation: two runs over the same bytes
	// must produce the same asset order, so the keys are sorted explicitly.
	logicalIDs := make([]string, 0, len(resources))
	for logicalID := range resources {
		logicalIDs = append(logicalIDs, logicalID)
	}
	sort.Strings(logicalIDs)

	assets := make([]Asset, 0, len(logicalIDs))
	unresolved := make([]Unresolved, 0, len(logicalIDs)+1)
	for _, logicalID := range logicalIDs {
		resourceType := resources[logicalID]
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

// cloudFormationResources returns the logical-ID -> type table of one template.
// JSON is tried first; YAML is a superset of JSON but its node walk also
// tolerates CloudFormation's intrinsic-function tags, so both syntaxes reach the
// same table.
func cloudFormationResources(raw []byte) (map[string]string, error) {
	var template cloudFormationTemplate
	if err := json.Unmarshal(raw, &template); err == nil {
		if template.Resources == nil {
			return nil, refuse("IMPORT_TEMPLATE_UNREADABLE", "the CloudFormation template has no Resources object")
		}
		table := make(map[string]string, len(template.Resources))
		for logicalID, resource := range template.Resources {
			table[logicalID] = resource.Type
		}
		return table, nil
	}
	table, yamlErr := yamlCloudFormationResources(raw)
	if yamlErr != nil {
		return nil, refuse("IMPORT_TEMPLATE_UNREADABLE", "decode the CloudFormation template as JSON or YAML: %v", yamlErr)
	}
	return table, nil
}

// yamlCloudFormationResources reads the Resources mapping through yaml nodes so
// that tags such as !Ref and !GetAtt in property values do not need to be
// decoded. Only the Resources keys and each resource's Type scalar are read.
func yamlCloudFormationResources(raw []byte) (map[string]string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	node := &document
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the template root is not a mapping")
	}
	var resourcesNode *yaml.Node
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == "Resources" {
			resourcesNode = node.Content[i+1]
			break
		}
	}
	if resourcesNode == nil {
		return nil, fmt.Errorf("the template has no Resources object")
	}
	if resourcesNode.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the Resources value is not a mapping")
	}
	table := make(map[string]string, len(resourcesNode.Content)/2)
	for i := 0; i+1 < len(resourcesNode.Content); i += 2 {
		logicalID := resourcesNode.Content[i].Value
		resource := resourcesNode.Content[i+1]
		if resource.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("resource %s is not a mapping", logicalID)
		}
		resourceType := ""
		for j := 0; j+1 < len(resource.Content); j += 2 {
			if resource.Content[j].Value == "Type" {
				resourceType = resource.Content[j+1].Value
				break
			}
		}
		table[logicalID] = resourceType
	}
	return table, nil
}
