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
			"quantity NUMERIC NOT NULL, direction VARCHAR NOT NULL, moved_on DATE NOT NULL, counted_on DATE, " +
			"reservation_id BIGINT)",
		// The stock items the movements move. Its shape is the stock ledger's
		// persistence mapping for stock.stock_item: the on hand and the
		// reserved amount, keyed by the warehouse and the SKU.
		"CREATE TABLE " + schema + ".stock_items (" +
			"warehouse_id BIGINT NOT NULL, sku VARCHAR NOT NULL, on_hand NUMERIC NOT NULL, reserved NUMERIC NOT NULL, " +
			"last_movement_on DATE, PRIMARY KEY (warehouse_id, sku))",
		// The stock counts. Its shape is the stock ledger's persistence
		// mapping for stock.stock_count. A count is a fact about a moment:
		// it is never rewritten, and a second count for the same id is a
		// conflict.
		"CREATE TABLE " + schema + ".stock_counts (" +
			"stock_count_id BIGINT PRIMARY KEY, warehouse_id BIGINT NOT NULL, sku VARCHAR NOT NULL, " +
			"counted_quantity NUMERIC NOT NULL, counted_on DATE NOT NULL)",
		// The reservations. Its shape is the stock ledger's persistence
		// mapping for stock.reservation. The state is placed (the stock is
		// held), waiting (the order stands but no stock was free), or
		// cancelled (released). The warehouse_id names the stock row that
		// holds the reservation once placed; a waiting reservation names the
		// warehouse the order asked for.
		"CREATE TABLE " + schema + ".stock_reservations (" +
			"reservation_id BIGINT PRIMARY KEY, warehouse_id BIGINT NOT NULL, sku VARCHAR NOT NULL, " +
			"quantity NUMERIC NOT NULL, state VARCHAR NOT NULL, order_ref VARCHAR)",
		// The deployment's exclusion-unit policy for placing reservations.
		// One row; the owner routine reads it inside the placing transaction.
		// 'row' locks the stock row (availability is that row's own);
		// 'product' locks the product across warehouses (availability is the
		// product's total, served from rows in warehouse order). This is a
		// deployment choice, not per-request business data, so the payload
		// does not carry it.
		"CREATE TABLE " + schema + ".stock_config (" +
			"exclusion_unit TEXT NOT NULL)",
		// The Provider locks the authority row through a definer function, so a
		// least-privilege effect writer never needs the authority table's own
		// grant. This is the shape the boundary's integration fixture installs;
		// the body is deployment-owned and re-verified there.
		lockAuthority(schema),
		"REVOKE ALL ON FUNCTION " + schema +
			".lock_authority(TEXT,TEXT,TEXT,TEXT,TEXT,TEXT,BIGINT,BIGINT,BIGINT) FROM PUBLIC",
		ownerRoutine(schema),
		stockCountRoutine(schema),
		reservationRoutine(schema),
		projectionRoutine(schema),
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
			v_reservation_id BIGINT;
			v_res_state TEXT;
			v_res_qty NUMERIC;
			v_res_wh BIGINT;
			v_res_sku TEXT;
			v_reserved NUMERIC;
			v_stop BOOLEAN;
			v_res_id BIGINT;
			v_unit TEXT;
		BEGIN
			v_body := convert_from(p_payload, 'UTF8')::JSONB;
			v_movement_id := (v_body->>'movementId')::BIGINT;
			v_warehouse_id := (v_body->>'warehouseId')::BIGINT;
			v_sku := v_body->>'sku';
			v_quantity := NULLIF(v_body->>'quantity','')::NUMERIC;
			v_direction := v_body->>'direction';
			v_moved_on := (v_body->>'movedOn')::DATE;
			v_counted_on := NULLIF(v_body->>'countedOn','')::DATE;
			v_reservation_id := NULLIF(v_body->>'reservationId','')::BIGINT;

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
			IF p_resource = 'stock.reservation' THEN
				RETURN ` + schema + `.apply_reservation(p_application, p_resource, p_expected, p_payload, p_operation);
			END IF;
			IF p_resource = 'stock.stock_item' THEN
				RETURN ` + schema + `.apply_projection(p_application, p_resource, p_expected, p_payload, p_operation);
			END IF;

			-- stock.movement.quantity_positive: 0 and negative are refused.
			-- An absent quantity is invalid input, not a pass-through of the
			-- NULL comparison.
			IF v_quantity IS NULL THEN RETURN -2; END IF;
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
				(movement_id, warehouse_id, sku, quantity, direction, moved_on, counted_on, reservation_id)
				VALUES (v_movement_id, v_warehouse_id, v_sku, v_quantity, v_direction, v_moved_on, v_counted_on, v_reservation_id)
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

			-- A SHIPMENT that names a reservation consumes that hold in THIS
			-- transaction. This is what the effect rule
			--   effect-rule stock.movement.consumes_reservation
			--     on capability stock.movement.record
			--     stage in-transaction
			--     effect update stock.reservation
			--     via capability stock.reservation.consume
			-- declares: the outbound stock and the hold it releases from the
			-- reservation belong to one transaction, so the goods never leave
			-- while the hold stays behind. This is the seam between the order
			-- side (which placed the hold) and this ledger.
			--
			-- The hold must be placed, and the shipment must ship the whole
			-- hold (partial shipments are not declared here). A mismatch is a
			-- business refusal: the movement rolls back with it.
			IF v_direction = 'out' AND v_reservation_id IS NOT NULL THEN
				SELECT state, quantity, warehouse_id, sku
					INTO v_res_state, v_res_qty, v_res_wh, v_res_sku
					FROM ` + schema + `.stock_reservations
					WHERE reservation_id = v_reservation_id
					FOR UPDATE;
				IF NOT FOUND THEN RETURN -1; END IF;
				IF v_res_state <> 'placed' THEN RETURN -1; END IF;
				IF v_res_wh <> v_warehouse_id OR v_res_sku <> v_sku THEN RETURN -1; END IF;
				IF v_res_qty <> v_quantity THEN RETURN -1; END IF;
				UPDATE ` + schema + `.stock_items
					SET reserved = reserved - v_res_qty
					WHERE warehouse_id = v_warehouse_id AND sku = v_sku;
				UPDATE ` + schema + `.stock_reservations
					SET state = 'fulfilled'
					WHERE reservation_id = v_reservation_id;
			END IF;

			-- An ARRIVAL (direction 'in') fulfils the waiting reservations for
			-- this SKU at this warehouse, in the SAME transaction. This is
			-- what the effect rule
			--   effect-rule stock.movement.fulfills_waiting
			--     on capability stock.movement.record
			--     stage in-transaction
			--     effect update stock.reservation
			--     via capability stock.reservation.fulfill
			-- declares: the arrival and the filling of the waiting queue
			-- belong to one transaction, so the stock never arrives without
			-- the waiting orders seeing it.
			--
			-- The queue is served in receiving order (reservation_id
			-- ascending) and the walk STOPS at the first waiting reservation
			-- the free stock cannot cover: a later, smaller order does not
			-- overtake an earlier, larger one (Issue #6085, receiving-order
			-- fairness).
			IF v_direction = 'in' THEN
				v_stop := FALSE;
				FOR v_res_id, v_res_qty IN
					SELECT reservation_id, quantity FROM ` + schema + `.stock_reservations
					WHERE warehouse_id = v_warehouse_id AND sku = v_sku AND state = 'waiting'
					ORDER BY reservation_id
					FOR UPDATE
				LOOP
					EXIT WHEN v_stop;
					SELECT on_hand, reserved INTO v_on_hand, v_reserved
						FROM ` + schema + `.stock_items
						WHERE warehouse_id = v_warehouse_id AND sku = v_sku
						FOR UPDATE;
					IF (v_on_hand - v_reserved) >= v_res_qty THEN
						UPDATE ` + schema + `.stock_items
							SET reserved = reserved + v_res_qty
							WHERE warehouse_id = v_warehouse_id AND sku = v_sku;
						UPDATE ` + schema + `.stock_reservations
							SET state = 'placed'
							WHERE reservation_id = v_res_id;
					ELSE
						v_stop := TRUE;
					END IF;
				END LOOP;
			END IF;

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
// grantStatements install one authority row. The resource-version rows are
// the installer's job, deduplicated by resource: placing and releasing share
// the reservation's resource, so a per-grant insert would collide on the
// primary key.
func grantStatements(schema string, grant authorityRow) []string {
	return []string{
		"INSERT INTO " + schema + ".authority(application, capability, subject, action, resource, source, subject_link, membership, policy, enabled) VALUES (" +
			quote(grant.Application) + "," + quote(grant.Capability) + "," + quote(grant.Subject) + "," + quote(grant.Action) + "," +
			quote(grant.Resource) + "," + quote(grant.Source) + "," + itoa(grant.SubjectLink) + "," + itoa(grant.Membership) + "," +
			itoa(grant.Policy) + ", TRUE)",
	}
}

// stockItemStatements insert the stock items the movements move. They are
// separate from the grant rows because the items exist once per schema, while
// the grants are one row per capability and resource. The on hand starts at
// 100 so an incoming movement of 30 leaves 130 and an outgoing one of 12
// leaves 88; a withdrawal of more than the on hand is refused.
func stockItemStatements(schema string) []string {
	// SKU-W sits at zero on hand: the FIFO scenario places two waiting
	// reservations on it and then arrives one unit. SKU-S exists in both
	// warehouses (2 in warehouse 1, none in warehouse 2): the exclusion-unit
	// scenario places against both.
	return []string{
		"INSERT INTO " + schema + ".stock_items(warehouse_id, sku, on_hand, reserved) VALUES " +
			"(1,'SKU-A',100,0),(1,'SKU-B',50,0),(2,'SKU-D',80,0)," +
			"(1,'SKU-W',0,0),(1,'SKU-S',2,0),(2,'SKU-S',0,0)",
		// The deployment's exclusion-unit policy. The row unit is the
		// default; the exclusion-unit test switches it to 'product' between
		// scenarios.
		"INSERT INTO " + schema + ".stock_config(exclusion_unit) VALUES ('row')",
	}
}

// reservationStatements seed the waiting queue the FIFO scenario fills. Both
// reservations ask for one unit of SKU-W at warehouse 1, whose on hand is
// zero, so both stand waiting; their ids fix the receiving order.
func reservationStatements(schema string) []string {
	return []string{
		"INSERT INTO " + schema + ".stock_reservations(reservation_id, warehouse_id, sku, quantity, state, order_ref) VALUES " +
			"(401, 1, 'SKU-W', 1, 'waiting', 'SO-1')," +
			"(402, 1, 'SKU-W', 1, 'waiting', 'SO-2')",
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

// projectionRoutine is the deployment-owned apply function for the stock
// items' projection column. The after-commit effect rule
// stock.movement.projects_last_movement routes here through the boundary AFTER
// the movement's transaction has committed: it writes the movement's date into
// the stock row's last_movement_on. It is a projection — a failure here does
// not roll the committed movement back; the journal carries the failure and
// the value stays stale until the next run.
func projectionRoutine(schema string) string {
	return `CREATE FUNCTION ` + schema + `.apply_projection(
		p_application TEXT, p_resource TEXT, p_expected BIGINT, p_payload BYTEA, p_operation TEXT)
		RETURNS BIGINT LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $proj$
		DECLARE
			v_version BIGINT;
			v_body JSONB;
			v_warehouse_id BIGINT;
			v_sku TEXT;
			v_moved_on DATE;
		BEGIN
			v_body := convert_from(p_payload, 'UTF8')::JSONB;
			v_warehouse_id := (v_body->>'warehouseId')::BIGINT;
			v_sku := v_body->>'sku';
			v_moved_on := (v_body->>'movedOn')::DATE;

			UPDATE ` + schema + `.stock_items
				SET last_movement_on = v_moved_on
				WHERE warehouse_id = v_warehouse_id AND sku = v_sku;
			IF NOT FOUND THEN RETURN -1; END IF;

			UPDATE ` + schema + `.objects SET value=p_payload, version=version+1
				WHERE application=p_application AND resource=p_resource AND version=p_expected
				RETURNING version INTO v_version;
			IF NOT FOUND THEN
				RETURN 0;
			END IF;
			RETURN v_version;
		END $proj$`
}

// reservationRoutine is the deployment-owned apply function for the
// reservations. The payload's `kind` names the operation ("place" or
// "release") because the boundary passes the resource, not the capability, and
// placing and releasing share the stock.reservation resource.
//
// The placement decides availability and takes the exclusion lock in ONE
// transaction (Issue #6085): the confirmation and the holding cannot come
// apart. The exclusion unit is the deployment's policy, read from
// stock_config inside the transaction:
//
//   - 'row' (the default): availability is the asked warehouse's own row
//     (on_hand - reserved), and the lock is that row's FOR UPDATE. Two
//     warehouses holding the same SKU are independent.
//   - 'product': availability is the product's total across ALL warehouses,
//     and the lock is a transaction advisory lock on the product, so only one
//     placement for the product runs at a time. The stock is served from rows
//     in warehouse order (splitting across rows when one row cannot cover the
//     whole quantity), which is where the unit's difference appears in the
//     outcome: an order aimed at an empty warehouse can still be placed from
//     another warehouse's stock.
//
// A placement that finds no free stock still RECORDS the reservation (state
// waiting): the policy allows orders to stand under shortage. A placement
// whose stock item is unknown is refused (the movements do not create rows
// either). The signal contract is the same as the other paths.
func reservationRoutine(schema string) string {
	return `CREATE FUNCTION ` + schema + `.apply_reservation(
		p_application TEXT, p_resource TEXT, p_expected BIGINT, p_payload BYTEA, p_operation TEXT)
		RETURNS BIGINT LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $resv$
		DECLARE
			v_version BIGINT;
			v_body JSONB;
			v_kind TEXT;
			v_res_id BIGINT;
			v_warehouse_id BIGINT;
			v_sku TEXT;
			v_quantity NUMERIC;
			v_order_ref TEXT;
			v_state TEXT;
			v_unit TEXT;
			v_available NUMERIC;
			v_remaining NUMERIC;
			v_serving_warehouse BIGINT;
			v_row_on_hand NUMERIC;
			v_row_reserved NUMERIC;
			v_release_state TEXT;
			v_release_qty NUMERIC;
			v_release_wh BIGINT;
			v_release_sku TEXT;
			v_stop BOOLEAN;
			v_on_hand NUMERIC;
			v_reserved NUMERIC;
			v_res_qty NUMERIC;
		BEGIN
			v_body := convert_from(p_payload, 'UTF8')::JSONB;
			v_kind := v_body->>'kind';
			v_res_id := (v_body->>'reservationId')::BIGINT;
			v_warehouse_id := (v_body->>'warehouseId')::BIGINT;
			v_sku := v_body->>'sku';
			v_quantity := NULLIF(v_body->>'quantity','')::NUMERIC;
			v_order_ref := v_body->>'orderRef';

			IF v_kind = 'release' THEN
				-- Release an existing reservation. A placed reservation held
				-- stock, so its row's reserved goes back down; a waiting one
				-- held nothing and just leaves the queue. Either way the
				-- state becomes cancelled. Releasing an unknown reservation
				-- is refused: there is nothing to release.
				SELECT state, quantity, warehouse_id, sku
					INTO v_release_state, v_release_qty, v_release_wh, v_release_sku
					FROM ` + schema + `.stock_reservations
					WHERE reservation_id = v_res_id
					FOR UPDATE;
				IF NOT FOUND THEN RETURN -1; END IF;
				IF v_release_state = 'cancelled' THEN RETURN -1; END IF;
				-- A fulfilled hold left with the goods: releasing it would
				-- subtract a hold that no longer exists and drive the row's
				-- reserved negative.
				IF v_release_state = 'fulfilled' THEN RETURN -1; END IF;
				IF v_release_state = 'placed' THEN
					UPDATE ` + schema + `.stock_items
						SET reserved = reserved - v_release_qty
						WHERE warehouse_id = v_release_wh AND sku = v_release_sku;
				END IF;
				UPDATE ` + schema + `.stock_reservations
					SET state = 'cancelled'
					WHERE reservation_id = v_res_id;

				-- The capacity the release freed is offered to the waiting
				-- queue in THIS transaction, the same way an arrival is: the
				-- effect rule stock.reservation.release.fulfills_waiting
				-- declares it. Receiving order (reservation_id ascending), and
				-- the walk stops at the first waiting reservation the free
				-- stock cannot cover.
				v_stop := FALSE;
				FOR v_res_id, v_res_qty IN
					SELECT reservation_id, quantity FROM ` + schema + `.stock_reservations
					WHERE warehouse_id = v_release_wh AND sku = v_release_sku AND state = 'waiting'
					ORDER BY reservation_id
					FOR UPDATE
				LOOP
					EXIT WHEN v_stop;
					SELECT on_hand, reserved INTO v_on_hand, v_reserved
						FROM ` + schema + `.stock_items
						WHERE warehouse_id = v_release_wh AND sku = v_release_sku
						FOR UPDATE;
					IF (v_on_hand - v_reserved) >= v_res_qty THEN
						UPDATE ` + schema + `.stock_items
							SET reserved = reserved + v_res_qty
							WHERE warehouse_id = v_release_wh AND sku = v_release_sku;
						UPDATE ` + schema + `.stock_reservations
							SET state = 'placed'
							WHERE reservation_id = v_res_id;
					ELSE
						v_stop := TRUE;
					END IF;
				END LOOP;
			ELSIF v_kind = 'place' THEN
				-- The quantity must be a positive measurement of demand.
				IF v_quantity IS NULL OR v_quantity <= 0 THEN RETURN -1; END IF;

				-- The deployment's exclusion unit. An unknown unit is refused:
				-- placing under an undecided policy would decide nothing.
				SELECT exclusion_unit INTO v_unit FROM ` + schema + `.stock_config LIMIT 1;
				IF v_unit IS NULL THEN v_unit := 'row'; END IF;
				IF v_unit NOT IN ('row','product') THEN RETURN -1; END IF;

				IF v_unit = 'product' THEN
					-- One placement for the product at a time, across
					-- warehouses. The transaction-scoped advisory lock is
					-- released at commit or rollback with everything else.
					PERFORM pg_advisory_xact_lock(hashtext(v_sku));
				END IF;

				-- The reservation identity. A second write for the same id is
				-- a conflict, not a new reservation.
				IF EXISTS (
					SELECT 1 FROM ` + schema + `.stock_reservations
					WHERE reservation_id = v_res_id
				) THEN RETURN 0; END IF;

				IF v_unit = 'row' THEN
					-- Availability is the asked warehouse's own row, locked
					-- so the confirmation and the holding are one step. A
					-- warehouse that does not hold the SKU has no row: the
					-- order still stands (waiting) rather than being
					-- refused, because refusing the placement would refuse
					-- the order, and the policy lets orders stand under
					-- shortage. The queue fills when the row exists and
					-- stock arrives.
					SELECT on_hand, reserved INTO v_row_on_hand, v_row_reserved
						FROM ` + schema + `.stock_items
						WHERE warehouse_id = v_warehouse_id AND sku = v_sku
						FOR UPDATE;
					IF FOUND AND (v_row_on_hand - v_row_reserved) >= v_quantity THEN
						UPDATE ` + schema + `.stock_items
							SET reserved = reserved + v_quantity
							WHERE warehouse_id = v_warehouse_id AND sku = v_sku;
						v_state := 'placed';
					ELSE
						v_state := 'waiting';
					END IF;
					v_serving_warehouse := v_warehouse_id;
				ELSE
					-- The product is one pool, but a placement takes its
					-- WHOLE quantity from ONE row: the row with the largest
					-- free stock (ties go to the lower warehouse). Splitting
					-- a placement across rows is deliberately unsupported —
					-- a reservation that spanned rows could not be released
					-- or consumed from a single record without a
					-- per-warehouse allocation table, and an earlier draft
					-- that split placements recorded a warehouse the hold
					-- was not on (measured: A=0, B=5, request 3 recorded A;
					-- releasing it took 5 from A alone and drove A negative).
					-- If no single row covers the whole quantity, the order
					-- waits with EVERY row unchanged: a partial hold that
					-- still reports placed is a false success.
					SELECT warehouse_id, on_hand, reserved
						INTO v_serving_warehouse, v_row_on_hand, v_row_reserved
						FROM ` + schema + `.stock_items
						WHERE sku = v_sku
						ORDER BY (on_hand - reserved) DESC, warehouse_id
						LIMIT 1
						FOR UPDATE;
					IF FOUND AND (v_row_on_hand - v_row_reserved) >= v_quantity THEN
						UPDATE ` + schema + `.stock_items
							SET reserved = reserved + v_quantity
							WHERE warehouse_id = v_serving_warehouse AND sku = v_sku;
						v_state := 'placed';
					ELSE
						v_state := 'waiting';
						IF NOT FOUND THEN
							-- The product has no row anywhere: the order
							-- waits at the warehouse it asked for.
							v_serving_warehouse := v_warehouse_id;
						END IF;
					END IF;
				END IF;

				INSERT INTO ` + schema + `.stock_reservations
					(reservation_id, warehouse_id, sku, quantity, state, order_ref)
					VALUES (v_res_id, v_serving_warehouse, v_sku, v_quantity, v_state, v_order_ref);
			ELSE
				RETURN -2;
			END IF;

			UPDATE ` + schema + `.objects SET value=p_payload, version=version+1
				WHERE application=p_application AND resource=p_resource AND version=p_expected
				RETURNING version INTO v_version;
			IF NOT FOUND THEN
				RETURN 0;
			END IF;
			RETURN v_version;
		END $resv$`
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
