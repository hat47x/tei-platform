package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// terraformCategories maps the Terraform resource types this line-oriented
// subset parser knows to the asset categories the tool uses. A type outside the
// table keeps its asset with an empty category and is named in Unresolved.
var terraformCategories = map[string]string{
	"aws_ecs_service":              "compute",
	"aws_instance":                 "compute",
	"google_cloud_run_service":     "compute",
	"aws_db_instance":              "relational",
	"google_sql_database_instance": "relational",
	"aws_s3_bucket":                "object",
	"google_storage_bucket":        "object",
	"aws_elasticache_cluster":      "cache",
	"google_redis_instance":        "cache",
	"aws_lb":                       "network",
	"aws_vpc":                      "network",
	"aws_security_group":           "network",
	"google_compute_network":       "network",
	"aws_secretsmanager_secret":    "secret",
}

var (
	// terraformResourceHeader matches the resource block header the subset
	// parser recognizes: resource "TYPE" "NAME" { on one line.
	terraformResourceHeader = regexp.MustCompile(`^resource[ \t]+"([^"]+)"[ \t]+"([^"]+)"[ \t]*\{`)
	// terraformConstructHeader matches the non-resource block headers the
	// parser names in Unresolved instead of importing them as assets.
	terraformConstructHeader = regexp.MustCompile(`^(data|module|provider|variable|output|locals)[ \t]+.*\{`)
	// terraformFirstQuoted finds the first quoted string on a construct line,
	// which the parser uses as the construct's subject name.
	terraformFirstQuoted = regexp.MustCompile(`"([^"]*)"`)
)

// importTerraform reads a saved Terraform file through a deliberately
// line-oriented subset parser. It sets no Source: the caller pins the bytes it
// read. It is not an HCL parser and never claims to have read a file the way
// Terraform would: attribute values, references, expressions, heredocs and
// nested blocks are all outside what it sees.
//
// The parser never refuses unknown content. The only refusal is IMPORT_
// TERRAFORM_UNREADABLE for empty bytes, because there is nothing to scan at
// all. Unknown constructs and unknown resource types stay visible in
// Unresolved instead of being dropped silently.
func importTerraform(raw []byte) (Observation, error) {
	if len(raw) == 0 {
		return Observation{}, refuse("IMPORT_TERRAFORM_UNREADABLE", "read the Terraform file: the file is empty")
	}

	assets := make([]Asset, 0)
	unresolved := make([]Unresolved, 0)
	depth := 0
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		// A full-line comment is skipped rather than scanned: braces in it are
		// prose, not block structure.
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		if depth == 0 {
			switch {
			case terraformResourceHeader.MatchString(trimmed):
				match := terraformResourceHeader.FindStringSubmatch(trimmed)
				resourceType, name := match[1], match[2]
				assetID := resourceType + "." + name
				category, mapped := terraformCategories[resourceType]
				assets = append(assets, Asset{
					ID:       assetID,
					Type:     resourceType,
					Category: category,
					Origin:   resourceType,
				})
				if !mapped {
					unresolved = append(unresolved, Unresolved{
						Code:    "IMPORT_RESOURCE_TYPE_NOT_MAPPED",
						Subject: assetID,
						Reason:  fmt.Sprintf("resource type %s is not mapped", resourceType),
					})
				}
			case terraformConstructHeader.MatchString(trimmed):
				match := terraformConstructHeader.FindStringSubmatch(trimmed)
				keyword := match[1]
				name := keyword
				if quoted := terraformFirstQuoted.FindStringSubmatch(trimmed); quoted != nil {
					name = quoted[1]
				}
				if keyword == "module" {
					// A module block is an asset identity even though its source
					// and the resources it expands to are not read.
					assetID := "module." + name
					assets = append(assets, Asset{
						ID:       assetID,
						Type:     "module",
						Category: "",
						Origin:   "module",
					})
					unresolved = append(unresolved, Unresolved{
						Code:    "IMPORT_MODULE_SOURCE_NOT_READ",
						Subject: assetID,
						Reason:  "the module source and the resources it expands to are not read",
					})
					break
				}
				subject := keyword + "." + name
				unresolved = append(unresolved, Unresolved{
					Code:    "IMPORT_CONSTRUCT_NOT_MAPPED",
					Subject: subject,
					Reason:  fmt.Sprintf("%s construct %s is not mapped", keyword, subject),
				})
			}
		}
		depth += terraformBraceDelta(trimmed)
		if depth < 0 {
			// A stray closing brace is tolerated: the parser never fails unknown
			// content, and one unbalanced brace must not hide later resources.
			depth = 0
		}
	}

	unresolved = append(unresolved, Unresolved{
		Code:    "IMPORT_ATTRIBUTES_NOT_COMPARED",
		Subject: "file",
		Reason:  "attribute values, references, expressions and nested blocks are not read",
	})
	if len(assets) == 0 {
		unresolved = append(unresolved, Unresolved{
			Code:    "IMPORT_NO_RESOURCE_FOUND",
			Subject: "file",
			Reason:  "no resource block was found in the file",
		})
	}

	sort.SliceStable(assets, func(i, j int) bool { return assets[i].ID < assets[j].ID })
	return Observation{
		Schema:          ObservationSchema,
		Format:          "terraform",
		Assets:          assets,
		Unresolved:      unresolved,
		AuthorityLimits: AuthorityLimits,
	}, nil
}

// terraformBraceDelta returns the net number of block braces one line opens,
// counting only braces outside quoted strings and outside a trailing # or //
// comment. The line parser uses it so a brace inside a value or a comment does
// not move the block depth it tracks.
func terraformBraceDelta(line string) int {
	delta := 0
	inString := false
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch c {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '#':
			return delta
		case '/':
			if i+1 < len(line) && line[i+1] == '/' {
				return delta
			}
		case '{':
			delta++
		case '}':
			delta--
		}
	}
	return delta
}
