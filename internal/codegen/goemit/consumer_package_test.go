package goemit_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
)

// Unlike a test in the emitted package, this caller is an existing Go package.
// It can keep its own types and module while calling a generated rule directly.
const existingCaller = `package host

import (
	"math/big"
	"example.com/generated/internal/rules"
)

func QuantityStatus(quantity *big.Rat) string {
	return string(rules.CheckQuantityIsPositive(quantity))
}
`

const existingCallerTest = `package host

import (
	"math/big"
	"testing"
)

func TestQuantityStatus(t *testing.T) {
	for _, c := range []struct {
		value *big.Rat
		want string
	}{
		{nil, "undecided"},
		{big.NewRat(0, 1), "not-satisfied"},
		{big.NewRat(-1, 100), "not-satisfied"},
		{big.NewRat(1, 100), "satisfied"},
	} {
		if got := QuantityStatus(c.value); got != c.want {
			t.Fatalf("quantity %v: got %s, want %s", c.value, got, c.want)
		}
	}
}
`

// The receiving application, not the emitter, binds fields to rule arguments.
const addedRuleCaller = `package host

import (
	"math/big"
	"example.com/generated/internal/rules"
)

type Line struct {
	Quantity, UnitPrice *big.Rat
}

func LineStatus(line Line) (quantity, unitPrice string) {
	return QuantityStatus(line.Quantity), string(rules.CheckUnitPriceIsPositive(line.UnitPrice))
}
`

const addedRuleCallerTest = `package host

import (
	"math/big"
	"testing"

	"example.com/generated/internal/rules"
)

func TestAddedUnitPriceRule(t *testing.T) {
	for _, c := range []struct {
		value *big.Rat
		want string
	}{
		{nil, "undecided"},
		{big.NewRat(0, 1), "not-satisfied"},
		{big.NewRat(100, 1), "satisfied"},
	} {
		if got := string(rules.CheckUnitPriceIsPositive(c.value)); got != c.want {
			t.Fatalf("unit price %v: got %s, want %s", c.value, got, c.want)
		}
	}
}

func TestLineStatus(t *testing.T) {
	for _, c := range []struct {
		name string
		line Line
		quantity, price string
	}{
		{"zero-price", Line{big.NewRat(1, 100), big.NewRat(0, 1)}, "satisfied", "not-satisfied"},
		{"zero-quantity", Line{big.NewRat(0, 1), big.NewRat(100, 1)}, "not-satisfied", "satisfied"},
		{"missing-quantity", Line{nil, big.NewRat(100, 1)}, "undecided", "satisfied"},
		{"missing-price", Line{big.NewRat(1, 100), nil}, "satisfied", "undecided"},
		{"negative-price", Line{big.NewRat(1, 100), big.NewRat(-1, 100)}, "satisfied", "not-satisfied"},
	} {
		t.Run(c.name, func(t *testing.T) {
			q, p := LineStatus(c.line)
			if q != c.quantity || p != c.price {
				t.Fatalf("quantity=%s price=%s, want %s/%s", q, p, c.quantity, c.price)
			}
		})
	}
}
`

func TestAnExistingGoPackageCanImportAndExtendEmittedRules(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and tests an external module with the go command")
	}

	first := goemit.Emit(goemit.Input{PackageName: "rules", Rules: []goemit.Rule{quantityRule}})
	if err := first.Err(); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"host.go":      []byte(existingCaller),
		"host_test.go": []byte(existingCallerTest),
	}
	for name, content := range goemittest.Files(first) {
		files["internal/rules/"+name] = content
	}
	dir := goemittest.WriteModule(t, files)
	module, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goemittest.RunGo(t, dir, "build", "-mod=readonly", "./...")
	goemittest.RunGo(t, dir, "test", "-mod=readonly", "-count=1", "./...")

	price := positiveRule("sales.order_line.unit_price_positive", "sales.order_line.unit_price")
	second := goemit.Emit(goemit.Input{PackageName: "rules", Rules: []goemit.Rule{quantityRule, price}})
	if err := second.Err(); err != nil {
		t.Fatal(err)
	}
	for _, file := range first.Files {
		if !bytes.Equal(file.Content, second.File(file.Path)) {
			t.Fatalf("adding the price rule changed the existing generated file %s", file.Path)
		}
	}
	if len(second.Files) != len(first.Files)+1 {
		t.Fatalf("adding one rule emitted %d files, want %d", len(second.Files), len(first.Files)+1)
	}
	// This models the consumer of the emitter, not the public target or
	// publication path. The caller owns the receiving Go module.
	for name, content := range goemittest.Files(second) {
		path := filepath.Join(dir, "internal", "rules", filepath.FromSlash(name))
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "price.go"), []byte(addedRuleCaller), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "price_test.go"), []byte(addedRuleCallerTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goemittest.RunGo(t, dir, "build", "-mod=readonly", "./...")
	goemittest.RunGo(t, dir, "test", "-mod=readonly", "-count=1", "./...")

	files["go.mod"] = module
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("adding the rule changed an existing module file %s: %v", name, err)
		}
	}
}
