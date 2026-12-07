/* The relation-unique rule: no two rows of a relation share a key.
 *
 * The reader hands the rule one key at a time through a callback, in read
 * order. The rule keeps no list of keys: each new present key is compared
 * against every present key read before it, so the memory of the decision
 * path is bounded by one reading and one comparison counter, whatever the
 * number of rows. The price is O(n^2) comparisons, which a small target pays
 * gladly for a bounded stack.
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

/* The generated header that includes this file declares the value states,
   the status codes and the attribute numbers the rule reads. */

/* The shape of one key the reader reports. state is one of the value states
   the generated header declares; text and length are set only when the state
   is TEI_PRESENT. */
typedef struct {
    tei_value_state state;
    const char *text;
    size_t length;
} tei_unique_key;

typedef tei_status (*tei_unique_read_fn)(void *context, uint32_t relation,
                                         uint32_t attribute, tei_unique_key *out);

typedef enum {
    TEI_UNIQUE_MORE_KEYS = 1,  /* the reader has another key to report */
    TEI_UNIQUE_DONE_KEYS = 2,  /* every key of the relation was reported */
} tei_unique_read_state;

/* The reader reports one key per call and returns TEI_UNIQUE_MORE_KEYS while
   more keys follow and TEI_UNIQUE_DONE_KEYS after the last one. coverage is
   set to true when the reader read every row of the relation and false when
   it read only a part; it is meaningful only after the last key. */
typedef tei_unique_read_state (*tei_unique_relation_read_fn)(
    void *context, uint32_t relation, uint32_t attribute,
    tei_unique_key *out, bool *coverage);

/* The most present keys one evaluation remembers. The number is declared at
   generation time, because a bundle that cannot hold the relation's keys
   cannot decide the rule. */
#ifndef TEI_UNIQUE_MAX_KEYS
#define TEI_UNIQUE_MAX_KEYS 64
#endif

/* tei_check_relation_unique decides the rule. The order of the checks
   follows the evaluator: a duplicate that was seen settles the rule before
   what reading more could settle is reported, and the partially-read relation
   is reported before the empty rows, because reading the rest could still
   produce a duplicate. */
tei_status tei_check_relation_unique(tei_unique_relation_read_fn read, void *ctx,
                                     uint32_t relation, uint32_t attribute,
                                     tei_result *result, tei_reason *reason,
                                     uint32_t *about);

