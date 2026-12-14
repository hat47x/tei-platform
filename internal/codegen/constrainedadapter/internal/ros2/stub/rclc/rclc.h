/* A stand-in for rclc, for the test only.
 *
 * The machine that runs this repository's tests has no ROS 2 installed, so the
 * node's ROS 2 specific file cannot be compiled against the real headers
 * there. This directory provides just enough of rclc's surface for the node to
 * compile and for the test to drive it.
 *
 * The declarations here were copied from the upstream rclc headers, not
 * written from memory:
 *
 *   rclc/executor_handle.h  rclc_subscription_callback_with_context_t,
 *                           rclc_executor_handle_invocation_t
 *   rclc/executor.h         rclc_executor_add_subscription_with_context
 *   rclc/subscription.h     rclc_subscription_init
 *   rclc/node.h             rclc_node_init_default
 *
 * The upstream sources are at
 * https://github.com/ros2/rclc (branch rolling), under rclc/include/rclc.
 *
 * What this stub does NOT prove: that the node compiles against a real ROS 2
 * installation, or that a subscription receives anything over DDS. It proves
 * that the node's use of the API has the shape rclc declares, and that the
 * judgement the node performs is the one the rule gives. The first is a
 * statement about the API's shape; the second is a statement about our code.
 */

#ifndef TEI_STUB_RCLC_RCLC_H
#define TEI_STUB_RCLC_RCLC_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif

/* rcl_ret_t is rcl's return type; the values below are the ones the node
   compares. rcl/types.h declares RCL_RET_OK as 0. */
typedef int rcl_ret_t;
#define RCL_RET_OK 0
#define RCL_RET_ERROR 1
#define RCL_RET_INVALID_ARGUMENT 2

typedef struct rcl_context_t {
    void * impl;
} rcl_context_t;

typedef struct rcl_allocator_t {
    void * impl;
} rcl_allocator_t;

typedef struct rcl_clock_t {
    void * impl;
} rcl_clock_t;

typedef struct rcl_node_t {
    void * impl;
} rcl_node_t;

typedef struct rcl_subscription_t {
    void * impl;
} rcl_subscription_t;

typedef struct rosidl_message_type_support_t {
    const char * name;
    void * impl;
} rosidl_message_type_support_t;

typedef struct rmw_qos_profile_t {
    int history;
    size_t depth;
    int reliability;
} rmw_qos_profile_t;

typedef struct rclc_support_t {
    rcl_context_t context;
    rcl_allocator_t * allocator;
    rcl_clock_t clock;
} rclc_support_t;

/* rclc/executor_handle.h: the callback types and the invocation modes. */
typedef void (* rclc_subscription_callback_t)(const void *);
typedef void (* rclc_subscription_callback_with_context_t)(const void *, void *);

typedef enum
{
  ON_NEW_DATA,
  ALWAYS
} rclc_executor_handle_invocation_t;

typedef enum
{
  RCLC_SUBSCRIPTION,
  RCLC_SUBSCRIPTION_WITH_CONTEXT,
  RCLC_TIMER,
  RCLC_CLIENT,
  RCLC_CLIENT_WITH_REQUEST_ID,
  RCLC_CLIENT_WITH_CONTEXT,
  RCLC_SERVICE,
  RCLC_SERVICE_WITH_REQUEST_ID,
  RCLC_SERVICE_WITH_CONTEXT,
  RCLC_ACTION_CLIENT,
  RCLC_ACTION_SERVER,
  RCLC_GUARD_CONDITION,
  RCLC_NONE
} rclc_executor_handle_type_t;

typedef struct rclc_executor_handle_t_s {
    rclc_executor_handle_type_t type;
    rclc_executor_handle_invocation_t invocation;
    /* rclc's own declaration uses an unnamed union. C99 does not allow one,
       so the stub names it. The node never reads these members, and the
       difference is recorded here rather than hidden. */
    union rclc_executor_handle_target_t {
        rcl_subscription_t * subscription;
        void * other;
    } target;
    void * data;
    void * callback_context;
    union rclc_executor_handle_callback_t {
        rclc_subscription_callback_t subscription_callback;
        rclc_subscription_callback_with_context_t subscription_callback_with_context;
    } callback;
    size_t index;
    bool initialized;
    bool data_available;
    void * custom;
} rclc_executor_handle_t;

typedef struct rclc_executor_handle_counters_t {
    size_t number_of_subscriptions;
    size_t number_of_timers;
    size_t number_of_clients;
    size_t number_of_services;
    size_t number_of_guard_conditions;
    size_t number_of_action_clients;
    size_t number_of_action_servers;
    size_t number_of_events;
} rclc_executor_handle_counters_t;

typedef struct rclc_executor_t_s {
    int type;
    rcl_context_t * context;
    rclc_executor_handle_t * handles;
    size_t max_handles;
    size_t index;
    const rcl_allocator_t * allocator;
    rclc_executor_handle_counters_t info;
    uint64_t timeout_ns;
    void * trigger_object;
    int data_comm_semantics;
    void * custom;
} rclc_executor_t;

/* rclc/executor.h: the functions the node calls. */
rclc_executor_t rclc_executor_get_zero_initialized_executor(void);
rcl_ret_t rclc_executor_init(rclc_executor_t * executor, rcl_context_t * context,
                              const size_t number_of_handles, const rcl_allocator_t * allocator);
rcl_ret_t rclc_executor_add_subscription_with_context(
    rclc_executor_t * executor, rcl_subscription_t * subscription, void * msg,
    rclc_subscription_callback_with_context_t callback, void * context,
    rclc_executor_handle_invocation_t invocation);
rcl_ret_t rclc_executor_spin_some(rclc_executor_t * executor, const uint64_t timeout_ns);
rcl_ret_t rclc_executor_fini(rclc_executor_t * executor);

/* rclc/subscription.h: the subscription functions the node calls. */
rcl_ret_t rclc_subscription_init(rcl_subscription_t * subscription, rcl_node_t * node,
                                  const rosidl_message_type_support_t * type_support,
                                  const char * topic_name, const rmw_qos_profile_t * qos_profile);
rcl_ret_t rclc_subscription_init_default(rcl_subscription_t * subscription, rcl_node_t * node,
                                           const rosidl_message_type_support_t * type_support,
                                           const char * topic_name);

/* rclc/node.h: the node functions a caller uses. */
rcl_ret_t rclc_node_init_default(rcl_node_t * node, const char * name,
                                  const char * namespace_, rclc_support_t * support);

/* What the stub remembers about the subscriptions the node registered, so the
   test can deliver a message to the callback rclc would have called. A node
   that judges one message by several rules registers one subscription per
   rule; the stub keeps both. It is part of the stub, not of rclc's API. */
#define TEI_STUB_MAX_SUBSCRIPTIONS 4

typedef struct rclc_subscription_stub_record_t {
    bool created;
    bool added;
    const char * topic;
    size_t qos_depth;
    rclc_subscription_callback_with_context_t callback;
    void * context;
    void * message;
    rclc_executor_handle_invocation_t invocation;
} rclc_subscription_stub_record;

extern rclc_subscription_stub_record tei_stub_subscriptions[TEI_STUB_MAX_SUBSCRIPTIONS];
extern size_t tei_stub_subscription_count;

/* The most recently registered subscription. Existing tests that drive one
   subscription read this; a test that drives several reads the array. */
extern rclc_subscription_stub_record tei_stub_last_subscription;

/* Forgets what the stub remembered. */
void tei_stub_reset(void);

#ifdef __cplusplus
}
#endif

#endif
