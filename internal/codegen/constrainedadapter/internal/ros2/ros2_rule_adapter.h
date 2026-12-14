#ifndef TEI_ROS2_RULE_ADAPTER_H
#define TEI_ROS2_RULE_ADAPTER_H

/* The ROS 2 side of a TEI rule: how a message becomes a decision.
 *
 * A TEI rule is a function over Attributes. A ROS 2 subscription delivers a
 * message of the node's own type, and the two meet here: the node reads the
 * message's fields, hands them to the rule, and does something with the
 * answer.
 *
 * Three things stay outside this header, and each of them is the node's
 * business rather than the rule's:
 *
 *   - the message type and its fields (the extract function);
 *   - the QoS, the topic name and the executor (the node);
 *   - what a violation means (the decision function).
 *
 * What stays inside is the part that carries meaning: the read attempt, and
 * the fact that one message is one attempt.
 */

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "adapter.h"

#ifdef __cplusplus
extern "C" {
#endif

/* The most Attributes one message may carry. A rule reads at most two; the
   margin lets a node pass the whole message without filtering it first. */
#define TEI_ROS2_MAX_FIELDS 8

/* One Attribute as the message carries it. The text is the decimal the rule
   reads. It is NULL when the message does not carry the value, and
   absent_state then says whether the message read the field and found it
   empty (TEI_NULL) or did not carry it at all (TEI_NOT_FETCHED). Those two
   are different answers for a rule and are never collapsed.

   Every field of one message gets the same attempt number. A rule that
   compares two Attributes requires both to come from the same read, and one
   message is one read.

   The field is the adapter's own type, so the message's fields can be handed
   to the rule without a second copy or a translation in between. */
typedef tei_adapter_field tei_ros2_field;

/* Reads the Attributes of one message into fields. It returns false when the
   message could not be read at all, which the node reports as a failed
   evaluation rather than as a rule that said no. */
typedef bool (*tei_ros2_extract_fn)(void *context, tei_ros2_field * fields,
                                     size_t capacity, size_t * count);

/* What the node does with the answer. The outcome says which answer the rule
   gave and, when it could not decide, why. */
typedef void (*tei_ros2_decision_fn)(void *context, const tei_adapter_outcome * outcome);

/* The state one subscription carries. */
typedef struct {
    /* The generated check the message is judged by. */
    tei_check_fn check;
    /* How the message's fields are read. */
    tei_ros2_extract_fn extract;
    void *extract_context;
    /* What happens with the answer. It may be NULL, and then the outcome is
       only recorded in the fields below. */
    tei_ros2_decision_fn decide;
    void *decide_context;
    /* The last answer, for a host that reads it after the callback. */
    tei_adapter_outcome last;
    tei_status last_status;
    /* How many messages this subscription has received. It is also the next
       attempt number: one message is one attempt. */
    uint32_t messages;
} tei_ros2_rule;

/* The callback rclc calls. Its signature is the one rclc declares for
   rclc_subscription_callback_with_context_t: void (*)(const void *, void *).
   The message is the node's own type; the context is the tei_ros2_rule. */
void tei_ros2_on_message(const void *message, void *context);

#ifdef __cplusplus
}
#endif

#endif
