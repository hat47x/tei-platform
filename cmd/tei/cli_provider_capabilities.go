package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/database/realization"
)

// runProviderCapabilitiesCommand prints the table of which database-provider
// capabilities this binary composes. It is the answer a caller reads before
// attempting a provider-specific command, so an unsupported provider is an
// answer rather than a failed attempt.
func runProviderCapabilitiesCommand(outPath string) error {
	table := realization.ProviderCapabilitiesOf()
	if outPath == "" {
		writeJSON(table)
		return nil
	}
	encoded, err := json.MarshalIndent(table, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}

// providerCapabilitiesText is the human-readable form: one line per
// provider/capability pair with its support and, when unsupported, the reason.
func writeProviderCapabilitiesText(table realization.ProviderCapabilityTable) error {
	for _, row := range table.Rows {
		status := "supported"
		if !row.Supported {
			status = "unsupported: " + row.Reason
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s/%s\t%s\n", row.Provider, row.Capability, status); err != nil {
			return err
		}
	}
	return nil
}
