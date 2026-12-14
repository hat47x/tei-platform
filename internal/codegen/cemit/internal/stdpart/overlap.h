/* The no-overlap rule: the periods of the rows of a relation do not overlap.
 *
 * A period is the days from its first day to its last day, both included. Two
 * periods overlap when they share a day: each starts on or before the last
 * day of the other. A row without a last day is a period that never ends only
 * when the rule says so (OpenEnded). With GroupBy, two rows are compared only
 * when they hold the same value for it.
 *
 * The algebra is the Kleene three-valued one: certain answers are yes and no,
 * and "not known yet" stays unknown until a certain answer settles it. The
 * rule answers as the evaluator answers (the Go table in
 * internal/codegen/overlapexpectations is the shared authority):
 *
 *   - an overlap that was certainly seen settles the rule as not satisfied
 *     whatever else is unknown;
 *   - an unread date that could still produce an overlap leaves the rule
 *     undecided, reported before what reading more could not settle;
 *   - a group value that was not read, at a time where a pair might overlap,
 *     leaves the rule undecided;
 *   - a relation of which only a part was read leaves the rule undecided;
 *   - a row whose period is not stated (a date that is not there) leaves the
 *     rule undecided, because the rule speaks about periods;
 *   - a pair whose group membership is not stated leaves the rule undecided;
 *   - otherwise the rule is satisfied.
 */

#ifndef TEI_OVERLAP_H
#define TEI_OVERLAP_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

/* One date of a period: present with a day number, or absent with a state. */
typedef struct {
    tei_value_state state;
    int32_t day;
} tei_overlap_date;

/* One row of the relation: the two dates of its period and its group value.
   group is read only when the rule groups. */
typedef struct {
    tei_overlap_date start;
    tei_overlap_date end;
    tei_value_state group_state;
    const char *group_text;
    size_t group_length;
} tei_overlap_row;

/* The reader reports one row per call and returns TEI_OVERLAP_MORE_ROWS
   while more rows follow and TEI_OVERLAP_DONE_ROWS after the last one.
   coverage is set to true when the reader read every row of the relation and
   false when it read only a part; it is meaningful only after the last row. */
typedef enum {
    TEI_OVERLAP_MORE_ROWS = 1,
    TEI_OVERLAP_DONE_ROWS = 2
} tei_overlap_read_state;

typedef tei_overlap_read_state (*tei_overlap_read_fn)(
    void *context, uint32_t relation, uint32_t start, uint32_t end,
    uint32_t group, tei_overlap_row *out, bool *coverage);

/* The most rows one evaluation remembers. The number is declared at
   generation time, because deciding the rule needs every pair. */
#ifndef TEI_OVERLAP_MAX_ROWS
#define TEI_OVERLAP_MAX_ROWS 32
#endif

/* The standard part uses one shared row buffer. Serialize checks using this
   bundle and do not invoke another no-overlap check from its reader. Any
   present group text must stay valid and unchanged until the check returns. */
tei_status tei_check_no_overlap(tei_overlap_read_fn read, void *ctx,
                                uint32_t relation, uint32_t start, uint32_t end,
                                uint32_t group, bool open_ended, bool grouped,
                                tei_result *result, tei_reason *reason,
                                uint32_t *about);

#endif
