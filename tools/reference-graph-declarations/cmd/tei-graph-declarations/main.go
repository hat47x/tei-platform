// Command tei-graph-declarations writes the declarations document the
// declaration-driven layouts (geo, timeline) read, from a TSV file or from a real
// PostgreSQL relation.
//
// It writes the document only. Whether the drawn point lands on the declared one
// is the layout's and the renderer's question, checked elsewhere.
//
//	tei-graph-declarations -positions-tsv positions.tsv -crs EPSG:4326 -axis-order lat-lon
//	tei-graph-declarations -dsn-env PDSN -positions-relation graph_positions -crs EPSG:4326 -axis-order lat-lon
//	tei-graph-declarations -dsn-env PDSN -instants-relation graph_instants -clock unix-seconds-utc
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"tei/tools/reference-graph-declarations"
)

func main() {
	os.Exit(run(os.Stdout, os.Stderr, os.Args[1:]))
}

func run(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("tei-graph-declarations", flag.ContinueOnError)
	fs.SetOutput(stderr)
	positionsTSV := fs.String("positions-tsv", "", "TSV file with the columns scope, kind, id, x, y")
	instantsTSV := fs.String("instants-tsv", "", "TSV file with the columns scope, kind, id, at")
	positionsRelation := fs.String("positions-relation", "", "PostgreSQL relation with the columns scope, kind, id, x, y")
	instantsRelation := fs.String("instants-relation", "", "PostgreSQL relation with the columns scope, kind, id, at")
	dsnEnv := fs.String("dsn-env", "", "name of the environment variable holding the PostgreSQL DSN (required with a relation)")
	crs := fs.String("crs", "", "coordinate reference system declared for the positions")
	axisOrder := fs.String("axis-order", "", "axis order declared for the positions (lon-lat or lat-lon)")
	clock := fs.String("clock", "", "clock declared for the instants")
	receiptOut := fs.String("receipt-out", "", "write a receipt recording what this document was made from to this path")
	verifyReceipt := fs.String("verify-receipt", "", "check a receipt against the inputs named by the other flags, instead of writing the document")
	scope := fs.String("scope", "", "scope to use for a row whose scope cell is empty")
	kind := fs.String("kind", "", "kind to use for a row whose kind cell is empty")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		return fail(stderr, "the command takes flags only; it refuses positional arguments")
	}
	if *positionsTSV != "" && *positionsRelation != "" {
		return fail(stderr, "name one positions source: -positions-tsv or -positions-relation, not both")
	}
	if *instantsTSV != "" && *instantsRelation != "" {
		return fail(stderr, "name one instants source: -instants-tsv or -instants-relation, not both")
	}
	if *positionsTSV == "" && *instantsTSV == "" && *positionsRelation == "" && *instantsRelation == "" {
		return fail(stderr, "name a source: -positions-tsv, -instants-tsv, -positions-relation or -instants-relation")
	}

	document := graphdecls.Document{
		CRS:       *crs,
		AxisOrder: *axisOrder,
		Clock:     *clock,
	}

	// The receipt names where the rows came from. One document may take positions
	// from one source and instants from another, so the receipt records both and
	// keeps only one kind when they agree.
	source := graphdecls.SourceIdentity{}
	noteSource := func(kind graphdecls.SourceKind, name string) {
		if source.Kind == "" {
			source.Kind, source.Name = kind, name
			return
		}
		if source.Kind != kind {
			// Mixed kinds are recorded as mixed: a receipt that collapsed them
			// would claim one place for rows that came from two.
			source.Kind = graphdecls.SourceKind(string(source.Kind) + "+" + string(kind))
			source.Name = source.Name + "+" + name
		}
	}

	if *positionsTSV != "" {
		noteSource(graphdecls.SourceTSV, *positionsTSV)
		file, err := os.Open(*positionsTSV)
		if err != nil {
			return fail(stderr, fmt.Sprintf("read the positions file: %v", err))
		}
		positions, err := graphdecls.ReadPositionsTSV(file, *scope, *kind)
		file.Close()
		if err != nil {
			return fail(stderr, err.Error())
		}
		document.Positions = positions
	}

	if *instantsTSV != "" {
		noteSource(graphdecls.SourceTSV, *instantsTSV)
		file, err := os.Open(*instantsTSV)
		if err != nil {
			return fail(stderr, fmt.Sprintf("read the instants file: %v", err))
		}
		instants, err := graphdecls.ReadInstantsTSV(file, *scope, *kind)
		file.Close()
		if err != nil {
			return fail(stderr, err.Error())
		}
		document.Instants = instants
	}

	if *positionsRelation != "" || *instantsRelation != "" {
		if *dsnEnv == "" {
			return fail(stderr, "a relation source needs -dsn-env naming the environment variable that holds the DSN")
		}
		dsn := os.Getenv(*dsnEnv)
		if dsn == "" {
			return fail(stderr, fmt.Sprintf("environment variable %s is empty; the command does not read a DSN from anywhere else", *dsnEnv))
		}
		if *positionsRelation != "" {
			noteSource(graphdecls.SourcePostgres, *positionsRelation)
			positions, err := graphdecls.ReadPositionsFromPostgres(dsn, *positionsRelation, *scope, *kind)
			if err != nil {
				return fail(stderr, err.Error())
			}
			document.Positions = positions
		}
		if *instantsRelation != "" {
			noteSource(graphdecls.SourcePostgres, *instantsRelation)
			instants, err := graphdecls.ReadInstantsFromPostgres(dsn, *instantsRelation, *scope, *kind)
			if err != nil {
				return fail(stderr, err.Error())
			}
			document.Instants = instants
		}
	}

	// Two runs over the same rows write the same document.
	document.Sort()

	receipt, err := graphdecls.MakeReceipt(document, source)
	if err != nil {
		return fail(stderr, err.Error())
	}
	if *verifyReceipt != "" {
		raw, err := os.ReadFile(*verifyReceipt)
		if err != nil {
			return fail(stderr, fmt.Sprintf("read the receipt: %v", err))
		}
		var recorded graphdecls.Receipt
		if err := json.Unmarshal(raw, &recorded); err != nil {
			return fail(stderr, fmt.Sprintf("parse the receipt: %v", err))
		}
		if err := graphdecls.VerifyReceipt(recorded, document, source); err != nil {
			return fail(stderr, err.Error())
		}
		fmt.Fprintln(stdout, "the receipt matches these inputs")
		return 0
	}

	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fail(stderr, fmt.Sprintf("write the document: %v", err))
	}
	if *receiptOut != "" {
		receiptRaw, err := json.MarshalIndent(receipt, "", "  ")
		if err != nil {
			return fail(stderr, fmt.Sprintf("write the receipt: %v", err))
		}
		if err := os.WriteFile(*receiptOut, append(receiptRaw, '\n'), 0o600); err != nil {
			return fail(stderr, fmt.Sprintf("write the receipt: %v", err))
		}
	}
	fmt.Fprintln(stdout, string(raw))
	return 0
}

func fail(stderr io.Writer, message string) int {
	fmt.Fprintln(stderr, message)
	return 2
}
