export PGPASSWORD=pg
A="psql -h localhost -U postgres -d postgres -X -q -At"
R="psql -h localhost -U reader -d postgres -X -q -At"
reset() { $A -c "DROP TABLE IF EXISTS h; CREATE TABLE h(id text); INSERT INTO h VALUES ('030'),('031'); GRANT SELECT ON h TO reader;" >/dev/null; }
$A -c "CREATE ROLE reader LOGIN PASSWORD 'pg'"
change="$A -c \"SET lock_timeout='2s'; ALTER TABLE h ENABLE ROW LEVEL SECURITY; CREATE POLICY p ON h FOR SELECT USING (id='030')\""
for iso in "READ COMMITTED" "REPEATABLE READ"; do
  for lock in none access-share; do
    reset
    L=""; [ $lock = access-share ] && L="LOCK TABLE h IN ACCESS SHARE MODE;"
    printf "BEGIN ISOLATION LEVEL %s READ ONLY;\n%s\nSELECT 'filtered=' || row_security_active('h'::regclass);\n\\\\! %s 2>&1 | sed 's/^/other: /'\nSELECT 'rows=' || count(*) FROM h;\nCOMMIT;\n" "$iso" "$L" "$change" > /tmp/a.sql
    echo "count CASE $iso / $lock: $($R -f /tmp/a.sql 2>&1 | tr '\n' ' ')"
  done
done
# the older build's read SQL, prepared read-only against a changed table
old="SELECT id, amount, currency FROM o WHERE created_at >= \$1 ORDER BY created_at"
for c in "none|SELECT 1" "read column dropped|ALTER TABLE o DROP COLUMN currency" "filter column dropped|ALTER TABLE o DROP COLUMN created_at" "unread column dropped|ALTER TABLE o DROP COLUMN note" "read column retyped|ALTER TABLE o ALTER COLUMN amount TYPE text" "filter column retyped|ALTER TABLE o ALTER COLUMN created_at TYPE integer USING 0"; do
  $A -c "DROP TABLE IF EXISTS o; CREATE TABLE o(id int, amount int, currency text, created_at date, note text); INSERT INTO o VALUES (1,10,'JPY','2026-12-29','n'); ${c#*|};" >/dev/null
  echo "count PREPARE ${c%%|*}: $($A -c "BEGIN READ ONLY; PREPARE q(date) AS $old; SELECT 'ok ' || result_types::text FROM pg_prepared_statements WHERE name='q'; ROLLBACK;" 2>&1 | head -1)"
done
$A -c "SELECT 'count server ' || version()"
