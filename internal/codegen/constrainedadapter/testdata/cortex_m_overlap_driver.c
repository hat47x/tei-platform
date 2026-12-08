/* The Cortex-M driver receives the authored inputs and reports the generated
 * rule's result, reason and subject through the shared emulator slot format. */
#include "members_rules.h"

#define MAGIC 0x54454935u

extern uint32_t tei_emulator_stack_top;
extern void tei_driver_entry(void);

__attribute__((section(".vectors"), used))
const uint32_t tei_vectors[2] = {
    (uint32_t)&tei_emulator_stack_top,
    (uint32_t)&tei_driver_entry,
};

typedef struct {
    uint32_t result;
    uint32_t reason;
    uint32_t status;
    uint32_t read_count;
    uint32_t reads[4];
} slot_result;

typedef char slot_result_must_match_slot_size[(sizeof(slot_result) == 32) ? 1 : -1];

typedef tei_status (*overlap_check)(tei_overlap_read_fn, void *,
                                   tei_result *, tei_reason *, uint32_t *);

typedef struct {
    const tei_overlap_row *rows;
    size_t count;
    bool complete;
    bool grouped;
    overlap_check check;
} overlap_case;

#include "cortex_m_overlap_cases.h"

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

typedef struct {
    const overlap_case *input;
    size_t offset;
    bool wrong_scope;
} overlap_reader;

static tei_overlap_read_state read_period(void *ctx, uint32_t relation,
                                          uint32_t start, uint32_t end, uint32_t group,
                                          tei_overlap_row *out, bool *coverage)
{
    overlap_reader *reader = ctx;
    const tei_overlap_row *row;
    uint32_t expected_group = reader->input->grouped ? TEI_ATTR_ORGANIZATION_MEMBERSHIP_PERSON : 0u;

    *coverage = reader->input->complete;
    if (relation != TEI_ATTR_ORGANIZATION_MEMBERS ||
        start != TEI_ATTR_ORGANIZATION_MEMBERSHIP_STARTS_ON ||
        end != TEI_ATTR_ORGANIZATION_MEMBERSHIP_ENDS_ON || group != expected_group) {
        reader->wrong_scope = true;
        return TEI_OVERLAP_DONE_ROWS;
    }
    if (reader->offset == reader->input->count) {
        return TEI_OVERLAP_DONE_ROWS;
    }
    row = &reader->input->rows[reader->offset++];
    out->start.state = row->start.state;
    out->start.day = row->start.day;
    out->end.state = row->end.state;
    out->end.day = row->end.day;
    out->group_state = row->group_state;
    out->group_text = row->group_text;
    out->group_length = row->group_length;
    return TEI_OVERLAP_MORE_ROWS;
}

void tei_driver_entry(void)
{
    for (size_t index = 0; index < SLOT_COUNT; ++index) {
        overlap_reader reader;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        reader.input = &cases[index];
        reader.offset = 0u;
        reader.wrong_scope = false;
        status = cases[index].check(read_period, &reader, &result, &reason, &about);
        tei_results[index].result = (uint32_t)result;
        tei_results[index].reason = (uint32_t)reason;
        tei_results[index].status = reader.wrong_scope ? (uint32_t)TEI_RANGE_INVALID : (uint32_t)status;
        tei_results[index].read_count = 1u;
        tei_results[index].reads[0] = about;
    }
    tei_magic = MAGIC;
    for (;;) {
        /* The emulator stops the core once it sees the magic word. */
    }
}
