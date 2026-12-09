package main

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// onPremHost is one host entry in an on-prem inventory. Site is read out of the
// file but never used: it is one of the facts the observation says it did not
// compare.
type onPremHost struct {
	Name string `yaml:"name"`
	Role string `yaml:"role"`
	Site string `yaml:"site"`
}

// onPremInventory is the hosts list this importer reads. Other keys an
// operator's inventory may carry are ignored, not refused.
type onPremInventory struct {
	Hosts []onPremHost `yaml:"hosts"`
}

// onPremRoleCategories maps the inventory roles this importer knows to the
// asset categories the tool uses. A role outside the table keeps its asset with
// an empty category and is named in Unresolved.
var onPremRoleCategories = map[string]string{
	"web":     "compute",
	"worker":  "compute",
	"db":      "relational",
	"storage": "object",
	"proxy":   "network",
	"cache":   "cache",
}

// importOnPremInventory reads one saved on-prem inventory YAML file into an
// observation. It sets no Source: the caller pins the bytes it read. It never
// writes the inventory and never promotes the observation into a plan or into
// accepted meaning.
//
// Invalid YAML, or a file without a hosts list, is refused with
// IMPORT_INVENTORY_UNREADABLE: "the file does not read" is not "the inventory
// lists no host".
func importOnPremInventory(raw []byte) (Observation, error) {
	var inventory onPremInventory
	if err := yaml.Unmarshal(raw, &inventory); err != nil {
		return Observation{}, refuse("IMPORT_INVENTORY_UNREADABLE", "decode the on-prem inventory: %v", err)
	}
	if inventory.Hosts == nil {
		return Observation{}, refuse("IMPORT_INVENTORY_UNREADABLE", "the on-prem inventory has no hosts list")
	}

	assets := make([]Asset, 0, len(inventory.Hosts))
	unresolved := make([]Unresolved, 0, len(inventory.Hosts)+1)
	for index, host := range inventory.Hosts {
		if strings.TrimSpace(host.Name) == "" {
			// A host with no name cannot be an asset: there is nothing to
			// identify it by, and inventing an ID would be a guess.
			unresolved = append(unresolved, Unresolved{
				Code:    "IMPORT_HOST_NAME_EMPTY",
				Subject: fmt.Sprintf("hosts[%d]", index),
				Reason:  "host name is empty",
			})
			continue
		}
		category, mapped := onPremRoleCategories[host.Role]
		assets = append(assets, Asset{
			ID:       host.Name,
			Type:     host.Role,
			Category: category,
			Origin:   "inventory-host",
		})
		if !mapped {
			unresolved = append(unresolved, Unresolved{
				Code:    "IMPORT_ROLE_NOT_MAPPED",
				Subject: host.Name,
				Reason:  fmt.Sprintf("role %q is not mapped", host.Role),
			})
		}
	}
	// Site, sizing, reachability and ownership are all facts a reader of the
	// file might expect the observation to hold; it holds none of them.
	unresolved = append(unresolved, Unresolved{
		Code:    "IMPORT_INVENTORY_ATTRIBUTES_NOT_COMPARED",
		Subject: "inventory",
		Reason:  "site, sizing, network reachability and ownership are not read",
	})

	sort.SliceStable(assets, func(i, j int) bool { return assets[i].ID < assets[j].ID })
	return Observation{
		Schema:          ObservationSchema,
		Format:          "onprem-inventory",
		Assets:          assets,
		Unresolved:      unresolved,
		AuthorityLimits: AuthorityLimits,
	}, nil
}
