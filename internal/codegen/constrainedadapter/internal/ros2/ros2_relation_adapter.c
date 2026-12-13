#include "ros2_relation_adapter.h"

tei_status tei_ros2_relation_add(tei_ros2_relation *relation,
                                  const tei_ros2_relation_row *row)
{
    if (relation == NULL || row == NULL) {
        return TEI_READER_ERROR;
    }
    if (relation->count == TEI_ROS2_RELATION_MAX_ROWS) {
        return TEI_RANGE_INVALID;
    }
    relation->rows[relation->count] = *row;
    ++relation->count;
    return TEI_OK;
}

void tei_ros2_relation_mark(tei_ros2_relation *relation, bool complete)
{
    if (relation == NULL) {
        return;
    }
    relation->complete = complete;
    /* A fresh evaluation starts from the first row. */
    relation->cursor = 0u;
}

void tei_ros2_relation_reset(tei_ros2_relation *relation)
{
    if (relation == NULL) {
        return;
    }
    relation->count = 0u;
    relation->cursor = 0u;
    relation->complete = false;
}

/* coverage is the node's statement of whether every row arrived. The wrapper
   reports it as told and never claims a completeness it was not given. */
static bool ros2_relation_coverage(const tei_ros2_relation *relation)
{
    return relation->complete;
}

tei_overlap_read_state tei_ros2_relation_overlap_read(void *context, uint32_t relation,
                                                       uint32_t start, uint32_t end,
                                                       uint32_t group,
                                                       tei_overlap_row *out, bool *coverage)
{
    tei_ros2_relation *rows = context;
    const tei_ros2_relation_row *row;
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
            *coverage = ros2_relation_coverage(rows);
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
       lets one node carry both kinds of no-overlap rule. */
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

tei_unique_read_state tei_ros2_relation_unique_read(void *context, uint32_t relation,
                                                     uint32_t attribute,
                                                     tei_unique_key *out, bool *coverage)
{
    tei_ros2_relation *rows = context;
    const tei_ros2_relation_row *row;
    size_t index;

    (void)relation;
    (void)attribute;

    if (rows == NULL || out == NULL) {
        return TEI_UNIQUE_DONE_KEYS;
    }
    if (rows->cursor >= rows->count) {
        if (coverage != NULL) {
            *coverage = ros2_relation_coverage(rows);
        }
        return TEI_UNIQUE_DONE_KEYS;
    }
    index = rows->cursor;
    ++rows->cursor;
    row = &rows->rows[index];

    out->state = row->key_state;
    if (row->key_state == TEI_PRESENT) {
        out->text = row->key_text;
        out->length = row->key_length;
    } else {
        out->text = NULL;
        out->length = 0u;
    }
    return TEI_UNIQUE_MORE_KEYS;
}
