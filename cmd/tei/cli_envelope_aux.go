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
)

// envelopeAuxiliaryCommandDecls names the unadvertised commands whose envelope
// answer is declared here; their full grammar migration is separate.
func envelopeAuxiliaryCommandDecls() []cliCommandDecl {
	return []cliCommandDecl{
		TargetEnvelopeDecl,
		TargetReadersEnvelopeDecl,
		MigrationApplyEnvelopeDecl,
	}
}
