package main

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// kubernetesManifest is the part of one YAML document this importer reads.
// Everything else in the document is left unread and declared as such.
type kubernetesManifest struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name      string `yaml:"name"`
		Namespace string `yaml:"namespace"`
	} `yaml:"metadata"`
}

// kubernetesCategory maps the Kubernetes kinds this importer knows to the
// asset categories the tool uses. An unknown kind keeps its asset with an empty
// category and is named in Unresolved.
var kubernetesCategories = map[string]string{
	"Deployment":            "compute",
	"StatefulSet":           "compute",
	"DaemonSet":             "compute",
	"Job":                   "compute",
	"CronJob":               "compute",
	"Service":               "network",
	"Ingress":               "network",
	"PersistentVolumeClaim": "object",
	"Secret":                "secret",
}

// importKubernetesManifests reads a saved multi-document Kubernetes manifest
// file. It reads `kind` and `metadata.name` only: spec, labels, containers,
// env, volumes, ingress rules and annotations are not read, and the
// observation says so. Unknown kinds and documents without an identity stay
// visible in Unresolved instead of being dropped.
func importKubernetesManifests(raw []byte) (Observation, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	observation := Observation{
		Schema:          ObservationSchema,
		Format:          "kubernetes-manifests",
		AuthorityLimits: AuthorityLimits,
	}
	documents := 0
	for {
		var document kubernetesManifest
		err := decoder.Decode(&document)
		if err == io.EOF {
			break
		}
		if err != nil {
			return Observation{}, refuse("IMPORT_MANIFESTS_UNREADABLE", "decode Kubernetes manifests: %v", err)
		}
		documents++
		kind := strings.TrimSpace(document.Kind)
		name := strings.TrimSpace(document.Metadata.Name)
		if kind == "" || name == "" {
			observation.Unresolved = append(observation.Unresolved, Unresolved{
				Code:    "IMPORT_MANIFEST_IDENTITY_MISSING",
				Subject: fmt.Sprintf("document.%d", documents),
				Reason:  "kind or metadata.name is missing",
			})
			continue
		}
		if kind == "List" {
			// A Kubernetes List wraps several objects; this importer does not
			// expand it and does not invent the wrapped objects.
			observation.Unresolved = append(observation.Unresolved, Unresolved{
				Code:    "IMPORT_LIST_KIND_NOT_READ",
				Subject: kind + "." + name,
				Reason:  "List objects are not expanded by this importer",
			})
			continue
		}
		category, mapped := kubernetesCategories[kind]
		assetID := kind + "." + name
		observation.Assets = append(observation.Assets, Asset{
			ID:       assetID,
			Type:     kind,
			Category: category,
			Origin:   kind,
		})
		if !mapped {
			observation.Unresolved = append(observation.Unresolved, Unresolved{
				Code:    "IMPORT_KIND_NOT_MAPPED",
				Subject: assetID,
				Reason:  fmt.Sprintf("Kubernetes kind %s is not mapped", kind),
			})
		}
	}
	if documents == 0 {
		return Observation{}, refuse("IMPORT_MANIFESTS_UNREADABLE", "the file has no YAML document")
	}
	observation.Unresolved = append(observation.Unresolved, Unresolved{
		Code:    "IMPORT_MANIFEST_ATTRIBUTES_NOT_COMPARED",
		Subject: "file",
		Reason:  "spec, labels, containers, env, volumes, ingress rules and annotations are not read",
	})
	sort.SliceStable(observation.Assets, func(i, j int) bool { return observation.Assets[i].ID < observation.Assets[j].ID })
	return observation, nil
}
