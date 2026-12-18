package main

// Declarations for the unadvertised commands whose envelope answer and grammar
// are declared here. They live outside cli_command_decl.go so the catalogue
// parsers (repository-plan-check's status coverage check reads every Name: in
// the declaration file) do not treat them as advertised catalogue commands.
//
// The flags are the ones their own FlagSet accepts; P0-6 added the target
// verification flags and this convergence declares them so the command
// catalogue, `commands -all` and completion expose the same grammar the
// command parses.

var (
	TargetEnvelopeDecl = cliCommandDecl{
		Name:                    "target",
		Effect:                  "write",
		Required:                []string{"-workspace", "-out (and -module with -build)"},
		SelfParsedRequiredFlags: []string{"workspace", "out"},
		SelfParsedOptionalFlags: []string{
			"module", "rule", "build", "replace", "reader", "atomic", "no-checkout",
			"verify", "plan", "place", "require-closure", "verify-examples",
			"target", "source-inventory", "generator-lock",
		},
		RepeatableFlags: []string{"-rule"},
		ResultEnvelope:  true,
	}

	TargetReadersEnvelopeDecl = cliCommandDecl{
		Name:                    "target-readers",
		Effect:                  "read-only",
		Required:                []string{"-workspace"},
		SelfParsedRequiredFlags: []string{"workspace"},
		ResultEnvelope:          true,
	}

	MigrationApplyEnvelopeDecl = cliCommandDecl{
		Name:     "migration-apply",
		Effect:   "write",
		Required: []string{"-plan, or -workspace with -version; -confirm always names the database"},
		SelfParsedOptionalFlags: []string{
			"plan", "dsn", "apply", "allow-destructive", "confirm", "workspace",
			"instance", "application", "alias", "version",
		},
		RepeatableFlags: []string{"-allow-destructive"},
		ResultEnvelope:  true,
	}

	// collectionSaveCommandDecl declares the business-data save entrance main
	// added (#8095, #8096 A5). It is unadvertised: it writes business data
	// through a derived operation and is not part of the read-only discovery
	// contract, but its grammar belongs to the command system so help,
	// completion and `commands -all` name the flags it reads.
	collectionSaveCommandDecl = cliCommandDecl{
		Name:                    "collection-save",
		Effect:                  "write",
		Required:                []string{"-workspace", "-operation", "-record (JSON object: parent key attributes, replacement detail set, detail_digest)"},
		Optional:                []string{"-application (optional because the operation ID names it)", "-receipts (confirmed-result table; required when the capability declares receipt required)"},
		SelfParsedRequiredFlags: []string{"workspace", "operation", "record"},
		SelfParsedOptionalFlags: []string{"application", "receipts"},
		ResultEnvelope:          true,
	}

	// dslCommandDecl is the typed surface of the P0-4 DSL reference command.
	// It is deliberately unadvertised (text output, no JSON contract); the
	// command catalogue still carries its grammar so help, completion and the
	// command catalogue can name the flags without a second list.
	dslCommandDecl = cliCommandDecl{
		Name:                    "dsl",
		Effect:                  "read-only",
		Required:                []string{"-file or -workspace (some modes also need -script, -rows or -decide)"},
		SelfParsedOptionalFlags: []string{"file", "workspace", "namespace", "rows", "decide", "script", "project", "project-native", "project-examples"},
		RepeatableFlags:         []string{"-file"},
	}
)

// unadvertisedCommandDecls names the commands whose declarations do not
// participate in the v0 discovery catalogue but do carry a grammar.
func unadvertisedCommandDecls() []cliCommandDecl {
	return []cliCommandDecl{
		collectionSaveCommandDecl,
		dslCommandDecl,
		TargetEnvelopeDecl,
		TargetReadersEnvelopeDecl,
		MigrationApplyEnvelopeDecl,
	}
}

// allCommandDecls is the declaration side of the whole dispatch surface: the
// catalogue's 58 records plus the unadvertised declarations that are not in it.
func allCommandDecls() []cliCommandDecl {
	out := append([]cliCommandDecl(nil), declaredCommandDecls()...)
	out = append(out, unadvertisedCommandDecls()...)
	return out
}

// envelopeAuxiliaryCommandDecls names the unadvertised commands whose envelope
// answer is declared here.
func envelopeAuxiliaryCommandDecls() []cliCommandDecl {
	return []cliCommandDecl{
		collectionSaveCommandDecl,
		TargetEnvelopeDecl,
		TargetReadersEnvelopeDecl,
		MigrationApplyEnvelopeDecl,
	}
}
