package main

// This file installs the disposable PostgreSQL fixture the stock movement slice
// runs against: the effect-commit boundary's own tables, the stock ledger's
// movement table, and the owner routine that applies one movement inside the
// caller's transaction.
//
// The boundary tables are the ones internal/security/effectcommit/postgres
// documents and its integration tests install. This file does not invent a
// second boundary: it installs the same shape so the slice exercises the real
// Runner, not a stand-in.
//
// The owner routine is the deployment-owned part. It decides, in one
// transaction, whether the movement may be applied: a positive quantity (the
// business rule stock.movement.quantity_positive), a known direction, and the
// movement date not after the count date when one is given (the rule
// stock.movement.moved_on_not_after_counted_on). A refusal is a negative return
// value, which the Provider turns into a business denial rather than an
// execution error.

const fixtureSchema = "stock_effect"

// fixtureStatements install the boundary and the business table.
//
// The bodies are assembled with string concatenation rather than one raw
// literal so that the schema placeholder appears everywhere it must, including
// inside the routine body.
func fixtureStatements(schema string) []string {
	return []string{
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".subjects (subject TEXT PRIMARY KEY, role TEXT NOT NULL, disabled BOOLEAN NOT NULL DEFAULT FALSE)",
		"CREATE TABLE " + schema + ".authority (" +
			"application TEXT NOT NULL, capability TEXT NOT NULL, subject TEXT NOT NULL, action TEXT NOT NULL, resource TEXT NOT NULL, " +
			"source TEXT NOT NULL, subject_link BIGINT NOT NULL CHECK (subject_link > 0), membership BIGINT NOT NULL CHECK (membership > 0), " +
			"policy BIGINT NOT NULL CHECK (policy > 0), enabled BOOLEAN NOT NULL, " +
			"PRIMARY KEY (application,capability,subject,action,resource))",
		"CREATE TABLE " + schema + ".objects (application TEXT NOT NULL, resource TEXT NOT NULL, version BIGINT NOT NULL, value BYTEA NOT NULL, PRIMARY KEY(application,resource))",
		"CREATE TABLE " + schema + ".receipts (" +
			"operation_id TEXT PRIMARY KEY, application TEXT NOT NULL, capability TEXT NOT NULL, subject TEXT NOT NULL, action TEXT NOT NULL, " +
			"resource TEXT NOT NULL, request_hash TEXT NOT NULL, resource_version BIGINT NOT NULL)",
		// The business table. Its shape is the stock ledger's persistence
		// mapping for stock.movement, under the fixture schema instead of
		// public so a disposable database can hold both.
		"CREATE TABLE " + schema + ".stock_movements (" +
			"movement_id BIGINT PRIMARY KEY, warehouse_id BIGINT NOT NULL, sku VARCHAR NOT NULL, " +
			"quantity NUMERIC NOT NULL, direction VARCHAR NOT NULL, moved_on DATE NOT NULL, counted_on DATE)",
		// The stock items the movements move. Its shape is the stock ledger's
		// persistence mapping for stock.stock_item: the on hand and the
		// reserved amount, keyed by the warehouse and the SKU.
		"CREATE TABLE " + schema + ".stock_items (" +
			"warehouse_id BIGINT NOT NULL, sku VARCHAR NOT NULL, on_hand NUMERIC NOT NULL, reserved NUMERIC NOT NULL, " +
			"PRIMARY KEY (warehouse_id, sku))",
		// The stock counts. Its shape is the stock ledger's persistence
		// mapping for stock.stock_count. A count is a fact about a moment:
		// it is never rewritten, and a second count for the same id is a
		// conflict.
		"CREATE TABLE " + schema + ".stock_counts (" +
			"stock_count_id BIGINT PRIMARY KEY, warehouse_id BIGINT NOT NULL, sku VARCHAR NOT NULL, " +
			"counted_quantity NUMERIC NOT NULL, counted_on DATE NOT NULL)",
		// The Provider locks the authority row through a definer function, so a
		// least-privilege effect writer never needs the authority table's own
		// grant. This is the shape the boundary's integration fixture installs;
		// the body is deployment-owned and re-verified there.
		lockAuthority(schema),
		"REVOKE ALL ON FUNCTION " + schema +
			".lock_authority(TEXT,TEXT,TEXT,TEXT,TEXT,TEXT,BIGINT,BIGINT,BIGINT) FROM PUBLIC",
		ownerRoutine(schema),
		stockCountRoutine(schema),
	}
}

// lockAuthority is the definer function the Provider calls to take the
// authority lock and check the caller's epochs in the same transaction.
func lockAuthority(schema string) string {
	return `CREATE FUNCTION ` + schema + `.lock_authority(
		p_application TEXT, p_capability TEXT, p_subject TEXT, p_action TEXT, p_resource TEXT,
		p_source TEXT, p_subject_link BIGINT, p_membership BIGINT, p_policy BIGINT)
		RETURNS BOOLEAN LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $lock$
		DECLARE v_source TEXT; v_link BIGINT; v_membership BIGINT; v_policy BIGINT; v_enabled BOOLEAN;
		BEGIN
			SELECT source,subject_link,membership,policy,enabled
				INTO v_source,v_link,v_membership,v_policy,v_enabled
				FROM ` + schema + `.authority
				WHERE application=p_application AND capability=p_capability AND subject=p_subject
				AND action=p_action AND resource=p_resource FOR UPDATE;
			IF NOT FOUND THEN RETURN FALSE; END IF;
			IF v_source='' OR v_link<=0 OR v_membership<=0 OR v_policy<=0 THEN
				RAISE EXCEPTION 'invalid authority version';
			END IF;
			RETURN v_enabled AND v_source=p_source AND v_link=p_subject_link AND
				v_membership=p_membership AND v_policy=p_policy;
		END $lock$`
}

// ownerRoutine is the deployment-owned apply function.
//
// Every refusal is a negative return (a business denial), never an exception: an
// exception would be an execution error and would be reported as a technical
// failure, which is the wrong axis for "the quantity is not positive".
func ownerRoutine(schema string) string {
	return `CREATE FUNCTION ` + schema + `.apply_owner_effect(
		p_application TEXT, p_resource TEXT, p_expected BIGINT, p_payload BYTEA, p_operation TEXT)
		RETURNS BIGINT LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $owner$
		DECLARE
			v_version BIGINT;
			v_body JSONB;
			v_movement_id BIGINT;
			v_warehouse_id BIGINT;
			v_sku TEXT;
			v_quantity NUMERIC;
			v_direction TEXT;
			v_moved_on DATE;
			v_counted_on DATE;
			v_on_hand NUMERIC;
		BEGIN
			v_body := convert_from(p_payload, 'UTF8')::JSONB;
			v_movement_id := (v_body->>'movementId')::BIGINT;
			v_warehouse_id := (v_body->>'warehouseId')::BIGINT;
			v_sku := v_body->>'sku';
			v_quantity := (v_body->>'quantity')::NUMERIC;
			v_direction := v_body->>'direction';
			v_moved_on := (v_body->>'movedOn')::DATE;
			v_counted_on := NULLIF(v_body->>'countedOn','')::DATE;

			-- The routine's return value is an encoded signal the Provider
			-- reads: positive = the new resource version, 0 = resource
			-- conflict, -1 = business denial, -2 = invalid input. Other
			-- negatives are contract violations. So every business refusal
			-- must be -1, and the reason travels in the denial, not in the
			-- number. (Measured: using -1/-2/-3 for three rules made the
			-- third read as "invalid input" and the Provider raised.)
			--
			-- A stock count is a different resource, so its own rules apply.
			-- Dispatching on the resource keeps one deployment-owned routine
			-- per schema, which is what the boundary's contract names. The
			-- schema is qualified because this routine's search_path is pinned
			-- to pg_catalog and pg_temp, so an unqualified name would not
			-- resolve to it.
			IF p_resource = 'stock.stock_count' THEN
				RETURN ` + schema + `.apply_stock_count(p_application, p_resource, p_expected, p_payload, p_operation);
			END IF;

			-- stock.movement.quantity_positive: 0 and negative are refused.
			IF v_quantity <= 0 THEN RETURN -1; END IF;
			-- The direction is one of the two the business names.
			IF v_direction NOT IN ('in','out') THEN RETURN -2; END IF;
			-- stock.movement.moved_on_not_after_counted_on, when a count date
			-- is given. A movement with no count date is accepted: the list
			-- read reports its date rule as undecided, not violated.
			IF v_counted_on IS NOT NULL AND v_moved_on > v_counted_on THEN RETURN -1; END IF;

			-- The movement id is the business identity. A second write for the
			-- same id is a conflict, not a new row.
			INSERT INTO ` + schema + `.stock_movements
				(movement_id, warehouse_id, sku, quantity, direction, moved_on, counted_on)
				VALUES (v_movement_id, v_warehouse_id, v_sku, v_quantity, v_direction, v_moved_on, v_counted_on)
				ON CONFLICT (movement_id) DO NOTHING;
			IF NOT FOUND THEN RETURN 0; END IF;

			-- The on hand moves with the movement, in THIS transaction. This is
			-- what the effect rule
			--   effect-rule stock.movement.records_on_hand
			--     on capability stock.movement.record
			--     stage in-transaction
			--     effect update stock.stock_item
			--     via capability stock.stock_item.apply_movement
			-- declares: the recording and the on-hand update belong to one
			-- transaction, so a failure of either leaves neither applied.
			--
			-- The stock item must exist: a movement for a SKU the warehouse does
			-- not hold is refused rather than creating a row with no business
			-- identity.
			UPDATE ` + schema + `.stock_items
				SET on_hand = on_hand + CASE WHEN v_direction = 'in' THEN v_quantity ELSE -v_quantity END
				WHERE warehouse_id = v_warehouse_id AND sku = v_sku
				RETURNING on_hand INTO v_on_hand;
			IF NOT FOUND THEN
				-- The movement row was inserted but the stock item is unknown.
				-- The transaction rolls back, so no movement survives.
				RETURN -1;
			END IF;
			-- The on hand must not go negative. A withdrawal larger than what is
			-- held is a business refusal, and the movement is rolled back with
			-- it.
			IF v_on_hand < 0 THEN RETURN -1; END IF;

			UPDATE ` + schema + `.objects SET value=p_payload, version=version+1
				WHERE application=p_application AND resource=p_resource AND version=p_expected
				RETURNING version INTO v_version;
			IF NOT FOUND THEN
				-- The row was created but the CAS failed. The whole transaction
				-- rolls back, so the row and the version move together or not
				-- at all.
				RETURN 0;
			END IF;
			RETURN v_version;
		END $owner$`
}

// authorityRow is one enabled grant for the slice's capability.
type authorityRow struct {
	Application string
	Capability  string
	Subject     string
	Action      string
	Resource    string
	Source      string
	SubjectLink int64
	Membership  int64
	Policy      int64
}

// seedStatements install the subject, its grant, and the resource version row
// the movement write starts from.
func seedStatements(schema string, subject string, grant authorityRow, resourceVersion int64) []string {
	// The subject is inserted once per schema. A second call with the same
	// subject would violate the primary key, so the caller must pass the
	// subject rows it needs without repeating this one.
	return []string{
		"INSERT INTO " + schema + ".authority(application, capability, subject, action, resource, source, subject_link, membership, policy, enabled) VALUES (" +
			quote(grant.Application) + "," + quote(grant.Capability) + "," + quote(grant.Subject) + "," + quote(grant.Action) + "," +
			quote(grant.Resource) + "," + quote(grant.Source) + "," + itoa(grant.SubjectLink) + "," + itoa(grant.Membership) + "," +
			itoa(grant.Policy) + ", TRUE)",
		"INSERT INTO " + schema + ".objects(application, resource, version, value) VALUES (" +
			quote(grant.Application) + "," + quote(grant.Resource) + "," + itoa(resourceVersion) + ",'{}')",
	}
}

// stockItemStatements insert the stock items the movements move. They are
// separate from the grant rows because the items exist once per schema, while
// the grants are one row per capability and resource. The on hand starts at
// 100 so an incoming movement of 30 leaves 130 and an outgoing one of 12
// leaves 88; a withdrawal of more than the on hand is refused.
func stockItemStatements(schema string) []string {
	return []string{
		"INSERT INTO " + schema + ".stock_items(warehouse_id, sku, on_hand, reserved) VALUES (1,'SKU-A',100,0),(1,'SKU-B',50,0),(2,'SKU-D',80,0)",
	}
}

// stockCountRoutine is the deployment-owned apply function for the stock
// counts. The boundary's Provider calls it through the same
// apply_owner_effect name, so the dispatch to this body happens inside the
// routine: the resource names the branch.
//
// The business rules it decides are the ones the stock ledger declares:
//
//   - the counted quantity is not negative (a count of zero is a fact, so it
//     is accepted; only a negative count is refused);
//   - the stock item the count is about must exist. A count of a SKU the
//     warehouse does not hold is refused rather than creating a row, for the
//     same reason the movements do not create one.
//
// The on hand is NOT changed here. Recording a count is recording what was
// measured. Adjusting the on hand to match the count is a separate decision
// the reader makes from the recorded facts, so this routine leaves it alone.
// That separation is why the effect rule
// stock.stock_count.adjusts_on_hand names a separate capability
// (stock.stock_item.adjust_to_count) to carry the adjustment.
func stockCountRoutine(schema string) string {
	return `CREATE FUNCTION ` + schema + `.apply_stock_count(
		p_application TEXT, p_resource TEXT, p_expected BIGINT, p_payload BYTEA, p_operation TEXT)
		RETURNS BIGINT LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $count$
		DECLARE
			v_version BIGINT;
			v_body JSONB;
			v_count_id BIGINT;
			v_warehouse_id BIGINT;
			v_sku TEXT;
			v_counted NUMERIC;
			v_counted_on DATE;
		BEGIN
			v_body := convert_from(p_payload, 'UTF8')::JSONB;
			v_count_id := (v_body->>'stockCountId')::BIGINT;
			v_warehouse_id := (v_body->>'warehouseId')::BIGINT;
			v_sku := v_body->>'sku';
			v_counted := (v_body->>'countedQuantity')::NUMERIC;
			v_counted_on := (v_body->>'countedOn')::DATE;

			-- A negative count is not a measurement; refuse it. A count of zero
			-- is a fact (the shelf is empty), so it is accepted.
			IF v_counted < 0 THEN RETURN -1; END IF;

			-- The count id is the business identity. A second write for the
			-- same id is a conflict, not a new count.
			INSERT INTO ` + schema + `.stock_counts
				(stock_count_id, warehouse_id, sku, counted_quantity, counted_on)
				VALUES (v_count_id, v_warehouse_id, v_sku, v_counted, v_counted_on)
				ON CONFLICT (stock_count_id) DO NOTHING;
			IF NOT FOUND THEN RETURN 0; END IF;

			-- The stock item must exist: a count of a SKU the warehouse does
			-- not hold is refused rather than creating a row, the same way the
			-- movements do not create one.
			IF NOT EXISTS (
				SELECT 1 FROM ` + schema + `.stock_items
				WHERE warehouse_id = v_warehouse_id AND sku = v_sku
			) THEN
				-- The count row was inserted but the stock item is unknown. The
				-- transaction rolls back, so no count survives.
				RETURN -1;
			END IF;

			-- The on hand is adjusted to the counted quantity in THIS
			-- transaction. This is what the effect rule
			--   effect-rule stock.stock_count.adjusts_on_hand
			--     on capability stock.stock_count.record
			--     stage in-transaction
			--     effect update stock.stock_item
			--     via capability stock.stock_item.adjust_to_count
			-- declares: recording a count and adjusting the on hand belong to
			-- one transaction, so the count and the on hand can never
			-- disagree. An earlier draft of this routine recorded the count
			-- without adjusting the on hand, which contradicted the
			-- declaration; the declaration is the meaning, so the routine was
			-- brought in line with it.
			UPDATE ` + schema + `.stock_items
				SET on_hand = v_counted
				WHERE warehouse_id = v_warehouse_id AND sku = v_sku;

			UPDATE ` + schema + `.objects SET value=p_payload, version=version+1
				WHERE application=p_application AND resource=p_resource AND version=p_expected
				RETURNING version INTO v_version;
			IF NOT FOUND THEN
				RETURN 0;
			END IF;
			RETURN v_version;
		END $count$`
}

// subjectStatements insert the clerk. They are separate from the grant rows
// because one subject holds several grants: the movement's grant and the stock
// count's grant are two rows in the boundary's authority table, and the subject
// must exist before either of them.
func subjectStatements(schema, subject string) []string {
	return []string{
		"INSERT INTO " + schema + ".subjects(subject, role) VALUES ('" + subject + "', 'stock-clerk')",
	}
}

func quote(s string) string { return "'" + s + "'" }

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}
