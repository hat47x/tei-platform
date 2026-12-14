/* The stub's side of rclc: what the node calls and what the test drives.
 *
 * The stub records what the node registered so the test can deliver a message
 * to the callback rclc would have called. It does not pretend to be a
 * middleware: there is no DDS, no queue and no executor spin.
 */

#include <rclc/rclc.h>

#include <string.h>

/* What the stub remembers about the subscriptions the node registered. A node
   that judges one message by several rules registers one subscription per
   rule; the stub keeps them all, and tei_stub_last_subscription keeps pointing
   at the most recent one for the existing one-subscription tests. */
rclc_subscription_stub_record tei_stub_subscriptions[TEI_STUB_MAX_SUBSCRIPTIONS];
size_t tei_stub_subscription_count;
rclc_subscription_stub_record tei_stub_last_subscription;

void tei_stub_reset(void)
{
    memset(&tei_stub_subscriptions, 0, sizeof tei_stub_subscriptions);
    tei_stub_subscription_count = 0;
    memset(&tei_stub_last_subscription, 0, sizeof tei_stub_last_subscription);
}

/* Records one subscription into the array and mirrors it into
   tei_stub_last_subscription. */
static rclc_subscription_stub_record * tei_stub_record_subscription(void)
{
    rclc_subscription_stub_record * slot;

    if (tei_stub_subscription_count == TEI_STUB_MAX_SUBSCRIPTIONS) {
        return NULL;
    }
    slot = &tei_stub_subscriptions[tei_stub_subscription_count];
    ++tei_stub_subscription_count;
    tei_stub_last_subscription = *slot;
    return slot;
}

rcl_ret_t rclc_subscription_init(rcl_subscription_t * subscription, rcl_node_t * node,
                                  const rosidl_message_type_support_t * type_support,
                                  const char * topic_name, const rmw_qos_profile_t * qos_profile)
{
    rclc_subscription_stub_record * slot;

    if (subscription == NULL || node == NULL || type_support == NULL || topic_name == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    slot = tei_stub_record_subscription();
    if (slot == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    subscription->impl = (void *)topic_name;
    slot->topic = topic_name;
    slot->qos_depth = qos_profile == NULL ? 0u : qos_profile->depth;
    slot->created = true;
    tei_stub_last_subscription = *slot;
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
    rclc_subscription_stub_record * slot;

    if (executor == NULL || subscription == NULL || msg == NULL || callback == NULL) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    if (tei_stub_subscription_count == 0) {
        return RCL_RET_INVALID_ARGUMENT;
    }
    /* The executor adds the callback to the most recently created
       subscription; that is the only ordering a one-rule node exercises, and
       a two-rule node creates both subscriptions before adding both
       callbacks, so the slot mirrors the creation order. */
    slot = &tei_stub_subscriptions[tei_stub_subscription_count - 1];
    slot->callback = callback;
    slot->context = context;
    slot->message = msg;
    slot->invocation = invocation;
    slot->added = true;
    tei_stub_last_subscription = *slot;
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
