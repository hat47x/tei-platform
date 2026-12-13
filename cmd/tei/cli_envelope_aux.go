package main

// Envelope-only declarations for the unadvertised commands whose envelope
// answer is declared before their full grammar migration. They live outside
// cli_command_decl.go so the catalogue parsers (repository-plan-check's
// status coverage check reads every Name: in the declaration file) do not treat
// them as advertised catalogue commands.

var (
	TargetEnvelopeDecl = cliCommandDecl{
		Name:           "target",
		ResultEnvelope: true,
	}

	TargetReadersEnvelopeDecl = cliCommandDecl{
		Name:           "target-readers",
		ResultEnvelope: true,
	}

	MigrationApplyEnvelopeDecl = cliCommandDecl{
		Name:           "migration-apply",
		ResultEnvelope: true,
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
// answer is declared here; their full grammar migration is separate.
func envelopeAuxiliaryCommandDecls() []cliCommandDecl {
	return []cliCommandDecl{
		TargetEnvelopeDecl,
		TargetReadersEnvelopeDecl,
		MigrationApplyEnvelopeDecl,
	}
}
