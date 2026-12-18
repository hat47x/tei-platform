package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"tei/internal/documentdraft"
	"tei/internal/operations"
)

// acceptedCommands is the single list of command names the CLI dispatches.
// The usage line and the unknown-command rejection both read it, so a name
// that cannot be dispatched is not advertised, and a name that is advertised
// is not reported as an unknown command.
var acceptedCommands = []string{
	"collection-save",
	"application-release-compatibility",
	"adoption-plan",
	"ael",
	"application-api",
	"artifact-status",
	"artifacts",
	"business-procedure",
	"change-classification",
	"command-catalog",
	"commands",
	"completion",
	"consumer-impact",
	"data-linkage",
	"database-compatibility",
	"database-reconcile",
	"db-call",
	"db-callables",
	"db-introspect",
	"db-measure",
	"db-realization-plan",
	"dsl",
	"dbcheck",
	"decide",
	"decisions",
	"deployment-abort",
	"deployment-pause",
	"deployment-provider-plan",
	"deployment-ready-commands",
	"deployment-reconcile",
	"deployment-record-attempt",
	"deployment-recovery",
	"deployment-resume",
	"deployment-retry",
	"deployment-simulate",
	"deployment-start",
	"deployment-start-recovery",
	"deployment-status",
	"external-candidates",
	"external-call",
	"external-contract",
	"external-utilization",
	"event-envelope",
	"desired-schema",
	"graph",
	"grants",
	"index",
	"init",
	"inspect",
	"integration-surface",
	"inspect-rule-dependencies",
	"issue-grant",
	"knowledge-context",
	"knowledge-data-design-candidate-review",
	"knowledge-qualify",
	"knowledge-review-disclose",
	"knowledge-review-handoff",
	"knowledge-review-plan",
	"migration-apply",
	"migration-fingerprint",
	"model",
	"notebook",
	"normalize-postgres-plan",
	"observed-index",
	"okf-bundle",
	"operation-api",
	"operation-contract",
	"operation-dialogue",
	"operation-dialogue-index",
	"operation-dialogue-session",
	"operation-form",
	"application-screen",
	"operations",
	"operations-manual",
	"operations-timeline",
	"project-index",
	"rule-constraint-plan",
	"run-plan",
	"periods",
	"plan-migration",
	"provider-capabilities",
	"rea-evidence",
	"recipes",
	"release-graph",
	"scenario",
	"schema-diff",
	"self-build",
	"settings-sheets",
	"messages",
	"shell",
	"solution-release-graph",
	"source-index",
	"standard-bindings",
	"three-element",
	"trace",
	"type-storage",
	"target",
	"target-readers",
	"test-cases",
	"validate",
	"version",
	"view",
	"workbench-model",
	"workspace-files",
	"world",
	"relation-query",
	"rename-plan",
}

// helperDispatchedCommands are handled by helper functions whose command
// name is checked inside the helper or by a result-envelope predicate, so a
// literal `command ==` search in main.go does not see them.
var helperDispatchedCommands = []string{
	"requirements",
	"plugin-lock",
	"plugin-lock-status",
	"settings-status",
	"lifecycle-status",
	"source-status",
	"plugin-resolve",
	"plugin-runtime-plan",
	"plugin-inventory",
	"plugin-plan",
	"plugin-plan-recheck",
	"plugin-package-sign",
	"plugin-package-verify",
	"plugin-trust-directory",
	"plugin-revocation-list",
	"plugin-package-adoption",
	"plugin-package-switch",
	"plugin-catalog-search",
	"plugin-package-conformance",
	"plugin-dependency-closure",
	"plugin-package-materialize",
	"plugin-version-compatibility",
	"plugin-dependency-coupling",
	"plugin-candidate-set",
}

func init() {
	acceptedCommands = append(acceptedCommands, helperDispatchedCommands...)
}

// usageText describes the command grammar without naming options, because
// every command has its own flags.
// writeFlagHelp renders one FlagSet the way `-h` shows it. `wanted` filters the
// names when the caller has an allowlist; nil means every flag is part of the
// grammar.
func writeFlagHelp(out *strings.Builder, fs *flag.FlagSet, command string, wanted map[string]bool) {
	fs.VisitAll(func(f *flag.Flag) {
		if wanted != nil && !wanted[f.Name] {
			return
		}
		placeholder, usage := flag.UnquoteUsage(f)
		line := "  -" + f.Name
		if placeholder != "" {
			line += " " + placeholder
		}
		fmt.Fprintf(out, "%s\n", line)
		if usage != "" {
			fmt.Fprintf(out, "    \t%s\n", usage)
		}
		if values, ok := valueSets(command)[f.Name]; ok {
			fmt.Fprintf(out, "    \tvalues: %s\n", strings.Join(values, ", "))
		}
		if value, ok := valueDefaults(command)[f.Name]; ok {
			fmt.Fprintf(out, "    \tdefault: %s\n", value)
		}
	})
}

// selfBuildHelpFlags holds both grammars the command accepts. It is built from
// the §4 FlagSet so the two cannot drift, and adds the primitive-only flags that
// the §4 form does not register.
func selfBuildHelpFlags() *flag.FlagSet {
	var scratch selfBuildOuterArgs
	outer := newSelfBuildOuterFlagSet(&scratch)
	fs := flag.NewFlagSet("self-build", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	outer.VisitAll(func(f *flag.Flag) {
		fs.Var(f.Value, f.Name, f.Usage)
	})
	fs.String("child-arg-file", "", "JSON array of child arguments in a file")
	fs.String("artifact", "", "path the child writes its artifact to (no-clobber)")
	fs.String("claimed-self", "", "digest this binary claims about itself; compared with the running image")
	return fs
}

// isEntryHelp reports whether argv is asking the CLI as a whole to explain
// itself: no command yet, one of the spellings the flag package answers.
func isEntryHelp(args []string) bool {
	if len(args) != 2 {
		return false
	}
	switch args[1] {
	case "-h", "-help", "--help", "help":
		return true
	}
	return false
}

// entryHelpText answers "what is this tool and what is safe to try first".
// The bare command list alone answered neither, so a first-time reader had to
// guess which of the commands are read-only. `tei commands` knows that for the
// read-only set, so this text points there instead of duplicating a list that
// would drift (#6612).
func entryHelpText() string {
	var out strings.Builder
	out.WriteString(usageText() + "\n")
	out.WriteString("\n")
	out.WriteString("Run a command with `-h` to read its own flags, for example:\n")
	out.WriteString("  tei validate -h\n")
	out.WriteString("\n")
	out.WriteString("`tei commands` lists the read-only commands this CLI advertises,\n")
	out.WriteString("with each one's required flags and output shape.\n")
	out.WriteString("\n")
	out.WriteString("`tei command-catalog` lists every command this binary dispatches,\n")
	out.WriteString("with its namespace, verb, output contract and exit-code table.\n")
	out.WriteString("\n")
	out.WriteString("`tei completion bash|zsh|fish|powershell` prints a completion script\n")
	out.WriteString("generated from that catalogue.\n")
	out.WriteString("\n")
	out.WriteString("`tei help <namespace>` lists the commands of one namespace, for example\n")
	out.WriteString("`tei help plugin`.\n")
	out.WriteString("\n")
	out.WriteString("The catalogue's namespace/verb spelling is accepted too: `tei plugin lock`\n")
	out.WriteString("is the same command as `tei plugin-lock`. The flat name stays the wire name.\n")
	out.WriteString("\n")
	out.WriteString("To start a new workspace from a template, run `tei init -h`.\n")
	out.WriteString("\n")
	out.WriteString("For how to write TEI source (which declarations exist and where they belong),\n")
	out.WriteString("see docs/syntax-reference.md and docs/README.md in the TEI repository,\n")
	out.WriteString("using the documentation for the version of this CLI.\n")
	out.WriteString("\n")
	out.WriteString("A command name this CLI does not dispatch is refused.\n")
	return out.String()
}

func usageText() string {
	return "usage: tei <" + strings.Join(acceptedCommands, "|") + "> [options]"
}

// isAcceptedCommand reports whether the first argv element is a command the
// CLI dispatches. It does not validate a command's flags or its inputs.
func isAcceptedCommand(name string) bool {
	for _, accepted := range acceptedCommands {
		if name == accepted {
			return true
		}
	}
	return false
}

// rejectUnknownCommand reports a name the CLI does not dispatch, in the same
// form whether or not a -workspace or -world flag follows it.
func rejectUnknownCommand(name string, errOut interface{ Write([]byte) (int, error) }) {
	fmt.Fprintf(errOut, "unknown command %q\n%s\n", name, usageText())
}

// helpText describes one command's flags. `-h` and `-help` ask the CLI to
// explain itself, so answering with INVALID_ARGUMENT and exit 2 made the most
// ordinary exploration look like a mistake (#3185).
//
// The shared FlagSet holds every command's flags, so printing all of them
// would answer a different question than the one asked. When the command has
// an advertised flag list, only those flags are described; otherwise the text
// names the command and points at `tei commands` rather than dumping the
// others' flags.
func helpText(fs *flag.FlagSet, command string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "usage: tei %s [options]\n", command)
	allowed, ok := selectedReadOnlyFlagAllowlist[command]
	if !ok {
		if command == "model catalog" {
			// model catalog parses its own FlagSet, so it is not in the shared
			// allowlist. Its two flags are the whole grammar it accepts.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -namespace string\n    \toptional exact semantic namespace ID\n")
			return out.String()
		}
		if command == "model locate" {
			// model locate parses its own FlagSet too; these five flags are its
			// whole grammar.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -subject-kind string\n    \texact subject kind from model catalog entries[].subject.kind\n")
			fmt.Fprintf(&out, "  -subject-id string\n    \texact subject ID\n")
			fmt.Fprintf(&out, "  -limit int\n    \tmaximum entries per list (children, siblings); default %d, at most %d\n", operations.LocationDefaultLimit, operations.LocationMaxLimit)
			fmt.Fprintf(&out, "  -expected-fingerprint string\n    \tsnapshot fingerprint an earlier read returned; fails when the World or Source Index changed\n")
			return out.String()
		}
		if command == "model search" {
			// model search parses its own FlagSet; the listing is derived from
			// the same one the parser uses, so a flag cannot be described here
			// and refused there (#3943).
			fs := flag.NewFlagSet("model search", flag.ContinueOnError)
			modelSearchFlags(fs)
			writeFlagHelp(&out, fs, command, nil)
			// The hit is evidence, so the listing says what it searched and what
			// it did not: a line belongs to the nearest preceding declaration of
			// the searched kinds, and a Source with no indexed declaration is
			// not searched at all. An empty hit list therefore is not "this text
			// appears nowhere".
			fmt.Fprintf(&out, "\neach hit carries the subject, the workspace-relative Source, the 1-based line and\nthat line as written, so a match can be opened instead of trusted. A line is\nattributed to the nearest preceding declaration among the searched kinds; a line\nbefore the first declaration of a Source, and a Source with no indexed\ndeclaration, are not searched (result.coverage).\nresult.kindCounts counts the hits per kind, not the matching subjects: it is\nresult.total broken down by kind, so its counts sum to result.total. A term one\nsubject writes on three lines is three hits and one subject.\nresult.subjectCount is the number of distinct subjects in the whole answer (the\nlength of result.subjects), so a page cut by -limit that shows one subject's\nlines is never read as the whole subject answer, and result.total is never read\nas a subject count.\nresult.distinctSubjectsOmitted is the number of distinct subjects among the\nmatches this page does not return, counted from those matches rather than\ninferred from the paging numbers.\nresult.subjects lists each matching subject once, with where it first matched and\nhow many of its lines matched (result.subjects[].matchCount), and is not cut by\n-limit, so \"which subjects declare this\" is read there rather than by removing\nthe repeats from result.hits.\n")
			return out.String()
		}
		if command == "model overview" {
			// model overview parses its own FlagSet; three flags are its grammar.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -limit int\n    \tmaximum sections listed; totals still cover every section; default %d, at most %d\n", operations.OverviewDefaultLimit, operations.OverviewMaxLimit)
			fmt.Fprintf(&out, "  -expected-fingerprint string\n    \tsnapshot fingerprint an earlier read returned; fails when the World or Source Index changed\n")
			// A section count is not a count of everything the workspace declares:
			// the sections mirror the model catalog (#4128). Say so here, where a
			// designer looks before reading the number.
			fmt.Fprintf(&out, "\nsections mirror the model catalog roots. The response's sectionScope names\nthe kinds the catalog covers, the declared kinds it does not, and which of those\n`inspect` can still read by name, so a section count is never a count of every\ndeclaration and a missing section never means a missing declaration.\n")
			return out.String()
		}
		if command == "model document-draft" {
			// model document-draft parses its own FlagSet; these flags are its
			// whole grammar.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -document-kind string\n    \tdocument kind: %s\n", strings.Join(documentdraft.SupportedDocumentKinds(), "|"))
			fmt.Fprintf(&out, "  -subject-kind string\n    \texact subject kind: %s\n", strings.Join(documentdraft.SupportedElementKinds(), "|"))
			fmt.Fprintf(&out, "  -subject-id string\n    \texact subject ID\n")
			fmt.Fprintf(&out, "  -relation-id string\n    \toptional exact semantic-relation ID declared by the subject\n")
			fmt.Fprintf(&out, "  -application string\n    \texact application ID; required by %s\n", documentdraft.DocumentKindCRUDTable)
			fmt.Fprintf(&out, "  -frozen\n    \tpin the draft to the model revision it is read at (a fixed delivery)\n")
			fmt.Fprintf(&out, "  -section string\n    \telement a %s chapter is about: <kind>:<id>[@<relation-id>]; repeatable, in chapter order\n", documentdraft.DocumentKindSpecification)
			fmt.Fprintf(&out, "  -model string\n    \tpath to a three-element analysis model JSON; required by %s\n", documentdraft.DocumentKindThreeElementDiagram)
			fmt.Fprintf(&out, "  -title string\n    \toptional document title\n")
			fmt.Fprintf(&out, "\n%s takes -subject-kind and -subject-id. %s takes -application instead and\nrefuses both element selectors. %s takes -section (repeatable, in chapter order) and\nrefuses both. %s takes -model (a three-element analysis model JSON) and reads no\nWorkspace. -frozen pins any of them. The result is a derived read-only\nprojection: saving the document it produces is not TEI model ingestion and not\nAccepted Meaning.\n",
				documentdraft.DocumentKindElementExplanation, documentdraft.DocumentKindCRUDTable,
				documentdraft.DocumentKindSpecification, documentdraft.DocumentKindThreeElementDiagram)
			return out.String()
		}
		if command == "model document-reconcile" {
			// model document-reconcile parses its own FlagSet; two flags are its
			// grammar.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -draft string\n    \tpath to the stored draft JSON\n")
			fmt.Fprintf(&out, "\nthe comparison is read-only. It names which occurrences need\nreconfirmation and never updates the draft, the document or a Source.\n")
			return out.String()
		}
		if command == "init" {
			// init is dispatched but deliberately absent from the read-only
			// discovery catalogue: it writes files, so a read-only list is the
			// wrong place to advertise it (#6612 C). Its flags are stated
			// here, and the shapes it writes are the shipped templates.
			fmt.Fprintf(&out, "  -template string\n    \tworkspace template: minimal|with-database|with-plugin (default minimal)\n")
			fmt.Fprintf(&out, "  -out string\n    \tdirectory to create; it must not exist yet\n")
			fmt.Fprintf(&out, "\nwrites the template's files and nothing else: no database is contacted, no\nSource is accepted and nothing is validated. Validate what it wrote with\n`tei validate -workspace <out>`; the three templates all validate as shipped.\n")
			return out.String()
		}
		if command == "db-introspect" {
			// db-introspect is dispatched but deliberately absent from the
			// read-only discovery catalog, so it cannot carry an allowlist
			// entry; the flags it reads are stated here (#3943).
			//
			// -snapshot-out and -database are stated because a caller has to
			// find them: the observation they produce is what plan-migration
			// reads, and without them the handoff needs a shell redirection
			// (whose encoding the producer does not control) and an
			// observation that names no Database definition.
			//
			// -observed reads one saved snapshot file instead of a database,
			// so an external developer can re-read an observation they saved
			// earlier without connecting to the database again (#6961). It
			// requires -semantic or -semantic-source, refuses -snapshot-out
			// and -database (the saved path writes to stdout only and keeps
			// the saved provenance), and is exclusive with -provider/-dsn.
			fmt.Fprintf(&out, "  -provider string\n    \tdatabase provider: postgres|sqlite\n")
			fmt.Fprintf(&out, "  -dsn string\n    \tdatabase connection string\n")
			fmt.Fprintf(&out, "  -database string\n    \tthe Database definition this observation belongs to; plan-migration compares it with the plan's database\n")
			fmt.Fprintf(&out, "  -snapshot-out string\n    \twrite the observed snapshot here instead of stdout\n")
			fmt.Fprintf(&out, "  -observed string\n    \tread one saved physical schema snapshot JSON (from an earlier -snapshot-out) instead of connecting to a database; requires -semantic or -semantic-source, and refuses -snapshot-out, -database, -provider and -dsn\n")
			fmt.Fprintf(&out, "  -semantic\n    \tconvert the physical schema to a TEI semantic namespace\n")
			fmt.Fprintf(&out, "  -semantic-source\n    \trender the semantic projection as Workspace source text; implies -semantic\n")
			fmt.Fprintf(&out, "\nreads the tables, columns, keys and foreign keys of one database and answers them as a\nphysical schema snapshot. The snapshot is not accepted meaning, and reading a database\nis not adopting it as a model: this command changes nothing. With -observed, the saved\nsnapshot is re-read without contacting any database, and the provenance names the file\nrather than a live read.\n")
			return out.String()
		}
		if command == "type-storage" {
			// type-storage is dispatched but deliberately absent from the
			// read-only discovery catalogue, so it cannot carry an allowlist
			// entry and "run `tei commands`" would point at a list without it.
			// Its flags are stated here, and its response shape is the same
			// question the catalogue answers for the listed commands.
			fmt.Fprintf(&out, "  -std-type string\n    \tone standard type (std.date, std.money, ...) to show instead of the whole correspondence\n")
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory; with it, the answer proposes a storage for every declared attribute\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the answer here instead of stdout\n")
			fmt.Fprintf(&out, "\nthe answer is read-only: it states which storage types carry which standard\nmeaning, which pairs `tei validate` refuses, and what storage this program would\npropose. A proposal is an answer to a database owner, not a changed column, and\na pair validation is silent about is not evidence that the meaning survives.\n")
			return out.String()
		}
		if command == "database-reconcile" {
			// database-reconcile is dispatched but absent from the read-only
			// discovery catalog, so its flags are stated here. The optional
			// -observation is what lets the compatibility verdict answer
			// whether existing rows need writing; without it the verdict stays
			// unknown rather than claiming compatibility.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -database string\n    \tdatabase canonical ID\n")
			fmt.Fprintf(&out, "  -provider string\n    \tdatabase provider: postgres|sqlite\n")
			fmt.Fprintf(&out, "  -actual string\n    \tactual physical schema snapshot JSON\n")
			fmt.Fprintf(&out, "  -history string\n    \tnormalized migration history JSON\n")
			fmt.Fprintf(&out, "  -observation string\n    \tPostgreSQL schema observation JSON whose existing-row counts answer the data question\n")
			return out.String()
		}
		if command == "change-classification" {
			// change-classification reads the same two snapshot files
			// schema-diff reads plus one optional observation file, and it is
			// dispatched but deliberately absent from the read-only discovery
			// catalog alongside schema-diff, so its flags are stated here.
			fmt.Fprintf(&out, "  -desired string\n    \tdesired physical schema JSON\n")
			fmt.Fprintf(&out, "  -actual string\n    \tactual physical schema snapshot JSON\n")
			fmt.Fprintf(&out, "  -observation string\n    \tPostgreSQL schema observation JSON whose existing-row counts answer the data question; without it those answers stay undetermined\n")
			return out.String()
		}
		if command == "desired-schema" {
			// desired-schema is dispatched but deliberately absent from the
			// read-only discovery catalog, so it has no allowlist entry and
			// "run `tei commands`" points at a list that does not contain it.
			// Its three flags are stated here (#5485).
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -database string\n    \tdatabase canonical ID\n")
			fmt.Fprintf(&out, "  -provider string\n    \tdatabase provider: postgres|sqlite\n")
			fmt.Fprintf(&out, "  -format string\n    \tjson for the schema snapshot, sql for the statements that create it (default \"json\")\n")
			return out.String()
		}
		if command == "dbcheck" {
			// dbcheck is dispatched but deliberately absent from the read-only
			// discovery catalog, so it cannot carry an allowlist entry; the one
			// flag it reads is stated here instead of dumping the shared set
			// (#3943).
			fmt.Fprintf(&out, "  -dsn string\n    \tdbcheck: PostgreSQL DSN (defaults to TEI_TEST_POSTGRES_DSN)\n")
			return out.String()
		}
		if command == "operation-api" || command == "application-api" ||
			command == "operation-contract" || command == "operation-form" ||
			command == "integration-surface" {
			// These are dispatched but absent from the read-only discovery
			// catalogue, so they carry no allowlist entry and the fallback
			// below would answer with a pointer to a page that omits them.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			if command == "integration-surface" {
				fmt.Fprintf(&out, "  -application string\n    \toptional application canonical ID; narrows the rules to the namespaces it uses\n")
			} else {
				fmt.Fprintf(&out, "  -application string\n    \tapplication canonical ID\n")
			}
			if command == "operation-api" || command == "operation-contract" || command == "operation-form" {
				fmt.Fprintf(&out, "  -operation string\n    \tderived operation ID (for example order_entry.update.sales.order)\n")
			}
			fmt.Fprintf(&out, "  -out string\n    \twrite the document here instead of stdout\n")
			if command == "integration-surface" {
				fmt.Fprintf(&out, "\nthe projection is read-only and derived from the declared `effect-rule`s. It names\nwhich capability raises which effect, at which stage, and through which capability.\nIt does NOT derive a destination, payload format, credential, retry rule,\nidempotency key or delivery receipt: an effect rule declares what runs around a\ncapability, not how a third party is reached. A local commit is not an external\nreceipt, and the projection grants no authority to call anything.\n")
				return out.String()
			}
			fmt.Fprintf(&out, "\nthe projection is read-only and derived from the operation contract. `operation-api` and\n`application-api` write an OpenAPI-shaped document whose request and response schemas\nare derived; they do NOT derive an HTTP path, verb, status code, media type or\nsecurity scheme, so `paths` is empty and every operation states `not-derived`.\nA business outcome named `conflict` is a business refusal, not an HTTP 409.\nThe document is not a deployment, a conformance claim or Owner meaning acceptance.\n")
			return out.String()
		}
		if command == "target" {
			// The command parses its own FlagSet, so the listing is derived from
			// the same FlagSet that parses the arguments. The prose after it
			// states what the command does not do, because a generation that
			// wrote files could be mistaken for a deployed application or an
			// accepted meaning.
			var args targetCLIArgs
			writeFlagHelp(&out, targetFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nreads the Workspace, lowers the rules the target can realize, and writes the\ngenerated application with the input record and the manifest beside it. The input\nrecord names what the generation read; the manifest names the files it wrote\nand the change from the previously published generation.\n\nwith -build the application is compiled and its dependency closure is recorded\nbeside it. The closure names the toolchain, the module and the sources the build\nread, and states what it does not fix: the standard library beyond its reported\nversion, the compiler's internal tools and the build environment.\n\nthis command lowers rules and writes files. It does not accept meaning, grant\npermission to run anything, or replace a published generation whose files a\nperson changed after they were written unless -replace says so.\n")
			return out.String()
		}
		if command == "target-readers" {
			// The command parses its own FlagSet, so the listing is derived from
			// the same FlagSet that parses the arguments.
			var args targetReadersArgs
			writeFlagHelp(&out, targetReadersFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nlists the readers a Workspace declares: each ID, the query it reads, the\ndatabase it belongs to, the inputs it takes and the Attributes it fills.\n`tei target -reader` takes one of these IDs.\n\n`tei target` refuses a generation that finds more than one fitting reader and\nnames the candidates; this command answers what those candidates are, without\nopening the Workspace's files by hand.\n\nlisting what a Workspace declares does not choose one, does not prove the SQL\nruns against a database, and is not Owner acceptance.\n")
			return out.String()
		}
		if command == "external-call" {
			// Dispatched but absent from the read-only discovery catalogue:
			// this command sends a request, so a read-only list is the wrong
			// place to advertise it. Its flags are stated here.
			fmt.Fprintf(&out, "  -document string\n    \tpath to the external API document; it is read, never fetched\n")
			fmt.Fprintf(&out, "  -binding string\n    \tBinding JSON naming the base URL, credential env name, timeout, idempotency header and lookup\n")
			fmt.Fprintf(&out, "  -operation string\n    \tMETHOD:/path or operationId the document declares\n")
			fmt.Fprintf(&out, "  -input string\n    \trequest body field as name=value; repeatable; complex values need -request\n")
			fmt.Fprintf(&out, "  -request string\n    \tJSON object sent as the whole body instead of -input\n")
			fmt.Fprintf(&out, "  -path-param string\n    \tpath parameter as name=value; repeatable\n")
			fmt.Fprintf(&out, "  -query-param string\n    \ta declared query parameter as name=value; repeatable\n")
			fmt.Fprintf(&out, "  -idempotency-key string\n    \tthe key sent in the binding's idempotency header; required by -lookup and -rerun\n")
			fmt.Fprintf(&out, "  -journal string\n    \tappend one attempt record here and read prior attempts from it\n")
			fmt.Fprintf(&out, "  -lookup\n    \tinquire about the attempt with -idempotency-key instead of sending the operation\n")
			fmt.Fprintf(&out, "  -rerun\n    \tsend the same operation with the same key, after checking the journal's prior attempt\n")
			fmt.Fprintf(&out, "  -dry-run\n    \tbuild and report the request without contacting the host\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the result document here instead of only to stdout\n")
			fmt.Fprintf(&out, "\nthe document supplies the operation, its declared types and response schemas. The\nbinding supplies what the document does not: base URL, a credential read from an\nenvironment variable (never a value), timeout, idempotency header, lookup path.\nInput is converted to the declared types; a number keeps the caller's digits.\nA 2xx response is not proof the external effect happened: externalEffect is always\nunknown, result inquiry and replay are separate operations, and the journal's\nprior attempt decides whether a rerun may be sent. A response that does not\nconform to the declared schema exits 1; a pre-send refusal exits 2.\n")
			return out.String()
		}
		if command == "external-utilization" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -document string\n    \tpath to the external API document; it is read, never fetched\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the projection here instead of stdout\n")
			fmt.Fprintf(&out, "\nstates what consuming one imported external operation would require: the method and\npath the document declares, and on top of that a base URL, a credential, a transport,\na timeout, a retry rule and an idempotency key that no declaration states. Each gap\nis reported as not-derived with the reason it is missing.\nA blocking gap (base URL, credential) means the fragment can never be called; the\nother four make a call unspecified rather than impossible.\nNothing here builds a request, contacts a host or reads a credential.\n")
			return out.String()
		}
		if command == "external-contract" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -document string\n    \tpath to the external API document; it is read, never fetched\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the projection here instead of stdout\n")
			fmt.Fprintf(&out, "\nreads one external OpenAPI document and states what it declares: each path/method\npair, its path/query/header parameters, its request and response schemas by status\ncode, and the security schemes it names. What the reader could not map is listed\nwith a reason rather than dropped.\nReading a document is NOT accepting it: a parsed schema is not Accepted Meaning, a\ndeclared endpoint is not a currently callable Provider, and nothing here fetches,\nauthenticates or sends a request.\n")
			return out.String()
		}
		if command == "data-linkage" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -application string\n    \toptional application canonical ID; narrows the answer to that application\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the projection here instead of stdout\n")
			fmt.Fprintf(&out, "\nstates how an application's data is linked to the databases that hold it: which alias\nreaches which Data, under which contract, through which table, and what the contract\ndeclares as writable. A Data no alias stores is named rather than dropped.\nWhat the declaration does NOT say — which Provider is selected, which host serves it,\nwhether it is reachable — is stated as not-derived. Nothing here connects or reads.\n")
			return out.String()
		}
		if command == "db-callables" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -catalog-schema string\n    \toptional schema name; narrows the catalog listing to that schema\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the answer here instead of stdout\n")
			fmt.Fprintf(&out, "\nlists the functions and procedures a real PostgreSQL database currently holds,\nread-only and without executing any of them. Each entry carries the catalog's\nargument and result text, volatility, whether it returns a rowset, and the\nrealization form a declaration would use. The DSN comes from TEI_DB_CALL_PG_DSN.\nThe listing is discovery, not acceptance: an object that looks similar is still\nbound to a Contract Query only by an explicit realization declaration and its\nmapping.\n")
			return out.String()
		}
		if command == "db-call" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -database string\n    \tdatabase ID the Contract Query belongs to\n")
			fmt.Fprintf(&out, "  -query string\n    \tQuery name to call\n")
			fmt.Fprintf(&out, "  -provider string\n    \tdatabase provider; this binary composes PostgreSQL only (default postgres)\n")
			fmt.Fprintf(&out, "  -input-json string\n    \tJSON object of Contract Query inputs; type and nullability come from the declaration\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the answer here instead of stdout\n")
			fmt.Fprintf(&out, "\ncalls one declared PostgreSQL database-function realization through the same\nSQL runner and result mapping the product read path uses, inside a server-enforced\nread-only transaction. The DSN comes from TEI_DB_CALL_PG_DSN, not from the Workspace.\nThe answer lists the rows the function returned; it does not prove the function body,\nits grant coverage or its semantics.\n")
			return out.String()
		}
		if command == "db-measure" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -database string\n    \tdatabase ID the Contract Query belongs to\n")
			fmt.Fprintf(&out, "  -query string\n    \tQuery name to measure\n")
			fmt.Fprintf(&out, "  -provider string\n    \tDatabase provider; PostgreSQL only (default postgres)\n")
			fmt.Fprintf(&out, "  -input-json string\n    \tJSON object of Contract Query inputs\n")
			fmt.Fprintf(&out, "  -expected-rows string\n    \tJSON array of independent Expected rows (attribute to value); required\n")
			fmt.Fprintf(&out, "  -dataset-digest string\n    \tdigest naming the dataset the rows came from; required\n")
			fmt.Fprintf(&out, "  -workload-digest string\n    \tdigest naming the workload; required\n")
			fmt.Fprintf(&out, "  -samples int\n    \ttimed samples per form (default 30)\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the measurement answer here instead of stdout\n")
			fmt.Fprintf(&out, "  -records-dir string\n    \twrite one measurement record JSON per form here; db-realization-plan -measurement reads them directly\n")
			fmt.Fprintf(&out, "\nmeasures every execution form the Workspace declares exactly once for one Contract\nQuery on a real PostgreSQL database, inside a read-only transaction. Every\nsample is checked against the caller-supplied independent Expected rows before\nits duration is kept. Records share dataset, workload and Expected digests so a\nlater comparison has one basis; no form is declared faster here.\n")
			return out.String()
		}
		if command == "db-realization-plan" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -database string\n    \toptional database canonical ID; narrows the answer to that database\n")
			fmt.Fprintf(&out, "  -query string\n    \toptional query name, or a full database/contract/query identity\n")
			fmt.Fprintf(&out, "  -provider string\n    \toptional database provider; narrows the answer to that provider\n")
			fmt.Fprintf(&out, "  -measurement string\n    \toptional declared measurement record JSON; repeatable, attached by full identity\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the projection here instead of stdout\n")
			fmt.Fprintf(&out, "\nstates, for each declared Contract Query and provider, which realization forms exist\n(native SQL, stored procedure, database function), which one a caller must select, and\nwhy any other candidate is not selectable. A rejected candidate carries its reason;\na plan never falls back to another form or provider.\nThis is a declaration-level plan: no connection is opened, no procedure or function is\ncalled, no SQL runs, and no performance is measured. A callable form is reported as\ndeclared-not-executable while this binary composes no callable executor, and an\nunbound contract revision is not read as current.\nA callable candidate also carries the call text this binary would render for it\n(named arguments, placeholders, no values), or the reason it cannot render one yet.\nRendering the call text is not executing it.\nA supplied -measurement record is an observation declared elsewhere; it is attached to\nits exact identity (target, provider, form and callable object) and never averaged\nacross datasets or workloads. Without a matching record the candidate says\nunmeasured, and a record no candidate matches is listed as unmatched.\n")
			return out.String()
		}
		if command == "external-candidates" {
			var args externalCandidatesCLIArgs
			writeFlagHelp(&out, externalCandidatesCLIFlags(&args), command, nil)
			return out.String()
		}
		if command == "event-envelope" {
			// Dispatched but absent from the read-only discovery catalogue, so
			// the fallback below would point at a page that omits it.
			fmt.Fprintf(&out, "  -workspace string\n    \tTEI workspace directory\n")
			fmt.Fprintf(&out, "  -application string\n    \toptional application canonical ID; narrows the answer to that application\n")
			fmt.Fprintf(&out, "  -out string\n    \twrite the projection here instead of stdout\n")
			fmt.Fprintf(&out, "\nreads the hooks an application's patterns declare and states what each one produces,\nwhich capability runs it and what it reads to decide. What the declaration does NOT\nsay — channel, endpoint, media type, credential, delivery confirmation — is stated\nas not-derived rather than guessed.\nDeclaring an event is not delivering it: nothing here publishes, subscribes or grants\npermission to send.\n")
			return out.String()
		}
		if command == "self-build" {
			// self-build is dispatched but deliberately absent from the
			// read-only discovery catalog, so "run `tei commands`" would point
			// at a list that does not contain it (#3414 §4.5).
			//
			// Two forms share this name: the §4 workspace form and the primitive
			// -child/-artifact form (§4.6). The text is derived from one FlagSet
			// holding both grammars, so a flag added to either form appears here
			// without a second edit — restating them by hand is what left the
			// catalog flags missing from -h.
			writeFlagHelp(&out, selfBuildHelpFlags(), command, nil)
			return out.String()
		}
		if command == "operations-timeline" {
			// The command parses its own FlagSet before the shared one exists, so
			// the listing is derived from the same FlagSet that parses the
			// arguments. The prose after it states the three things a reader
			// cannot infer from the flags: what an unnamed record means, that the
			// cross-record order is unknown, and that a diagnosed state is an
			// answer rather than an exit code.
			var args operationsTimelineArgs
			writeFlagHelp(&out, operationsTimelineFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nevery record is optional and at least one must be named. A record that was not\nnamed is reported as not-supplied, which is not the same as an empty record: it\nmeans nothing was asked about it.\n\n-operation-log reads a different shape: the reference operation log is one JSON\narray, not JSON Lines, and its events are numbered by entry rather than by\nphysical line. It is the one record that carries both a business operation's\nrequest and the effect the executor reported.\n\nnone of the named records records when a decision was made, so the order inside\none record is its own order and the order between two records is unknown. The\nresult states this in timeline.ordering rather than leaving the field order to be\nread as a chronology.\n\na diagnosed state is an answer, not a process failure: a refusal and an unknown\neffect exit 0, a partial read exits 1, and an argument error exits 2.\n")
			return out.String()
		}
		if command == "deployment-status" {
			// The command parses its own FlagSet, so the listing is derived from the
			// same FlagSet that parses the arguments. The prose after it states what
			// the command does not do, because a status read that looked like a
			// health check would be a claim its inputs cannot support.
			var args deploymentStatusArgs
			writeFlagHelp(&out, deploymentStatusFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nthe read is derived: it joins the durable run, the environment declaration and\nthe routing between them, and writes nothing. A ready action that resolves to no\nexecutor, or to more than one, is reported as a configuration defect rather than\na failed deployment: nothing ran and the fix is in the declaration.\n\nwith -current the run's last observation is compared with a fresh one, and the\ndifferences are reported one by one. A database or application that disappeared is\ndrift, not 'nothing to compare': comparing only the keys both sides have would call\na removed database unchanged. A run that recorded no observation has no baseline,\nand every facet is reported as unobserved rather than as equal. The comparison\ndoes not decide whether a difference is an incident.\n\nthe same read derives remediation candidates from the run's own declared command\nactions: a candidate exists only when the run's plan declares a command whose target\nmatches what the run recorded. No inverse action, database creation, or action the\nrun never declared is invented; every other difference is reported as notDerived\nwith the declaration fact that leaves it without a candidate. A candidate is a\nproposal, not a dispatch: nothing is executed or authorized, and whether an executor\nwould treat the run's idempotency key as a new attempt is not established.\n\nstatus.unchecked names what this read did not verify: whether a bound executor is\nreachable, whether a provider answers, and whether the recorded observation is\nstill current. An exit code of 0 means the declaration and the run were read, not\nthat the environment is healthy; a caller that wants to fail on an unconfigured\nenvironment reads configuration.gaps.\n\nwith -plugin-lock the run's pinned plugin lock and runtime policy are compared with\nthe fingerprints the current declaration resolves. A moved pin makes the run's\ncontinuation refused by the deployment commands, so a would-be dispatch, reconcile\nor resume step becomes start-new-run: a new run under the current declaration is\nthe next explicit decision. Recovery steps are not overridden because a recovery\nrun may bind another implementation set. pinRemediation states one candidate (start\na new deployment run) or the fact that leaves a difference without one; the read\nstarts and resumes nothing, and a matching pin is not permission to resume.\n")
			return out.String()
		}
		if command == "artifact-status" {
			// artifact-status parses its own FlagSet, so the listing is derived
			// from the same FlagSet that parses the arguments. The prose says
			// what the comparison can and cannot establish, because a matching
			// manifest is not a publication and not a consumer read.
			var args artifactStatusArgs
			writeFlagHelp(&out, artifactStatusFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nthe read is derived: it derives the current artifact set from the Workspace,\nreads the manifest a previous `tei artifacts -out` wrote, and states the differences.\nA published artifact whose file is missing or whose bytes differ is named; a file\nthe current derivation does not name is named too. It writes nothing and publishes\nnothing.\n\nthe same read derives one repair candidate, republishing the current set, only when\nthe current derivation recorded no consistency findings, its manifest is complete,\nand no two artifacts want the same output file name. Every other difference names\nthe current-set fact that blocks republishing. A candidate is a proposal: it is not\nauthorization, and a successful publish is not verified here.\n\ncomparison.note and remediation.unchecked name what the read did not establish:\nwhether a consumer serves the published directory, whether files a consumer already\ncopied were updated, and whether republishing succeeds. Status `current` means the\ncompared sets agree, not that the publication or its consumers are healthy.\n")
			return out.String()
		}
		if command == "plugin-lock-status" {
			// plugin-lock-status parses its own FlagSet, so the listing is derived
			// from the same FlagSet that parses the arguments. The prose says what
			// the comparison cannot establish, because a matching lock is not a
			// host state observation.
			var args pluginLockStatusArgs
			writeFlagHelp(&out, pluginLockStatusFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nthe read is derived: it compares a recorded Plugin Lock with the selection the\ncurrent declaration resolves to for one environment. The current side uses the\nsame scoped resolution that issues locks, so the comparison and lock issuance\nagree about what the declaration selects. It issues no lock, load no plugin, and\nwrites nothing.\n\nthe same read derives one repair candidate, issuing a new lock, only when the current\ndeclaration resolves. Every other difference names why a lock issued now would\nrecord no current pins. A candidate is a proposal: it is not authorization, and\nissuing a lock writes a configuration that is not verified here.\n\nstatus `current` means the lock and the current selection agree, not that a host\nloaded or enabled the pins. unchecked names what the read did not establish: host\nloading, package existence, and whether a deployment run pinned to the old lock\nwould accept a new one.\n")
			return out.String()
		}
		if command == "lifecycle-status" {
			// lifecycle-status parses its own FlagSet, so the listing is derived
			// from the same FlagSet that parses the arguments. The prose states
			// that the read rolls the domains up and does not run them periodically.
			var args lifecycleStatusArgs
			writeFlagHelp(&out, lifecycleStatusFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nthe read runs only the lifecycle domains whose inputs are all supplied:\ndeployment (with -environment, optionally -run/-current/-plugin-lock), artifact\n(with -application and -published), plugin lock (with -environment and\n-plugin-lock), configuration settings (with -values) and design source (with\n-recorded). Domains whose inputs are missing are listed in notChecked with the\nmissing input, not called current.\n\nthe rolled-up status is current only when at least one domain ran and every\ndomain that ran is current; any stale or unresolved domain makes it stale. Each\ndomain keeps its own note and unchecked list, and its detail is carried in the\nresponse. This read does not run the domains periodically, does not persist the\nresult, and does not establish that the observations describe the same moment.\n\n-fail-on-stale makes the command exit 3 when the rolled-up status is not current,\nfor a periodic job; the response remains a successful read (ok true).\n")
			return out.String()
		}
		if command == "source-status" {
			// source-status parses its own FlagSet, so the listing is derived from
			// the same FlagSet that parses the arguments. The prose says what the
			// comparison cannot establish: a stale snapshot is not an incident
			// and a current one is not a consumer's read of the current bytes.
			var args sourceStatusArgs
			writeFlagHelp(&out, sourceStatusFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nthe read is derived: it compares a recorded Source Index with the Workspace's\ncurrent managed Source bytes. The recorded side is the envelope `tei source-index`\nwrote, or its result object. Per-file byte fingerprints are compared by path;\nadded, removed and changed Sources are named one by one. It writes no record and\nre-indexes nothing for a consumer.\n\nwhen the recorded snapshot names another Workspace, the read reports that instead\nof comparing files across Workspaces: comparing a snapshot of one Workspace with\nanother's Sources would call every difference between them a change of one. A\nsnapshot that names no Workspace is compared by file, and the read says the\nbelonging was not established.\n\nthe same read derives one candidate action, refreshing the recorded Source Index,\nfor each file difference; a Workspace mismatch yields no action about this\nWorkspace's Sources. A candidate is a proposal: this read does not refresh the\nrecord, and a refreshed snapshot is not evidence that a consumer used it.\n")
			return out.String()
		}
		if command == "settings-status" {
			// settings-status parses its own FlagSet, so the listing is derived
			// from the same FlagSet that parses the arguments. A CLI process's own
			// environment is not the deployed application's configuration, so the
			// deployment side is a file the caller observed.
			var args settingsStatusArgs
			writeFlagHelp(&out, settingsStatusFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nthe read runs the same startup settings check the generated application runs\n(internal/settingstartup), against a deployment configuration the caller observed\nand named by -values. It does not read the CLI process's environment, does not\nspeak to the deployment, and does not start the application.\n\nfor every finding the read proposes one candidate action (provide a required\nsetting, deliver a secret through an allowed channel, fix a duplicate declaration,\nor remove/declare an undeclared value), or names why no action can be derived when\nthe declaration itself could not be checked. The candidates are actions for the\ndeployment owner or the declaration's owner; this read changes neither.\n\nvalues are never echoed: the observation is read to know which names are stated,\nand the text is not carried into the check, the report or a diagnostic. status\n`resolved` means the check passed for the observed configuration, not that the\ndeployment is healthy or that the application started.\n")
			return out.String()
		}
		if command == "business-procedure" {
			// business-procedure parses its own FlagSet, so it cannot carry an
			// allowlist entry. The listing is derived from the same FlagSet
			// that parses the arguments.
			var args businessProcedureArgs
			writeFlagHelp(&out, businessProcedureFlagSet(&args), command, nil)
			fmt.Fprintf(&out, "\nthe projection is read-only. A manual step is kept with its actor and\ninstruction, a business trigger is not an automatic run, approval and\nrejection are separate branches, and a Function reference that does not\nreach exactly one declared target is reported, never guessed.\n")
			return out.String()
		}
		if command == "migration-apply" {
			// migration-apply parses its own FlagSet, and #7802 added -workspace
			// and -version to it for applying a migration the Workspace declares.
			// The listing is derived from the same FlagSet that parses the
			// arguments, so a flag added to the grammar cannot be missing from
			// -h (the shared fallback map below was written before them).
			writeFlagHelp(&out, fs, command, nil)
			fmt.Fprintf(&out, "\napplying a migration is a write: -confirm must name the database, and -dsn is required with -apply.\nA run with neither -plan nor -workspace with -version only reports what it would do.\n")
			return out.String()
		}
		if command == "ael" {
			// ael parses its own FlagSet before the shared FlagSet exists, so the
			// listing is derived from that FlagSet rather than restated by hand.
			// The prose says what a check reads and what it does not do, because
			// a report that looked like a build or a test run would claim more
			// than the command performed.
			var checkArgs aelCheckArgs
			fmt.Fprintf(&out, "usage: tei ael check [options]\n")
			writeFlagHelp(&out, aelCheckFlagSet(&checkArgs), "ael check", nil)
			var verifyArgs aelVerifyArgs
			fmt.Fprintf(&out, "\nusage: tei ael verify [options]\n")
			writeFlagHelp(&out, aelVerifyFlagSet(&verifyArgs), "ael verify", nil)
			fmt.Fprintf(&out, "\nsubcommands: check, verify\n\ncheck reads one AEL declaration (ael/tei.ael.json by default) and the Go packages under the roots it names, then reports every disagreement: a package no component owns, a package two components own, an import the layer order forbids, an external module go.mod does not pin, a forbidden import or symbol, a convention violation, and a verification condition that is missing. Exit 0 is clean (or warnings only), exit 1 is at least one error at the -fail-on severity, exit 2 is an unusable argument or declaration.\n\nverify runs the verification conditions the declaration states: a test-presence condition checks that the named test exists in the scanned source, and a command condition runs the declared argv in the repository root without a shell and compares the exit code and requested output. Exit 0 is every selected condition passed, exit 1 is at least one failed, exit 2 is an unusable argument or declaration. Verify runs repository code; check never does.\n")
			return out.String()
		}
		if strings.HasPrefix(command, "three-element") {
			// three-element's subcommands parse their own FlagSets and are
			// dispatched before the shared FlagSet exists, so they cannot carry
			// an allowlist entry. Each listing is derived from the same
			// FlagSet that parses its arguments, not restated by hand (#2332,
			// #6113): a hand-written line said only `-model` for a subcommand
			// that needs four flags, and the machine-readable discovery had
			// nothing to check it against.
			subcommand := strings.TrimSpace(strings.TrimPrefix(command, "three-element"))
			if subcommand == "" {
				fmt.Fprintf(&out, "  requires a subcommand: %s\n", strings.Join(threeElementSubcommandNames(), "|"))
				return out.String()
			}
			if fs := threeElementSubcommandFlagSet(subcommand); fs != nil {
				writeFlagHelp(&out, fs, command, nil)
				return out.String()
			}
			fmt.Fprintf(&out, "%s parses its own arguments; `tei three-element %s -h` lists them\n", command, subcommand)
			return out.String()
		}
		// This command is dispatched but is not in the discovery catalogue, so
		// "run `tei commands`" would send the caller to a list that does not
		// contain it. Say that, but still list the flags the command reads
		// (#6612): the shared FlagSet holds every command's flags, so dumping
		// all of them would answer a different question than the one asked,
		// while saying nothing at all leaves the caller unable to call the
		// command. sharedFlagNamesForDispatch case names the flags that case
		// dereferences, and the listing is derived from that map rather than
		// restated here.
		wanted, listed := sharedFlagNamesForDispatch[command]
		if !listed {
			fmt.Fprintf(&out, "%s is not in the read-only discovery catalogue, and its flags are not derived from the dispatch table; `tei commands` does not list it\n", command)
			return out.String()
		}
		fmt.Fprintf(&out, "dispatched but absent from the read-only discovery catalogue; the flags below are the ones its dispatch reads\n")
		if len(wanted) == 0 {
			fmt.Fprintf(&out, "  (this command reads none of the shared flags)\n")
			return out.String()
		}
		allow := make(map[string]bool, len(wanted))
		for _, name := range wanted {
			allow[name] = true
		}
		writeFlagHelp(&out, fs, command, allow)
		return out.String()
	}
	wanted := make(map[string]bool, len(allowed))
	for _, name := range allowed {
		wanted[name] = true
	}
	writeFlagHelp(&out, fs, command, wanted)
	return out.String()
}

// requestedHelp reports whether the arguments ask for the usage listing.
// Only the flag form counts, so a value that happens to be "-h" after a
// positional argument is not taken for a help request.
func requestedHelp(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "-h" || arg == "-help" || arg == "--help" {
			return true
		}
	}
	return false
}

// printHelp answers a requested usage listing on standard output. It is not an
// argument failure: the caller asked to read the grammar, did not ask for a
// diagnosis, and no command ran.
func printHelp(out io.Writer, fs *flag.FlagSet, command string) {
	io.WriteString(out, helpText(fs, command))
}

// sharedFlagNamesForDispatch states, for each command the dispatcher handles,
// which flags of the shared FlagSet that command's case reads. `tei <command>
// -h` lists exactly these, so a command that is absent from the read-only
// discovery catalogue can still say what it accepts (#6612): before this map
// the fallback answered 29 of 39 dispatched commands with "no per-command flag
// listing is published", which left the caller unable to call the command at
// all while naming it in the usage line.
//
// The map is derived from the dispatch table: a case reads the flag variables
// it dereferences, and the shared FlagSet binds each variable to one name.
// cmd/tei/shared_flag_names_test.go re-derives the same answers from main.go
// and fails when the two disagree, so a newly dispatched command or a
// changed dereference cannot leave this map behind.
var sharedFlagNamesForDispatch = map[string][]string{
	"dsl":                               {},
	"standard-bindings":                 {"application", "bindings", "components", "form", "pretty", "workspace"},
	"application-api":                   {"application", "out", "workspace"},
	"application-release-compatibility": {"application", "deployment", "state", "version"},
	"application-screen":                {"application", "command-base", "out", "workspace"},
	"artifacts":                         {"application", "check", "out", "verification-output", "workspace"},
	"change-classification":             {"actual", "desired", "observation"},
	"consumer-impact":                   {"database", "deployment", "version"},
	"data-linkage":                      {"application", "out", "workspace"},
	"database-compatibility":            {"application", "deployment", "state"},
	"database-reconcile":                {"actual", "database", "history", "history-dsn", "observation", "provider"},
	"db-realization-plan":               {"database", "measurement", "out", "provider", "query", "workspace"},
	"db-call":                           {"database", "input-json", "out", "provider", "query", "workspace"},
	"db-callables":                      {"catalog-schema", "check-declarations", "out", "workspace"},
	"db-measure":                        {"database", "dataset-digest", "expected-rows", "input-json", "out", "provider", "query", "records-dir", "samples", "workload-digest", "workspace"},
	"dbcheck":                           {"dsn"},
	"deployment-abort":                  {"expected-revision", "plugin-lock", "reason", "run", "solution", "version"},
	"deployment-pause":                  {"expected-revision", "plugin-lock", "reason", "run", "solution", "version"},
	"deployment-provider-plan":          {"expected-revision", "plugin-lock", "run", "solution", "version"},
	"deployment-ready-commands":         {"expected-revision", "plugin-lock", "run", "solution", "version"},
	"deployment-reconcile":              {"deployment", "evidence", "expected-revision", "plugin-lock", "run", "solution", "version"},
	"deployment-record-attempt":         {"attempt", "expected-revision", "plugin-lock", "run", "solution", "version"},
	"deployment-recovery":               {"action", "expected-revision", "plugin-lock", "reason", "run", "solution", "strategy", "target-solution", "target-version", "version"},
	"deployment-resume":                 {"expected-revision", "plugin-lock", "run", "solution", "version"},
	"deployment-retry":                  {"action", "expected-revision", "plugin-lock", "reason", "run", "solution", "version"},
	"deployment-simulate":               {"deployment", "solution", "version"},
	"deployment-start":                  {"deployment", "plugin-lock", "run-id", "solution", "version"},
	"deployment-start-recovery":         {"expected-revision", "plugin-lock", "run", "run-id", "solution", "target-plugin-lock", "version"},
	"desired-schema":                    {"database", "format", "provider"},
	"external-contract":                 {"document", "out"},
	"external-call":                     {"binding", "document", "dry-run", "idempotency-key", "input", "journal", "lookup", "operation", "out", "path-param", "query-param", "request", "rerun"},
	"external-utilization":              {"document", "out"},
	"event-envelope":                    {"application", "out", "workspace"},
	"grants":                            {"application", "grants-out", "workspace"},
	"index":                             {},
	"init":                              {},
	"integration-surface":               {"application", "out", "workspace"},
	"issue-grant":                       {"grant-access", "grant-capability", "grant-declaration", "grant-declared-scope", "grant-issuer", "grant-kind", "grant-out", "grant-reason", "grant-resolved-root", "grant-run-key", "grant-scope", "issue-log"},
	"migration-fingerprint":             {"database", "version"},
	"normalize-postgres-plan":           {"database", "explain", "query", "schema"},
	"observed-index":                    {"analysis", "plan", "schema"},
	"operation-api":                     {"application", "operation", "out", "workspace"},
	"operation-contract":                {"application", "operation", "out", "workspace"},
	"operation-dialogue":                {"application", "dialogue-channel", "dialogue-format", "operation", "out", "workspace"},
	"operation-dialogue-index":          {"application", "dialogue-channel", "dialogue-format", "out", "workspace"},
	"operation-dialogue-session":        {"application", "dialogue-answer", "dialogue-channel", "dialogue-format", "operation", "out", "workspace"},
	"operation-form":                    {"application", "operation", "out", "workspace"},
	"operations":                        {"application", "out", "workspace"},
	"operations-manual":                 {"root", "workspace", "governance-workspace"},
	"periods":                           {"advance", "application", "close-capability", "period-state-file", "period-states", "workspace"},
	"plan-migration":                    {"actual", "database", "plan-out", "plan-source", "provider", "version", "workspace", "write-version"},
	"provider-capabilities":             {"out"},
	"relation-query":                    {},
	"release-graph":                     {"application", "deployment", "state", "version"},
	"rule-constraint-plan":              {"format", "out", "workspace"},
	"run-plan":                          {"application", "breakpoint", "business-date", "execute", "grant-env", "holidays", "lifecycle", "lookup-binding", "lookup-document", "lookup-key-template", "lookup-observed-means", "lookup-operation", "operation-input", "output-dsn", "store-confirm", "store-dsn", "period-state-file", "period-states", "run-log", "run-plan", "time-zone", "workspace"},
	"rename-plan":                       {"apply", "new-name", "subject-id", "subject-kind", "workspace"},
	"schema-diff":                       {"actual", "desired"},
	"solution-release-graph":            {"deployment", "solution", "version"},
	// test-cases parses its own FlagSet before the shared flags, so it reads
	// none of them.
	"test-cases":      {},
	"validate":        {},
	"workbench-model": {"analysis", "plan", "schema"},
}
