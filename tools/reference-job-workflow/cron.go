package jobflow

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// cronExpression is a parsed five-field cron expression. The parser supports
// the subset the reference runner can explain: "*", numbers, ranges, steps and
// comma lists, plus weekday and month names. It refuses six-field expressions
// (seconds) because the scheduler ticks by the minute.
type cronExpression struct {
	minute cronField
	hour   cronField
	dom    cronField
	month  cronField
	dow    cronField
}

type cronField struct {
	values map[int]bool
	any    bool
}

func (f cronField) matches(value int) bool { return f.any || f.values[value] }

var weekdayNames = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
	"7": 0,
}

var monthNames = map[string]int{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

func parseCron(expression string) (*cronExpression, error) {
	fields := strings.Fields(expression)
	if len(fields) != 5 {
		return nil, fmt.Errorf("%q has %d fields, want five (minute hour day-of-month month day-of-week)", expression, len(fields))
	}
	parsed := &cronExpression{}
	var err error
	if parsed.minute, err = parseCronField(fields[0], 0, 59, nil); err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	if parsed.hour, err = parseCronField(fields[1], 0, 23, nil); err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	if parsed.dom, err = parseCronField(fields[2], 1, 31, nil); err != nil {
		return nil, fmt.Errorf("day-of-month: %w", err)
	}
	if parsed.month, err = parseCronField(fields[3], 1, 12, monthNames); err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	if parsed.dow, err = parseCronField(fields[4], 0, 6, weekdayNames); err != nil {
		return nil, fmt.Errorf("day-of-week: %w", err)
	}
	return parsed, nil
}

func parseCronField(field string, minimum, maximum int, names map[string]int) (cronField, error) {
	result := cronField{values: map[int]bool{}}
	normalize := func(value int) (int, error) {
		// Seven is Sunday in the common five-field dialect; the field uses
		// 0-6 internally.
		if maximum == 6 && value == 7 {
			value = 0
		}
		if value < minimum || value > maximum {
			return 0, fmt.Errorf("value %d is outside %d-%d", value, minimum, maximum)
		}
		return value, nil
	}
	if field == "*" {
		result.any = true
		return result, nil
	}
	if field == "" {
		return result, fmt.Errorf("an empty field is refused")
	}
	for _, part := range strings.Split(field, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			return result, fmt.Errorf("an empty list item is refused")
		}
		if item == "*" {
			result.any = true
			continue
		}
		if strings.HasPrefix(item, "*/") {
			step, err := strconv.Atoi(strings.TrimPrefix(item, "*/"))
			if err != nil || step <= 0 {
				return result, fmt.Errorf("step %q is not a positive integer", item)
			}
			for value := minimum; value <= maximum; value += step {
				result.values[value] = true
			}
			continue
		}
		if strings.Contains(item, "-") {
			bounds := strings.SplitN(item, "-", 2)
			step := 1
			endText := bounds[1]
			if strings.Contains(endText, "/") {
				stepParts := strings.SplitN(endText, "/", 2)
				endText = stepParts[0]
				parsedStep, err := strconv.Atoi(stepParts[1])
				if err != nil || parsedStep <= 0 {
					return result, fmt.Errorf("step in %q is not a positive integer", item)
				}
				step = parsedStep
			}
			start, err := cronValue(bounds[0], names)
			if err != nil {
				return result, err
			}
			end, err := cronValue(endText, names)
			if err != nil {
				return result, err
			}
			if start, err = normalize(start); err != nil {
				return result, err
			}
			if end, err = normalize(end); err != nil {
				return result, err
			}
			if start > end {
				return result, fmt.Errorf("range %q starts after it ends", item)
			}
			for value := start; value <= end; value += step {
				result.values[value] = true
			}
			continue
		}
		value, err := cronValue(item, names)
		if err != nil {
			return result, err
		}
		if value, err = normalize(value); err != nil {
			return result, err
		}
		result.values[value] = true
	}
	if len(result.values) == 0 && !result.any {
		return result, fmt.Errorf("field %q selects no value", field)
	}
	return result, nil
}

func cronValue(text string, names map[string]int) (int, error) {
	if names != nil {
		if value, ok := names[strings.ToUpper(strings.TrimSpace(text))]; ok {
			return value, nil
		}
	}
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, fmt.Errorf("%q is not a number%s", text, nameHint(names))
	}
	return value, nil
}

func nameHint(names map[string]int) string {
	if len(names) == 0 {
		return ""
	}
	keys := make([]string, 0, len(names))
	for name := range names {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	return " or one of " + strings.Join(keys, ", ")
}

func (c *cronExpression) matches(t time.Time) bool {
	return c.minute.matches(t.Minute()) &&
		c.hour.matches(t.Hour()) &&
		c.dom.matches(t.Day()) &&
		c.month.matches(int(t.Month())) &&
		c.dow.matches(int(t.Weekday()))
}

// nextAtOrAfter returns the first matching minute at or after start. A
// expression that never matches (for example 31 February) is refused instead
// of returning a zero time.
func (c *cronExpression) nextAtOrAfter(start time.Time) (time.Time, error) {
	cursor := start.Truncate(time.Minute)
	limit := cursor.AddDate(5, 0, 0)
	for !cursor.After(limit) {
		if c.matches(cursor) {
			return cursor, nil
		}
		cursor = cursor.Add(time.Minute)
	}
	return time.Time{}, fmt.Errorf("cron expression matches no minute within five years")
}
