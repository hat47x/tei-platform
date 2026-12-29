package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/reportmedia"
)

// printDeliveryInquiry answers what the delivery records say about one
// unconfirmed handover.
//
// The records are read from the files the caller names: the delivery chain and
// the issuance chain are the caller's own records, and the CLI is the place
// they are read together. Both flags are required, because an inquiry about a
// handover nobody recorded would invent one.
func printDeliveryInquiry(out io.Writer, deliveryID, chainPath, issuancePath string, fail func(code, message string, exit int) (int, error)) (int, error) {
	if strings.TrimSpace(chainPath) == "" {
		return fail("INVALID_ARGUMENT", "view -report-inquiry requires -report-delivery-chain (a delivery chain file)", 2)
	}
	if strings.TrimSpace(issuancePath) == "" {
		return fail("INVALID_ARGUMENT", "view -report-inquiry requires -report-issuance-chain (an issuance chain file)", 2)
	}
	chain, err := readDeliveryChainFile(chainPath)
	if err != nil {
		return fail("VIEW_FAILED", "view -report-delivery-chain: "+err.Error(), 1)
	}
	issuances, err := readIssuanceChainFile(issuancePath)
	if err != nil {
		return fail("VIEW_FAILED", "view -report-issuance-chain: "+err.Error(), 1)
	}
	delivery, ok, err := chain.Find(deliveryID)
	if err != nil {
		return fail("VIEW_FAILED", "view -report-delivery-id: "+err.Error(), 1)
	}
	if !ok {
		return fail("VIEW_FAILED", fmt.Sprintf("view -report-delivery-id: no delivery %s is recorded", deliveryID), 1)
	}
	inquiry, err := reportmedia.InquireDelivery(chain, delivery.IssuanceID, deliveryID, issuances)
	if err != nil {
		return fail("VIEW_FAILED", err.Error(), 1)
	}
	encoded, err := json.MarshalIndent(inquiry, "", "  ")
	if err != nil {
		return fail("VIEW_FAILED", err.Error(), 1)
	}
	if _, err := out.Write(append(encoded, '\n')); err != nil {
		return 2, err
	}
	return 0, nil
}

// lookupFlagValue reads one flag's value out of the command's flag set, so the
// inquiry reads the flags the caller actually passed rather than a second
// parse. It is kept for callers that hold a flag set rather than parsed values.
func lookupFlagValue(fs *flag.FlagSet, name string) string {
	f := fs.Lookup(name)
	if f == nil {
		return ""
	}
	return f.Value.String()
}

// readDeliveryChainFile reads a delivery chain the caller recorded. The file
// is JSON as the chain's own shape serialises it.
func readDeliveryChainFile(path string) (reportmedia.DeliveryChain, error) {
	content, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return reportmedia.DeliveryChain{}, err
	}
	var chain reportmedia.DeliveryChain
	if err := json.Unmarshal(content, &chain); err != nil {
		return reportmedia.DeliveryChain{}, fmt.Errorf("the delivery chain file is not a recorded chain: %w", err)
	}
	return chain, nil
}

// readIssuanceChainFile reads an issuance chain the caller recorded.
func readIssuanceChainFile(path string) (reportmedia.IssuanceChain, error) {
	content, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return reportmedia.IssuanceChain{}, err
	}
	var issuances reportmedia.IssuanceChain
	if err := json.Unmarshal(content, &issuances); err != nil {
		return reportmedia.IssuanceChain{}, fmt.Errorf("the issuance chain file is not a recorded chain: %w", err)
	}
	return issuances, nil
}
