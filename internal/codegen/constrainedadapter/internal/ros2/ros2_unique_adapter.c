#include "ros2_unique_adapter.h"

tei_status tei_ros2_unique_add(tei_ros2_unique *relation,
                                const tei_ros2_unique_key *key)
{
    if (relation == NULL || key == NULL) {
        return TEI_READER_ERROR;
    }
    if (relation->count == TEI_ROS2_UNIQUE_MAX_KEYS) {
        return TEI_RANGE_INVALID;
    }
    relation->keys[relation->count] = *key;
    ++relation->count;
    return TEI_OK;
}

void tei_ros2_unique_mark(tei_ros2_unique *relation, bool complete)
{
    if (relation == NULL) {
        return;
    }
    relation->complete = complete;
    /* A fresh evaluation starts from the first key. */
    relation->cursor = 0u;
}

void tei_ros2_unique_reset(tei_ros2_unique *relation)
{
    if (relation == NULL) {
        return;
    }
    relation->count = 0u;
    relation->cursor = 0u;
    relation->complete = false;
}

tei_unique_read_state tei_ros2_unique_read(void *context, uint32_t relation,
                                            uint32_t attribute,
                                            tei_unique_key *out, bool *coverage)
{
    tei_ros2_unique *keys = context;
    const tei_ros2_unique_key *key;
    size_t index;

    (void)relation;
    (void)attribute;

    if (keys == NULL || out == NULL) {
        return TEI_UNIQUE_DONE_KEYS;
    }
    if (keys->cursor >= keys->count) {
        if (coverage != NULL) {
            /* coverage is the node's statement, reported as told. */
            *coverage = keys->complete;
        }
        return TEI_UNIQUE_DONE_KEYS;
    }
    index = keys->cursor;
    ++keys->cursor;
    key = &keys->keys[index];

    out->state = key->state;
    if (key->state == TEI_PRESENT) {
        out->text = key->text;
        out->length = key->length;
    } else {
        out->text = NULL;
        out->length = 0u;
    }
    return TEI_UNIQUE_MORE_KEYS;
}
