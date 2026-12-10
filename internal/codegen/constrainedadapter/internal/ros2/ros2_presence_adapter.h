/* The ROS 2 delivery of a presence rule: how a message whose fields say
 * whether a value is there becomes a decision of a required-if rule.
 *
 * A presence rule's check takes a presence reader (tei_presence_read_fn), not
 * the generic tei_check_fn the ROS 2 adapter carries. This wrapper is the
 * adapter between the two, the same shape as the date wrapper
 * (ros2_date_adapter): it holds the message's two fields — the attribute the
 * rule requires and the attribute whose presence triggers it — and its reader
 * answers from the field the check asks about.
 *
 * A presence reading says whether a value is there, not what it is, so the
 * reader has no conversion to fail: a field with text is present, a field
 * without text is whatever state the message states for it. The wrapper is a
 * struct with one function, sized for a node that carries one presence rule.
 */

#ifndef TEI_ROS2_PRESENCE_ADAPTER_H
#define TEI_ROS2_PRESENCE_ADAPTER_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "adapter.h"

#ifdef __cplusplus
extern "C" {
#endif

/* One field of the message, as the presence rule reads it. text is NULL when
   the message does not carry the value; absent_state then says whether the
   message read the field and found it empty (TEI_NULL) or did not carry it at
   all (TEI_NOT_FETCHED). Those two are different answers for a rule and are
   never collapsed. */
typedef struct {
    uint32_t attribute;
    const char *text;
    tei_value_state absent_state;
} tei_ros2_presence_field;

/* The two fields of one message: required is the attribute the rule requires,
   compared is the attribute whose presence triggers the requirement. */
typedef struct {
    tei_ros2_presence_field required;
    tei_ros2_presence_field compared;
} tei_ros2_presence_fields;

/* The wrapper state. The node fills fields, the check reads through read. */
typedef struct {
    tei_ros2_presence_fields fields;
} tei_ros2_presence_adapter;

/* The reader the presence check calls. attribute says which of the two
   fields the check wants; the wrapper answers from the field the node filled.
   A presence reading carries no value, so this cannot fail on a conversion:
   every answer is TEI_OK with a state. */
tei_status tei_ros2_presence_read(void *context, uint32_t attribute,
                                  tei_presence_reading *out);

#ifdef __cplusplus
}
#endif

#endif
