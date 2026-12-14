/* The ROS 2 delivery of a date rule: how a message whose fields are date
 * texts becomes a decision of a not-after rule.
 *
 * A date rule's check takes a date reader (tei_date_read_fn), not the generic
 * tei_check_fn the ROS 2 adapter carries. This wrapper is the adapter between
 * the two: it holds the message's date fields as texts and their states, and
 * its reader converts the text of the attribute the check asks for into a
 * date, strictly, with tei_date_from_text.
 *
 * The wrapper is a struct with one function, sized for a node that carries
 * one date rule. A node that carries several date rules makes one wrapper per
 * rule; the message's fields are shared, the wrappers are not.
 */

#ifndef TEI_ROS2_DATE_ADAPTER_H
#define TEI_ROS2_DATE_ADAPTER_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "adapter.h"

/* The date types (tei_date_reading, tei_date_from_text) live in the generated
   header, which adapter.h includes. */

#ifdef __cplusplus
extern "C" {
#endif

/* One date field of the message: the attribute the rule reads, its text, and
   the state the message states for it. text is NULL when the message does not
   carry the value; absent_state then says whether the message read the field
   and found it empty (TEI_NULL) or did not carry it at all (TEI_NOT_FETCHED). */
typedef struct {
    uint32_t attribute;
    const char *text;
    tei_value_state absent_state;
} tei_ros2_date_field;

/* The date fields of one message, as the node's extract function hands them
   over. start and end are the two dates a not-after rule reads; group is not
   part of a not-after rule's reading and stays empty here. */
typedef struct {
    tei_ros2_date_field start;
    tei_ros2_date_field end;
} tei_ros2_date_fields;

/* The wrapper state. The node fills fields, the check reads through read. */
typedef struct {
    tei_ros2_date_fields fields;
} tei_ros2_date_adapter;

/* The reader the date check calls. attribute says which of the two dates the
   check wants; the wrapper answers from the field the node filled, converting
   the text strictly. A conversion failure is returned as the conversion's own
   status (TEI_DECIMAL_INVALID is not possible here; TEI_DATE_INVALID is),
   which the check reports as TEI_INVALID_READING rather than as a decision. */
tei_status tei_ros2_date_read(void *context, uint32_t attribute, tei_date_reading *out);

#ifdef __cplusplus
}
#endif

#endif
