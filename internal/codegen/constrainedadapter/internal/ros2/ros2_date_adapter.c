#include "ros2_date_adapter.h"

#include <string.h>

tei_status tei_ros2_date_read(void *context, uint32_t attribute, tei_date_reading *out)
{
    const tei_ros2_date_adapter *adapter = context;
    const tei_ros2_date_field *field;

    if (adapter == NULL || out == NULL) {
        return TEI_READER_ERROR;
    }
    if (attribute == adapter->fields.start.attribute) {
        field = &adapter->fields.start;
    } else if (attribute == adapter->fields.end.attribute) {
        field = &adapter->fields.end;
    } else {
        return TEI_READER_ERROR;
    }
    out->state = field->absent_state;
    if (field->absent_state == TEI_PRESENT) {
        /* The date text is strict YYYY-MM-DD; the generated header declares
           the length it reads. */
        size_t length = 0u;
        while (field->text[length] != '\0') {
            ++length;
        }
        return tei_date_from_text(field->text, length, &out->value) == TEI_DATE_OK
               ? TEI_OK : TEI_INVALID_READING;
    }
    return TEI_OK;
}
