/* The sketch a person would write for an Arduino board that judges a sensor
 * value by a TEI rule.
 *
 * It is a real sketch: the Arduino core compiles it, for a real board's
 * toolchain, with the core's own startup code and libraries. The generated
 * rules are compiled beside it.
 *
 * The sketch keeps its value in a fixed buffer and reads it through the
 * generated code. It uses no String, no heap and no floating point, so the
 * rule's answer is the answer of the sensor's decimal text and not of a
 * binary float that was rounded on the way in.
 */

#include "tei_rules.h"

#include <Arduino.h>

/* The generated rules are compiled beside it. They are C, and the generated
   header carries the extern "C" guard, so the C++ compiler looks for the same
   names the C object defines. */

/* The sensor's value, as decimal text. Its size is fixed at compile time: a
   value that needs more room is refused, not accommodated by growing it. */
static char quantity_buffer[24];

/* read_quantity_into is what the sketch's own driver code would write. It
   returns how many bytes it wrote. The declaration and the definition both
   say extern "C", so they are one function: a sketch is C++, and a mismatch
   between the two linkages is a compile error the core reports. */
extern "C" size_t read_quantity_into(char *buffer, size_t capacity);

/* What the sketch does when the rule says no. */
static bool alarm_active;

void setup()
{
    Serial.begin(115200);
    alarm_active = false;
}

void loop()
{
    tei_decimal quantity;
    const size_t length = read_quantity_into(quantity_buffer, sizeof quantity_buffer);
    tei_result result;

    if (tei_decimal_from_text(quantity_buffer, length, &quantity) != TEI_OK) {
        /* The sensor sent something the rule cannot read. The rule did not say
           the value is out of range; the value could not be read at all. */
        alarm_active = true;
        Serial.println(F("quantity unread"));
        return;
    }
    result = tei_rules_sales_order_line_quantity_positive_decision(quantity);
    alarm_active = result == TEI_NOT_SATISFIED;
    if (alarm_active) {
        Serial.println(F("quantity not positive"));
    }
}

/* The driver's own part. A real sketch reads a sensor here; this one reads a
   fixed value, so the build and the rule's answer can be checked without a
   board attached. */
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
