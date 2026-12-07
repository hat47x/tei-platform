/* The driver a host would write for a Cortex-M build of a no-overlap rule:
 * it holds the inputs of the authored cases in read-only tables, calls the
 * generated check, and writes the answers into a fixed RAM buffer.
 *
 * It holds no expectations. What each case should answer is written in the Go
 * test, so a driver that computed its own expectation could not agree with
 * itself and pass.
 *
 * No C library is linked. The program writes its results and sets a magic
 * word, which the emulator script polls; there is no way to print from here,
 * and adding one (semihosting or a UART) would add a dependency the decision
 * path does not have.
 */

#include "members_rules.h"

#define SLOT_COUNT 22
#define SLOT_SIZE 32
#define MAGIC 0x54454935u

/* The core reads the initial stack pointer and the reset handler from these
 * two words; the linker script puts them first in the image. */
extern uint32_t tei_emulator_stack_top;
extern void tei_driver_entry(void);
__attribute__((section(".vectors"), used))
const uint32_t tei_vectors[2] = {
    (uint32_t)&tei_emulator_stack_top,
    (uint32_t)&tei_driver_entry,
};

/* The slot keeps the shape the emulator script reads for every driver:
   result, reason, status, read count, then up to four read attributes. */
typedef struct {
    uint32_t result;
    uint32_t reason;
    uint32_t status;
    uint32_t read_count;
    uint32_t reads[4];
} slot_result;

typedef char slot_result_must_match_slot_size[(sizeof(slot_result) == SLOT_SIZE) ? 1 : -1];

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

/* Each case is the rows of the relation, in read order. A row is one string
   of up to four fields separated by ',': start, end, group, then a flag byte
   with bit 0 partial, bit 1 open-ended, bit 2 grouped. A date is 1..6 (the
   day of April the shared table uses), 'N' for a value that is not there, or
   '?' for a value that was not read. An empty string means no rows. */
typedef struct {
    const char *rows;
} emulator_case;

#define FIELD_SEPARATOR ','
#define ROW_SEPARATOR ';'

static const emulator_case cases[SLOT_COUNT] = {
    {"1,2,p1;3,4,p1"},                  /* a person moves to another post the next day */
    {"1,4,p1;2,3,p2"},                  /* two people at the same time */
    {"1,4,p1;2,3,p1"},                  /* one person twice at the same time */
    {"1,2,p1;2,3,p1"},                  /* the last day and the first day are the same day */
    {"1,2,;3,N,"},                      /* prices of one item, no grouping */
    {"1,N,p1;5,N,p1"},                  /* two open periods of one person */
    {"1,4,p1;2,3,p1"},                  /* an overlap seen in a part */
    {"1,4,p1;?,?,?;2,3,p1"},            /* an overlap seen beside an unread row */
    {"1,2,p1"},                         /* only a part, nothing seen */
    {"1,?,p1"},                         /* an end that was not read */
    {"1,?,p1"},                         /* an end that was not read, or open, alone */
    {"1,?,p1;3,4,p1"},                  /* an end that was not read, or open, beside a later row */
    {"1,?,p1;3,4,p2"},                  /* an end that was not read, or open, beside another person */
    {"?,2,p1;5,6,p1"},                  /* a start that was not read */
    {"1,N,p1"},                         /* no end, and the rule does not call it open */
    {"N,2,p1"},                         /* no start */
    {"1,4,?;2,3,p1"},                   /* a person not read, at the same time as another row */
    {"1,2,?;3,4,p1"},                   /* a person not read, at another time */
    {"1,4,N;2,3,N"},                    /* two rows without a person at the same time */
    {"1,4,N;2,3,p1"},                   /* a row without a person beside a row with one */
    {"1,?,p1"},                         /* unread before partial */
    {"1,N,p1"},                         /* partial before empty */
};

/* The flags of the case at the same index: bit 0 partial, bit 1 open-ended,
   bit 2 grouped. The dates are day numbers 1..6; a date the table states as
   2026-04-01..2026-04-06 keeps its day of April. */
static const uint8_t case_flags[SLOT_COUNT] = {
    0x04, /* grouped */
    0x04,
    0x04,
    0x04,
    0x02, /* open-ended */
    0x06, /* open-ended, grouped */
    0x05, /* partial, grouped */
    0x04,
    0x05,
    0x04,
    0x06,
    0x06,
    0x06,
    0x04,
    0x04,
    0x06,
    0x04,
    0x04,
    0x04,
    0x04,
    0x05,
    0x05,
};

static tei_overlap_row slot_rows[8];
static size_t slot_row_count;
static size_t read_position;
static uint8_t current_flags;

static int32_t day_of(char first, char second)
{
    return (int32_t)(first - '0') * 10 + (int32_t)(second - '0');
}

static void set_date(tei_overlap_date *date, const char *text, size_t length)
{
    date->state = TEI_PRESENT;
    date->day = 0;
    if (length == 1 && text[0] == 'N') {
        date->state = TEI_NULL;
    } else if (length == 1 && text[0] == '?') {
        date->state = TEI_NOT_FETCHED;
    } else if (length == 1) {
        /* A single digit is the day of April the shared table uses. */
        date->day = day_of('0', text[0]);
    } else if (length == 10) {
        /* 2026-04-01 .. 2026-04-06: the day of April orders as the dates do. */
        date->day = day_of(text[8], text[9]);
    }
}

static tei_overlap_read_state read_relation(void *ctx, uint32_t relation,
                                            uint32_t start, uint32_t end,
                                            uint32_t group,
                                            tei_overlap_row *out, bool *coverage)
{
    (void)ctx;
    (void)relation;
    (void)start;
    (void)end;
    (void)group;
    if (read_position >= slot_row_count) {
        *coverage = (current_flags & 0x01u) == 0u;
        return TEI_OVERLAP_DONE_ROWS;
    }
    *out = slot_rows[read_position];
    ++read_position;
    *coverage = (current_flags & 0x01u) == 0u;
    return TEI_OVERLAP_MORE_ROWS;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        const char *cursor = cases[index].rows;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        current_flags = case_flags[index];
        /* Parse the rows of this case: "start,end,group" separated by ';'. */
        slot_row_count = 0;
        read_position = 0;
        while (*cursor != '\0' && slot_row_count < 8) {
            const char *row = cursor;
            const char *row_end = cursor;
            const char *fields[3];
            size_t lengths[3];
            size_t field;

            while (*row_end != '\0' && *row_end != ROW_SEPARATOR) {
                ++row_end;
            }
            fields[0] = row;
            field = 0;
            lengths[0] = 0;
            while (*cursor != '\0' && cursor != row_end && field < 3) {
                if (*cursor == FIELD_SEPARATOR) {
                    lengths[field] = (size_t)(cursor - fields[field]);
                    ++field;
                    fields[field] = cursor + 1;
                    lengths[field] = 0;
                }
                ++cursor;
            }
            lengths[field] = (size_t)(cursor - fields[field]);
            set_date(&slot_rows[slot_row_count].start, fields[0], lengths[0]);
            set_date(&slot_rows[slot_row_count].end, fields[1], lengths[1]);
            if (lengths[2] == 1 && fields[2][0] == 'N') {
                slot_rows[slot_row_count].group_state = TEI_NULL;
                slot_rows[slot_row_count].group_text = NULL;
                slot_rows[slot_row_count].group_length = 0;
            } else if (lengths[2] == 1 && fields[2][0] == '?') {
                slot_rows[slot_row_count].group_state = TEI_NOT_FETCHED;
                slot_rows[slot_row_count].group_text = NULL;
                slot_rows[slot_row_count].group_length = 0;
            } else {
                slot_rows[slot_row_count].group_state = TEI_PRESENT;
                slot_rows[slot_row_count].group_text = fields[2];
                slot_rows[slot_row_count].group_length = lengths[2];
            }
            ++slot_row_count;
            cursor = *row_end == ROW_SEPARATOR ? row_end + 1 : row_end;
        }
        /* The flags come from the case, so one compiled body serves every
           combination the table holds. The generated check that bakes a
           rule's own facts is verified by the cemit test. */
        status = tei_check_no_overlap(read_relation, NULL,
                                      TEI_ATTR_ORGANIZATION_MEMBERS,
                                      TEI_ATTR_ORGANIZATION_MEMBERSHIP_STARTS_ON,
                                      TEI_ATTR_ORGANIZATION_MEMBERSHIP_ENDS_ON,
                                      TEI_ATTR_ORGANIZATION_MEMBERSHIP_PERSON,
                                      (current_flags & 0x02u) != 0u,
                                      (current_flags & 0x04u) != 0u,
                                      &result, &reason, &about);
        tei_results[index].result = (uint32_t)result;
        tei_results[index].reason = (uint32_t)reason;
        tei_results[index].status = (uint32_t)status;
        tei_results[index].read_count = 0u;
        tei_results[index].reads[0] = 0u;
        tei_results[index].reads[1] = 0u;
        tei_results[index].reads[2] = 0u;
        tei_results[index].reads[3] = 0u;
    }
    tei_magic = MAGIC;
    for (;;) {
        /* The emulator script stops the core once it sees the magic word. */
    }
}
