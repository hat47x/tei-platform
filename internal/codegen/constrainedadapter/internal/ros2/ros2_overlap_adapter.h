/* The ROS 2 delivery of a no-overlap rule: how the periodic rows of a relation,
 * which arrive one message at a time, become the reading the check asks for.
 *
 * A no-overlap rule's check takes a row-at-a-time reader (tei_overlap_read_fn),
 * not the generic tei_check_fn the ROS 2 adapter carries. This wrapper is the
 * adapter between the two, in the shape of the date wrapper (#7961) and the
 * presence wrapper (#8327): the node adds one row per message, and the reader
 * walks the rows the node accumulated, reporting one row per call and ending
 * with TEI_OVERLAP_DONE_ROWS.
 *
 * A relation-unique rule has its own wrapper (ros2_unique_adapter.h). The two
 * are separate files rather than one, because a bundle that carries only one
 * kind of relation rule does not declare the other kind's reader types — one
 * shared header would not compile against a single-kind bundle.
 *
 * Two design decisions are stated here rather than hidden in code:
 *
 *   1. The node decides when the relation is complete. A subscription cannot
 *      know whether more rows follow, so the node tells the wrapper. The reader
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
 */

#ifndef TEI_ROS2_OVERLAP_ADAPTER_H
#define TEI_ROS2_OVERLAP_ADAPTER_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "adapter.h"

/* tei_overlap_row and tei_overlap_read_fn live in the generated header, which
   adapter.h includes. */

#ifdef __cplusplus
extern "C" {
#endif

/* The most rows one wrapper accumulates. A node whose relation has more rows
   than this cannot hold it, and its add call says so rather than dropping a
   row silently. */
#ifndef TEI_ROS2_OVERLAP_MAX_ROWS
#define TEI_ROS2_OVERLAP_MAX_ROWS 32
#endif

/* One row of a period relation, as one message states it.
 *
 * start_day and end_day are the row's day index (days since the epoch, the
 * convention tei_overlap_date.day uses), with the states saying whether the
 * message carried the value at all. A rule that groups its rows also reads the
 * row's group value, so the group fields are carried always and ignored by a
 * rule that does not group.
 */
typedef struct {
    tei_value_state start_state;
    int32_t start_day;
    tei_value_state end_state;
    int32_t end_day;
    tei_value_state group_state;
    const char *group_text;
} tei_ros2_overlap_row;

/* The accumulated periods, plus what the node says about its completeness.
   cursor is the reader's own position; the node does not touch it. */
typedef struct {
    size_t count;
    size_t cursor;
    bool complete;
    tei_ros2_overlap_row rows[TEI_ROS2_OVERLAP_MAX_ROWS];
} tei_ros2_overlap;

/* tei_ros2_overlap_add appends one message's row. It returns TEI_OK on success
   and TEI_RANGE_INVALID when the wrapper already holds the declared maximum.
   The caller must not append a row it was told to refuse. */
tei_status tei_ros2_overlap_add(tei_ros2_overlap *relation,
                                 const tei_ros2_overlap_row *row);

/* tei_ros2_overlap_mark records what the node knows about completeness and
   resets the reader's position, so a node that evaluates the same relation
   again starts from the first row. */
void tei_ros2_overlap_mark(tei_ros2_overlap *relation, bool complete);

/* tei_ros2_overlap_reset forgets the accumulated rows. */
void tei_ros2_overlap_reset(tei_ros2_overlap *relation);

/* The reader the no-overlap check calls. It reports one row per call and ends
   with TEI_OVERLAP_DONE_ROWS; coverage is set only after the last row, and is
   the node's statement of whether every row arrived. */
tei_overlap_read_state tei_ros2_overlap_read(void *context, uint32_t relation,
                                              uint32_t start, uint32_t end,
                                              uint32_t group,
                                              tei_overlap_row *out, bool *coverage);

#ifdef __cplusplus
}
#endif

#endif
