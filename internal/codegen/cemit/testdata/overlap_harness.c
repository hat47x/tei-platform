/* The harness for a no-overlap rule: it holds the periods of the relation as
 * the reader reports them and prints what the generated check answered.
 *
 * Input line:  <name>|<partial>|<openEnded>|<grouped>|<rows>
 * A row is "start,end,group" with a date for present, "NULL" for a value that
 * is not there, or "?" for a value that was not read. Rows are separated by
 * ';'.
 *
 * Output line: <result>|<reason>, with an empty result when the check did not
 * answer one. The harness computes no expectation: what the answer should be
 * is written in the Go test.
 */

#include "members_rules.h"

#include <stdio.h>
#include <string.h>

#define RELATION TEI_ATTR_ORGANIZATION_MEMBERS
#define START TEI_ATTR_ORGANIZATION_MEMBERSHIP_STARTS_ON
#define END TEI_ATTR_ORGANIZATION_MEMBERSHIP_ENDS_ON
#define GROUP TEI_ATTR_ORGANIZATION_MEMBERSHIP_PERSON

#define MAX_ROWS (TEI_OVERLAP_MAX_ROWS + 1u)

static tei_overlap_row rows_data[MAX_ROWS];
static size_t rows_count;
static bool relation_partial;
static size_t read_position;

static tei_overlap_read_state read_relation(void *ctx, uint32_t relation,
                                            uint32_t start, uint32_t end,
                                            uint32_t group,
                                            tei_overlap_row *out, bool *coverage)
{
    (void)ctx;
    if (relation != RELATION || start != START || end != END || group != GROUP) {
        return TEI_OVERLAP_DONE_ROWS;
    }
    if (read_position >= rows_count) {
        *coverage = !relation_partial;
        return TEI_OVERLAP_DONE_ROWS;
    }
    *out = rows_data[read_position];
    ++read_position;
    *coverage = !relation_partial;
    return TEI_OVERLAP_MORE_ROWS;
}

static int32_t day_of(const char *text)
{
    /* The dates of the table are 2026-04-01 .. 2026-04-06. The day number is
       the day of April, which orders the same way the dates do. */
    return (int32_t)((text[8] - '0') * 10 + (text[9] - '0'));
}

static void set_date(tei_overlap_date *date, const char *text)
{
    date->state = TEI_PRESENT;
    date->day = 0;
    if (strcmp(text, "NULL") == 0) {
        date->state = TEI_NULL;
    } else if (strcmp(text, "?") == 0) {
        date->state = TEI_NOT_FETCHED;
    } else {
        date->day = day_of(text);
    }
}

static const char *result_name(tei_result result)
{
    switch (result) {
    case TEI_SATISFIED: return "satisfied";
    case TEI_NOT_SATISFIED: return "not-satisfied";
    case TEI_UNDECIDED: return "undecided";
    }
    return "?";
}

static const char *reason_name(tei_reason reason)
{
    switch (reason) {
    case TEI_REASON_NONE: return "";
    case TEI_REASON_VALUE_NULL: return "value-null";
    case TEI_REASON_VALUE_NOT_FETCHED: return "value-not-fetched";
    case TEI_REASON_RELATION_KEY_NOT_FETCHED: return "relation-key-not-fetched";
    case TEI_REASON_RELATION_PARTIALLY_READ: return "relation-partially-read";
    case TEI_REASON_RELATION_KEY_NULL: return "relation-key-null";
    /* The reasons of the other rule kinds cannot happen here, but the switch
       must name every value or the compiler warns. */
    case TEI_REASON_READ_ATTEMPT_UNKNOWN: return "read-attempt-unknown";
    }
    return "?";
}

int main(void)
{
    char line[1024];

    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[5];
        char *cursor = line;
        size_t index;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 5; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 2;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        relation_partial = strcmp(fields[1], "true") == 0;
        bool open_ended = strcmp(fields[2], "true") == 0;
        bool grouped = strcmp(fields[3], "true") == 0;
        rows_count = 0;
        read_position = 0;
        cursor = fields[4];
        while (*cursor != '\0' && rows_count < MAX_ROWS) {
            char *row = cursor;
            char *row_end = strchr(cursor, ';');
            if (row_end != NULL) {
                *row_end = '\0';
            }
            char *parts[3];
            char *scan = row;
            for (index = 0; index < 2; ++index) {
                parts[index] = scan;
                char *comma = strchr(scan, ',');
                if (comma == NULL) {
                    return 3;
                }
                *comma = '\0';
                scan = comma + 1;
            }
            parts[2] = scan;
            set_date(&rows_data[rows_count].start, parts[0]);
            set_date(&rows_data[rows_count].end, parts[1]);
            if (strcmp(parts[2], "NULL") == 0) {
                rows_data[rows_count].group_state = TEI_NULL;
                rows_data[rows_count].group_text = NULL;
                rows_data[rows_count].group_length = 0;
            } else if (strcmp(parts[2], "?") == 0) {
                rows_data[rows_count].group_state = TEI_NOT_FETCHED;
                rows_data[rows_count].group_text = NULL;
                rows_data[rows_count].group_length = 0;
            } else {
                rows_data[rows_count].group_state = TEI_PRESENT;
                rows_data[rows_count].group_text = parts[2];
                rows_data[rows_count].group_length = strlen(parts[2]);
            }
            ++rows_count;
            cursor = row_end == NULL ? cursor + strlen(cursor) : row_end + 1;
        }
        /* The flags come from the input, so one compiled body serves every
           combination the table holds. The generated check that bakes a
           rule's own facts is verified by the other test. */
        status = tei_check_no_overlap(read_relation, NULL, RELATION, START, END,
                                      GROUP, open_ended, grouped,
                                      &result, &reason, &about);
        if (status != TEI_OK) {
            printf("|%s\n", status == TEI_RANGE_INVALID ? "range-invalid" : "error");
            continue;
        }
        printf("%s|%s\n", result_name(result), reason_name(reason));
    }
    return 0;
}
