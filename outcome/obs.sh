export PGPASSWORD=pg
A="psql -h localhost -U postgres -d postgres -X -q -At"
old="SELECT id, code, amount FROM o ORDER BY id"
for c in "no change|SELECT 1" "not null dropped|ALTER TABLE o ALTER COLUMN code DROP NOT NULL" "varchar widened|ALTER TABLE o ALTER COLUMN code TYPE varchar(8)" "numeric precision widened|ALTER TABLE o ALTER COLUMN amount TYPE numeric(12,2)" "numeric scale changed|ALTER TABLE o ALTER COLUMN amount TYPE numeric(10,4)"; do
  $A -c "DROP TABLE IF EXISTS o; CREATE TABLE o(id int NOT NULL, code varchar(3) NOT NULL, amount numeric(10,2) NOT NULL); ${c#*|};" >/dev/null
  r=$($A -c "PREPARE q AS $old; SELECT result_types::text FROM pg_prepared_statements WHERE name='q';" 2>&1 | head -1)
  d=$(printf '%s \\gdesc\n' "$old" | $A 2>&1 | tr '\n' ' ')
  echo "count ${c%%|*}: regtype=$r | describe=$d"
done
