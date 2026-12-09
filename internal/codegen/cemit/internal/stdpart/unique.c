/* The relation-unique rule: no two rows of a relation share a key.
 *
 * The reader hands the rule one key at a time through a callback, in read
 * order. The rule keeps the present keys it has seen, so a present key can be
 * compared against every present key before it: one reading is enough, and a
 * duplicate that was seen settles the rule before anything else is reported.
 *
 * The keys are remembered in an array whose length is the generation's
 * declared limit (TEI_UNIQUE_MAX_KEYS). A relation with more present keys
 * than the limit holds is not readable by this bundle, and the rule says so
 * with TEI_RANGE_INVALID instead of guessing an answer. Keeping the keys is
 * what makes one reading enough.
 *
 * The rule answers as the evaluator answers (the Go table in
 * internal/codegen/uniqueexpectations is the shared authority):
 *
 *   - two present keys that are equal settle the rule as not satisfied
 *     whatever else is unknown — no unread row can undo a duplicate that was
 *     seen;
 *   - a key that was not read, beside at least one other row, leaves the
 *     rule undecided (it could collide with that other row);
 *   - a relation of which only a part was read leaves the rule undecided;
 *   - two or more rows that hold no value leave the rule undecided (whether
 *     they share a key is not stated);
 *   - otherwise the rule is satisfied.
 *
 * A key is text of any length, so the reader hands it as a pointer and a
 * length, and the rule compares keys by content. A key the reader reports as
 * null or not fetched carries no text, and the rule counts it but never
 * compares it.
 */

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

/* tei_unique_equal compares two keys by content. A freestanding target has no
   library memcmp to call, so the comparison walks the bytes itself; the loop
   is what memcmp would inline to, and it keeps the decision path free of a
   library dependency. */
static bool tei_unique_equal(const char *a, const char *b, size_t length)
{
    size_t i;
    for (i = 0; i < length; ++i) {
        if (a[i] != b[i]) {
            return false;
        }
    }
    return true;
}

tei_status tei_check_relation_unique(tei_unique_relation_read_fn read, void *ctx,
                                     uint32_t relation, uint32_t attribute,
                                     tei_result *result, tei_reason *reason,
                                     uint32_t *about)
{
    /* The keys the rule has seen. The number is the generation's declared
       limit: a bundle that cannot hold the relation's keys cannot decide the
       rule. */
    static const char *seen_text[TEI_UNIQUE_MAX_KEYS];
    static size_t seen_length[TEI_UNIQUE_MAX_KEYS];
    size_t seen_count = 0;
    size_t present_count = 0;
    size_t null_count = 0;
    size_t not_fetched_count = 0;
    size_t rows = 0;
    bool coverage = true;
    tei_unique_key key;
    tei_unique_read_state state;

    if (result == NULL || reason == NULL || about == NULL) {
        return TEI_RANGE_INVALID;
    }
    if (read == NULL) {
        return TEI_READER_ERROR;
    }

    while ((state = read(ctx, relation, attribute, &key, &coverage)) == TEI_UNIQUE_MORE_KEYS) {
        ++rows;
        if (key.state == TEI_PRESENT) {
            if (key.text == NULL) {
                return TEI_INVALID_READING;
            }
            ++present_count;
            /* A duplicate that was seen settles the rule before anything
               else is reported: no unread row can undo it. */
            for (size_t i = 0; i < seen_count; ++i) {
                if (seen_length[i] == key.length &&
                    tei_unique_equal(seen_text[i], key.text, key.length)) {
                    *result = TEI_NOT_SATISFIED;
                    *reason = TEI_REASON_NONE;
                    *about = relation;
                    return TEI_OK;
                }
            }
            if (seen_count == TEI_UNIQUE_MAX_KEYS) {
                return TEI_RANGE_INVALID;
            }
            seen_text[seen_count] = key.text;
            seen_length[seen_count] = key.length;
            ++seen_count;
        } else if (key.state == TEI_NULL) {
            if (key.text != NULL) {
                return TEI_INVALID_READING;
            }
            ++null_count;
        } else if (key.state == TEI_NOT_FETCHED) {
            if (key.text != NULL) {
                return TEI_INVALID_READING;
            }
            ++not_fetched_count;
        } else {
            return TEI_INVALID_READING;
        }
    }
    if (state != TEI_UNIQUE_DONE_KEYS) {
        return TEI_READER_ERROR;
    }

    /* No duplicate. Now the undecided reasons, in the order the evaluator
       reports them: what reading more could settle before what it could
       not. An unread key beside another row could collide with it. */
    if (not_fetched_count > 0 && rows > 1) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_RELATION_KEY_NOT_FETCHED;
        *about = relation;
        return TEI_OK;
    }
    if (!coverage) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_RELATION_PARTIALLY_READ;
        *about = relation;
        return TEI_OK;
    }
    if (null_count > 1) {
        *result = TEI_UNDECIDED;
        *reason = TEI_REASON_RELATION_KEY_NULL;
        *about = relation;
        return TEI_OK;
    }
    *result = TEI_SATISFIED;
    *reason = TEI_REASON_NONE;
    *about = relation;
    return TEI_OK;
}
