/* The stub's side of rclc: what the node calls and what the test drives.
 *
 * The stub records what the node registered so the test can deliver a message
 * to the callback rclc would have called. It does not pretend to be a
 * middleware: there is no DDS, no queue and no executor spin.
 */

#include <rclc/rclc.h>

#include <string.h>

/* What the stub remembers about the last subscription. */
rclc_subscription_stub_record tei_stub_last_subscription;

void tei_stub_reset(void)
{
    memset(&tei_stub_last_subscription, 0, sizeof tei_stub_last_subscription);
}

rcl_ret_t rclc_subscription_init(rcl_subscription_t * subscription, rcl_node_t * node,
                                  const rosidl_message_type_support_t * type_support,
                                  const char * topic_name, const rmw_qos_profile_t * qos_profile)
{
    if (subscription == NULL || node == NULL || type_support == NULL || topic_name == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    subscription->impl = (void *)topic_name;
    tei_stub_last_subscription.topic = topic_name;
    tei_stub_last_subscription.qos_depth = qos_profile == NULL ? 0u : qos_profile->depth;
    tei_stub_last_subscription.created = true;
    return RCL_RET_OK;
}

rcl_ret_t rclc_subscription_init_default(rcl_subscription_t * subscription, rcl_node_t * node,
                                           const rosidl_message_type_support_t * type_support,
                                           const char * topic_name)
{
    rmw_qos_profile_t default_profile = {0, 10, 0};
    return rclc_subscription_init(subscription, node, type_support, topic_name, &default_profile);
}

rcl_ret_t rclc_executor_add_subscription_with_context(
    rclc_executor_t * executor, rcl_subscription_t * subscription, void * msg,
    rclc_subscription_callback_with_context_t callback, void * context,
    rclc_executor_handle_invocation_t invocation)
{
    if (executor == NULL || subscription == NULL || msg == NULL || callback == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    tei_stub_last_subscription.callback = callback;
    tei_stub_last_subscription.context = context;
    tei_stub_last_subscription.message = msg;
    tei_stub_last_subscription.invocation = invocation;
    tei_stub_last_subscription.added = true;
    return RCL_RET_OK;
}

/* The executor functions the node does not call are present so that the
   header's declarations all have a definition; the linker needs them only if
   something references them. */
rclc_executor_t rclc_executor_get_zero_initialized_executor(void)
{
    rclc_executor_t executor;
    memset(&executor, 0, sizeof executor);
    return executor;
}

rcl_ret_t rclc_executor_init(rclc_executor_t * executor, rcl_context_t * context,
                              const size_t number_of_handles, const rcl_allocator_t * allocator)
{
    if (executor == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    executor->context = context;
    executor->max_handles = number_of_handles;
    executor->allocator = allocator;
    return RCL_RET_OK;
}

rcl_ret_t rclc_executor_spin_some(rclc_executor_t * executor, const uint64_t timeout_ns)
{
    (void)executor;
    (void)timeout_ns;
    return RCL_RET_OK;
}

rcl_ret_t rclc_executor_fini(rclc_executor_t * executor)
{
    if (executor == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    return RCL_RET_OK;
}

rcl_ret_t rclc_node_init_default(rcl_node_t * node, const char * name,
                                  const char * namespace_, rclc_support_t * support)
{
    if (node == NULL || name == NULL || namespace_ == NULL || support == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    node->impl = (void *)name;
    return RCL_RET_OK;
}
