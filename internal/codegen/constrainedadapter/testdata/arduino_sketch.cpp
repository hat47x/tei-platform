/* The sketch a person would write for a small controller: it keeps the sensor
 * value in a fixed buffer, calls the generated rule, and decides what to do.
 *
 * This file stands in for an Arduino sketch. It is compiled as C++ because a
 * sketch is C++, with the Arduino core replaced by the small shim below. What
 * is checked is the shape of the host code: a fixed buffer, no heap, and a
 * call into the generated C.
 *
 * The generated rules are C, so the sketch reaches them through the C adapter.
 * A sketch that already holds a value uses the decision function; one that
 * must tell "no value" from "a value that breaks the rule" uses the check.
 */

#include "adapter.h"
#include "tei_rules.h"

#include <stddef.h>
#include <stdint.h>

/* The buffer a sensor value is read into. Its size is fixed at compile time.
   A value that needs more room is refused, not accommodated by growing it. */
static char quantity_buffer[24];

/* What the sketch's own driver code would provide. */
extern "C" size_t read_quantity_into(char *buffer, size_t capacity);

/* The observation the sketch acts on. */
bool alarm_active;

/* One run of loop(): read, convert, decide. */
extern "C" void loop(void)
{
    tei_decimal quantity;
    const size_t length = read_quantity_into(quantity_buffer, sizeof quantity_buffer);
    tei_result result;

    if (tei_decimal_from_text(quantity_buffer, length, &quantity) != TEI_OK) {
        /* The sensor sent something the rule cannot read. The rule did not say
           the value breaks it; the value could not be read at all. */
        alarm_active = true;
        return;
    }
    result = tei_adapter_evaluate_decision(
        tei_rules_sales_order_line_quantity_positive_decision, quantity);
    alarm_active = result == TEI_NOT_SATISFIED;
}

/* The shim that stands in for the parts of the Arduino core this sketch
   touches. A real sketch includes <Arduino.h> instead. */
extern "C" unsigned long millis(void)
{
    static unsigned long ticks;
    ticks += 10u;
    return ticks;
}

extern "C" size_t read_quantity_into(char *buffer, size_t capacity)
{
    static const char text[] = "2.5";
    const size_t length = sizeof text - 1;

    if (capacity < length) {
        return 0;
    }
    for (size_t i = 0; i < length; ++i) {
        buffer[i] = text[i];
    }
    return length;
}
