#include "ros2_presence_adapter.h"

tei_status tei_ros2_presence_read(void *context, uint32_t attribute,
                                  tei_presence_reading *out)
{
    const tei_ros2_presence_adapter *adapter = context;
    const tei_ros2_presence_field *field;

    if (adapter == NULL || out == NULL) {
        return TEI_READER_ERROR;
    }
    if (attribute == adapter->fields.required.attribute) {
        field = &adapter->fields.required;
    } else if (attribute == adapter->fields.compared.attribute) {
        field = &adapter->fields.compared;
    } else {
        return TEI_READER_ERROR;
    }
    out->attempt = 0u;
    out->attempt_known = true;
    /* A presence reading says whether a value is there, not what it is: a
       field with text is present, a field without text is the state the
       message states for it. No conversion happens, so no status here can be
       anything but TEI_OK. */
    out->state = field->text == NULL ? field->absent_state : TEI_PRESENT;
    return TEI_OK;
}
