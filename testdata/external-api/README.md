# external-api fixtures

`order-api.json` is an OpenAPI 3.1 document used to exercise the import and call
path: `tei external-contract` reads it, and `tei external-call` sends one
declared operation to an HTTP server the test starts.

`binding.json` names what the document does not supply — base URL, a credential
environment variable (never a value), timeout, idempotency header, lookup path
and replay-signal header.

`independent-expected.json` is the status/conformance table written from the
call specification before reading the classifier. A test compares the
classifier's answer with that table, so changing an outcome fails against a
value the implementation did not produce.

The fixture is not a deployment, not a Provider selection, and not a statement
that the endpoint exists. Tests replace `baseUrl` with the address of a server
they start; the value here names only the default the document declares.

