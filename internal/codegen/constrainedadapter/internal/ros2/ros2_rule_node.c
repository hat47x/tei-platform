/* The ROS 2 node that judges a message by a TEI rule.
 *
 * This file is the ROS 2 specific part and the only one that includes rclc.
 * What it does is small on purpose:
 *
 *   - it subscribes to a topic of the node's own message type;
 *   - it hands the callback and the rule's state to the executor;
 *   - it spins.
 *
 * The judgement itself lives in ros2_rule_adapter.c, which knows nothing about
 * ROS 2. That split is what lets the rule's behaviour be tested where ROS 2 is
 * not installed, and it keeps the meaning of a rule away from the plumbing of
 * a subscription.
 *
 * The message type is the node's business. A caller passes the type support
 * and a message buffer of that type; this file never names a message.
 */

#include "ros2_rule_adapter.h"

#include <rclc/executor.h>
#include <rclc/node.h>
#include <rclc/rclc.h>
#include <rclc/subscription.h>

/* What the node needs to keep alive for as long as it spins. The caller owns
   the memory; this file only holds the pointers. */
typedef struct {
    rcl_subscription_t subscription;
    rclc_executor_t executor;
} tei_ros2_node;

/* tei_ros2_subscribe judges the messages of one topic by one rule.
 *
 * The subscription is created on the given node with the given QoS, and the
 * callback is added to the executor with the rule's state as its context.
 * rclc calls the callback as
 *
 *     void callback(const void * message, void * context)
 *
 * which is the signature of rclc_subscription_callback_with_context_t, so the
 * state reaches the callback without a global.
 *
 * The message buffer is the node's own; it must stay valid until the executor
 * stops. rclc writes each received message into it before the callback runs.
 */
rcl_ret_t tei_ros2_subscribe(tei_ros2_node * node,
                              rcl_node_t * rcl_node,
                              rclc_executor_t * executor,
                              const rosidl_message_type_support_t * type_support,
                              const char * topic_name,
                              const rmw_qos_profile_t * qos_profile,
                              void * message,
                              tei_ros2_rule * rule)
{
    rcl_ret_t status;

    if (node == NULL || rcl_node == NULL || executor == NULL || type_support == NULL ||
        topic_name == NULL || message == NULL || rule == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    status = rclc_subscription_init(&node->subscription, rcl_node, type_support,
                                    topic_name, qos_profile);
    if (status != RCL_RET_OK) {
        return status;
    }
    status = rclc_executor_add_subscription_with_context(
        executor, &node->subscription, message, tei_ros2_on_message, rule, ON_NEW_DATA);
    if (status != RCL_RET_OK) {
        return status;
    }
    return RCL_RET_OK;
}
