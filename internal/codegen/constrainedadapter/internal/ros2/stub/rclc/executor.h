/* The stub's rclc headers. The real rclc has one header per area; the stub
   keeps that shape so the node's includes are the ones a real build would
   use, and so a missing include is caught here rather than in a ROS 2
   workspace.
 *
 * Every one of them includes the single stub header. The declarations were
 * copied from the upstream rclc headers of branch rolling:
 *
 *   rclc/executor.h          rclc_executor_add_subscription_with_context
 *   rclc/executor_handle.h   rclc_subscription_callback_with_context_t,
 *                            rclc_executor_handle_invocation_t
 *   rclc/subscription.h      rclc_subscription_init
 *   rclc/node.h              rclc_node_init_default
 *   rclc/types.h             rclc_support_t
 *
 * The upstream sources are at https://github.com/ros2/rclc, under
 * rclc/include/rclc.
 */

#ifndef TEI_STUB_RCLC_EXECUTOR_H
#define TEI_STUB_RCLC_EXECUTOR_H

#include <rclc/rclc.h>

#endif
