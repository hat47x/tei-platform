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
	// Items is read only for `kind: List`, where it wraps the documents the
	// list collects. The list's own `metadata` is not an asset.
	Items []kubernetesManifest `yaml:"items"`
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

// kubernetesListDepthLimit bounds how deep a List inside a List is followed.
const kubernetesListDepthLimit = 4

// kubernetesImportState carries the assets already named so a List can be
// expanded without duplicating an identity. The namespace is kept with the
// identity: kind and name alone are not a complete Kubernetes identity.
type kubernetesImportState struct {
	namespaces map[string]string
}

// importKubernetesManifests reads a saved multi-document Kubernetes manifest
// file. It reads `kind`, `metadata.name` and, for a `List`, the `items` the list
// wraps; everything else (spec, labels, containers, env, volumes, ingress rules,
// annotations) is not read and the observation says so. Unknown kinds,
// identity-less documents and repeated identities stay visible in Unresolved
// instead of being dropped.
func importKubernetesManifests(raw []byte) (Observation, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	observation := Observation{
		Schema:          ObservationSchema,
		Format:          "kubernetes-manifests",
		AuthorityLimits: AuthorityLimits,
	}
	state := &kubernetesImportState{namespaces: map[string]string{}}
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
		state.walk(&observation, document, fmt.Sprintf("document.%d", documents), 1)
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

// walk appends one document's facts. A List is expanded through its items; the
// expansion is bounded so a malformed or adversarial nesting cannot recurse
// without end.
func (s *kubernetesImportState) walk(observation *Observation, document kubernetesManifest, subject string, depth int) {
	kind := strings.TrimSpace(document.Kind)
	if kind == "List" {
		if depth >= kubernetesListDepthLimit {
			observation.Unresolved = append(observation.Unresolved, Unresolved{
				Code:    "IMPORT_LIST_DEPTH_LIMIT",
				Subject: subject,
				Reason:  fmt.Sprintf("List nesting exceeds the depth limit of %d", kubernetesListDepthLimit),
			})
			return
		}
		if len(document.Items) == 0 {
			observation.Unresolved = append(observation.Unresolved, Unresolved{
				Code:    "IMPORT_LIST_WITHOUT_ITEMS",
				Subject: subject,
				Reason:  "a List document has no items to expand",
			})
			return
		}
		for i := range document.Items {
			s.walk(observation, document.Items[i], fmt.Sprintf("%s.items[%d]", subject, i), depth+1)
		}
		return
	}
	name := strings.TrimSpace(document.Metadata.Name)
	if kind == "" || name == "" {
		observation.Unresolved = append(observation.Unresolved, Unresolved{
			Code:    "IMPORT_MANIFEST_IDENTITY_MISSING",
			Subject: subject,
			Reason:  "kind or metadata.name is missing",
		})
		return
	}
	assetID := kind + "." + name
	namespace := strings.TrimSpace(document.Metadata.Namespace)
	if previousNamespace, seen := s.namespaces[assetID]; seen {
		if previousNamespace != namespace {
			observation.Unresolved = append(observation.Unresolved, Unresolved{
				Code:    "IMPORT_MANIFEST_NAMESPACE_COLLISION",
				Subject: assetID,
				Reason:  "the same kind and name appear in different namespaces; kind and name alone are not a complete identity, so the repeat is not merged",
			})
			return
		}
		observation.Unresolved = append(observation.Unresolved, Unresolved{
			Code:    "IMPORT_MANIFEST_DUPLICATE_ID",
			Subject: assetID,
			Reason:  "the same kind, name and namespace appear more than once; the first is kept and the repeat is not merged",
		})
		return
	}
	s.namespaces[assetID] = namespace
	category, mapped := kubernetesCategories[kind]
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
