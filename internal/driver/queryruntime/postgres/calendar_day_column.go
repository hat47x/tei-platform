package postgresquery

import (
	"database/sql"
	"fmt"
	"time"

	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/semantic"
)

// A calendar day stored as a PostgreSQL `date` column reaches the read as a
// `time.Time`, because that is what the driver hands back for that column type.
// The view then prints the moment (`2026-03-31T00:00:00Z`) instead of the day,
// which decision section 7 refuses: a moment's day depends on a zone the record
// does not hold, and the reader of a calendar day takes ONLY `YYYY-MM-DD` text.
// Measured on main `b744369158`: a `date` column read through `tei view
// -format json` reported `2026-03-31T00:00:00Z` for a row whose day is 2026-03-31.
//
// The conversion belongs where the column's type is known, which is here: the
// runner asks the driver for the result column types and turns a `date` column's
// value into the `YYYY-MM-DD` text the reader expects. A `timestamp` column is
// left as the moment it is, so the reader still refuses it as a calendar date
// instead of silently taking the machine's day.
const postgresDateColumnType = "DATE"

// calendarDayColumns reports, by column position, which result columns the
// driver reports as a calendar day. A column with no reported type is not a day.
func calendarDayColumns(columnTypes []*sql.ColumnType) []bool {
	names := make([]string, len(columnTypes))
	for i, columnType := range columnTypes {
		if columnType == nil {
			continue
		}
		names[i] = columnType.DatabaseTypeName()
	}
	return calendarDayColumnsByTypeName(names)
}

// calendarDayColumnsByTypeName is calendarDayColumns over the driver's type
// names, so the rule can be stated without a live driver: only the day type is a
// day, and every other name (including the empty one) is not.
func calendarDayColumnsByTypeName(names []string) []bool {
	isDay := make([]bool, len(names))
	for i, name := range names {
		isDay[i] = name == postgresDateColumnType
	}
	return isDay
}

// asCalendarDayText turns one day column's value into the YYYY-MM-DD text the
// reader reads as a day. Anything that is not a moment is passed through: a NULL
// and the text a driver may hand back need no conversion, and a value of another
// Go type is the reader's own refusal to make.
func asCalendarDayText(value any) any {
	moment, ok := value.(time.Time)
	if !ok {
		return value
	}
	return moment.Format("2006-01-02")
}

// calendarDayValues applies asCalendarDayText to the columns calendarDayColumns
// marked and leaves every other column as it was.
func calendarDayValues(values []any, isDay []bool) {
	for i := range values {
		if i < len(isDay) && isDay[i] {
			values[i] = asCalendarDayText(values[i])
		}
	}
}

// The read names the day type once: this package holds no second table of types,
// and the raw execution it returns is the runner's own shape.
var _ = semantic.CalendarDate{}
var _ = fmt.Sprintf
var _ = sqlquery.RawExecution{}
