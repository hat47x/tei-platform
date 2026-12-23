set -uo pipefail; P=postgres://postgres:local_fixture_only@127.0.0.1:5432; Q="?sslmode=disable"; K=../review/checks; rc=0
q() { psql -h 127.0.0.1 -U postgres "$@"; }
show() { grep -vE "^=== |--- PASS: Test[^R]|^ +--- PASS" "$1" | cut -c1-600 | tail -${2:-120}; }
