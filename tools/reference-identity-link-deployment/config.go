package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// configSchema is the schema name this command refuses to accept other
// documents under. A config from a different deployment must not be read as
// this one's.
const configSchema = "tei.reference.identity-link-deployment/candidate-v0"

// config is the deployment's fixed names. Everything here is a deployment
// choice made before startup; the request body never carries them.
type config struct {
	Schema string `json:"schema"`
	// Person is the orgperson directory's fixed table and column: the table
	// the person-resolution stage reads to confirm the linked person is in
	// the organization model.
	Person struct {
		Table        string `json:"table"`
		PersonColumn string `json:"personColumn"`
	} `json:"person"`
	// PersonLink is the decidedbinding ã®PersonLink store's fixed table and columns: the
	// subject → person links the person-resolution stage reads.
	PersonLink struct {
		Table         string `json:"table"`
		SubjectColumn string `json:"subjectColumn"`
		PersonColumn  string `json:"personColumn"`
	} `json:"personLink"`
}

func readConfig(path string) (config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return config{}, fmt.Errorf("the deployment config could not be read: %w", err)
	}
	var c config
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return config{}, fmt.Errorf("the deployment config is not a %s document: %w", configSchema, err)
	}
	if c.Schema == "" || c.Person.Table == "" || c.Person.PersonColumn == "" ||
		c.PersonLink.Table == "" || c.PersonLink.SubjectColumn == "" || c.PersonLink.PersonColumn == "" {
		return config{}, fmt.Errorf("the deployment config needs schema, person table/personColumn and personLink table/subjectColumn/personColumn")
	}
	return c, nil
}
