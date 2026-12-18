#!/usr/bin/env bash
# Reject a real-PostgreSQL skip in a `go test -v` log.
#
# A skipped test exits 0, so a job whose DSN did not reach the test would stay
# green. `go test -v` does not put the reason on the `--- SKIP:` line: it writes
# an indented `<file>.go:<line>: ...` diagnostic line immediately above it.
# A pattern anchored on `--- SKIP:` alone therefore never sees the reason and
# silently accepts every DSN-gated skip; the name on the summary line can only
# match by accident (a test named after a DSN variable).
#
# This script reads the diagnostic line that belongs to each SKIP. It is
# supplemental to the per-workflow `required` PASS receipts: those prove a
# named test ran, this proves the run did not skip a database-gated one.
# A skip for an unrelated reason (for example an optional browser) does not
# match and stays allowed.
#
# usage: check-real-postgres-skip.sh <go-test-log>
set -euo pipefail

log="${1:?usage: check-real-postgres-skip.sh <go-test-log>}"
test -r "$log" || { echo "log is unreadable: $log" >&2; exit 2; }

dsn_skips="$(awk '
  /^[[:space:]]*--- SKIP:/ && previous ~ /^[[:space:]]+[^[:space:]]+\.go:[0-9]+:.*(PG_DSN|POSTGRES_DSN|PostgreSQL)/ { print previous; print }
  { previous = $0 }
' "$log")"

if [[ -n "$dsn_skips" ]]; then
  printf 'a DSN-gated test skipped although the DSNs are set:\n%s\n' "$dsn_skips" >&2
  exit 1
fi
