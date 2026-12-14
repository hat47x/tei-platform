/* The ROS 2 delivery of a relation-unique rule: how the keys of a relation, one
 * per message, become the reading the check asks for.
 *
 * A relation-unique rule's check takes a key-at-a-time reader
 * (tei_unique_relation_read_fn), not the generic tei_check_fn the ROS 2 adapter
 * carries. This wrapper is the adapter between the two, in the shape of the
 * date wrapper (#7961) and the presence wrapper (#8327): the node adds one key
 * per message, and the reader walks the keys the node accumulated, reporting
 * one key per call and ending with TEI_UNIQUE_DONE_KEYS.
 *
 * A no-overlap rule has its own wrapper (ros2_overlap_adapter.h). The two are
 * separate files rather than one, because a bundle that carries only one kind
 * of relation rule does not declare the other kind's reader types — one shared
 * header would not compile against a single-kind bundle.
 *
 * The wrapper holds no key state of its own: a relation-unique rule's keys are
 * the rows' own text, and the check is what remembers the keys it has seen. The
 * node decides when the relation is complete, and the reader reports coverage
 * only as the node stated it — an incomplete relation leaves the rule undecided
 * with relation-partially-read.
 */

#ifndef TEI_ROS2_UNIQUE_ADAPTER_H
#define TEI_ROS2_UNIQUE_ADAPTER_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "adapter.h"

/* tei_unique_key and tei_unique_relation_read_fn live in the generated header,
   which adapter.h includes. */

#ifdef __cplusplus
extern "C" {
#endif

/* The most keys one wrapper accumulates. */
#ifndef TEI_ROS2_UNIQUE_MAX_KEYS
#define TEI_ROS2_UNIQUE_MAX_KEYS 32
#endif

/* One key of a relation, as one message states it. The text is the message's
   own and must stay valid until the evaluation finishes. */
typedef struct {
    tei_value_state state;
    const char *text;
    size_t length;
} tei_ros2_unique_key;

/* The accumulated keys, plus what the node says about their completeness.
   cursor is the reader's own position; the node does not touch it. */
typedef struct {
    size_t count;
    size_t cursor;
    bool complete;
    tei_ros2_unique_key keys[TEI_ROS2_UNIQUE_MAX_KEYS];
} tei_ros2_unique;

/* tei_ros2_unique_add appends one message's key. It returns TEI_OK on success
   and TEI_RANGE_INVALID when the wrapper already holds the declared maximum. */
tei_status tei_ros2_unique_add(tei_ros2_unique *relation,
                                const tei_ros2_unique_key *key);

/* tei_ros2_unique_mark records what the node knows about completeness and
   resets the reader's position. */
void tei_ros2_unique_mark(tei_ros2_unique *relation, bool complete);

/* tei_ros2_unique_reset forgets the accumulated keys. */
void tei_ros2_unique_reset(tei_ros2_unique *relation);

/* The reader the relation-unique check calls. It reports one key per call and
   ends with TEI_UNIQUE_DONE_KEYS; coverage is the node's statement of whether
   every row arrived. */
tei_unique_read_state tei_ros2_unique_read(void *context, uint32_t relation,
                                            uint32_t attribute,
                                            tei_unique_key *out, bool *coverage);

#ifdef __cplusplus
}
#endif

#endif
