/* The ROS 2 delivery of a relation rule: how the rows of a relation, which
 * arrive one message at a time, become the reading a relation check asks for.
 *
 * A relation rule's check takes a row-at-a-time reader
 * (tei_overlap_read_fn / tei_unique_relation_read_fn), not the generic
 * tei_check_fn the ROS 2 adapter carries. This wrapper is the adapter between
 * the two, in the shape of the date wrapper (#7961) and the presence wrapper
 * (#8327): the node adds one row per message, and the reader walks the rows the
 * node accumulated, reporting one row per call and ending with
 * TEI_OVERLAP_DONE_ROWS / TEI_UNIQUE_DONE_KEYS.
 *
 * Three design decisions are stated here rather than hidden in code:
 *
 *   1. The node decides when a relation is complete. A subscription cannot know
 *      whether more rows follow, so the node tells the wrapper. The reader
 *      reports coverage only as the node stated it and never claims a
 *      completeness it was not told; an incomplete relation leaves the rule
 *      undecided with relation-partially-read, which is the algebra the
 *      standard parts already implement. This is the coupling a relation has
 *      and a value rule does not: a value rule's reading is one message, a
 *      relation's rows arrive across several.
 *
 *   2. The node supplies the day numbers. The no-overlap standard part works on
 *      a day index (the same number the shared expectation table uses: days
 *      since the epoch), not on a calendar text. Converting a message's own
 *      time representation (text, epoch seconds, a civil date triple) into that
 *      index is the node's business — it is the only side that knows what its
 *      message carries — and the wrapper does not parse, so it holds no second
 *      copy of the calendar rules.
 *
 *   3. The wrapper holds no key state of its own. A relation-unique rule's
 *      keys are the rows' own text; the check remembers the keys it has seen.
 */

#ifndef TEI_ROS2_RELATION_ADAPTER_H
#define TEI_ROS2_RELATION_ADAPTER_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "adapter.h"

/* The relation types (tei_overlap_row, tei_unique_key and their readers) live
   in the generated header, which adapter.h includes. */

#ifdef __cplusplus
extern "C" {
#endif

/* The most rows one wrapper accumulates. A node whose relation has more rows
   than this cannot hold it, and its add call says so rather than dropping a
   row silently. */
#ifndef TEI_ROS2_RELATION_MAX_ROWS
#define TEI_ROS2_RELATION_MAX_ROWS 32
#endif

/* One row of the relation, as one message states it.
 *
 * A relation-unique rule reads the row's key: key_text is that field, and its
 * text must stay valid until the evaluation finishes.
 *
 * A no-overlap rule reads the row's period: start_day and end_day are its day
 * index (days since the epoch, the convention tei_overlap_date.day uses), with
 * the states saying whether the message carried the value at all. A rule that
 * groups its rows also reads the row's group value, so the group fields are
 * carried always and ignored by a rule that does not group.
 */
typedef struct {
    tei_value_state key_state;
    const char *key_text;
    size_t key_length;
    tei_value_state start_state;
    int32_t start_day;
    tei_value_state end_state;
    int32_t end_day;
    /* The group value, read only by a rule that groups its rows. The standard
       part ignores it when the rule does not group, so a node that carries
       both kinds of rule fills it always and is never wrong. */
    tei_value_state group_state;
    const char *group_text;
} tei_ros2_relation_row;

/* The accumulated relation, plus what the node says about its completeness.
   cursor is the reader's own position; the node does not touch it. */
typedef struct {
    size_t count;
    size_t cursor;
    bool complete;
    tei_ros2_relation_row rows[TEI_ROS2_RELATION_MAX_ROWS];
} tei_ros2_relation;

/* tei_ros2_relation_add appends one message's row. It returns TEI_OK on
   success and TEI_RANGE_INVALID when the relation already holds the declared
   maximum. The caller must not append a row it was told to refuse. */
tei_status tei_ros2_relation_add(tei_ros2_relation *relation,
                                  const tei_ros2_relation_row *row);

/* tei_ros2_relation_mark records what the node knows about completeness and
   resets the reader's position, so a node that evaluates the same relation
   again starts from the first row. */
void tei_ros2_relation_mark(tei_ros2_relation *relation, bool complete);

/* tei_ros2_relation_reset forgets the accumulated rows. */
void tei_ros2_relation_reset(tei_ros2_relation *relation);

/* The no-overlap reader. It reports one row per call and ends with
   TEI_OVERLAP_DONE_ROWS; coverage is set only after the last row, and is the
   node's statement of whether every row arrived. */
tei_overlap_read_state tei_ros2_relation_overlap_read(void *context, uint32_t relation,
                                                       uint32_t start, uint32_t end,
                                                       uint32_t group,
                                                       tei_overlap_row *out, bool *coverage);

/* The relation-unique reader. It reports one key per call and ends with
   TEI_UNIQUE_DONE_KEYS; coverage is the node's statement, as above. */
tei_unique_read_state tei_ros2_relation_unique_read(void *context, uint32_t relation,
                                                     uint32_t attribute,
                                                     tei_unique_key *out, bool *coverage);

#ifdef __cplusplus
}
#endif

#endif
