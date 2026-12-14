#include "ros2_overlap_adapter.h"

tei_status tei_ros2_overlap_add(tei_ros2_overlap *relation,
                                 const tei_ros2_overlap_row *row)
{
    if (relation == NULL || row == NULL) {
        return TEI_READER_ERROR;
    }
    if (relation->count == TEI_ROS2_OVERLAP_MAX_ROWS) {
        return TEI_RANGE_INVALID;
    }
    relation->rows[relation->count] = *row;
    ++relation->count;
    return TEI_OK;
}

void tei_ros2_overlap_mark(tei_ros2_overlap *relation, bool complete)
{
    if (relation == NULL) {
        return;
    }
    relation->complete = complete;
    /* A fresh evaluation starts from the first row. */
    relation->cursor = 0u;
}

void tei_ros2_overlap_reset(tei_ros2_overlap *relation)
{
    if (relation == NULL) {
        return;
    }
    relation->count = 0u;
    relation->cursor = 0u;
    relation->complete = false;
}

tei_overlap_read_state tei_ros2_overlap_read(void *context, uint32_t relation,
                                              uint32_t start, uint32_t end,
                                              uint32_t group,
                                              tei_overlap_row *out, bool *coverage)
{
    tei_ros2_overlap *rows = context;
    const tei_ros2_overlap_row *row;
    size_t index;

    (void)relation;
    (void)start;
    (void)end;
    (void)group;

    if (rows == NULL || out == NULL) {
        return TEI_OVERLAP_DONE_ROWS;
    }
    if (rows->cursor >= rows->count) {
        if (coverage != NULL) {
            /* coverage is the node's statement: the wrapper reports what it
               was told and never claims a completeness it was not given. */
            *coverage = rows->complete;
        }
        return TEI_OVERLAP_DONE_ROWS;
    }
    index = rows->cursor;
    ++rows->cursor;
    row = &rows->rows[index];

    out->start.state = row->start_state;
    out->start.day = row->start_day;
    out->end.state = row->end_state;
    out->end.day = row->end_day;
    /* The group value is carried always: a rule that does not group ignores
       it, and a rule that groups reads it. Filling it unconditionally is what
       lets one node carry both kinds of no-overlap rule. The length is counted
       here rather than with the library's strlen, which a freestanding link
       does not carry. */
    out->group_state = row->group_state;
    out->group_text = row->group_text;
    {
        size_t length = 0u;
        while (row->group_text != NULL && row->group_text[length] != '\0') {
            ++length;
        }
        out->group_length = length;
    }
    return TEI_OVERLAP_MORE_ROWS;
}
