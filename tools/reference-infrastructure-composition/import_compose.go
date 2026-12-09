package main

import (
	"bytes"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// composeSections lists the Docker Compose sections whose declaration keys this
// importer reads as asset identities. Values under those keys are not read.
var composeSections = []string{"services", "networks", "secrets", "volumes"}

// composeAssetPrefixes names the asset ID prefix for each section. The prefix
// keeps a service and a network with the same declaration name apart.
var composeAssetPrefixes = map[string]string{
	"services": "service",
	"networks": "network",
	"secrets":  "secret",
	"volumes":  "volume",
}

// composeCategories maps a section to the asset category its declarations are
// candidates for. Volumes are deliberately unmapped: a named volume is not an
// object store, so the importer does not guess a category for it.
var composeCategories = map[string]string{
	"services": "compute",
	"networks": "network",
	"secrets":  "secret",
}

// importDockerCompose reads a saved Docker Compose file. It reads only the
// declaration keys of the services, networks, secrets and volumes sections: a
// service's image, ports, environment, build, healthcheck, deploy policy and
// dependency graph are configuration, not asset identity, and stay unread.
//
// A file with none of the four sections is refused with
// IMPORT_COMPOSE_UNREADABLE rather than imported as an empty observation,
// because "I could not find the sections" and "it declares no asset" are
// different facts.
func importDockerCompose(raw []byte) (Observation, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var document yaml.Node
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return Observation{}, refuse("IMPORT_COMPOSE_UNREADABLE", "decode the Docker Compose file: %v", err)
	}
	return readComposeDocument(&document)
}

// readComposeDocument walks the top-level mapping through yaml nodes so the
// values under the declaration keys (which may carry anchors and tags) are
// never decoded.
func readComposeDocument(document *yaml.Node) (Observation, error) {
	root := document
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return Observation{}, refuse("IMPORT_COMPOSE_UNREADABLE", "the Docker Compose file root is not a mapping")
	}
	assets := make([]Asset, 0, 16)
	unresolved := make([]Unresolved, 0, 16)
	seenSections := 0
	for i := 0; i+1 < len(root.Content); i += 2 {
		section := root.Content[i].Value
		prefix, ok := composeAssetPrefixes[section]
		if !ok {
			continue
		}
		seenSections++
		value := root.Content[i+1]
		if value.Kind != yaml.MappingNode {
			unresolved = append(unresolved, Unresolved{
				Code:    "IMPORT_COMPOSE_SECTION_UNREADABLE",
				Subject: section,
				Reason:  "the section value is not a mapping; its declarations are not read",
			})
			continue
		}
		for j := 0; j+1 < len(value.Content); j += 2 {
			name := value.Content[j].Value
			if strings.HasPrefix(name, "x-") {
				// Compose extensions are not declarations of an asset.
				continue
			}
			assetID := prefix + "." + name
			category, mapped := composeCategories[section]
			assets = append(assets, Asset{
				ID:       assetID,
				Type:     section,
				Category: category,
				Origin:   section + "/" + name,
			})
			if !mapped {
				unresolved = append(unresolved, Unresolved{
					Code:    "IMPORT_COMPOSE_VOLUME_ROLE_NOT_DERIVED",
					Subject: assetID,
					Reason:  "a named volume is not mapped to a category; it is not an object store by declaration",
				})
			}
		}
	}
	if seenSections == 0 {
		return Observation{}, refuse("IMPORT_COMPOSE_UNREADABLE",
			"the Docker Compose file has no services, networks, secrets or volumes section")
	}
	unresolved = append(unresolved, Unresolved{
		Code:    "IMPORT_COMPOSE_CONFIGURATION_NOT_READ",
		Subject: "file",
		Reason:  "images, ports, environment, build, deploy, healthcheck, command, dependency graph and extension fields are not read",
	})
	sort.SliceStable(assets, func(i, j int) bool { return assets[i].ID < assets[j].ID })
	return Observation{
		Schema:          ObservationSchema,
		Format:          "docker-compose",
		Assets:          assets,
		Unresolved:      unresolved,
		AuthorityLimits: AuthorityLimits,
	}, nil
}
