# Source Adapter Reference

This command reads a caller-provided XML source file locally and can emit a bounded receipt or candidate evidence. It does not include or distribute external model files. Unknown elements and attributes remain unresolved; source observations do not become accepted TEI meaning.

## Inspect a local file

```bash
go run ./tools/reference-xead-source-adapter -format xead -input /path/to/local-model.xead
```

To exercise optional classification using synthetic data, pass the deliberately incomplete example contract:

```bash
go run ./tools/reference-xead-source-adapter \
  -format xead \
  -input /path/to/local-model.xead \
  -contract reference/xead-source-transcription-contract.synthetic.json
```

With this example contract, `-candidate-evidence-node` can emit mapped evidence for `System`, `Table`, `TableField`, `TableKey`, and `Relationship` nodes of an `xead` source. Other constructs that the contract lists without an `extension` are refused. An element the reader does not know gives `unmapped` evidence without its name.

Mapped evidence says which node was observed, not what the node says. It holds no attribute values, such as `Nullable` or the `Type` of a key, and does not list the members of a key, so no command checks that a change it is attached to agrees with the source. A person must compare them. In particular, a `TableKey` does not become a TEI candidate key by itself: a person chooses the attributes. A `Relationship` does not become a TEI relation by itself either: a person chooses the target and the cardinality. Its evidence does not show its type, its keys, or the text of a condition (`ExistWhen1`, `ExistWhen2`).

With this example contract, the evidence of a `Relationship` whose `ExistWhen1` or `ExistWhen2` has text lists `conditional-prose-is-not-executable-constraint` in `authorityLimits`, and so does the review of the change. An empty or blank attribute does not add it. Read the condition in the source before accepting: the change can otherwise make a relation that always holds. The change is not refused.

Neither the limit nor its absence proves anything about a condition by itself:

- A contract of your own can name the same limit for `Relationship`. Its evidence then always lists it. If the contract does not map `Relationship`, the evidence is `unmapped` and never lists it.
- Evidence that was edited, or made before this limit was added, can lack it. `-verify-candidate-evidence` refuses such evidence, but attaching it does not.
- In the output of `-local-candidates`, the same limit is a standing caution on every `Relationship`, and receipts name `ExistWhen1` even when it is empty.

The example contract is not comprehensive, does not encode a particular Reference Model, and does not establish semantic acceptance or runtime compatibility. A consumer that needs broader classification must supply and review its own contract.

Saved evidence becomes stale when the source or the contract changes, and accepting a change does not check this. To check it, pass the saved output of `-candidate-evidence-node` with the current source and contract:

```bash
go run ./tools/reference-xead-source-adapter \
  -format xead \
  -input /path/to/local-model.xead \
  -contract reference/xead-source-transcription-contract.synthetic.json \
  -verify-candidate-evidence /path/to/saved-evidence.json
```

Only white space in the saved file may differ from that output. Repeated or reordered members, names in another case, and characters written as `\uXXXX` escapes are refused, and so is a byte order mark (BOM) at the start. `>` in Windows PowerShell 5.1 saves UTF-16 with a BOM by default. In that case the evidence is not stale: save it again as UTF-8 without a BOM, for example:

```powershell
$text = Get-Content -Raw -LiteralPath C:\path\to\saved-evidence.json
[IO.File]::WriteAllText('C:\path\to\saved-evidence.json', $text)
```

The command prints the evidence again if it still matches. Otherwise it prints only the reason, on standard error, and exits with an error. A match does not say that the evidence supports the change it is attached to.

Observed source values and structural locators can be sensitive. Keep inputs, detailed observations, and generated local evidence outside the public repository. Error messages can also repeat text from the inputs, for example an unsupported `FormatVersion`, a name in malformed XML, or a value in an edited evidence file, and they can show digests. Do not publish them without checking. Public receipts omit source values, text, unknown schema names, and structural paths.
