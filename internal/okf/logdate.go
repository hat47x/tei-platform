package okf

import (
	"regexp"
	"time"
)

// okfLogDateHeading matches exactly YYYY-MM-DD, the date heading form OKF v0.2
// section 9 requires in a log.md.
func okfLogDateHeading() *regexp.Regexp {
	return regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
}

const monthName = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\.?`

// dateLikeHeading recognises a heading written as a date in some other form:
// three numeric parts (2026-5-22, 22/05/2026, 2026.05.22) or an English month
// name with a day (May 22, 22 May 2026, July 1, 2026). Section 9 governs date
// headings only, so a heading that is not a date at all (## Notes) is not held
// to the ISO form; it is reported as an F1 observation instead.
var dateLikeHeading = regexp.MustCompile(`(?i)^(?:` +
	`\d{1,4}[-/.]\d{1,2}[-/.]\d{1,4}` +
	`|` + monthName + `\s+\d{1,2}(?:st|nd|rd|th)?(?:,?\s+\d{4})?` +
	`|\d{1,2}(?:st|nd|rd|th)?\s+` + monthName + `(?:,?\s+\d{4})?` +
	`)$`)

// logHeadingKind classifies one `## ` heading of a log.md.
type logHeadingKind int

const (
	logHeadingValidDate logHeadingKind = iota // YYYY-MM-DD and a real calendar date
	logHeadingBadDate                         // written as a date, but not a valid ISO 8601 calendar date
	logHeadingNotDate                         // not a date heading at all
)

func classifyLogHeading(heading string) logHeadingKind {
	if logDateLine.MatchString(heading) {
		// ISO 8601 YYYY-MM-DD denotes a calendar date; 2026-02-30 has the shape but is not one.
		if _, err := time.Parse("2006-01-02", heading); err == nil {
			return logHeadingValidDate
		}
		return logHeadingBadDate
	}
	if dateLikeHeading.MatchString(heading) {
		return logHeadingBadDate
	}
	return logHeadingNotDate
}
