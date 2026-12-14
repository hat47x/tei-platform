package etlbatchslice

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// RateTable is the conversion table this slice applies, read from a declared
// Data instead of a Go literal.
//
// The design's §W1 tests require the rate table's effective date, source digest
// and business period to be fixed independently of the code, and require an
// undeclared currency to be refused rather than converted at zero. A map in the
// source would satisfy the refusal but not the "which bytes did this run use"
// question, so the table carries its own Source revision and business period.
type RateTable struct {
	// BaseCurrency is the currency amounts are converted into.
	BaseCurrency string
	// FiscalYear and MonthSequence are the business period the run applies.
	// They are inputs, not "now": a run does not read the clock to decide which
	// rate applies (design §W1: 実行時刻からrate適用日を推測しない).
	FiscalYear    int
	MonthSequence int
	// SourceRevision is the digest of the rate file's bytes.
	SourceRevision string
	// Quality is the declared quality gate's answer over the rate rows, when
	// the caller asked for it (ReadRateTableWithQuality). It is nil for the
	// plain ReadRateTable, and a reader must not read a nil as "the table was
	// checked": only the field's own answer speaks.
	Quality *QualityResult
	// Rows is the declared table, sorted by currency.
	Rows []RateRow
}

// RateRow is one declared conversion rate.
type RateRow struct {
	Currency      string
	BaseCurrency  string
	FiscalYear    int
	MonthSequence int
	Rate          *big.Rat
	// Row is the 1-based line in the rate file, so a refusal can name the row
	// without quoting its value.
	Row int
}

// ratesVersionOf names a set of rate rows by their content. Two tables with the
// same rows have the same version, so a run's recorded version is checkable
// against the bytes it says it used.
func ratesVersionOf(inputDigest string, table RateTable) string {
	var builder strings.Builder
	builder.WriteString("tei.reference.etl-batch-slice.rates/v0\n")
	builder.WriteString(table.BaseCurrency + "\n")
	fmt.Fprintf(&builder, "%d/%d\n", table.FiscalYear, table.MonthSequence)
	builder.WriteString(inputDigest + "\n")
	for _, row := range table.Rows {
		fmt.Fprintf(&builder, "%s\t%d\t%d\t%s\n", row.Currency, row.FiscalYear, row.MonthSequence, row.Rate.RatString())
	}
	return sourceindex.Fingerprint([]byte(builder.String()))
}

// RateFor returns the declared rate for a currency in the run's business period.
// A currency with no row in that period is an error, never a zero: the design's
// N-01 requires an undeclared currency to be refused.
func (t RateTable) RateFor(currency string) (*big.Rat, error) {
	for _, row := range t.Rows {
		if row.Currency != currency {
			continue
		}
		if row.FiscalYear != t.FiscalYear || row.MonthSequence != t.MonthSequence {
			// The currency is declared, but not for this period: that is a
			// different refusal from an unknown currency and must not be
			// silently served by another period's rate.
			return nil, &ErrUnsupported{
				What:   "rate-period",
				Detail: fmt.Sprintf("%s has no rate for %d/%d", currency, t.FiscalYear, t.MonthSequence),
			}
		}
		return row.Rate, nil
	}
	return nil, &ErrUnsupported{What: "currency", Detail: "no rate declared for " + currency}
}

// ReadRateTable reads a TSV rate file through the declared RateRow Data.
//
// The header must name every attribute the Data declares and nothing else, a
// duplicate business key is refused, and an unparsable value is refused with its
// row number. The table's business period comes from opts, never from the file,
// so a run cannot pick a period by editing the input.
func ReadRateTable(data *semantic.Data, types map[string]semantic.Type, input []byte, opts RateOptions) (RateTable, error) {
	table, _, err := readRateTableInner(data, types, input, opts)
	return table, err
}

// ReadRateTableWithQuality reads the conversion table and evaluates the
// declared positive rules of the rate Data over the same one Read, so the
// table's rows are judged by the same gate the input rows go through.
//
// The rule must exist: a Workspace whose rate Data declares no positive rule
// over the attribute this path requires is refused here, so a missing
// declaration can never let a zero rate through ("宣言漏れでゼロが通る構成には
// しない"). A row the gate refuses is refused with the rule's own answer beside
// it, and the three-valued result rides on the table for the run record.
func ReadRateTableWithQuality(world namespaceSource, data *semantic.Data, types map[string]semantic.Type, input []byte, opts RateOptions) (RateTable, error) {
	table, reading, err := readRateTableInner(data, types, input, opts)
	if err != nil {
		return RateTable{}, err
	}
	ruleIDs := RuleIDsOf(world, data)
	if len(ruleIDs) == 0 {
		return RateTable{}, fmt.Errorf("the conversion table's Data %s declares no positive quality rule: the rate path requires one, so a missing declaration cannot let a zero rate through", data.ID)
	}
	quality, err := Quality(world, data, ruleIDs, reading)
	if err != nil {
		return RateTable{}, fmt.Errorf("evaluate the conversion table's declared quality rules: %w", err)
	}
	table.Quality = &quality
	return table, nil
}

// readRateTableInner is ReadRateTable's body, which also returns the reading so
// the quality variant can evaluate the declared rules over the same one Read
// instead of reading the file twice.
func readRateTableInner(data *semantic.Data, types map[string]semantic.Type, input []byte, opts RateOptions) (RateTable, Reading, error) {
	if opts.FiscalYear <= 0 || opts.MonthSequence <= 0 {
		return RateTable{}, Reading{}, fmt.Errorf("the rate table's business period is required: fiscal year and month sequence")
	}
	if opts.BaseCurrency == "" {
		return RateTable{}, Reading{}, fmt.Errorf("the rate table's base currency is required")
	}
	reading, err := Read(data, types, input, ReadOptions{})
	if err != nil {
		return RateTable{}, Reading{}, err
	}
	if reading.Completeness != VComplete {
		return RateTable{}, Reading{}, fmt.Errorf("the rate table could not be read to its end")
	}
	if len(reading.Findings) > 0 {
		codes := make([]string, 0, len(reading.Findings))
		for _, finding := range reading.Findings {
			codes = append(codes, finding.Code)
		}
		return RateTable{}, Reading{}, fmt.Errorf("the rate table does not match its declaration: %s", strings.Join(unique(codes), ", "))
	}
	if len(reading.Outcomes) > 0 {
		for _, outcome := range reading.Outcomes {
			if outcome.Status != OutcomeOK {
				return RateTable{}, Reading{}, fmt.Errorf("rate row %d is %s: %s",
					outcome.Row, outcome.Status, strings.Join(outcome.Codes, ", "))
			}
		}
	}
	table := RateTable{
		BaseCurrency:   opts.BaseCurrency,
		FiscalYear:     opts.FiscalYear,
		MonthSequence:  opts.MonthSequence,
		SourceRevision: reading.SourceRevision,
		Rows:           []RateRow{},
	}
	for _, row := range reading.Rows {
		currency := row.Cell("currency")
		fiscalYear := row.Cell("fiscal_year")
		monthSequence := row.Cell("month_sequence")
		rate := row.Cell("rate")
		base := row.Cell("base_currency")
		if !currency.Present || !fiscalYear.Present || !monthSequence.Present || !rate.Present || !base.Present {
			return RateTable{}, Reading{}, fmt.Errorf("rate row %d has an absent value", row.Row)
		}
		value, ok := parseDecimal(rate.Raw)
		if !ok {
			return RateTable{}, Reading{}, fmt.Errorf("rate row %d has a rate that is not a decimal", row.Row)
		}
		year, ok := new(big.Int).SetString(fiscalYear.Raw, 10)
		if !ok {
			return RateTable{}, Reading{}, fmt.Errorf("rate row %d has a fiscal year that is not an integer", row.Row)
		}
		month, ok := new(big.Int).SetString(monthSequence.Raw, 10)
		if !ok {
			return RateTable{}, Reading{}, fmt.Errorf("rate row %d has a month sequence that is not an integer", row.Row)
		}
		table.Rows = append(table.Rows, RateRow{
			Currency:      currency.Raw,
			BaseCurrency:  base.Raw,
			FiscalYear:    int(year.Int64()),
			MonthSequence: int(month.Int64()),
			Rate:          value,
			Row:           row.Row,
		})
	}
	if len(table.Rows) == 0 {
		return RateTable{}, Reading{}, fmt.Errorf("the rate table has no rows")
	}
	for _, row := range table.Rows {
		if row.BaseCurrency != table.BaseCurrency {
			return RateTable{}, Reading{}, fmt.Errorf("rate row %d converts into %s, not the declared base %s",
				row.Row, row.BaseCurrency, table.BaseCurrency)
		}
		if row.Rate.Sign() <= 0 {
			return RateTable{}, Reading{}, fmt.Errorf("rate row %d is not a positive rate", row.Row)
		}
	}
	sort.Slice(table.Rows, func(i, j int) bool { return table.Rows[i].Currency < table.Rows[j].Currency })
	return table, reading, nil
}

// RateOptions are the inputs that decide which rate period a run applies. They
// are explicit so a run's period is a recorded input, not the wall clock.
type RateOptions struct {
	BaseCurrency  string
	FiscalYear    int
	MonthSequence int
}
