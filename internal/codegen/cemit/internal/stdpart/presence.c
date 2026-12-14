/* The presence standard part: the rule that says "Attribute holds a value
 * whenever Compared does".
 *
 * The rule constrains presence, not the value. Any value of Attribute
 * satisfies it, including zero and an empty string. It speaks only about
 * records that have Compared, so a record without one satisfies it whatever
 * Attribute holds.
 *
 * Because the rule asks only whether a value is there, its reader is its own
 * type. A number reader would have to convert a value to answer a question
 * that does not ask about values, and the conversion could fail for a reason
 * that has nothing to do with the rule.
 */

static tei_status tei_read_presence(tei_presence_read_fn read, void *ctx,
                                    uint32_t attribute, tei_presence_reading *out)
{
    tei_presence_reading unset;

    /* Field writes, not a struct constant: a struct-wide constant assignment
       becomes a memset call on freestanding targets. */
    unset.state = (tei_value_state)-1;
    unset.attempt = 0u;
    unset.attempt_known = false;
    *out = unset;
    if (read == NULL || read(ctx, attribute, out) != TEI_OK) {
        return TEI_READER_ERROR;
    }
    switch (out->state) {
    case TEI_PRESENT:
    case TEI_NULL:
    case TEI_NOT_FETCHED:
        return TEI_OK;
    default:
        return TEI_INVALID_READING;
    }
}

static tei_status tei_presence_undecided(tei_reason why, uint32_t attribute,
                                         tei_result *result, tei_reason *reason,
                                         uint32_t *about)
{
    *result = TEI_UNDECIDED;
    *reason = why;
    *about = attribute;
    return TEI_OK;
}

/* tei_check_required_if is the required-if rule's body. The order of the
   checks is part of the rule's meaning and follows the evaluator:
 *
     1. a record whose Attribute holds a value satisfies the rule whatever the
        trigger turns out to be;
     2. a trigger the rule does not speak about satisfies it whatever
        Attribute holds, including a value that was not read;
     3. a trigger that speaks about the record and an Attribute that holds
        nothing is the rejection the rule states, settled even if the trigger
        was not read, because either way the rule applies;
     4. what reading more could settle is reported before what it could not.
 */
static tei_status tei_check_required_if(tei_presence_read_fn read, void *ctx,
                                        uint32_t required_attribute, uint32_t trigger_attribute,
                                        tei_result *result, tei_reason *reason, uint32_t *about)
{
    tei_presence_reading trigger, required;
    tei_status status;

    if (result == NULL || reason == NULL || about == NULL) {
        return TEI_RANGE_INVALID;
    }
    status = tei_read_presence(read, ctx, trigger_attribute, &trigger);
    if (status != TEI_OK) {
        return status;
    }
    status = tei_read_presence(read, ctx, required_attribute, &required);
    if (status != TEI_OK) {
        return status;
    }
    if (required.state == TEI_PRESENT) {
        *result = TEI_SATISFIED;
        *reason = TEI_REASON_NONE;
        return TEI_OK;
    }
    if (trigger.state == TEI_NULL) {
        *result = TEI_SATISFIED;
        *reason = TEI_REASON_NONE;
        return TEI_OK;
    }
    if (trigger.state == TEI_PRESENT && required.state == TEI_NULL) {
        *result = TEI_NOT_SATISFIED;
        *reason = TEI_REASON_NONE;
        return TEI_OK;
    }
    if (trigger.state == TEI_NOT_FETCHED) {
        return tei_presence_undecided(TEI_REASON_VALUE_NOT_FETCHED, trigger_attribute,
                                      result, reason, about);
    }
    return tei_presence_undecided(TEI_REASON_VALUE_NOT_FETCHED, required_attribute,
                                  result, reason, about);
}
